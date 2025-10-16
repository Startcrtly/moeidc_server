package totp

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
	"moeserver/shared/infrastructure/logging"
	"time"
)

// TOTPService TOTP服务接口
type TOTPService interface {
	// 密钥管理
	GenerateSecret(ctx context.Context, userID string) (*TOTPSecret, error)
	EnableTOTP(ctx context.Context, userID, secret, code string) error
	DisableTOTP(ctx context.Context, userID string) error

	// 验证码验证
	ValidateCode(ctx context.Context, userID, code string) (*ValidationResult, error)

	// 恢复代码
	GenerateRecoveryCodes(ctx context.Context, userID string) ([]string, error)
	ValidateRecoveryCode(ctx context.Context, userID, code string) error

	// 状态查询
	GetTOTPStatus(ctx context.Context, userID string) (*TOTPStatus, error)

	// 二维码生成
	GenerateQRCode(secret, issuer, accountName string) ([]byte, error)
	GenerateQRCodeURL(secret, issuer, accountName string) string

	// 安全和监控功能
	GetSecurityService() *SecurityService
	GetMonitoringService() *MonitoringService
	GetMonitoringIntegration() *MonitoringIntegration
	StartMonitoring() error
	StopMonitoring() error
}

// TOTPRepository TOTP数据仓储接口
type TOTPRepository interface {
	// TOTP密钥管理
	SaveTOTPSecret(ctx context.Context, userTOTP *UserTOTP) error
	GetTOTPSecret(ctx context.Context, userID string) (*UserTOTP, error)
	UpdateTOTPStatus(ctx context.Context, userID string, enabled bool) error
	UpdateLastUsedAt(ctx context.Context, userID string) error
	DeleteTOTPSecret(ctx context.Context, userID string) error

	// 恢复代码管理
	SaveRecoveryCodes(ctx context.Context, userID string, codes []RecoveryCode) error
	GetRecoveryCodes(ctx context.Context, userID string) ([]RecoveryCode, error)
	GetRecoveryCodeByHash(ctx context.Context, userID, codeHash string) (*RecoveryCode, error)
	MarkRecoveryCodeUsed(ctx context.Context, userID, codeHash string) error
	CountUnusedRecoveryCodes(ctx context.Context, userID string) (int, error)
	DeleteRecoveryCodes(ctx context.Context, userID string) error

	// 验证日志管理
	LogValidation(ctx context.Context, log *TOTPValidationLog) error
	GetValidationLogs(ctx context.Context, userID string, limit int) ([]TOTPValidationLog, error)
	GetFailedValidationCount(ctx context.Context, userID string, since int64) (int, error)

	// 审计和安全分析
	GetSuspiciousActivities(ctx context.Context, userID string, hours int) ([]TOTPValidationLog, error)
	GetValidationsByIP(ctx context.Context, clientIP string, hours int) ([]TOTPValidationLog, error)
	GetFailedAttemptsFromIP(ctx context.Context, clientIP string, minutes int) (int, error)
	CleanupOldLogs(ctx context.Context, retentionDays int) (int64, error)

	// 状态查询
	GetTOTPStatus(ctx context.Context, userID string) (*TOTPStatus, error)
	IsTOTPEnabled(ctx context.Context, userID string) (bool, error)

	// 批量操作
	GetTOTPUsers(ctx context.Context, limit, offset int) ([]UserTOTP, error)
	CountTOTPUsers(ctx context.Context) (int64, error)

	// 统计和分析
	GetValidationLogsByDateRange(ctx context.Context, userID string, startDate, endDate time.Time, limit int) ([]TOTPValidationLog, error)
	GetValidationStatsByUser(ctx context.Context, userID string, days int) (*ValidationStats, error)
	GetTopFailedIPs(ctx context.Context, hours int, limit int) ([]IPFailureStats, error)
	GetUserAgentStats(ctx context.Context, userID string, days int) ([]UserAgentStats, error)
	GetRecentFailedAttempts(ctx context.Context, userID string, minutes int) ([]TOTPValidationLog, error)
	GetUniqueIPsForUser(ctx context.Context, userID string, days int) ([]string, error)
}

