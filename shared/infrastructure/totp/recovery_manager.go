package totp

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math/big"
	"strings"
	"time"
)

// RecoveryCodeManager 恢复代码管理器接口
type RecoveryCodeManager interface {
	GenerateRecoveryCodes(ctx context.Context, userID string, count int) ([]string, error)
	ValidateRecoveryCode(ctx context.Context, userID, code string) error
	GetRecoveryCodesStatus(ctx context.Context, userID string) (*RecoveryCodesStatus, error)
	RegenerateRecoveryCodes(ctx context.Context, userID string) ([]string, error)
}

// RecoveryCodesStatus 恢复代码状态
type RecoveryCodesStatus struct {
	UserID        string    `json:"user_id"`
	TotalCodes    int       `json:"total_codes"`
	UsedCodes     int       `json:"used_codes"`
	RemainingCodes int      `json:"remaining_codes"`
	LastUsedAt    *time.Time `json:"last_used_at"`
	CreatedAt     time.Time `json:"created_at"`
}

// recoveryCodeManager 恢复代码管理器实现
type recoveryCodeManager struct {
	config     *TOTPConfig
	repository TOTPRepository
	cache      TOTPCache
}

// NewRecoveryCodeManager 创建恢复代码管理器
func NewRecoveryCodeManager(config *TOTPConfig, repository TOTPRepository, cache TOTPCache) RecoveryCodeManager {
	return &recoveryCodeManager{
		config:     config,
		repository: repository,
		cache:      cache,
	}
}

// GenerateRecoveryCodes 生成恢复代码
func (r *recoveryCodeManager) GenerateRecoveryCodes(ctx context.Context, userID string, count int) ([]string, error) {
	if count <= 0 {
		count = r.config.RecoveryCodesCount
	}

	codes := make([]string, count)
	recoveryCodeEntities := make([]RecoveryCode, count)

	// 生成指定数量的恢复代码
	for i := 0; i < count; i++ {
		code, err := r.generateSingleRecoveryCode()
		if err != nil {
			return nil, fmt.Errorf("failed to generate recovery code %d: %w", i, err)
		}

		codes[i] = code
		
		// 创建恢复代码实体
		recoveryCodeEntities[i] = RecoveryCode{
			UserID:    userID,
			CodeHash:  r.hashRecoveryCode(code),
			Used:      false,
			CreatedAt: time.Now(),
		}
	}

	// 保存到数据库
	if err := r.repository.SaveRecoveryCodes(ctx, userID, recoveryCodeEntities); err != nil {
		return nil, fmt.Errorf("failed to save recovery codes: %w", err)
	}

	return codes, nil
}

// ValidateRecoveryCode 验证恢复代码
func (r *recoveryCodeManager) ValidateRecoveryCode(ctx context.Context, userID, code string) error {
	// 验证代码格式
	if err := r.validateRecoveryCodeFormat(code); err != nil {
		return err
	}

	// 计算代码哈希
	codeHash := r.hashRecoveryCode(code)

	// 获取用户的恢复代码
	recoveryCodes, err := r.repository.GetRecoveryCodes(ctx, userID)
	if err != nil {
		return fmt.Errorf("failed to get recovery codes: %w", err)
	}

	// 查找匹配的恢复代码
	var foundCode *RecoveryCode
	for i := range recoveryCodes {
		if recoveryCodes[i].CodeHash == codeHash {
			foundCode = &recoveryCodes[i]
			break
		}
	}

	if foundCode == nil {
		return ErrInvalidRecoveryCode
	}

	if foundCode.Used {
		return ErrRecoveryCodeUsed
	}

	// 标记代码为已使用
	if err := r.repository.MarkRecoveryCodeUsed(ctx, userID, codeHash); err != nil {
		return fmt.Errorf("failed to mark recovery code as used: %w", err)
	}

	return nil
}

