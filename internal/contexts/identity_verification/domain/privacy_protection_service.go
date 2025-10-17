package domain

import (
	"context"
	"fmt"
	"time"

	"moeserver/shared/domain"
)

// AccessLevel 访问级别枚举
type AccessLevel int

const (
	AccessLevelPublic AccessLevel = iota // 公开级别（无敏感信息）
	AccessLevelBasic                     // 基础级别（脱敏信息）
	AccessLevelFull                      // 完整级别（完整信息，需要超级管理员权限）
)

// String 返回访问级别的字符串表示
func (al AccessLevel) String() string {
	switch al {
	case AccessLevelPublic:
		return "public"
	case AccessLevelBasic:
		return "basic"
	case AccessLevelFull:
		return "full"
	default:
		return "unknown"
	}
}

// PrivacyProtectedData 隐私保护数据接口
type PrivacyProtectedData interface {
	// GetPublicView 获取公开视图（无敏感信息）
	GetPublicView() interface{}
	// GetBasicView 获取基础视图（脱敏信息）
	GetBasicView() interface{}
	// GetFullView 获取完整视图（完整信息）
	GetFullView() interface{}
	// GetAccessLevel 获取当前访问级别
	GetAccessLevel() AccessLevel
}

// DesensitizedIdentityData 脱敏身份数据
type DesensitizedIdentityData struct {
	RealName string `json:"real_name"` // 脱敏后的姓名，如"张*明"
	IDNumber string `json:"id_number"` // 脱敏后的身份证号，如"110101********1234"
}

// FullIdentityData 完整身份数据（仅供超级管理员访问）
type FullIdentityData struct {
	RealName string `json:"real_name"` // 完整姓名
	IDNumber string `json:"id_number"` // 完整身份证号
}

// PublicIdentityData 公开身份数据（无敏感信息）
type PublicIdentityData struct {
	HasVerification bool   `json:"has_verification"` // 是否有认证记录
	Status          string `json:"status"`           // 认证状态
}

// PrivacyProtectedIdentityData 隐私保护的身份数据
type PrivacyProtectedIdentityData struct {
	publicData       *PublicIdentityData
	desensitizedData *DesensitizedIdentityData
	fullData         *FullIdentityData
	accessLevel      AccessLevel
}

// NewPrivacyProtectedIdentityData 创建隐私保护的身份数据
func NewPrivacyProtectedIdentityData(
	hasVerification bool,
	status string,
	desensitizedRealName, desensitizedIDNumber string,
	fullRealName, fullIDNumber string,
	accessLevel AccessLevel,
) *PrivacyProtectedIdentityData {
	return &PrivacyProtectedIdentityData{
		publicData: &PublicIdentityData{
			HasVerification: hasVerification,
			Status:          status,
		},
		desensitizedData: &DesensitizedIdentityData{
			RealName: desensitizedRealName,
			IDNumber: desensitizedIDNumber,
		},
		fullData: &FullIdentityData{
			RealName: fullRealName,
			IDNumber: fullIDNumber,
		},
		accessLevel: accessLevel,
	}
}

// GetPublicView 获取公开视图
func (p *PrivacyProtectedIdentityData) GetPublicView() interface{} {
	return p.publicData
}

// GetBasicView 获取基础视图（脱敏信息）
func (p *PrivacyProtectedIdentityData) GetBasicView() interface{} {
	return p.desensitizedData
}

// GetFullView 获取完整视图
func (p *PrivacyProtectedIdentityData) GetFullView() interface{} {
	return p.fullData
}

// GetAccessLevel 获取当前访问级别
func (p *PrivacyProtectedIdentityData) GetAccessLevel() AccessLevel {
	return p.accessLevel
}

// PrivacyProtectionService 隐私保护服务接口
type PrivacyProtectionService interface {
	// 数据脱敏
	DesensitizeRealName(realName string) string
	DesensitizeIDNumber(idNumber string) string

	// 访问控制
	CheckAccessPermission(ctx context.Context, userID string, targetUserID string, requiredLevel AccessLevel) error

	// 数据分级处理
	ProcessIdentityDataByAccessLevel(ctx context.Context, data *EncryptedVerificationData, accessLevel AccessLevel) (PrivacyProtectedData, error)

	// 审计日志
	LogDataAccess(ctx context.Context, accessorID, targetUserID string, accessLevel AccessLevel, operation string) error
}

// DefaultPrivacyProtectionService 默认隐私保护服务实现
type DefaultPrivacyProtectionService struct {
	encryptionService EncryptionService
	auditService      AuditService
	rbacService       RBACService // 用于权限检查
}

// NewDefaultPrivacyProtectionService 创建默认隐私保护服务
func NewDefaultPrivacyProtectionService(
	encryptionService EncryptionService,
	auditService AuditService,
	rbacService RBACService,
) *DefaultPrivacyProtectionService {
	return &DefaultPrivacyProtectionService{
		encryptionService: encryptionService,
		auditService:      auditService,
		rbacService:       rbacService,
	}
}

