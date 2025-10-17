package configs

import (
	"fmt"
	"time"
)

// Config 应用配置结构
type Config struct {
	Server         ServerConfig         `yaml:"server" env:"SERVER"`
	Database       DatabaseConfig       `yaml:"database" env:"DATABASE"`
	DragonflyDB    DragonflyDBConfig    `yaml:"dragonflydb" env:"DRAGONFLYDB"`
	Logger         LoggerConfig         `yaml:"logger" env:"LOGGER"`
	Auth           AuthConfig           `yaml:"auth" env:"AUTH"`
	TokenBlacklist TokenBlacklistConfig `yaml:"token_blacklist" env:"TOKEN_BLACKLIST"`
}

// ServerConfig HTTP服务器配置
type ServerConfig struct {
	Host         string        `yaml:"host" env:"HOST" default:"localhost"`
	Port         int           `yaml:"port" env:"PORT" default:"8080"`
	ReadTimeout  time.Duration `yaml:"read_timeout" env:"READ_TIMEOUT" default:"30s"`
	WriteTimeout time.Duration `yaml:"write_timeout" env:"WRITE_TIMEOUT" default:"30s"`
}

// DatabaseConfig 数据库配置
type DatabaseConfig struct {
	Driver   string `yaml:"driver" env:"DRIVER" default:"postgres"`
	Host     string `yaml:"host" env:"HOST" default:"localhost"`
	Port     int    `yaml:"port" env:"PORT" default:"5432"`
	Database string `yaml:"database" env:"DATABASE"`
	Username string `yaml:"username" env:"USERNAME"`
	Password string `yaml:"password" env:"PASSWORD"`
	SSLMode  string `yaml:"ssl_mode" env:"SSL_MODE" default:"disable"`

	// PostgreSQL 18 特性配置
	PostgreSQL18 *PostgreSQL18Config `yaml:"postgresql18" env:"POSTGRESQL18"`
}

// PostgreSQL18Config PostgreSQL 18 特性配置
type PostgreSQL18Config struct {
	// 异步I/O配置
	AsyncIO AsyncIOConfig `yaml:"async_io" env:"ASYNC_IO"`

	// 特性开关
	FeatureFlags PostgreSQL18FeatureFlags `yaml:"feature_flags" env:"FEATURE_FLAGS"`

	// 版本兼容性配置
	VersionCompatibility VersionCompatibilityConfig `yaml:"version_compatibility" env:"VERSION_COMPATIBILITY"`

	// 页面校验和配置
	PageChecksums PageChecksumsConfig `yaml:"page_checksums" env:"PAGE_CHECKSUMS"`

	// 升级兼容性配置
	UpgradeCompatibility UpgradeCompatibilityConfig `yaml:"upgrade_compatibility" env:"UPGRADE_COMPATIBILITY"`
}

// AsyncIOConfig 异步I/O配置
type AsyncIOConfig struct {
	// 启用异步I/O
	Enabled bool `yaml:"enabled" env:"ENABLED" default:"true"`

	// I/O方法: "worker", "io_uring", "sync"
	IOMethod string `yaml:"io_method" env:"IO_METHOD" default:"worker"`

	// 并发I/O请求数
	ConcurrentRequests int `yaml:"concurrent_requests" env:"CONCURRENT_REQUESTS" default:"8"`

	// 异步I/O缓冲区大小
	BufferSize int `yaml:"buffer_size" env:"BUFFER_SIZE" default:"8192"`

	// 超时配置
	IOTimeout time.Duration `yaml:"io_timeout" env:"IO_TIMEOUT" default:"30s"`

	// 优化配置
	OptimizeSequentialScans  bool `yaml:"optimize_sequential_scans" env:"OPTIMIZE_SEQUENTIAL_SCANS" default:"true"`
	OptimizeBitmapHeapScans  bool `yaml:"optimize_bitmap_heap_scans" env:"OPTIMIZE_BITMAP_HEAP_SCANS" default:"true"`
	OptimizeVacuumOperations bool `yaml:"optimize_vacuum_operations" env:"OPTIMIZE_VACUUM_OPERATIONS" default:"true"`
}

