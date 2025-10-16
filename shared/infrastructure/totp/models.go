package totp

import (
	"time"
)

// TOTP算法常量
const (
	// DefaultDigits TOTP验证码位数
	DefaultDigits = 6
	// DefaultPeriod TOTP时间窗口（秒）
	DefaultPeriod = 30
	// DefaultSkew 允许的时间窗口偏移
	DefaultSkew = 1
	// DefaultAlgorithm 默认哈希算法
	DefaultAlgorithm = "SHA256"
	// SecretLength TOTP密钥长度（字节）
	SecretLength = 32
	// RecoveryCodeLength 恢复代码长度
	RecoveryCodeLength = 8
	// RecoveryCodesCount 恢复代码数量
	RecoveryCodesCount = 10
)

// TOTPSecret TOTP密钥信息
type TOTPSecret struct {
	UserID    string `json:"user_id"`
	Secret    string `json:"secret"`
	QRCodeURL string `json:"qr_code_url"`
	Issuer    string `json:"issuer"`
	Account   string `json:"account"`
}

// ValidationResult TOTP验证结果
type ValidationResult struct {
	Valid     bool      `json:"valid"`
	UserID    string    `json:"user_id"`
	Timestamp time.Time `json:"timestamp"`
	Window    int       `json:"window"`
	Error     string    `json:"error,omitempty"`
}

// TOTPStatus TOTP状态信息
type TOTPStatus struct {
	UserID           string     `json:"user_id"`
	Enabled          bool       `json:"enabled"`
	BackupCodesCount int        `json:"backup_codes_count"`
	LastUsedAt       *time.Time `json:"last_used_at"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

// UserTOTP 用户TOTP配置
type UserTOTP struct {
	ID                 string     `json:"id" gorm:"primaryKey"`
	UserID             string     `json:"user_id" gorm:"uniqueIndex"`
	SecretKeyEncrypted string     `json:"-" gorm:"column:secret_key_encrypted"`
	Enabled            bool       `json:"enabled"`
	BackupCodesCount   int        `json:"backup_codes_count"`
	LastUsedAt         *time.Time `json:"last_used_at"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
}

// RecoveryCode 恢复代码
type RecoveryCode struct {
	ID        string     `json:"id" gorm:"primaryKey"`
	UserID    string     `json:"user_id"`
	CodeHash  string     `json:"-" gorm:"column:code_hash"`
	Used      bool       `json:"used"`
	UsedAt    *time.Time `json:"used_at"`
	CreatedAt time.Time  `json:"created_at"`
}

// TOTPValidationLog TOTP验证日志
type TOTPValidationLog struct {
	ID             string    `json:"id" gorm:"primaryKey"`
	UserID         string    `json:"user_id"`
	ValidationType string    `json:"validation_type"`
	Success        bool      `json:"success"`
	ClientIP       string    `json:"client_ip"`
	UserAgent      string    `json:"user_agent"`
	ErrorReason    string    `json:"error_reason"`
	CreatedAt      time.Time `json:"created_at"`
}

// TOTPConfig TOTP配置
type TOTPConfig struct {
	Issuer               string        `yaml:"issuer" json:"issuer"`
	Algorithm            string        `yaml:"algorithm" json:"algorithm"`
	Digits               int           `yaml:"digits" json:"digits"`
	Period               int           `yaml:"period" json:"period"`
	Skew                 int           `yaml:"skew" json:"skew"`
	MaxAttemptsPerMinute int           `yaml:"max_attempts_per_minute" json:"max_attempts_per_minute"`
	LockoutDuration      time.Duration `yaml:"lockout_duration" json:"lockout_duration"`
	SecretEncryptionKey  string        `yaml:"secret_encryption_key" json:"-"`
	RecoveryCodesCount   int           `yaml:"recovery_codes_count" json:"recovery_codes_count"`
	RecoveryCodeLength   int           `yaml:"recovery_code_length" json:"recovery_code_length"`
	CacheTTL             time.Duration `yaml:"cache_ttl" json:"cache_ttl"`
	StatusCacheTTL       time.Duration `yaml:"status_cache_ttl" json:"status_cache_ttl"`
}

// ValidationType 验证类型枚举
type ValidationType string

const (
	ValidationTypeTOTPCode     ValidationType = "totp_code"
	ValidationTypeRecoveryCode ValidationType = "recovery_code"
)

// TOTPCacheData TOTP缓存数据
type TOTPCacheData struct {
	UserID   string    `json:"user_id"`
	Enabled  bool      `json:"enabled"`
	LastUsed time.Time `json:"last_used"`
	CachedAt time.Time `json:"cached_at"`
}

// 缓存键前缀
const (
	TOTPSecretCachePrefix   = "totp:secret:"
	TOTPStatusCachePrefix   = "totp:status:"
	TOTPUsedCodeCachePrefix = "totp:used:"
	TOTPAttemptCachePrefix  = "totp:attempt:"
)

// ValidationStats 验证统计信息
type ValidationStats struct {
	UserID               string  `json:"user_id"`
	Period               int     `json:"period_days"`
	TotalAttempts        int64   `json:"total_attempts"`
	SuccessfulAttempts   int64   `json:"successful_attempts"`
	FailedAttempts       int64   `json:"failed_attempts"`
	TOTPAttempts         int64   `json:"totp_attempts"`
	RecoveryCodeAttempts int64   `json:"recovery_code_attempts"`
	SuccessRate          float64 `json:"success_rate"`
}

// IPFailureStats IP失败统计
type IPFailureStats struct {
	ClientIP      string `json:"client_ip"`
	FailureCount  int64  `json:"failure_count"`
	AffectedUsers int64  `json:"affected_users"`
}

// UserAgentStats User-Agent统计
type UserAgentStats struct {
	UserAgent    string `json:"user_agent"`
	UsageCount   int64  `json:"usage_count"`
	SuccessCount int64  `json:"success_count"`
}
