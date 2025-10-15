package infrastructure

import (
	"context"
	"time"
)

// ConfigManager 配置管理器接口
type ConfigManager interface {
	// Get 获取配置值
	Get(key string) (any, error)
	GetString(key string) (string, error)
	GetInt(key string) (int, error)
	GetBool(key string) (bool, error)
	GetDuration(key string) (time.Duration, error)
	GetStringSlice(key string) ([]string, error)

	// Set 设置配置值
	Set(key string, value any) error

	// Exists 检查配置是否存在
	Exists(key string) bool

	// GetAll 获取所有配置
	GetAll() map[string]any

	// Reload 重载配置
	Reload() error

	// Watch 监听配置变化
	Watch(ctx context.Context, callback ConfigChangeCallback) error

	// Validate 验证配置
	Validate() error
}

// ConfigChangeCallback 配置变化回调函数
type ConfigChangeCallback func(key string, oldValue, newValue any)

// ConfigLoader 配置加载器接口
type ConfigLoader interface {
	Load() (map[string]any, error)
	LoadFromFile(filename string) (map[string]any, error)
	LoadFromEnv() (map[string]any, error)
}

// ConfigValidator 配置验证器接口
type ConfigValidator interface {
	Validate(config map[string]any) error
	ValidateField(key string, value any) error
}

// ConfigWatcher 配置监听器接口
type ConfigWatcher interface {
	Start(ctx context.Context) error
	Stop() error
	AddCallback(callback ConfigChangeCallback)
	RemoveCallback(callback ConfigChangeCallback)
}

// HotReloadConfig 热重载配置
type HotReloadConfig struct {
	Enabled       bool          `yaml:"enabled" json:"enabled" default:"true"`
	CheckInterval time.Duration `yaml:"check_interval" json:"check_interval" default:"30s"`
	WatchFiles    []string      `yaml:"watch_files" json:"watch_files"`
	WatchEnv      bool          `yaml:"watch_env" json:"watch_env" default:"false"`
}

// DatabaseConfig 数据库配置接口
type DatabaseConfig interface {
	GetDSN() string
	GetDriver() string
	GetMaxOpenConns() int
	GetMaxIdleConns() int
	GetConnMaxLifetime() time.Duration
}

// CacheConfig 缓存配置接口
type CacheConfig interface {
	GetAddress() string
	GetPassword() string
	GetDatabase() int
	GetPoolSize() int
	GetTimeout() time.Duration
}

// LoggerConfig 日志配置接口
type LoggerConfig interface {
	GetLevel() string
	GetFormat() string
	GetOutput() string
	GetFilename() string
	IsEnabled() bool
}