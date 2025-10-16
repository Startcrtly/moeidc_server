package application

import (
	"sync"
)

// ConfigManager 配置管理器
type ConfigManager struct {
	config *AuthConfig
	loader *ConfigLoader
	mutex  sync.RWMutex
}

var (
	configManagerInstance *ConfigManager
	configManagerOnce     sync.Once
)

// GetConfigManager 获取配置管理器单例
func GetConfigManager() *ConfigManager {
	configManagerOnce.Do(func() {
		configManagerInstance = &ConfigManager{
			loader: NewConfigLoader(GetDefaultConfigPath()),
		}
	})
	return configManagerInstance
}

// GetConfigManagerWithPath 使用指定路径获取配置管理器
func GetConfigManagerWithPath(configPath string) *ConfigManager {
	return &ConfigManager{
		loader: NewConfigLoader(configPath),
	}
}

// LoadConfig 加载配置
func (cm *ConfigManager) LoadConfig() error {
	cm.mutex.Lock()
	defer cm.mutex.Unlock()

	config, err := cm.loader.LoadAuthConfig()
	if err != nil {
		return err
	}

	cm.config = config
	return nil
}

// GetConfig 获取当前配置
func (cm *ConfigManager) GetConfig() *AuthConfig {
	cm.mutex.RLock()
	defer cm.mutex.RUnlock()

	if cm.config == nil {
		// 如果配置未加载，尝试加载默认配置
		if err := cm.LoadConfig(); err != nil {
			// 如果加载失败，返回默认配置
			return DefaultAuthConfig()
		}
	}

	return cm.config.Clone()
}

// UpdateConfig 更新配置
func (cm *ConfigManager) UpdateConfig(config *AuthConfig) error {
	if err := config.Validate(); err != nil {
		return err
	}

	cm.mutex.Lock()
	defer cm.mutex.Unlock()

	cm.config = config.Clone()
	return nil
}

// SaveConfig 保存配置到文件
func (cm *ConfigManager) SaveConfig() error {
	cm.mutex.RLock()
	config := cm.config
	cm.mutex.RUnlock()

	if config == nil {
		return nil
	}

	return cm.loader.SaveAuthConfig(config)
}

// ReloadConfig 重新加载配置
func (cm *ConfigManager) ReloadConfig() error {
	return cm.LoadConfig()
}

// GetJWTConfig 获取JWT配置
func (cm *ConfigManager) GetJWTConfig() JWTConfig {
	config := cm.GetConfig()
	return config.JWT
}

// GetTrustedProxyConfig 获取可信代理配置
func (cm *ConfigManager) GetTrustedProxyConfig() TrustedProxyConfig {
	config := cm.GetConfig()
	return config.TrustedProxy
}

// GetSessionConfig 获取会话配置
func (cm *ConfigManager) GetSessionConfig() SessionConfig {
	config := cm.GetConfig()
	return config.Session
}

// GetSecurityConfig 获取安全配置
func (cm *ConfigManager) GetSecurityConfig() SecurityConfig {
	config := cm.GetConfig()
	return config.Security
}

// IsConfigLoaded 检查配置是否已加载
func (cm *ConfigManager) IsConfigLoaded() bool {
	cm.mutex.RLock()
	defer cm.mutex.RUnlock()
	return cm.config != nil
}

// 便利函数，用于快速访问配置

// GetJWTSecret 获取JWT密钥
func GetJWTSecret() string {
	return GetConfigManager().GetJWTConfig().Secret
}

// GetJWTIssuer 获取JWT签发者
func GetJWTIssuer() string {
	return GetConfigManager().GetJWTConfig().Issuer
}

// GetAccessTokenExpiration 获取访问令牌过期时间
func GetAccessTokenExpiration() int64 {
	config := GetConfigManager().GetJWTConfig()
	return config.GetAccessTokenExpirationSeconds()
}

// GetRefreshTokenExpiration 获取刷新令牌过期时间
func GetRefreshTokenExpiration() int64 {
	config := GetConfigManager().GetJWTConfig()
	return config.GetRefreshTokenExpirationSeconds()
}

// GetTrustedProxies 获取可信代理列表
func GetTrustedProxies() []string {
	return GetConfigManager().GetTrustedProxyConfig().TrustedProxies
}

// IsTrustAllProxies 检查是否信任所有代理
func IsTrustAllProxies() bool {
	return GetConfigManager().GetTrustedProxyConfig().TrustAll
}

// ValidatePasswordWithPolicy 使用当前安全策略验证密码
func ValidatePasswordWithPolicy(password string) error {
	config := GetConfigManager().GetSecurityConfig()
	return config.ValidatePassword(password)
}

// IsRateLimitEnabledGlobal 检查全局是否启用速率限制
func IsRateLimitEnabledGlobal() bool {
	config := GetConfigManager().GetSecurityConfig()
	return config.IsRateLimitEnabled()
}

// GetGlobalRateLimitConfig 获取全局速率限制配置
func GetGlobalRateLimitConfig() (requests int, window string) {
	config := GetConfigManager().GetSecurityConfig()
	requests, windowDuration := config.GetRateLimitConfig()
	return requests, windowDuration.String()
}