// TOTPCache TOTP缓存接口
type TOTPCache interface {
	SetTOTPStatus(ctx context.Context, userID string, status *TOTPStatus, ttl time.Duration) error
	GetTOTPStatus(ctx context.Context, userID string) (*TOTPStatus, error)
	DeleteTOTPStatus(ctx context.Context, userID string) error

	SetUsedCode(ctx context.Context, userID, code string, ttl time.Duration) error
	IsCodeUsed(ctx context.Context, userID, code string) (bool, error)

	IncrementAttempts(ctx context.Context, userID string, ttl time.Duration) (int, error)
	GetAttempts(ctx context.Context, userID string) (int, error)
	ResetAttempts(ctx context.Context, userID string) error

	// 账户锁定功能
	SetUserLockout(ctx context.Context, userID string, ttl time.Duration) error
	IsUserLockedOut(ctx context.Context, userID string) (bool, error)
	RemoveUserLockout(ctx context.Context, userID string) error
}

// CryptoService 加密服务接口
type CryptoService interface {
	Encrypt(plaintext string) (string, error)
	Decrypt(ciphertext string) (string, error)
}

// totpService TOTP服务基础实现
type totpService struct {
	config                *TOTPConfig
	generator             *TOTPGenerator
	validator             *TOTPValidator
	repository            TOTPRepository
	cache                 TOTPCache
	crypto                CryptoService
	audit                 *AuditService
	security              *SecurityService
	monitoring            *MonitoringService
	monitoringIntegration *MonitoringIntegration
}

// NewTOTPService 创建TOTP服务实例
func NewTOTPService(
	config *TOTPConfig,
	repository TOTPRepository,
	cache TOTPCache,
	crypto CryptoService,
	logger logging.Logger,
) TOTPService {
	audit := NewAuditService(repository)
	security := NewSecurityService(config, repository, cache, audit)
	monitoring := NewMonitoringService(config, repository, cache, audit, security)
	monitoringIntegration := NewMonitoringIntegration(monitoring, logger, config)

	return &totpService{
		config:                config,
		generator:             NewTOTPGenerator(config),
		validator:             NewTOTPValidator(config),
		repository:            repository,
		cache:                 cache,
		crypto:                crypto,
		audit:                 audit,
		security:              security,
		monitoring:            monitoring,
		monitoringIntegration: monitoringIntegration,
	}
}

// GenerateSecret 生成TOTP密钥
func (s *totpService) GenerateSecret(ctx context.Context, userID string) (*TOTPSecret, error) {
	// 生成随机密钥
	secret, err := s.generator.GenerateSecret()
	if err != nil {
		return nil, err
	}

	// 生成二维码URL
	qrURL := s.generator.GenerateQRCodeURL(secret, s.config.Issuer, userID)

	return &TOTPSecret{
		UserID:    userID,
		Secret:    secret,
		QRCodeURL: qrURL,
		Issuer:    s.config.Issuer,
		Account:   userID,
	}, nil
}

// EnableTOTP 启用TOTP
func (s *totpService) EnableTOTP(ctx context.Context, userID, secret, code string) error {
	clientInfo := GetClientInfo(ctx)

	// 验证提供的TOTP代码
	result, err := s.validator.ValidateCurrentCode(secret, code)
	if err != nil {
		// 记录验证失败
		s.audit.LogTOTPValidation(ctx, userID, false, clientInfo.IP, clientInfo.UserAgent, err.Error())
		return err
	}

	if !result.Valid {
		// 记录验证失败
		s.audit.LogTOTPValidation(ctx, userID, false, clientInfo.IP, clientInfo.UserAgent, "invalid TOTP code during setup")
		return ErrInvalidTOTPCode
	}

	// 加密密钥
	encryptedSecret, err := s.crypto.Encrypt(secret)
	if err != nil {
		return err
	}

	// 保存到数据库
	userTOTP := &UserTOTP{
		UserID:             userID,
		SecretKeyEncrypted: encryptedSecret,
		Enabled:            true,
		BackupCodesCount:   0,
		CreatedAt:          time.Now(),
		UpdatedAt:          time.Now(),
	}

	if err := s.repository.SaveTOTPSecret(ctx, userTOTP); err != nil {
		return err
	}

	// 清除缓存
	s.cache.DeleteTOTPStatus(ctx, userID)

	// 记录TOTP启用事件
	s.audit.LogTOTPEnabled(ctx, userID, clientInfo.IP, clientInfo.UserAgent)

	return nil
}

