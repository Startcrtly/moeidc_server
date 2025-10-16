package totp

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

// DefaultTOTPConfig 返回默认TOTP配置
func DefaultTOTPConfig() *TOTPConfig {
	return &TOTPConfig{
		Issuer:               "MoeServer",
		Algorithm:            DefaultAlgorithm,
		Digits:               DefaultDigits,
		Period:               DefaultPeriod,
		Skew:                 DefaultSkew,
		MaxAttemptsPerMinute: 5,
		LockoutDuration:      15 * time.Minute,
		RecoveryCodesCount:   RecoveryCodesCount,
		RecoveryCodeLength:   RecoveryCodeLength,
		CacheTTL:             5 * time.Minute,
		StatusCacheTTL:       15 * time.Minute,
	}
}

// LoadTOTPConfigFromEnv 从环境变量加载TOTP配置
func LoadTOTPConfigFromEnv() (*TOTPConfig, error) {
	config := DefaultTOTPConfig()

	// 从环境变量覆盖配置
	if issuer := os.Getenv("TOTP_ISSUER"); issuer != "" {
		config.Issuer = issuer
	}

	if algorithm := os.Getenv("TOTP_ALGORITHM"); algorithm != "" {
		config.Algorithm = algorithm
	}

	if digits := os.Getenv("TOTP_DIGITS"); digits != "" {
		if d, err := strconv.Atoi(digits); err == nil && d > 0 {
			config.Digits = d
		}
	}

	if period := os.Getenv("TOTP_PERIOD"); period != "" {
		if p, err := strconv.Atoi(period); err == nil && p > 0 {
			config.Period = p
		}
	}

	if skew := os.Getenv("TOTP_SKEW"); skew != "" {
		if s, err := strconv.Atoi(skew); err == nil && s >= 0 {
			config.Skew = s
		}
	}

	if maxAttempts := os.Getenv("TOTP_MAX_ATTEMPTS_PER_MINUTE"); maxAttempts != "" {
		if m, err := strconv.Atoi(maxAttempts); err == nil && m > 0 {
			config.MaxAttemptsPerMinute = m
		}
	}

	if lockoutDuration := os.Getenv("TOTP_LOCKOUT_DURATION"); lockoutDuration != "" {
		if d, err := time.ParseDuration(lockoutDuration); err == nil {
			config.LockoutDuration = d
		}
	}

	if recoveryCodesCount := os.Getenv("TOTP_RECOVERY_CODES_COUNT"); recoveryCodesCount != "" {
		if c, err := strconv.Atoi(recoveryCodesCount); err == nil && c > 0 {
			config.RecoveryCodesCount = c
		}
	}

	if recoveryCodeLength := os.Getenv("TOTP_RECOVERY_CODE_LENGTH"); recoveryCodeLength != "" {
		if l, err := strconv.Atoi(recoveryCodeLength); err == nil && l > 0 {
			config.RecoveryCodeLength = l
		}
	}

	if cacheTTL := os.Getenv("TOTP_CACHE_TTL"); cacheTTL != "" {
		if t, err := time.ParseDuration(cacheTTL); err == nil {
			config.CacheTTL = t
		}
	}

	if statusCacheTTL := os.Getenv("TOTP_STATUS_CACHE_TTL"); statusCacheTTL != "" {
		if t, err := time.ParseDuration(statusCacheTTL); err == nil {
			config.StatusCacheTTL = t
		}
	}

	// 必需的加密密钥
	config.SecretEncryptionKey = os.Getenv("TOTP_ENCRYPTION_KEY")

	// 验证配置
	if err := config.Validate(); err != nil {
		return nil, fmt.Errorf("invalid TOTP configuration: %w", err)
	}

	return config, nil
}