// PostgreSQL18FeatureFlags PostgreSQL 18 特性开关
type PostgreSQL18FeatureFlags struct {
	EnableAsyncIO            bool `yaml:"enable_async_io" env:"ENABLE_ASYNC_IO" default:"true"`
	EnableSkipScan           bool `yaml:"enable_skip_scan" env:"ENABLE_SKIP_SCAN" default:"true"`
	EnableVirtualColumns     bool `yaml:"enable_virtual_columns" env:"ENABLE_VIRTUAL_COLUMNS" default:"true"`
	EnableUUIDv7             bool `yaml:"enable_uuidv7" env:"ENABLE_UUIDV7" default:"true"`
	EnableReturningOldNew    bool `yaml:"enable_returning_old_new" env:"ENABLE_RETURNING_OLD_NEW" default:"true"`
	EnableEnhancedMonitoring bool `yaml:"enable_enhanced_monitoring" env:"ENABLE_ENHANCED_MONITORING" default:"true"`
	EnableSecurityFeatures   bool `yaml:"enable_security_features" env:"ENABLE_SECURITY_FEATURES" default:"true"`
	EnablePageChecksums      bool `yaml:"enable_page_checksums" env:"ENABLE_PAGE_CHECKSUMS" default:"true"`
	EnableParallelIndexBuild bool `yaml:"enable_parallel_index_build" env:"ENABLE_PARALLEL_INDEX_BUILD" default:"true"`
	EnableOAuthAuth          bool `yaml:"enable_oauth_auth" env:"ENABLE_OAUTH_AUTH" default:"false"`
	EnableTLS13              bool `yaml:"enable_tls13" env:"ENABLE_TLS13" default:"true"`
}

// VersionCompatibilityConfig 版本兼容性配置
type VersionCompatibilityConfig struct {
	RequiredVersion         string        `yaml:"required_version" env:"REQUIRED_VERSION" default:"18.0"`
	CheckVersionOnStartup   bool          `yaml:"check_version_on_startup" env:"CHECK_VERSION_ON_STARTUP" default:"true"`
	FeatureDetectionTimeout time.Duration `yaml:"feature_detection_timeout" env:"FEATURE_DETECTION_TIMEOUT" default:"10s"`
	StrictVersionCheck      bool          `yaml:"strict_version_check" env:"STRICT_VERSION_CHECK" default:"true"`
}

// PageChecksumsConfig 页面校验和配置
type PageChecksumsConfig struct {
	Enabled                bool `yaml:"enabled" env:"ENABLED" default:"true"`
	VerifyOnRead           bool `yaml:"verify_on_read" env:"VERIFY_ON_READ" default:"true"`
	LogCorruption          bool `yaml:"log_corruption" env:"LOG_CORRUPTION" default:"true"`
	IgnoreChecksumsFailure bool `yaml:"ignore_checksums_failure" env:"IGNORE_CHECKSUMS_FAILURE" default:"false"`
}

// UpgradeCompatibilityConfig 升级兼容性配置
type UpgradeCompatibilityConfig struct {
	PreserveStatistics    bool          `yaml:"preserve_statistics" env:"PRESERVE_STATISTICS" default:"true"`
	EnableParallelUpgrade bool          `yaml:"enable_parallel_upgrade" env:"ENABLE_PARALLEL_UPGRADE" default:"true"`
	ParallelJobs          int           `yaml:"parallel_jobs" env:"PARALLEL_JOBS" default:"4"`
	EnableDirectorySwap   bool          `yaml:"enable_directory_swap" env:"ENABLE_DIRECTORY_SWAP" default:"true"`
	UpgradeTimeout        time.Duration `yaml:"upgrade_timeout" env:"UPGRADE_TIMEOUT" default:"30m"`
	ValidateUpgradePath   bool          `yaml:"validate_upgrade_path" env:"VALIDATE_UPGRADE_PATH" default:"true"`
	BackupBeforeUpgrade   bool          `yaml:"backup_before_upgrade" env:"BACKUP_BEFORE_UPGRADE" default:"true"`
	ProactivePageFreezing bool          `yaml:"proactive_page_freezing" env:"PROACTIVE_PAGE_FREEZING" default:"true"`
}

// LoggerConfig 日志配置
type LoggerConfig struct {
	Level      string `yaml:"level" env:"LEVEL" default:"info"`
	Format     string `yaml:"format" env:"FORMAT" default:"json"`
	Output     string `yaml:"output" env:"OUTPUT" default:"stdout"`
	TimeFormat string `yaml:"time_format" env:"TIME_FORMAT" default:"2006-01-02T15:04:05.000Z07:00"`
}

