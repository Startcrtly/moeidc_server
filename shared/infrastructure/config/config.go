package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

// PostgreSQL18Config PostgreSQL 18特性配置 - 强制启用所有特性
type PostgreSQL18Config struct {
	// 异步I/O配置
	IOMethod                 string `yaml:"io_method" json:"io_method"` // "worker", "io_uring", "sync"
	OptimizeSequentialScans  bool   `yaml:"optimize_sequential_scans" json:"optimize_sequential_scans"`
	OptimizeBitmapHeapScans  bool   `yaml:"optimize_bitmap_heap_scans" json:"optimize_bitmap_heap_scans"`
	OptimizeVacuumOperations bool   `yaml:"optimize_vacuum_operations" json:"optimize_vacuum_operations"`

	// 监控配置
	MonitoringInterval time.Duration `yaml:"monitoring_interval" json:"monitoring_interval"`
	RetentionPeriod    time.Duration `yaml:"retention_period" json:"retention_period"`

	// 查询优化配置
	EnableSkipScanOptimization bool `yaml:"enable_skip_scan_optimization" json:"enable_skip_scan_optimization"`
	EnableParallelIndexBuilds  bool `yaml:"enable_parallel_index_builds" json:"enable_parallel_index_builds"`

	// 开发者特性配置
	DefaultVirtualColumns bool `yaml:"default_virtual_columns" json:"default_virtual_columns"`
	UseUUIDv7AsDefault    bool `yaml:"use_uuidv7_as_default" json:"use_uuidv7_as_default"`

	// 安全特性配置
	DefaultHashAlgorithm string `yaml:"default_hash_algorithm" json:"default_hash_algorithm"` // "sha256", "sha512"
	EnableFIPSMode       bool   `yaml:"enable_fips_mode" json:"enable_fips_mode"`
}

// Config 应用配置
type Config struct {
	Server   ServerConfig   `yaml:"server" json:"server"`
	Database DatabaseConfig `yaml:"database" json:"database"`
	Cache    CacheConfig    `yaml:"cache" json:"cache"`
	Logging  LoggingConfig  `yaml:"logging" json:"logging"`
	Security SecurityConfig `yaml:"security" json:"security"`
}

// ServerConfig 服务器配置
type ServerConfig struct {
	Host         string        `yaml:"host" json:"host"`
	Port         int           `yaml:"port" json:"port"`
	ReadTimeout  time.Duration `yaml:"read_timeout" json:"read_timeout"`
	WriteTimeout time.Duration `yaml:"write_timeout" json:"write_timeout"`
	IdleTimeout  time.Duration `yaml:"idle_timeout" json:"idle_timeout"`
	EnableTLS    bool          `yaml:"enable_tls" json:"enable_tls"`
	TLSCertFile  string        `yaml:"tls_cert_file" json:"tls_cert_file"`
	TLSKeyFile   string        `yaml:"tls_key_file" json:"tls_key_file"`
}

// DatabaseConfig 数据库配置
type DatabaseConfig struct {
	Driver          string        `yaml:"driver" json:"driver"`
	Host            string        `yaml:"host" json:"host"`
	Port            int           `yaml:"port" json:"port"`
	Database        string        `yaml:"database" json:"database"`
	Username        string        `yaml:"username" json:"username"`
	Password        string        `yaml:"password" json:"password"`
	SSLMode         string        `yaml:"ssl_mode" json:"ssl_mode"`
	Timezone        string        `yaml:"timezone" json:"timezone"`
	MaxOpenConns    int           `yaml:"max_open_conns" json:"max_open_conns"`
	MaxIdleConns    int           `yaml:"max_idle_conns" json:"max_idle_conns"`
	ConnMaxLifetime time.Duration `yaml:"conn_max_lifetime" json:"conn_max_lifetime"`
	ConnMaxIdleTime time.Duration `yaml:"conn_max_idle_time" json:"conn_max_idle_time"`
	LogLevel        string        `yaml:"log_level" json:"log_level"`
	SlowThreshold   time.Duration `yaml:"slow_threshold" json:"slow_threshold"`

	// PostgreSQL 18 特性配置
	PostgreSQL18 *PostgreSQL18Config `yaml:"postgresql18" json:"postgresql18"`
}

