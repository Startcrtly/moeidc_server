package application

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// ConfigLoader 配置加载器
type ConfigLoader struct {
	configPath string
}

// NewConfigLoader 创建新的配置加载器
func NewConfigLoader(configPath string) *ConfigLoader {
	return &ConfigLoader{
		configPath: configPath,
	}
}

// LoadAuthConfig 加载认证配置
func (cl *ConfigLoader) LoadAuthConfig() (*AuthConfig, error) {
	// 首先尝试从YAML文件加载
	config, err := cl.loadFromYAML()
	if err != nil {
		// 如果YAML文件加载失败，使用默认配置
		config = DefaultAuthConfig()
	}

	// 然后从环境变量覆盖配置
	envConfig, err := LoadAuthConfigFromEnv()
	if err != nil {
		return nil, fmt.Errorf("从环境变量加载配置失败: %w", err)
	}

	// 合并配置（环境变量优先）
	mergedConfig := cl.mergeConfigs(config, envConfig)

	// 验证最终配置
	if err := mergedConfig.Validate(); err != nil {
		return nil, fmt.Errorf("配置验证失败: %w", err)
	}

	return mergedConfig, nil
}

// loadFromYAML 从YAML文件加载配置
func (cl *ConfigLoader) loadFromYAML() (*AuthConfig, error) {
	if cl.configPath == "" {
		return DefaultAuthConfig(), nil
	}

	// 检查文件是否存在
	if _, err := os.Stat(cl.configPath); os.IsNotExist(err) {
		return DefaultAuthConfig(), nil
	}

	// 读取文件内容
	data, err := os.ReadFile(cl.configPath)
	if err != nil {
		return nil, fmt.Errorf("读取配置文件失败: %w", err)
	}

	// 解析YAML
	var yamlConfig struct {
		Auth AuthConfig `yaml:"auth"`
	}

	if err := yaml.Unmarshal(data, &yamlConfig); err != nil {
		return nil, fmt.Errorf("解析YAML配置失败: %w", err)
	}

	// 如果YAML中没有auth配置，返回默认配置
	if yamlConfig.Auth.JWT.Secret == "" && yamlConfig.Auth.JWT.Issuer == "" {
		return DefaultAuthConfig(), nil
	}

	// 与默认配置合并
	config := yamlConfig.Auth.MergeWithDefaults()
	return config, nil
}