// DesensitizeRealName 脱敏真实姓名
func (s *DefaultPrivacyProtectionService) DesensitizeRealName(realName string) string {
	if realName == "" {
		return ""
	}

	runes := []rune(realName)
	length := len(runes)

	if length <= 1 {
		return "*"
	} else if length == 2 {
		return string(runes[0]) + "*"
	} else {
		// 对于3个字符以上的姓名，保留首尾字符，中间用*替代
		result := string(runes[0])
		for i := 1; i < length-1; i++ {
			result += "*"
		}
		result += string(runes[length-1])
		return result
	}
}

// DesensitizeIDNumber 脱敏身份证号码
func (s *DefaultPrivacyProtectionService) DesensitizeIDNumber(idNumber string) string {
	if len(idNumber) != 18 {
		return "***************"
	}

	// 保留前6位（地区码）和后4位，中间8位用*替代
	return idNumber[:6] + "********" + idNumber[14:]
}

// CheckAccessPermission 检查访问权限
func (s *DefaultPrivacyProtectionService) CheckAccessPermission(ctx context.Context, userID string, targetUserID string, requiredLevel AccessLevel) error {
	// 用户可以访问自己的基础信息
	if userID == targetUserID && requiredLevel <= AccessLevelBasic {
		return nil
	}

	// 检查是否有管理员权限（可访问脱敏信息）
	if requiredLevel == AccessLevelBasic {
		hasAdminPermission, err := s.rbacService.HasPermission(ctx, userID, "identity_verification.view_basic")
		if err != nil {
			return fmt.Errorf("failed to check admin permission: %w", err)
		}
		if hasAdminPermission {
			return nil
		}
	}

	// 检查是否有超级管理员权限（可访问完整信息）
	if requiredLevel == AccessLevelFull {
		isSuperAdmin, err := s.rbacService.IsSuperAdmin(ctx, userID)
		if err != nil {
			return fmt.Errorf("failed to check super admin permission: %w", err)
		}
		if !isSuperAdmin {
			return domain.NewForbiddenError("super admin permission required for full access")
		}
		return nil
	}

	return domain.NewForbiddenError("insufficient permission for requested access level")
}

// ProcessIdentityDataByAccessLevel 根据访问级别处理身份数据
func (s *DefaultPrivacyProtectionService) ProcessIdentityDataByAccessLevel(ctx context.Context, data *EncryptedVerificationData, accessLevel AccessLevel) (PrivacyProtectedData, error) {
	if data == nil {
		return nil, domain.NewValidationError("encrypted verification data cannot be nil")
	}

	var fullRealName, fullIDNumber string
	var err error

	// 只有在需要完整或脱敏数据时才解密
	if accessLevel >= AccessLevelBasic {
		fullRealName, err = s.encryptionService.DecryptData(ctx, data.EncryptedRealName(), data.EncryptionKeyVersion())
		if err != nil {
			return nil, fmt.Errorf("failed to decrypt real name: %w", err)
		}

		fullIDNumber, err = s.encryptionService.DecryptData(ctx, data.EncryptedIDNumber(), data.EncryptionKeyVersion())
		if err != nil {
			return nil, fmt.Errorf("failed to decrypt ID number: %w", err)
		}
	}

	// 生成脱敏数据
	var desensitizedRealName, desensitizedIDNumber string
	if accessLevel >= AccessLevelBasic {
		desensitizedRealName = s.DesensitizeRealName(fullRealName)
		desensitizedIDNumber = s.DesensitizeIDNumber(fullIDNumber)
	}

	// 根据访问级别返回相应数据
	protectedData := NewPrivacyProtectedIdentityData(
		true,       // 有认证记录
		"verified", // 状态（这里简化处理，实际应该从上下文获取）
		desensitizedRealName,
		desensitizedIDNumber,
		fullRealName,
		fullIDNumber,
		accessLevel,
	)

	return protectedData, nil
}

// LogDataAccess 记录数据访问日志
func (s *DefaultPrivacyProtectionService) LogDataAccess(ctx context.Context, accessorID, targetUserID string, accessLevel AccessLevel, operation string) error {
	auditEvent := IdentityDataAccessAuditEvent{
		VerificationID: "", // 这里可能需要从上下文获取
		UserID:         targetUserID,
		AccessorID:     accessorID,
		AccessorType:   "user",
		AccessType:     operation,
		IPAddress:      getIPFromContext(ctx),
		UserAgent:      getUserAgentFromContext(ctx),
		AccessedAt:     time.Now(),
		Details: map[string]interface{}{
			"access_level": accessLevel.String(),
			"operation":    operation,
		},
	}

	return s.auditService.LogIdentityDataAccess(ctx, auditEvent)
}

// RBACService RBAC服务接口（用于权限检查）
type RBACService interface {
	HasPermission(ctx context.Context, userID, permission string) (bool, error)
	IsSuperAdmin(ctx context.Context, userID string) (bool, error)
}

// 辅助函数：从上下文获取IP地址
func getIPFromContext(ctx context.Context) string {
	if ip, ok := ctx.Value("ip_address").(string); ok {
		return ip
	}
	return ""
}

// 辅助函数：从上下文获取用户代理
func getUserAgentFromContext(ctx context.Context) string {
	if ua, ok := ctx.Value("user_agent").(string); ok {
		return ua
	}
	return ""
}