// CacheConfig 缓存配置
type CacheConfig struct {
	Host            string        `yaml:"host" json:"host"`
	Port            int           `yaml:"port" json:"port"`
	Password        string        `yaml:"password" json:"password"`
	Database        int           `yaml:"database" json:"database"`
	PoolSize        int           `yaml:"pool_size" json:"pool_size"`
	MinIdleConns    int           `yaml:"min_idle_conns" json:"min_idle_conns"`
	MaxConnAge      time.Duration `yaml:"max_conn_age" json:"max_conn_age"`
	PoolTimeout     time.Duration `yaml:"pool_timeout" json:"pool_timeout"`
	IdleTimeout     time.Duration `yaml:"idle_timeout" json:"idle_timeout"`
	IdleCheckFreq   time.Duration `yaml:"idle_check_freq" json:"idle_check_freq"`
	ReadTimeout     time.Duration `yaml:"read_timeout" json:"read_timeout"`
	WriteTimeout    time.Duration `yaml:"write_timeout" json:"write_timeout"`
	DialTimeout     time.Duration `yaml:"dial_timeout" json:"dial_timeout"`
	MaxRetries      int           `yaml:"max_retries" json:"max_retries"`
	MinRetryBackoff time.Duration `yaml:"min_retry_backoff" json:"min_retry_backoff"`
	MaxRetryBackoff time.Duration `yaml:"max_retry_backoff" json:"max_retry_backoff"`
}

// LoggingConfig 日志配置
type LoggingConfig struct {
	Level      string `yaml:"level" json:"level"`
	Format     string `yaml:"format" json:"format"`
	Output     string `yaml:"output" json:"output"`
	Filename   string `yaml:"filename" json:"filename"`
	MaxSize    int    `yaml:"max_size" json:"max_size"`
	MaxAge     int    `yaml:"max_age" json:"max_age"`
	MaxBackups int    `yaml:"max_backups" json:"max_backups"`
	Compress   bool   `yaml:"compress" json:"compress"`
}

// SecurityConfig 安全配置
type SecurityConfig struct {
	JWTSecret             string        `yaml:"jwt_secret" json:"jwt_secret"`
	JWTIssuer             string        `yaml:"jwt_issuer" json:"jwt_issuer"`
	JWTExpiration         time.Duration `yaml:"jwt_expiration" json:"jwt_expiration"`
	RefreshExpiration     time.Duration `yaml:"refresh_expiration" json:"refresh_expiration"`
	PasswordMinLength     int           `yaml:"password_min_length" json:"password_min_length"`
	PasswordRequireUpper  bool          `yaml:"password_require_upper" json:"password_require_upper"`
	PasswordRequireLower  bool          `yaml:"password_require_lower" json:"password_require_lower"`
	PasswordRequireDigit  bool          `yaml:"password_require_digit" json:"password_require_digit"`
	PasswordRequireSymbol bool          `yaml:"password_require_symbol" json:"password_require_symbol"`
	RateLimitEnabled      bool          `yaml:"rate_limit_enabled" json:"rate_limit_enabled"`
	RateLimitRequests     int           `yaml:"rate_limit_requests" json:"rate_limit_requests"`
	RateLimitWindow       time.Duration `yaml:"rate_limit_window" json:"rate_limit_window"`
}

