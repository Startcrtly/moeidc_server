package application

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// AuthConfig 认证配置结构
type AuthConfig struct {
	JWT          JWTConfig          `yaml:"jwt" env:"JWT"`
	TrustedProxy TrustedProxyConfig `yaml:"trusted_proxy" env:"TRUSTED_PROXY"`
	Session      SessionConfig      `yaml:"session" env:"SESSION"`
	Security     SecurityConfig     `yaml:"security" env:"SECURITY"`
}

// JWTConfig JWT配置
type JWTConfig struct {
	// Secret JWT签名密钥
	Secret string `yaml:"secret" env:"JWT_SECRET"`
	// Issuer JWT签发者
	Issuer string `yaml:"issuer" env:"JWT_ISSUER" default:"auth-service"`
	// AccessTokenExpiration 访问令牌过期时间
	AccessTokenExpiration time.Duration `yaml:"access_token_expiration" env:"JWT_ACCESS_TOKEN_EXPIRATION" default:"24h"`
	// RefreshTokenExpiration 刷新令牌过期时间
	RefreshTokenExpiration time.Duration `yaml:"refresh_token_expiration" env:"JWT_REFRESH_TOKEN_EXPIRATION" default:"168h"`
	// Algorithm 签名算法
	Algorithm string `yaml:"algorithm" env:"JWT_ALGORITHM" default:"HS256"`
}

// SessionConfig 会话配置
type SessionConfig struct {
	// CookieName 会话Cookie名称
	CookieName string `yaml:"cookie_name" env:"SESSION_COOKIE_NAME" default:"auth_session"`
	// CookieDomain Cookie域名
	CookieDomain string `yaml:"cookie_domain" env:"SESSION_COOKIE_DOMAIN"`
	// CookiePath Cookie路径
	CookiePath string `yaml:"cookie_path" env:"SESSION_COOKIE_PATH" default:"/"`
	// CookieSecure 是否仅HTTPS传输Cookie
	CookieSecure bool `yaml:"cookie_secure" env:"SESSION_COOKIE_SECURE" default:"false"`
	// CookieHTTPOnly 是否仅HTTP访问Cookie
	CookieHTTPOnly bool `yaml:"cookie_http_only" env:"SESSION_COOKIE_HTTP_ONLY" default:"true"`
	// CookieSameSite Cookie SameSite属性
	CookieSameSite string `yaml:"cookie_same_site" env:"SESSION_COOKIE_SAME_SITE" default:"Lax"`
	// MaxAge 会话最大存活时间（秒）
	MaxAge int `yaml:"max_age" env:"SESSION_MAX_AGE" default:"86400"`
}

// SecurityConfig 安全配置
type SecurityConfig struct {
	// PasswordMinLength 密码最小长度
	PasswordMinLength int `yaml:"password_min_length" env:"PASSWORD_MIN_LENGTH" default:"8"`
	// PasswordRequireUpper 是否要求大写字母
	PasswordRequireUpper bool `yaml:"password_require_upper" env:"PASSWORD_REQUIRE_UPPER" default:"true"`
	// PasswordRequireLower 是否要求小写字母
	PasswordRequireLower bool `yaml:"password_require_lower" env:"PASSWORD_REQUIRE_LOWER" default:"true"`
	// PasswordRequireDigit 是否要求数字
	PasswordRequireDigit bool `yaml:"password_require_digit" env:"PASSWORD_REQUIRE_DIGIT" default:"true"`
	// PasswordRequireSymbol 是否要求特殊字符
	PasswordRequireSymbol bool `yaml:"password_require_symbol" env:"PASSWORD_REQUIRE_SYMBOL" default:"false"`
	// RateLimitEnabled 是否启用速率限制
	RateLimitEnabled bool `yaml:"rate_limit_enabled" env:"RATE_LIMIT_ENABLED" default:"true"`
	// RateLimitRequests 速率限制请求数
	RateLimitRequests int `yaml:"rate_limit_requests" env:"RATE_LIMIT_REQUESTS" default:"100"`
	// RateLimitWindow 速率限制时间窗口
	RateLimitWindow time.Duration `yaml:"rate_limit_window" env:"RATE_LIMIT_WINDOW" default:"1m"`
}