// mergeConfigs 合并两个配置，envConfig优先
func (cl *ConfigLoader) mergeConfigs(yamlConfig, envConfig *AuthConfig) *AuthConfig {
	merged := yamlConfig.Clone()

	// JWT配置合并
	if envConfig.JWT.Secret != "" && envConfig.JWT.Secret != generateDefaultJWTSecret() {
		merged.JWT.Secret = envConfig.JWT.Secret
	}
	if envConfig.JWT.Issuer != "" && envConfig.JWT.Issuer != "auth-service" {
		merged.JWT.Issuer = envConfig.JWT.Issuer
	}
	if envConfig.JWT.AccessTokenExpiration != 0 && envConfig.JWT.AccessTokenExpiration != DefaultAuthConfig().JWT.AccessTokenExpiration {
		merged.JWT.AccessTokenExpiration = envConfig.JWT.AccessTokenExpiration
	}
	if envConfig.JWT.RefreshTokenExpiration != 0 && envConfig.JWT.RefreshTokenExpiration != DefaultAuthConfig().JWT.RefreshTokenExpiration {
		merged.JWT.RefreshTokenExpiration = envConfig.JWT.RefreshTokenExpiration
	}
	if envConfig.JWT.Algorithm != "" && envConfig.JWT.Algorithm != "HS256" {
		merged.JWT.Algorithm = envConfig.JWT.Algorithm
	}

	// 可信代理配置合并
	if len(envConfig.TrustedProxy.TrustedProxies) > 0 {
		merged.TrustedProxy.TrustedProxies = envConfig.TrustedProxy.TrustedProxies
	}
	if envConfig.TrustedProxy.TrustAll != DefaultAuthConfig().TrustedProxy.TrustAll {
		merged.TrustedProxy.TrustAll = envConfig.TrustedProxy.TrustAll
	}

	// 会话配置合并
	if envConfig.Session.CookieName != "" && envConfig.Session.CookieName != "auth_session" {
		merged.Session.CookieName = envConfig.Session.CookieName
	}
	if envConfig.Session.CookieDomain != "" {
		merged.Session.CookieDomain = envConfig.Session.CookieDomain
	}
	if envConfig.Session.CookiePath != "" && envConfig.Session.CookiePath != "/" {
		merged.Session.CookiePath = envConfig.Session.CookiePath
	}
	if envConfig.Session.CookieSecure != DefaultAuthConfig().Session.CookieSecure {
		merged.Session.CookieSecure = envConfig.Session.CookieSecure
	}
	if envConfig.Session.CookieHTTPOnly != DefaultAuthConfig().Session.CookieHTTPOnly {
		merged.Session.CookieHTTPOnly = envConfig.Session.CookieHTTPOnly
	}
	if envConfig.Session.CookieSameSite != "" && envConfig.Session.CookieSameSite != "Lax" {
		merged.Session.CookieSameSite = envConfig.Session.CookieSameSite
	}
	if envConfig.Session.MaxAge != 0 && envConfig.Session.MaxAge != 86400 {
		merged.Session.MaxAge = envConfig.Session.MaxAge
	}

	// 安全配置合并
	if envConfig.Security.PasswordMinLength != 0 && envConfig.Security.PasswordMinLength != 8 {
		merged.Security.PasswordMinLength = envConfig.Security.PasswordMinLength
	}
	if envConfig.Security.PasswordRequireUpper != DefaultAuthConfig().Security.PasswordRequireUpper {
		merged.Security.PasswordRequireUpper = envConfig.Security.PasswordRequireUpper
	}
	if envConfig.Security.PasswordRequireLower != DefaultAuthConfig().Security.PasswordRequireLower {
		merged.Security.PasswordRequireLower = envConfig.Security.PasswordRequireLower
	}
	if envConfig.Security.PasswordRequireDigit != DefaultAuthConfig().Security.PasswordRequireDigit {
		merged.Security.PasswordRequireDigit = envConfig.Security.PasswordRequireDigit
	}
	if envConfig.Security.PasswordRequireSymbol != DefaultAuthConfig().Security.PasswordRequireSymbol {
		merged.Security.PasswordRequireSymbol = envConfig.Security.PasswordRequireSymbol
	}
	if envConfig.Security.RateLimitEnabled != DefaultAuthConfig().Security.RateLimitEnabled {
		merged.Security.RateLimitEnabled = envConfig.Security.RateLimitEnabled
	}
	if envConfig.Security.RateLimitRequests != 0 && envConfig.Security.RateLimitRequests != 100 {
		merged.Security.RateLimitRequests = envConfig.Security.RateLimitRequests
	}
	if envConfig.Security.RateLimitWindow != 0 && envConfig.Security.RateLimitWindow != DefaultAuthConfig().Security.RateLimitWindow {
		merged.Security.RateLimitWindow = envConfig.Security.RateLimitWindow
	}

	return merged
}

// SaveAuthConfig 保存认证配置到YAML文件
func (cl *ConfigLoader) SaveAuthConfig(config *AuthConfig) error {
	if cl.configPath == "" {
		return fmt.Errorf("配置文件路径未设置")
	}

	// 确保目录存在
	dir := filepath.Dir(cl.configPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("创建配置目录失败: %w", err)
	}

	// 读取现有配置文件（如果存在）
	var existingConfig map[string]interface{}
	if data, err := os.ReadFile(cl.configPath); err == nil {
		yaml.Unmarshal(data, &existingConfig)
	}

	if existingConfig == nil {
		existingConfig = make(map[string]interface{})
	}

	// 更新auth部分
	existingConfig["auth"] = config

	// 序列化为YAML
	data, err := yaml.Marshal(existingConfig)
	if err != nil {
		return fmt.Errorf("序列化配置失败: %w", err)
	}

	// 写入文件
	if err := os.WriteFile(cl.configPath, data, 0644); err != nil {
		return fmt.Errorf("写入配置文件失败: %w", err)
	}

	return nil
}

// GetDefaultConfigPath 获取默认配置文件路径
func GetDefaultConfigPath() string {
	// 按优先级查找配置文件
	paths := []string{
		"configs/config.yaml",
		"config.yaml",
		"./configs/config.yml",
		"./config.yml",
	}

	for _, path := range paths {
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}

	// 如果都不存在，返回默认路径
	return "configs/config.yaml"
}

// LoadAuthConfigFromFile 从指定文件加载认证配置
func LoadAuthConfigFromFile(configPath string) (*AuthConfig, error) {
	loader := NewConfigLoader(configPath)
	return loader.LoadAuthConfig()
}

// LoadAuthConfigDefault 使用默认路径加载认证配置
func LoadAuthConfigDefault() (*AuthConfig, error) {
	configPath := GetDefaultConfigPath()
	return LoadAuthConfigFromFile(configPath)
}