// DragonflyDBConfig DragonflyDB配置
type DragonflyDBConfig struct {
	Host         string        `yaml:"host" env:"HOST" default:"localhost"`
	Port         int           `yaml:"port" env:"PORT" default:"6379"`
	Password     string        `yaml:"password" env:"PASSWORD" default:""`
	Database     int           `yaml:"database" env:"DATABASE" default:"0"`
	PoolSize     int           `yaml:"pool_size" env:"POOL_SIZE" default:"10"`
	MinIdleConns int           `yaml:"min_idle_conns" env:"MIN_IDLE_CONNS" default:"5"`
	DialTimeout  time.Duration `yaml:"dial_timeout" env:"DIAL_TIMEOUT" default:"5s"`
	ReadTimeout  time.Duration `yaml:"read_timeout" env:"READ_TIMEOUT" default:"3s"`
	WriteTimeout time.Duration `yaml:"write_timeout" env:"WRITE_TIMEOUT" default:"3s"`
}

// GetDSN 获取数据库连接字符串
func (d *DatabaseConfig) GetDSN() string {
	switch d.Driver {
	case "postgres":
		return fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=%s",
			d.Host, d.Port, d.Username, d.Password, d.Database, d.SSLMode)
	case "mysql":
		return fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?charset=utf8mb4&parseTime=True&loc=Local",
			d.Username, d.Password, d.Host, d.Port, d.Database)
	default:
		return ""
	}
}

// GetDragonflyDBAddr 获取DragonflyDB地址
func (k *DragonflyDBConfig) GetDragonflyDBAddr() string {
	return fmt.Sprintf("%s:%d", k.Host, k.Port)
}

// AuthConfig 认证配置
type AuthConfig struct {
	JWT          JWTConfig          `yaml:"jwt" env:"JWT"`
	TrustedProxy TrustedProxyConfig `yaml:"trusted_proxy" env:"TRUSTED_PROXY"`
	Session      SessionConfig      `yaml:"session" env:"SESSION"`
	Security     SecurityConfig     `yaml:"security" env:"SECURITY"`
	TOTP         TOTPConfig         `yaml:"totp" env:"TOTP"`
}

// JWTConfig JWT配置
type JWTConfig struct {
	Secret                 string        `yaml:"secret" env:"JWT_SECRET"`
	Issuer                 string        `yaml:"issuer" env:"JWT_ISSUER" default:"auth-service"`
	AccessTokenExpiration  time.Duration `yaml:"access_token_expiration" env:"JWT_ACCESS_TOKEN_EXPIRATION" default:"24h"`
	RefreshTokenExpiration time.Duration `yaml:"refresh_token_expiration" env:"JWT_REFRESH_TOKEN_EXPIRATION" default:"168h"`
	Algorithm              string        `yaml:"algorithm" env:"JWT_ALGORITHM" default:"HS256"`
}

// TrustedProxyConfig 可信代理配置
type TrustedProxyConfig struct {
	TrustedProxies []string `yaml:"trusted_proxies" env:"TRUSTED_PROXIES"`
	TrustAll       bool     `yaml:"trust_all" env:"TRUSTED_PROXY_TRUST_ALL" default:"false"`
}

// SessionConfig 会话配置
type SessionConfig struct {
	CookieName     string `yaml:"cookie_name" env:"SESSION_COOKIE_NAME" default:"auth_session"`
	CookieDomain   string `yaml:"cookie_domain" env:"SESSION_COOKIE_DOMAIN"`
	CookiePath     string `yaml:"cookie_path" env:"SESSION_COOKIE_PATH" default:"/"`
	CookieSecure   bool   `yaml:"cookie_secure" env:"SESSION_COOKIE_SECURE" default:"false"`
	CookieHTTPOnly bool   `yaml:"cookie_http_only" env:"SESSION_COOKIE_HTTP_ONLY" default:"true"`
	CookieSameSite string `yaml:"cookie_same_site" env:"SESSION_COOKIE_SAME_SITE" default:"Lax"`
	MaxAge         int    `yaml:"max_age" env:"SESSION_MAX_AGE" default:"86400"`
}

// SecurityConfig 安全配置
type SecurityConfig struct {
	PasswordMinLength     int           `yaml:"password_min_length" env:"PASSWORD_MIN_LENGTH" default:"8"`
	PasswordRequireUpper  bool          `yaml:"password_require_upper" env:"PASSWORD_REQUIRE_UPPER" default:"true"`
	PasswordRequireLower  bool          `yaml:"password_require_lower" env:"PASSWORD_REQUIRE_LOWER" default:"true"`
	PasswordRequireDigit  bool          `yaml:"password_require_digit" env:"PASSWORD_REQUIRE_DIGIT" default:"true"`
	PasswordRequireSymbol bool          `yaml:"password_require_symbol" env:"PASSWORD_REQUIRE_SYMBOL" default:"false"`
	RateLimitEnabled      bool          `yaml:"rate_limit_enabled" env:"RATE_LIMIT_ENABLED" default:"true"`
	RateLimitRequests     int           `yaml:"rate_limit_requests" env:"RATE_LIMIT_REQUESTS" default:"100"`
	RateLimitWindow       time.Duration `yaml:"rate_limit_window" env:"RATE_LIMIT_WINDOW" default:"1m"`
}