// DefaultAuthConfig 默认认证配置
func DefaultAuthConfig() *AuthConfig {
	return &AuthConfig{
		JWT: JWTConfig{
			Secret:                 generateDefaultJWTSecret(),
			Issuer:                 "auth-service",
			AccessTokenExpiration:  24 * time.Hour,
			RefreshTokenExpiration: 168 * time.Hour, // 7 days
			Algorithm:              "HS256",
		},
		TrustedProxy: TrustedProxyConfig{
			TrustedProxies: []string{
				"127.0.0.1/8",    // 本地回环
				"10.0.0.0/8",     // 私有网络A类
				"172.16.0.0/12",  // 私有网络B类
				"192.168.0.0/16", // 私有网络C类
				"::1/128",        // IPv6本地回环
				"fc00::/7",       // IPv6唯一本地地址
			},
			TrustAll: false,
		},
		Session: SessionConfig{
			CookieName:     "auth_session",
			CookieDomain:   "",
			CookiePath:     "/",
			CookieSecure:   false,
			CookieHTTPOnly: true,
			CookieSameSite: "Lax",
			MaxAge:         86400, // 24 hours
		},
		Security: SecurityConfig{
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

// LoadAuthConfigFromEnv 从环境变量加载认证配置
func LoadAuthConfigFromEnv() (*AuthConfig, error) {
	config := DefaultAuthConfig()

	// 加载JWT配置
	if secret := os.Getenv("JWT_SECRET"); secret != "" {
		config.JWT.Secret = secret
	}
	if issuer := os.Getenv("JWT_ISSUER"); issuer != "" {
		config.JWT.Issuer = issuer
	}
	if expiration := os.Getenv("JWT_ACCESS_TOKEN_EXPIRATION"); expiration != "" {
		if duration, err := time.ParseDuration(expiration); err == nil {
			config.JWT.AccessTokenExpiration = duration
		}
	}
	if expiration := os.Getenv("JWT_REFRESH_TOKEN_EXPIRATION"); expiration != "" {
		if duration, err := time.ParseDuration(expiration); err == nil {
			config.JWT.RefreshTokenExpiration = duration
		}
	}
	if algorithm := os.Getenv("JWT_ALGORITHM"); algorithm != "" {
		config.JWT.Algorithm = algorithm
	}

	// 加载可信代理配置
	if proxies := os.Getenv("TRUSTED_PROXIES"); proxies != "" {
		config.TrustedProxy.TrustedProxies = strings.Split(proxies, ",")
		for i, proxy := range config.TrustedProxy.TrustedProxies {
			config.TrustedProxy.TrustedProxies[i] = strings.TrimSpace(proxy)
		}
	}
	if trustAll := os.Getenv("TRUSTED_PROXY_TRUST_ALL"); trustAll != "" {
		if value, err := strconv.ParseBool(trustAll); err == nil {
			config.TrustedProxy.TrustAll = value
		}
	}

	// 加载会话配置
	if cookieName := os.Getenv("SESSION_COOKIE_NAME"); cookieName != "" {
		config.Session.CookieName = cookieName
	}
	if cookieDomain := os.Getenv("SESSION_COOKIE_DOMAIN"); cookieDomain != "" {
		config.Session.CookieDomain = cookieDomain
	}
	if cookiePath := os.Getenv("SESSION_COOKIE_PATH"); cookiePath != "" {
		config.Session.CookiePath = cookiePath
	}
	if cookieSecure := os.Getenv("SESSION_COOKIE_SECURE"); cookieSecure != "" {
		if value, err := strconv.ParseBool(cookieSecure); err == nil {
			config.Session.CookieSecure = value
		}
	}
	if cookieHTTPOnly := os.Getenv("SESSION_COOKIE_HTTP_ONLY"); cookieHTTPOnly != "" {
		if value, err := strconv.ParseBool(cookieHTTPOnly); err == nil {
			config.Session.CookieHTTPOnly = value
		}
	}
	if cookieSameSite := os.Getenv("SESSION_COOKIE_SAME_SITE"); cookieSameSite != "" {
		config.Session.CookieSameSite = cookieSameSite
	}
	if maxAge := os.Getenv("SESSION_MAX_AGE"); maxAge != "" {
		if value, err := strconv.Atoi(maxAge); err == nil {
			config.Session.MaxAge = value
		}
	}

	// 加载安全配置
	if minLength := os.Getenv("PASSWORD_MIN_LENGTH"); minLength != "" {
		if value, err := strconv.Atoi(minLength); err == nil {
			config.Security.PasswordMinLength = value
		}
	}
	if requireUpper := os.Getenv("PASSWORD_REQUIRE_UPPER"); requireUpper != "" {
		if value, err := strconv.ParseBool(requireUpper); err == nil {
			config.Security.PasswordRequireUpper = value
		}
	}
	if requireLower := os.Getenv("PASSWORD_REQUIRE_LOWER"); requireLower != "" {
		if value, err := strconv.ParseBool(requireLower); err == nil {
			config.Security.PasswordRequireLower = value
		}
	}
	if requireDigit := os.Getenv("PASSWORD_REQUIRE_DIGIT"); requireDigit != "" {
		if value, err := strconv.ParseBool(requireDigit); err == nil {
			config.Security.PasswordRequireDigit = value
		}
	}
	if requireSymbol := os.Getenv("PASSWORD_REQUIRE_SYMBOL"); requireSymbol != "" {
		if value, err := strconv.ParseBool(requireSymbol); err == nil {
			config.Security.PasswordRequireSymbol = value
		}
	}
	if rateLimitEnabled := os.Getenv("RATE_LIMIT_ENABLED"); rateLimitEnabled != "" {
		if value, err := strconv.ParseBool(rateLimitEnabled); err == nil {
			config.Security.RateLimitEnabled = value
		}
	}
	if rateLimitRequests := os.Getenv("RATE_LIMIT_REQUESTS"); rateLimitRequests != "" {
		if value, err := strconv.Atoi(rateLimitRequests); err == nil {
			config.Security.RateLimitRequests = value
		}
	}
	if rateLimitWindow := os.Getenv("RATE_LIMIT_WINDOW"); rateLimitWindow != "" {
		if duration, err := time.ParseDuration(rateLimitWindow); err == nil {
			config.Security.RateLimitWindow = duration
		}
	}

	// 验证配置
	if err := config.Validate(); err != nil {
		return nil, fmt.Errorf("配置验证失败: %w", err)
	}

	return config, nil
}

// Validate 验证认证配置
func (c *AuthConfig) Validate() error {
	// 验证JWT配置
	if err := c.JWT.Validate(); err != nil {
		return fmt.Errorf("JWT配置验证失败: %w", err)
	}

	// 验证会话配置
	if err := c.Session.Validate(); err != nil {
		return fmt.Errorf("会话配置验证失败: %w", err)
	}

	// 验证安全配置
	if err := c.Security.Validate(); err != nil {
		return fmt.Errorf("安全配置验证失败: %w", err)
	}

	return nil
}

// Validate 验证JWT配置
func (c *JWTConfig) Validate() error {
	if c.Secret == "" {
		return fmt.Errorf("JWT密钥不能为空")
	}

	if len(c.Secret) < 32 {
		return fmt.Errorf("JWT密钥长度至少需要32个字符，当前长度: %d", len(c.Secret))
	}

	if c.Issuer == "" {
		return fmt.Errorf("JWT签发者不能为空")
	}

	if c.AccessTokenExpiration <= 0 {
		return fmt.Errorf("访问令牌过期时间必须大于0")
	}

	if c.RefreshTokenExpiration <= 0 {
		return fmt.Errorf("刷新令牌过期时间必须大于0")
	}

	if c.AccessTokenExpiration >= c.RefreshTokenExpiration {
		return fmt.Errorf("刷新令牌过期时间必须大于访问令牌过期时间")
	}

	validAlgorithms := []string{"HS256", "HS384", "HS512", "RS256", "RS384", "RS512", "ES256", "ES384", "ES512"}
	isValidAlgorithm := false
	for _, alg := range validAlgorithms {
		if c.Algorithm == alg {
			isValidAlgorithm = true
			break
		}
	}
	if !isValidAlgorithm {
		return fmt.Errorf("不支持的JWT算法: %s", c.Algorithm)
	}

	return nil
}

// Validate 验证会话配置
func (c *SessionConfig) Validate() error {
	if c.CookieName == "" {
		return fmt.Errorf("Cookie名称不能为空")
	}

	if c.CookiePath == "" {
		return fmt.Errorf("Cookie路径不能为空")
	}

	validSameSiteValues := []string{"Strict", "Lax", "None", ""}
	isValidSameSite := false
	for _, value := range validSameSiteValues {
		if c.CookieSameSite == value {
			isValidSameSite = true
			break
		}
	}
	if !isValidSameSite {
		return fmt.Errorf("无效的Cookie SameSite值: %s", c.CookieSameSite)
	}

	if c.MaxAge <= 0 {
		return fmt.Errorf("会话最大存活时间必须大于0")
	}

	return nil
}

// Validate 验证安全配置
func (c *SecurityConfig) Validate() error {
	if c.PasswordMinLength < 4 {
		return fmt.Errorf("密码最小长度不能小于4，当前值: %d", c.PasswordMinLength)
	}

	if c.PasswordMinLength > 128 {
		return fmt.Errorf("密码最小长度不能大于128，当前值: %d", c.PasswordMinLength)
	}

	if c.RateLimitRequests <= 0 {
		return fmt.Errorf("速率限制请求数必须大于0")
	}

	if c.RateLimitWindow <= 0 {
		return fmt.Errorf("速率限制时间窗口必须大于0")
	}

	return nil
}

// GetJWTSecretBytes 获取JWT密钥字节数组
func (c *JWTConfig) GetJWTSecretBytes() []byte {
	return []byte(c.Secret)
}

// IsHMACAlgorithm 检查是否为HMAC算法
func (c *JWTConfig) IsHMACAlgorithm() bool {
	return strings.HasPrefix(c.Algorithm, "HS")
}

// IsRSAAlgorithm 检查是否为RSA算法
func (c *JWTConfig) IsRSAAlgorithm() bool {
	return strings.HasPrefix(c.Algorithm, "RS")
}

// IsECDSAAlgorithm 检查是否为ECDSA算法
func (c *JWTConfig) IsECDSAAlgorithm() bool {
	return strings.HasPrefix(c.Algorithm, "ES")
}

// GetAccessTokenExpirationSeconds 获取访问令牌过期时间（秒）
func (c *JWTConfig) GetAccessTokenExpirationSeconds() int64 {
	return int64(c.AccessTokenExpiration.Seconds())
}

// GetRefreshTokenExpirationSeconds 获取刷新令牌过期时间（秒）
func (c *JWTConfig) GetRefreshTokenExpirationSeconds() int64 {
	return int64(c.RefreshTokenExpiration.Seconds())
}

// GetCookieMaxAge 获取Cookie最大存活时间
func (c *SessionConfig) GetCookieMaxAge() int {
	return c.MaxAge
}

// ShouldSecureCookie 是否应该使用安全Cookie
func (c *SessionConfig) ShouldSecureCookie() bool {
	return c.CookieSecure
}

// ShouldHTTPOnlyCookie 是否应该使用仅HTTP访问的Cookie
func (c *SessionConfig) ShouldHTTPOnlyCookie() bool {
	return c.CookieHTTPOnly
}

// ValidatePassword 验证密码是否符合安全策略
func (c *SecurityConfig) ValidatePassword(password string) error {
	if len(password) < c.PasswordMinLength {
		return fmt.Errorf("密码长度至少需要%d个字符", c.PasswordMinLength)
	}

	if c.PasswordRequireUpper {
		hasUpper := false
		for _, char := range password {
			if char >= 'A' && char <= 'Z' {
				hasUpper = true
				break
			}
		}
		if !hasUpper {
			return fmt.Errorf("密码必须包含至少一个大写字母")
		}
	}

	if c.PasswordRequireLower {
		hasLower := false
		for _, char := range password {
			if char >= 'a' && char <= 'z' {
				hasLower = true
				break
			}
		}
		if !hasLower {
			return fmt.Errorf("密码必须包含至少一个小写字母")
		}
	}

	if c.PasswordRequireDigit {
		hasDigit := false
		for _, char := range password {
			if char >= '0' && char <= '9' {
				hasDigit = true
				break
			}
		}
		if !hasDigit {
			return fmt.Errorf("密码必须包含至少一个数字")
		}
	}

	if c.PasswordRequireSymbol {
		symbols := "!@#$%^&*()_+-=[]{}|;:,.<>?"
		hasSymbol := false
		for _, char := range password {
			for _, symbol := range symbols {
				if char == symbol {
					hasSymbol = true
					break
				}
			}
			if hasSymbol {
				break
			}
		}
		if !hasSymbol {
			return fmt.Errorf("密码必须包含至少一个特殊字符")
		}
	}

	return nil
}

// IsRateLimitEnabled 检查是否启用速率限制
func (c *SecurityConfig) IsRateLimitEnabled() bool {
	return c.RateLimitEnabled
}

// GetRateLimitConfig 获取速率限制配置
func (c *SecurityConfig) GetRateLimitConfig() (requests int, window time.Duration) {
	return c.RateLimitRequests, c.RateLimitWindow
}

// generateDefaultJWTSecret 生成默认JWT密钥
func generateDefaultJWTSecret() string {
	// 在生产环境中，这应该是一个随机生成的强密钥
	// 这里提供一个默认值，但强烈建议在生产环境中通过环境变量设置
	return "your-very-secure-jwt-secret-key-at-least-32-characters-long-change-this-in-production"
}

// MergeWithDefaults 将当前配置与默认配置合并
func (c *AuthConfig) MergeWithDefaults() *AuthConfig {
	defaults := DefaultAuthConfig()

	// 如果当前配置的字段为空，使用默认值
	if c.JWT.Secret == "" {
		c.JWT.Secret = defaults.JWT.Secret
	}
	if c.JWT.Issuer == "" {
		c.JWT.Issuer = defaults.JWT.Issuer
	}
	if c.JWT.AccessTokenExpiration == 0 {
		c.JWT.AccessTokenExpiration = defaults.JWT.AccessTokenExpiration
	}
	if c.JWT.RefreshTokenExpiration == 0 {
		c.JWT.RefreshTokenExpiration = defaults.JWT.RefreshTokenExpiration
	}
	if c.JWT.Algorithm == "" {
		c.JWT.Algorithm = defaults.JWT.Algorithm
	}

	if len(c.TrustedProxy.TrustedProxies) == 0 {
		c.TrustedProxy.TrustedProxies = defaults.TrustedProxy.TrustedProxies
	}

	if c.Session.CookieName == "" {
		c.Session.CookieName = defaults.Session.CookieName
	}
	if c.Session.CookiePath == "" {
		c.Session.CookiePath = defaults.Session.CookiePath
	}
	if c.Session.CookieSameSite == "" {
		c.Session.CookieSameSite = defaults.Session.CookieSameSite
	}
	if c.Session.MaxAge == 0 {
		c.Session.MaxAge = defaults.Session.MaxAge
	}

	if c.Security.PasswordMinLength == 0 {
		c.Security.PasswordMinLength = defaults.Security.PasswordMinLength
	}
	if c.Security.RateLimitRequests == 0 {
		c.Security.RateLimitRequests = defaults.Security.RateLimitRequests
	}
	if c.Security.RateLimitWindow == 0 {
		c.Security.RateLimitWindow = defaults.Security.RateLimitWindow
	}

	return c
}

// Clone 创建配置的深拷贝
func (c *AuthConfig) Clone() *AuthConfig {
	clone := &AuthConfig{
		JWT: JWTConfig{
			Secret:                 c.JWT.Secret,
			Issuer:                 c.JWT.Issuer,
			AccessTokenExpiration:  c.JWT.AccessTokenExpiration,
			RefreshTokenExpiration: c.JWT.RefreshTokenExpiration,
			Algorithm:              c.JWT.Algorithm,
		},
		TrustedProxy: TrustedProxyConfig{
			TrustedProxies: make([]string, len(c.TrustedProxy.TrustedProxies)),
			TrustAll:       c.TrustedProxy.TrustAll,
		},
		Session: SessionConfig{
			CookieName:     c.Session.CookieName,
			CookieDomain:   c.Session.CookieDomain,
			CookiePath:     c.Session.CookiePath,
			CookieSecure:   c.Session.CookieSecure,
			CookieHTTPOnly: c.Session.CookieHTTPOnly,
			CookieSameSite: c.Session.CookieSameSite,
			MaxAge:         c.Session.MaxAge,
		},
		Security: SecurityConfig{
			PasswordMinLength:     c.Security.PasswordMinLength,
			PasswordRequireUpper:  c.Security.PasswordRequireUpper,
			PasswordRequireLower:  c.Security.PasswordRequireLower,
			PasswordRequireDigit:  c.Security.PasswordRequireDigit,
			PasswordRequireSymbol: c.Security.PasswordRequireSymbol,
			RateLimitEnabled:      c.Security.RateLimitEnabled,
			RateLimitRequests:     c.Security.RateLimitRequests,
			RateLimitWindow:       c.Security.RateLimitWindow,
		},
	}

	copy(clone.TrustedProxy.TrustedProxies, c.TrustedProxy.TrustedProxies)
	return clone
}