// Validate 验证TOTP配置
func (c *TOTPConfig) Validate() error {
	if c.Issuer == "" {
		return fmt.Errorf("issuer cannot be empty")
	}

	if c.Algorithm != "SHA1" && c.Algorithm != "SHA256" && c.Algorithm != "SHA512" {
		return fmt.Errorf("unsupported algorithm: %s", c.Algorithm)
	}

	if c.Digits < 4 || c.Digits > 10 {
		return fmt.Errorf("digits must be between 4 and 10, got %d", c.Digits)
	}

	if c.Period <= 0 {
		return fmt.Errorf("period must be positive, got %d", c.Period)
	}

	if c.Skew < 0 {
		return fmt.Errorf("skew must be non-negative, got %d", c.Skew)
	}

	if c.MaxAttemptsPerMinute <= 0 {
		return fmt.Errorf("max attempts per minute must be positive, got %d", c.MaxAttemptsPerMinute)
	}

	if c.LockoutDuration <= 0 {
		return fmt.Errorf("lockout duration must be positive, got %v", c.LockoutDuration)
	}

	if c.RecoveryCodesCount <= 0 {
		return fmt.Errorf("recovery codes count must be positive, got %d", c.RecoveryCodesCount)
	}

	if c.RecoveryCodeLength < 4 || c.RecoveryCodeLength > 16 {
		return fmt.Errorf("recovery code length must be between 4 and 16, got %d", c.RecoveryCodeLength)
	}

	if c.CacheTTL <= 0 {
		return fmt.Errorf("cache TTL must be positive, got %v", c.CacheTTL)
	}

	if c.StatusCacheTTL <= 0 {
		return fmt.Errorf("status cache TTL must be positive, got %v", c.StatusCacheTTL)
	}

	if c.SecretEncryptionKey == "" {
		return fmt.Errorf("secret encryption key cannot be empty")
	}

	if len(c.SecretEncryptionKey) != 32 {
		return fmt.Errorf("secret encryption key must be 32 bytes, got %d", len(c.SecretEncryptionKey))
	}

	return nil
}

// GetQRCodeSize 获取二维码大小配置
func (c *TOTPConfig) GetQRCodeSize() int {
	if size := os.Getenv("QR_CODE_SIZE"); size != "" {
		if s, err := strconv.Atoi(size); err == nil && s > 0 {
			return s
		}
	}
	return 256 // 默认大小
}

// GetQRCodeErrorCorrection 获取二维码错误纠正级别
func (c *TOTPConfig) GetQRCodeErrorCorrection() string {
	if level := os.Getenv("QR_CODE_ERROR_CORRECTION"); level != "" {
		return level
	}
	return "medium" // 默认级别
}

// IsAuditEnabled 检查是否启用审计日志
func (c *TOTPConfig) IsAuditEnabled() bool {
	if enabled := os.Getenv("TOTP_AUDIT_ENABLED"); enabled != "" {
		if b, err := strconv.ParseBool(enabled); err == nil {
			return b
		}
	}
	return true // 默认启用
}

// GetAuditRetentionDays 获取审计日志保留天数
func (c *TOTPConfig) GetAuditRetentionDays() int {
	if days := os.Getenv("TOTP_AUDIT_RETENTION_DAYS"); days != "" {
		if d, err := strconv.Atoi(days); err == nil && d > 0 {
			return d
		}
	}
	return 90 // 默认90天
}

// Clone 克隆配置
func (c *TOTPConfig) Clone() *TOTPConfig {
	return &TOTPConfig{
		Issuer:               c.Issuer,
		Algorithm:            c.Algorithm,
		Digits:               c.Digits,
		Period:               c.Period,
		Skew:                 c.Skew,
		MaxAttemptsPerMinute: c.MaxAttemptsPerMinute,
		LockoutDuration:      c.LockoutDuration,
		SecretEncryptionKey:  c.SecretEncryptionKey,
		RecoveryCodesCount:   c.RecoveryCodesCount,
		RecoveryCodeLength:   c.RecoveryCodeLength,
		CacheTTL:             c.CacheTTL,
		StatusCacheTTL:       c.StatusCacheTTL,
	}
}

// String 返回配置的字符串表示（隐藏敏感信息）
func (c *TOTPConfig) String() string {
	return fmt.Sprintf(
		"TOTPConfig{Issuer: %s, Algorithm: %s, Digits: %d, Period: %d, Skew: %d, MaxAttemptsPerMinute: %d, LockoutDuration: %v, RecoveryCodesCount: %d, RecoveryCodeLength: %d, CacheTTL: %v, StatusCacheTTL: %v}",
		c.Issuer,
		c.Algorithm,
		c.Digits,
		c.Period,
		c.Skew,
		c.MaxAttemptsPerMinute,
		c.LockoutDuration,
		c.RecoveryCodesCount,
		c.RecoveryCodeLength,
		c.CacheTTL,
		c.StatusCacheTTL,
	)
}