// DefaultConfig 默认配置
func DefaultConfig() Config {
	return Config{
		Server: ServerConfig{
			Host:         "localhost",
			Port:         8080,
			ReadTimeout:  30 * time.Second,
			WriteTimeout: 30 * time.Second,
			IdleTimeout:  120 * time.Second,
			EnableTLS:    false,
		},
		Database: DatabaseConfig{
			Host:            "localhost",
			Port:            5432,
			Database:        "moeserver",
			Username:        "postgres",
			Password:        "password",
			SSLMode:         "disable",
			Timezone:        "Asia/Shanghai",
			MaxOpenConns:    25,
			MaxIdleConns:    5,
			ConnMaxLifetime: 5 * time.Minute,
			ConnMaxIdleTime: 10 * time.Minute,
			LogLevel:        "warn",
			SlowThreshold:   200 * time.Millisecond,
			// PostgreSQL 18 默认配置 - 启用所有特性
			PostgreSQL18: &PostgreSQL18Config{
				IOMethod:                   "worker",
				OptimizeSequentialScans:    true,
				OptimizeBitmapHeapScans:    true,
				OptimizeVacuumOperations:   true,
				MonitoringInterval:         30 * time.Second,
				RetentionPeriod:            24 * time.Hour,
				EnableSkipScanOptimization: true,
				EnableParallelIndexBuilds:  true,
				DefaultVirtualColumns:      true,
				UseUUIDv7AsDefault:         true,
				DefaultHashAlgorithm:       "sha256",
				EnableFIPSMode:             false,
			},
		},
		Cache: CacheConfig{
			Host:            "localhost",
			Port:            6379,
			Password:        "",
			Database:        0,
			PoolSize:        10,
			MinIdleConns:    2,
			MaxConnAge:      30 * time.Minute,
			PoolTimeout:     4 * time.Second,
			IdleTimeout:     5 * time.Minute,
			IdleCheckFreq:   1 * time.Minute,
			ReadTimeout:     3 * time.Second,
			WriteTimeout:    3 * time.Second,
			DialTimeout:     5 * time.Second,
			MaxRetries:      3,
			MinRetryBackoff: 8 * time.Millisecond,
			MaxRetryBackoff: 512 * time.Millisecond,
		},
		Logging: LoggingConfig{
			Level:      "info",
			Format:     "json",
			Output:     "stdout",
			MaxSize:    100,
			MaxAge:     30,
			MaxBackups: 3,
			Compress:   true,
		},
		Security: SecurityConfig{
			JWTSecret:             "your-secret-key",
			JWTIssuer:             "moeserver-auth",
			JWTExpiration:         24 * time.Hour,
			RefreshExpiration:     7 * 24 * time.Hour,
			PasswordMinLength:     8,
			PasswordRequireUpper:  true,
			PasswordRequireLower:  true,
			PasswordRequireDigit:  true,
			PasswordRequireSymbol: false,
			RateLimitEnabled:      true,
			RateLimitRequests:     100,
			RateLimitWindow:       time.Minute,
		},
	}
}

// LoadFromEnv 从环境变量加载配置
func (c *Config) LoadFromEnv() {
	// Server
	if host := os.Getenv("SERVER_HOST"); host != "" {
		c.Server.Host = host
	}
	if port := os.Getenv("SERVER_PORT"); port != "" {
		if p, err := strconv.Atoi(port); err == nil {
			c.Server.Port = p
		}
	}

	// Database
	if host := os.Getenv("DB_HOST"); host != "" {
		c.Database.Host = host
	}
	if port := os.Getenv("DB_PORT"); port != "" {
		if p, err := strconv.Atoi(port); err == nil {
			c.Database.Port = p
		}
	}
	if db := os.Getenv("DB_NAME"); db != "" {
		c.Database.Database = db
	}
	if user := os.Getenv("DB_USER"); user != "" {
		c.Database.Username = user
	}
	if pass := os.Getenv("DB_PASSWORD"); pass != "" {
		c.Database.Password = pass
	}

	// Cache
	if host := os.Getenv("CACHE_HOST"); host != "" {
		c.Cache.Host = host
	}
	if port := os.Getenv("CACHE_PORT"); port != "" {
		if p, err := strconv.Atoi(port); err == nil {
			c.Cache.Port = p
		}
	}
	if pass := os.Getenv("CACHE_PASSWORD"); pass != "" {
		c.Cache.Password = pass
	}

	// Security
	if secret := os.Getenv("JWT_SECRET_KEY"); secret != "" {
		c.Security.JWTSecret = secret
	}
	if issuer := os.Getenv("JWT_ISSUER"); issuer != "" {
		c.Security.JWTIssuer = issuer
	}
	if duration := os.Getenv("JWT_DURATION"); duration != "" {
		if d, err := time.ParseDuration(duration); err == nil {
			c.Security.JWTExpiration = d
		}
	}
}

// Validate 验证配置
func (c *Config) Validate() error {
	if c.Server.Port <= 0 || c.Server.Port > 65535 {
		return fmt.Errorf("invalid server port: %d", c.Server.Port)
	}

	if c.Database.Host == "" {
		return fmt.Errorf("database host is required")
	}

	if c.Database.Username == "" {
		return fmt.Errorf("database username is required")
	}

	if c.Security.JWTSecret == "" {
		return fmt.Errorf("JWT secret is required")
	}

	if len(c.Security.JWTSecret) < 32 {
		return fmt.Errorf("JWT secret must be at least 32 characters long")
	}

	return nil
}