// DisableTOTP 禁用TOTP
func (s *totpService) DisableTOTP(ctx context.Context, userID string) error {
	clientInfo := GetClientInfo(ctx)

	// 删除TOTP配置
	if err := s.repository.DeleteTOTPSecret(ctx, userID); err != nil {
		return err
	}

	// 清除缓存
	s.cache.DeleteTOTPStatus(ctx, userID)
	s.cache.ResetAttempts(ctx, userID)

	// 记录TOTP禁用事件
	s.audit.LogTOTPDisabled(ctx, userID, clientInfo.IP, clientInfo.UserAgent)

	return nil
}

// ValidateCode 验证TOTP代码
func (s *totpService) ValidateCode(ctx context.Context, userID, code string) (*ValidationResult, error) {
	clientInfo := GetClientInfo(ctx)

	// 使用安全服务检查速率限制和账户锁定
	if err := s.security.CheckRateLimit(ctx, userID); err != nil {
		result := &ValidationResult{
			Valid:  false,
			UserID: userID,
			Error:  err.Error(),
		}

		// 记录监控数据
		s.monitoring.RecordValidationAttempt(ctx, userID, false, string(ValidationTypeTOTPCode))

		// 记录安全事件
		s.audit.LogTOTPValidation(ctx, userID, false, clientInfo.IP, clientInfo.UserAgent, err.Error())
		return result, err
	}

	// 检查代码是否已被使用
	used, err := s.cache.IsCodeUsed(ctx, userID, code)
	if err != nil {
		return nil, err
	}

	if used {
		result := &ValidationResult{
			Valid:  false,
			UserID: userID,
			Error:  "code already used",
		}
		// 记录重放攻击尝试
		s.audit.LogTOTPValidation(ctx, userID, false, clientInfo.IP, clientInfo.UserAgent, "code already used")
		return result, ErrTOTPCodeReused
	}

	// 获取用户TOTP配置
	userTOTP, err := s.repository.GetTOTPSecret(ctx, userID)
	if err != nil {
		return nil, err
	}

	if userTOTP == nil || !userTOTP.Enabled {
		result := &ValidationResult{
			Valid:  false,
			UserID: userID,
			Error:  "TOTP not enabled",
		}
		// 记录未启用TOTP的验证尝试
		s.audit.LogTOTPValidation(ctx, userID, false, clientInfo.IP, clientInfo.UserAgent, "TOTP not enabled")
		return result, ErrTOTPNotEnabled
	}

	// 解密密钥
	secret, err := s.crypto.Decrypt(userTOTP.SecretKeyEncrypted)
	if err != nil {
		return nil, err
	}

	// 验证代码
	result, err := s.validator.ValidateCurrentCode(secret, code)
	if err != nil {
		// 记录验证错误
		s.audit.LogTOTPValidation(ctx, userID, false, clientInfo.IP, clientInfo.UserAgent, err.Error())
		return nil, err
	}

	result.UserID = userID

	// 处理验证结果
	if result.Valid {
		// 记录成功尝试
		if err := s.security.RecordSuccessfulAttempt(ctx, userID); err != nil {
			// 记录错误但不影响验证结果
			s.audit.LogTOTPValidation(ctx, userID, true, clientInfo.IP, clientInfo.UserAgent,
				fmt.Sprintf("failed to record successful attempt: %v", err))
		}

		// 标记代码为已使用
		s.cache.SetUsedCode(ctx, userID, code, time.Duration(s.config.Period)*time.Second*2)

		// 更新最后使用时间
		now := time.Now()
		userTOTP.LastUsedAt = &now
		s.repository.SaveTOTPSecret(ctx, userTOTP)
	} else {
		// 记录失败尝试
		if err := s.security.RecordFailedAttempt(ctx, userID, result.Error); err != nil {
			// 记录错误但不影响验证结果
			s.audit.LogTOTPValidation(ctx, userID, false, clientInfo.IP, clientInfo.UserAgent,
				fmt.Sprintf("failed to record failed attempt: %v", err))
		}
	}

	// 记录监控数据
	s.monitoring.RecordValidationAttempt(ctx, userID, result.Valid, string(ValidationTypeTOTPCode))

	// 记录验证日志（成功或失败）
	errorReason := ""
	if !result.Valid {
		errorReason = result.Error
	}
	s.audit.LogTOTPValidation(ctx, userID, result.Valid, clientInfo.IP, clientInfo.UserAgent, errorReason)

	return result, nil
}

