package domain

import (
	"context"
	"fmt"
	"moeserver/shared/domain"
)

// IdentityVerificationDomainService 实名认证领域服务
type IdentityVerificationDomainService struct {
	encryptionService EncryptionService
	auditService      AuditService
}

// NewIdentityVerificationDomainService 创建实名认证领域服务
func NewIdentityVerificationDomainService(
	encryptionService EncryptionService,
	auditService AuditService,
) *IdentityVerificationDomainService {
	return &IdentityVerificationDomainService{
		encryptionService: encryptionService,
		auditService:      auditService,
	}
}

// CreateVerificationData 创建加密的认证数据
func (s *IdentityVerificationDomainService) CreateVerificationData(
	ctx context.Context,
	realName, idNumber string,
) (*EncryptedVerificationData, error) {
	// 验证输入数据
	if err := ValidateRealName(realName); err != nil {
		return nil, err
	}

	if err := ValidateIDNumber(idNumber); err != nil {
		return nil, err
	}

	// 创建哈希数据
	hashedRealName, hashedIDNumber, err := CreateHashedData(realName, idNumber)
	if err != nil {
		return nil, err
	}

	// 加密真实姓名
	encryptedRealName, keyVersion, err := s.encryptionService.EncryptData(ctx, realName)
	if err != nil {
		return nil, fmt.Errorf("failed to encrypt real name: %w", err)
	}

	// 加密身份证号码
	encryptedIDNumber, keyVersion2, err := s.encryptionService.EncryptData(ctx, idNumber)
	if err != nil {
		return nil, fmt.Errorf("failed to encrypt ID number: %w", err)
	}

	// 确保使用相同的密钥版本
	if keyVersion != keyVersion2 {
		return nil, domain.NewInfrastructureError("encryption key version mismatch")
	}

	// 创建加密数据对象
	verificationData, err := NewEncryptedVerificationData(
		encryptedRealName,
		encryptedIDNumber,
		hashedRealName,
		hashedIDNumber,
		keyVersion,
	)
	if err != nil {
		return nil, err
	}

	return verificationData, nil
}

// DecryptVerificationData 解密认证数据
func (s *IdentityVerificationDomainService) DecryptVerificationData(
	ctx context.Context,
	verificationData *EncryptedVerificationData,
) (realName, idNumber string, err error) {
	if verificationData == nil {
		return "", "", domain.NewValidationError("verification data cannot be nil")
	}

	// 解密真实姓名
	realName, err = s.encryptionService.DecryptData(
		ctx,
		verificationData.EncryptedRealName(),
		verificationData.EncryptionKeyVersion(),
	)
	if err != nil {
		return "", "", fmt.Errorf("failed to decrypt real name: %w", err)
	}

	// 解密身份证号码
	idNumber, err = s.encryptionService.DecryptData(
		ctx,
		verificationData.EncryptedIDNumber(),
		verificationData.EncryptionKeyVersion(),
	)
	if err != nil {
		return "", "", fmt.Errorf("failed to decrypt ID number: %w", err)
	}

	return realName, idNumber, nil
}

// CreateMaskedData 创建脱敏数据
func (s *IdentityVerificationDomainService) CreateMaskedData(
	ctx context.Context,
	verificationData *EncryptedVerificationData,
) (*MaskedVerificationData, error) {
	// 解密数据
	realName, idNumber, err := s.DecryptVerificationData(ctx, verificationData)
	if err != nil {
		return nil, err
	}

	// 创建脱敏数据
	maskedData := NewMaskedVerificationData(realName, idNumber)

	return maskedData, nil
}

// ValidateVerificationTransition 验证认证状态转换
func (s *IdentityVerificationDomainService) ValidateVerificationTransition(
	verification *IdentityVerification,
	targetStatus VerificationStatus,
	actorID, actorType string,
) error {
	if verification == nil {
		return domain.NewValidationError("verification cannot be nil")
	}

	if actorID == "" {
		return domain.NewValidationError("actor ID cannot be empty")
	}

	if actorType == "" {
		return domain.NewValidationError("actor type cannot be empty")
	}

	// 验证状态转换规则
	if err := verification.Status().Validate(targetStatus); err != nil {
		return err
	}

	// 验证操作权限
	switch targetStatus {
	case StatusVerified, StatusRejected:
		// 只有管理员可以审核
		if actorType != "admin" && actorType != "super_admin" {
			return domain.NewForbiddenError("only admins can verify or reject identity verification")
		}
	case StatusExpired:
		// 只有系统可以设置过期
		if actorType != "system" {
			return domain.NewForbiddenError("only system can expire identity verification")
		}
	case StatusPending:
		// 重新提交只能由用户本人或系统执行
		if actorType == "user" && actorID != verification.UserID() {
			return domain.NewForbiddenError("users can only resubmit their own verification")
		}
	}

	return nil
}

// CheckDuplicateVerification 检查重复认证
func (s *IdentityVerificationDomainService) CheckDuplicateVerification(
	ctx context.Context,
	repository IdentityVerificationRepository,
	hashedIDNumber string,
	excludeUserID string,
) error {
	// 根据身份证号码哈希查找现有记录
	existingVerification, err := repository.FindByHashedIDNumber(ctx, hashedIDNumber)
	if err != nil {
		// 如果是未找到错误，说明没有重复，这是正常的
		if domain.IsNotFoundError(err) {
			return nil
		}
		return fmt.Errorf("failed to check duplicate verification: %w", err)
	}

	// 如果找到记录且不是同一用户，则为重复认证
	if existingVerification.UserID() != excludeUserID {
		return domain.NewBusinessRuleError("identity number already used for verification")
	}

	return nil
}

// MaskedVerificationData 脱敏的认证数据
type MaskedVerificationData struct {
	maskedRealName string
	maskedIDNumber string
}

// NewMaskedVerificationData 创建脱敏认证数据
func NewMaskedVerificationData(realName, idNumber string) *MaskedVerificationData {
	return &MaskedVerificationData{
		maskedRealName: maskRealName(realName),
		maskedIDNumber: maskIDNumber(idNumber),
	}
}

// MaskedRealName 获取脱敏的真实姓名
func (m *MaskedVerificationData) MaskedRealName() string {
	return m.maskedRealName
}

// MaskedIDNumber 获取脱敏的身份证号码
func (m *MaskedVerificationData) MaskedIDNumber() string {
	return m.maskedIDNumber
}

// maskRealName 脱敏真实姓名
func maskRealName(realName string) string {
	runes := []rune(realName)
	if len(runes) <= 1 {
		return realName
	}

	if len(runes) == 2 {
		return string(runes[0]) + "*"
	}

	// 保留首尾字符，中间用*替换
	masked := make([]rune, len(runes))
	masked[0] = runes[0]
	masked[len(runes)-1] = runes[len(runes)-1]

	for i := 1; i < len(runes)-1; i++ {
		masked[i] = '*'
	}

	return string(masked)
}

// maskIDNumber 脱敏身份证号码
func maskIDNumber(idNumber string) string {
	if len(idNumber) != 18 {
		return idNumber
	}

	// 保留前4位和后4位，中间用*替换
	return idNumber[:4] + "**********" + idNumber[14:]
}