// TokenBlacklistConfig 令牌黑名单优化配置
type TokenBlacklistConfig struct {
	Cache      TokenBlacklistCacheConfig      `yaml:"cache" env:"CACHE"`
	Cleanup    TokenBlacklistCleanupConfig    `yaml:"cleanup" env:"CLEANUP"`
	Monitoring TokenBlacklistMonitoringConfig `yaml:"monitoring" env:"MONITORING"`
	Database   TokenBlacklistDatabaseConfig   `yaml:"database" env:"DATABASE"`
}

// TokenBlacklistCacheConfig 缓存配置
type TokenBlacklistCacheConfig struct {
	L1     TokenBlacklistL1CacheConfig `yaml:"l1" env:"L1"`
	L2     TokenBlacklistL2CacheConfig `yaml:"l2" env:"L2"`
	Warmup TokenBlacklistWarmupConfig  `yaml:"warmup" env:"WARMUP"`
}

// TokenBlacklistL1CacheConfig L1缓存配置
type TokenBlacklistL1CacheConfig struct {
	Enabled bool          `yaml:"enabled" env:"ENABLED" default:"true"`
	MaxSize int           `yaml:"max_size" env:"MAX_SIZE" default:"10000"`
	TTL     time.Duration `yaml:"ttl" env:"TTL" default:"5m"`
}

// TokenBlacklistL2CacheConfig L2缓存配置
type TokenBlacklistL2CacheConfig struct {
	Enabled   bool          `yaml:"enabled" env:"ENABLED" default:"true"`
	KeyPrefix string        `yaml:"key_prefix" env:"KEY_PREFIX" default:"blacklist:token:"`
	TTL       time.Duration `yaml:"ttl" env:"TTL" default:"30m"`
}

// TokenBlacklistWarmupConfig 缓存预热配置
type TokenBlacklistWarmupConfig struct {
	Enabled   bool `yaml:"enabled" env:"ENABLED" default:"true"`
	BatchSize int  `yaml:"batch_size" env:"BATCH_SIZE" default:"1000"`
}

// TokenBlacklistCleanupConfig 清理配置
type TokenBlacklistCleanupConfig struct {
	Enabled     bool          `yaml:"enabled" env:"ENABLED" default:"true"`
	Interval    time.Duration `yaml:"interval" env:"INTERVAL" default:"1h"`
	BatchSize   int           `yaml:"batch_size" env:"BATCH_SIZE" default:"1000"`
	MaxDuration time.Duration `yaml:"max_duration" env:"MAX_DURATION" default:"10m"`
}

// TokenBlacklistMonitoringConfig 监控配置
type TokenBlacklistMonitoringConfig struct {
	Enabled         bool                          `yaml:"enabled" env:"ENABLED" default:"true"`
	MetricsInterval time.Duration                 `yaml:"metrics_interval" env:"METRICS_INTERVAL" default:"1m"`
	AlertThresholds TokenBlacklistAlertThresholds `yaml:"alert_thresholds" env:"ALERT_THRESHOLDS"`
}

// TokenBlacklistAlertThresholds 告警阈值配置
type TokenBlacklistAlertThresholds struct {
	CacheHitRate    float64       `yaml:"cache_hit_rate" env:"CACHE_HIT_RATE" default:"0.8"`
	ResponseTimeP95 time.Duration `yaml:"response_time_p95" env:"RESPONSE_TIME_P95" default:"100ms"`
}