// GetRecoveryCodesStatus 获取恢复代码状态
func (r *recoveryCodeManager) GetRecoveryCodesStatus(ctx context.Context, userID string) (*RecoveryCodesStatus, error) {
	recoveryCodes, err := r.repository.GetRecoveryCodes(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get recovery codes: %w", err)
	}

	status := &RecoveryCodesStatus{
		UserID:     userID,
		TotalCodes: len(recoveryCodes),
		UsedCodes:  0,
	}

	var lastUsedAt *time.Time
	var createdAt time.Time

	for i, code := range recoveryCodes {
		if i == 0 {
			createdAt = code.CreatedAt
		}
		
		if code.Used {
			status.UsedCodes++
			if code.UsedAt != nil && (lastUsedAt == nil || code.UsedAt.After(*lastUsedAt)) {
				lastUsedAt = code.UsedAt
			}
		}
	}

	status.RemainingCodes = status.TotalCodes - status.UsedCodes
	status.LastUsedAt = lastUsedAt
	status.CreatedAt = createdAt

	return status, nil
}

// RegenerateRecoveryCodes 重新生成恢复代码
func (r *recoveryCodeManager) RegenerateRecoveryCodes(ctx context.Context, userID string) ([]string, error) {
	// 删除现有的恢复代码（通过生成新的来覆盖）
	return r.GenerateRecoveryCodes(ctx, userID, r.config.RecoveryCodesCount)
}

// generateSingleRecoveryCode 生成单个恢复代码
func (r *recoveryCodeManager) generateSingleRecoveryCode() (string, error) {
	// 生成指定长度的随机数字代码
	const charset = "0123456789"
	code := make([]byte, r.config.RecoveryCodeLength)

	for i := range code {
		// 生成0到9之间的随机数
		num, err := rand.Int(rand.Reader, big.NewInt(10))
		if err != nil {
			return "", fmt.Errorf("failed to generate random number: %w", err)
		}
		code[i] = charset[num.Int64()]
	}

	return string(code), nil
}

// hashRecoveryCode 计算恢复代码的哈希值
func (r *recoveryCodeManager) hashRecoveryCode(code string) string {
	hash := sha256.Sum256([]byte(code))
	return hex.EncodeToString(hash[:])
}

// validateRecoveryCodeFormat 验证恢复代码格式
func (r *recoveryCodeManager) validateRecoveryCodeFormat(code string) error {
	// 移除空格和特殊字符
	code = strings.TrimSpace(code)
	
	if len(code) != r.config.RecoveryCodeLength {
		return fmt.Errorf("recovery code must be %d digits, got %d", r.config.RecoveryCodeLength, len(code))
	}

	// 验证是否为纯数字
	for _, char := range code {
		if char < '0' || char > '9' {
			return fmt.Errorf("recovery code must contain only digits")
		}
	}

	return nil
}

// IsRecoveryCodeLow 检查恢复代码数量是否过低
func (r *recoveryCodeManager) IsRecoveryCodeLow(ctx context.Context, userID string) (bool, error) {
	status, err := r.GetRecoveryCodesStatus(ctx, userID)
	if err != nil {
		return false, err
	}

	// 如果剩余代码少于3个，认为数量过低
	return status.RemainingCodes < 3, nil
}

// FormatRecoveryCode 格式化恢复代码显示（添加分隔符）
func (r *recoveryCodeManager) FormatRecoveryCode(code string) string {
	if len(code) != r.config.RecoveryCodeLength {
		return code
	}

	// 将8位代码格式化为 XXXX-XXXX 的形式
	if r.config.RecoveryCodeLength == 8 {
		return fmt.Sprintf("%s-%s", code[:4], code[4:])
	}

	return code
}

// ParseRecoveryCode 解析格式化的恢复代码（移除分隔符）
func (r *recoveryCodeManager) ParseRecoveryCode(formattedCode string) string {
	// 移除所有非数字字符
	var result strings.Builder
	for _, char := range formattedCode {
		if char >= '0' && char <= '9' {
			result.WriteRune(char)
		}
	}
	return result.String()
}