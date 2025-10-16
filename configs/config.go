package configs

import (
	"fmt"
	"time"
)

// Config 应用配置结构
type Config struct {
	Server      ServerConfig      `yaml:"server" env:"SERVER"`
	Database    DatabaseConfig    `yaml:"database" env:"DATABASE"`
	DragonflyDB DragonflyDBConfig `yaml:"dragonflydb" env:"DRAGONFLYDB"`
	Logger      LoggerConfig      `yaml:"logger" env:"LOGGER"`
	Auth        AuthConfig        `yaml:"auth" env:"AUTH"`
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