// GetTOTPStatus 获取TOTP状态
func (s *totpService) GetTOTPStatus(ctx context.Context, userID string) (*TOTPStatus, error) {
	// 尝试从缓存获取
	if status, err := s.cache.GetTOTPStatus(ctx, userID); err == nil && status != nil {
		return status, nil
	}

	// 从数据库获取
	userTOTP, err := s.repository.GetTOTPSecret(ctx, userID)
	if err != nil {
		return &TOTPStatus{
			UserID:  userID,
			Enabled: false,
		}, nil
	}

	status := &TOTPStatus{
		UserID:           userTOTP.UserID,
		Enabled:          userTOTP.Enabled,
		BackupCodesCount: userTOTP.BackupCodesCount,
		LastUsedAt:       userTOTP.LastUsedAt,
		CreatedAt:        userTOTP.CreatedAt,
		UpdatedAt:        userTOTP.UpdatedAt,
	}

	// 缓存状态
	s.cache.SetTOTPStatus(ctx, userID, status, s.config.StatusCacheTTL)

	return status, nil
}

// GenerateQRCodeURL 生成二维码URL
func (s *totpService) GenerateQRCodeURL(secret, issuer, accountName string) string {
	return s.generator.GenerateQRCodeURL(secret, issuer, accountName)
}

// AESCryptoService AES加密服务实现
type AESCryptoService struct {
	key []byte
}

// NewAESCryptoService 创建AES加密服务
func NewAESCryptoService(key string) (*AESCryptoService, error) {
	if len(key) != 32 {
		return nil, fmt.Errorf("encryption key must be 32 bytes, got %d", len(key))
	}

	return &AESCryptoService{
		key: []byte(key),
	}, nil
}

// Encrypt 使用AES-256-GCM加密
func (c *AESCryptoService) Encrypt(plaintext string) (string, error) {
	block, err := aes.NewCipher(c.key)
	if err != nil {
		return "", fmt.Errorf("failed to create cipher: %w", err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("failed to create GCM: %w", err)
	}

	// 生成随机nonce
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("failed to generate nonce: %w", err)
	}

	// 加密数据
	ciphertext := gcm.Seal(nonce, nonce, []byte(plaintext), nil)

	// 返回Base64编码的结果
	return base64.StdEncoding.EncodeToString(ciphertext), nil
}