// TokenBlacklistDatabaseConfig 数据库优化配置
type TokenBlacklistDatabaseConfig struct {
	// 连接池配置
	MaxOpenConns    int           `yaml:"max_open_conns" env:"MAX_OPEN_CONNS" default:"30"`
	MaxIdleConns    int           `yaml:"max_idle_conns" env:"MAX_IDLE_CONNS" default:"15"`
	ConnMaxLifetime time.Duration `yaml:"conn_max_lifetime" env:"CONN_MAX_LIFETIME" default:"10m"`
	ConnMaxIdleTime time.Duration `yaml:"conn_max_idle_time" env:"CONN_MAX_IDLE_TIME" default:"2m"`

	// 查询配置
	QueryTimeout time.Duration `yaml:"query_timeout" env:"QUERY_TIMEOUT" default:"5s"`
	MaxRetries   int           `yaml:"max_retries" env:"MAX_RETRIES" default:"3"`
	RetryDelay   time.Duration `yaml:"retry_delay" env:"RETRY_DELAY" default:"50ms"`

	// 断路器配置
	CircuitBreakerEnabled bool          `yaml:"circuit_breaker_enabled" env:"CIRCUIT_BREAKER_ENABLED" default:"true"`
	FailureThreshold      int           `yaml:"failure_threshold" env:"FAILURE_THRESHOLD" default:"5"`
	RecoveryTimeout       time.Duration `yaml:"recovery_timeout" env:"RECOVERY_TIMEOUT" default:"30s"`
	HalfOpenMaxCalls      int           `yaml:"half_open_max_calls" env:"HALF_OPEN_MAX_CALLS" default:"3"`

	// 性能监控配置
	MetricsEnabled     bool          `yaml:"metrics_enabled" env:"METRICS_ENABLED" default:"true"`
	SlowQueryThreshold time.Duration `yaml:"slow_query_threshold" env:"SLOW_QUERY_THRESHOLD" default:"100ms"`
}

// TOTPConfig TOTP双因子认证配置
type TOTPConfig struct {
	// 基础TOTP参数
	Issuer    string `yaml:"issuer" env:"TOTP_ISSUER" default:"MoeServer"`
	Algorithm string `yaml:"algorithm" env:"TOTP_ALGORITHM" default:"SHA1"`
	Digits    int    `yaml:"digits" env:"TOTP_DIGITS" default:"6"`
	Period    int    `yaml:"period" env:"TOTP_PERIOD" default:"30"`
	Skew      int    `yaml:"skew" env:"TOTP_SKEW" default:"1"`

	// 安全配置
	MaxAttemptsPerMinute int           `yaml:"max_attempts_per_minute" env:"TOTP_MAX_ATTEMPTS_PER_MINUTE" default:"5"`
	LockoutDuration      time.Duration `yaml:"lockout_duration" env:"TOTP_LOCKOUT_DURATION" default:"15m"`
	SecretEncryptionKey  string        `yaml:"secret_encryption_key" env:"TOTP_ENCRYPTION_KEY"`

	// 恢复代码配置
	RecoveryCodesCount int `yaml:"recovery_codes_count" env:"TOTP_RECOVERY_CODES_COUNT" default:"10"`
	RecoveryCodeLength int `yaml:"recovery_code_length" env:"TOTP_RECOVERY_CODE_LENGTH" default:"8"`

	// 缓存配置
	CacheTTL          time.Duration `yaml:"cache_ttl" env:"TOTP_CACHE_TTL" default:"5m"`
	StatusCacheTTL    time.Duration `yaml:"status_cache_ttl" env:"TOTP_STATUS_CACHE_TTL" default:"15m"`
	UsedCodesCacheTTL time.Duration `yaml:"used_codes_cache_ttl" env:"TOTP_USED_CODES_CACHE_TTL" default:"1h"`

	// QR码配置
	QRCodeSize            int    `yaml:"qr_code_size" env:"TOTP_QR_CODE_SIZE" default:"256"`
	QRCodeErrorCorrection string `yaml:"qr_code_error_correction" env:"TOTP_QR_CODE_ERROR_CORRECTION" default:"medium"`

	// 审计日志配置
	AuditEnabled       bool `yaml:"audit_enabled" env:"TOTP_AUDIT_ENABLED" default:"true"`
	AuditRetentionDays int  `yaml:"audit_retention_days" env:"TOTP_AUDIT_RETENTION_DAYS" default:"90"`

	// 监控配置
	MetricsEnabled               bool `yaml:"metrics_enabled" env:"TOTP_METRICS_ENABLED" default:"true"`
	AlertOnSuspiciousActivity    bool `yaml:"alert_on_suspicious_activity" env:"TOTP_ALERT_ON_SUSPICIOUS_ACTIVITY" default:"true"`
	MaxFailedAttemptsBeforeAlert int  `yaml:"max_failed_attempts_before_alert" env:"TOTP_MAX_FAILED_ATTEMPTS_BEFORE_ALERT" default:"10"`
}