// Decrypt 使用AES-256-GCM解密
func (c *AESCryptoService) Decrypt(ciphertext string) (string, error) {
	// Base64解码
	data, err := base64.StdEncoding.DecodeString(ciphertext)
	if err != nil {
		return "", fmt.Errorf("failed to decode base64: %w", err)
	}

	block, err := aes.NewCipher(c.key)
	if err != nil {
		return "", fmt.Errorf("failed to create cipher: %w", err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("failed to create GCM: %w", err)
	}

	nonceSize := gcm.NonceSize()
	if len(data) < nonceSize {
		return "", fmt.Errorf("ciphertext too short")
	}

	// 提取nonce和密文
	nonce, cipherData := data[:nonceSize], data[nonceSize:]

	// 解密数据
	plaintext, err := gcm.Open(nil, nonce, cipherData, nil)
	if err != nil {
		return "", fmt.Errorf("failed to decrypt: %w", err)
	}

	return string(plaintext), nil
}

// GenerateQRCode 生成二维码
func (s *totpService) GenerateQRCode(secret, issuer, accountName string) ([]byte, error) {
	generator := NewQRCodeGenerator(s.config)
	return generator.GenerateQRCode(secret, issuer, accountName)
}

// GenerateRecoveryCodes 生成恢复代码
func (s *totpService) GenerateRecoveryCodes(ctx context.Context, userID string) ([]string, error) {
	clientInfo := GetClientInfo(ctx)

	manager := NewRecoveryCodeManager(s.config, s.repository, s.cache)
	codes, err := manager.GenerateRecoveryCodes(ctx, userID, s.config.RecoveryCodesCount)
	if err != nil {
		return nil, err
	}

	// 更新用户TOTP配置中的恢复代码数量
	userTOTP, err := s.repository.GetTOTPSecret(ctx, userID)
	if err != nil {
		return codes, nil // 即使更新失败，也返回生成的代码
	}

	userTOTP.BackupCodesCount = len(codes)
	userTOTP.UpdatedAt = time.Now()
	s.repository.SaveTOTPSecret(ctx, userTOTP)

	// 清除缓存
	s.cache.DeleteTOTPStatus(ctx, userID)

	// 记录恢复代码生成事件
	s.audit.LogRecoveryCodesGenerated(ctx, userID, clientInfo.IP, clientInfo.UserAgent, len(codes))

	return codes, nil
}

// ValidateRecoveryCode 验证恢复代码
func (s *totpService) ValidateRecoveryCode(ctx context.Context, userID, code string) error {
	clientInfo := GetClientInfo(ctx)

	// 使用安全服务检查速率限制和账户锁定
	if err := s.security.CheckRateLimit(ctx, userID); err != nil {
		// 记录监控数据
		s.monitoring.RecordValidationAttempt(ctx, userID, false, string(ValidationTypeRecoveryCode))

		// 记录安全事件
		s.audit.LogRecoveryCodeValidation(ctx, userID, false, clientInfo.IP, clientInfo.UserAgent, err.Error())
		return err
	}

	manager := NewRecoveryCodeManager(s.config, s.repository, s.cache)
	err := manager.ValidateRecoveryCode(ctx, userID, code)

	// 处理验证结果
	success := err == nil
	if success {
		// 记录成功尝试
		if secErr := s.security.RecordSuccessfulAttempt(ctx, userID); secErr != nil {
			// 记录错误但不影响验证结果
			s.audit.LogRecoveryCodeValidation(ctx, userID, true, clientInfo.IP, clientInfo.UserAgent,
				fmt.Sprintf("failed to record successful attempt: %v", secErr))
		}

		// 更新恢复代码数量
		userTOTP, getErr := s.repository.GetTOTPSecret(ctx, userID)
		if getErr == nil {
			userTOTP.BackupCodesCount--
			userTOTP.UpdatedAt = time.Now()
			s.repository.SaveTOTPSecret(ctx, userTOTP)

			// 清除缓存
			s.cache.DeleteTOTPStatus(ctx, userID)
		}
	} else {
		// 记录失败尝试
		if secErr := s.security.RecordFailedAttempt(ctx, userID, err.Error()); secErr != nil {
			// 记录错误但不影响验证结果
			s.audit.LogRecoveryCodeValidation(ctx, userID, false, clientInfo.IP, clientInfo.UserAgent,
				fmt.Sprintf("failed to record failed attempt: %v", secErr))
		}
	}

	// 记录监控数据
	s.monitoring.RecordValidationAttempt(ctx, userID, success, string(ValidationTypeRecoveryCode))

	// 记录验证日志
	errorReason := ""
	if err != nil {
		errorReason = err.Error()
	}
	s.audit.LogRecoveryCodeValidation(ctx, userID, success, clientInfo.IP, clientInfo.UserAgent, errorReason)

	return err
}

// GetSecurityService 获取安全服务
func (s *totpService) GetSecurityService() *SecurityService {
	return s.security
}

// GetMonitoringService 获取监控服务
func (s *totpService) GetMonitoringService() *MonitoringService {
	return s.monitoring
}

// GetMonitoringIntegration 获取监控集成服务
func (s *totpService) GetMonitoringIntegration() *MonitoringIntegration {
	return s.monitoringIntegration
}

// StartMonitoring 启动监控服务
func (s *totpService) StartMonitoring() error {
	return s.monitoringIntegration.Start()
}

// StopMonitoring 停止监控服务
func (s *totpService) StopMonitoring() error {
	return s.monitoringIntegration.Stop()
}
