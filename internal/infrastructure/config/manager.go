package config

import (
	"fmt"
	"sync"
	"time"
)

// Manager 配置管理器接口
type Manager interface {
	Load(paths ...string) error
	Get() *Config
	Reload() error
	Subscribe(callback ChangeCallback) string
	Unsubscribe(id string)
	Close() error
}

// ChangeCallback 配置变更回调函数
type ChangeCallback func(oldConfig, newConfig *Config)

// ConfigManager 配置管理器实现
type ConfigManager struct {
	loader      Loader
	config      *Config
	configPaths []string

	// 订阅者管理
	subscribers map[string]ChangeCallback
	subMutex    sync.RWMutex
	subCounter  int

	// 配置保护
	configMutex sync.RWMutex

	// 热重载相关
	watchEnabled bool
	stopWatch    chan bool
}

// NewConfigManager 创建配置管理器
func NewConfigManager(loader Loader) *ConfigManager {
	return &ConfigManager{
		loader:      loader,
		subscribers: make(map[string]ChangeCallback),
		stopWatch:   make(chan bool),
	}
}

// Load 加载配置
func (m *ConfigManager) Load(paths ...string) error {
	if len(paths) == 0 {
		return fmt.Errorf("no configuration paths provided")
	}

	// 加载配置
	config, err := m.loader.Load(paths...)
	if err != nil {
		return fmt.Errorf("failed to load configuration: %w", err)
	}

	m.configMutex.Lock()
	oldConfig := m.config
	m.config = config
	m.configPaths = paths
	m.configMutex.Unlock()

	// 通知订阅者
	m.notifySubscribers(oldConfig, config)

	return nil
}

// Get 获取当前配置
func (m *ConfigManager) Get() *Config {
	m.configMutex.RLock()
	defer m.configMutex.RUnlock()

	return m.config
}

// Reload 重新加载配置
func (m *ConfigManager) Reload() error {
	if len(m.configPaths) == 0 {
		return fmt.Errorf("no configuration paths to reload")
	}

	return m.Load(m.configPaths...)
}

// Subscribe 订阅配置变更
func (m *ConfigManager) Subscribe(callback ChangeCallback) string {
	m.subMutex.Lock()
	defer m.subMutex.Unlock()

	m.subCounter++
	id := fmt.Sprintf("sub_%d_%d", m.subCounter, time.Now().UnixNano())
	m.subscribers[id] = callback

	return id
}

// Unsubscribe 取消订阅配置变更
func (m *ConfigManager) Unsubscribe(id string) {
	m.subMutex.Lock()
	defer m.subMutex.Unlock()

	delete(m.subscribers, id)
}

// Close 关闭配置管理器
func (m *ConfigManager) Close() error {
	// 停止监听
	if m.watchEnabled {
		select {
		case m.stopWatch <- true:
		default:
		}
		m.watchEnabled = false
	}

	// 清空订阅者
	m.subMutex.Lock()
	m.subscribers = make(map[string]ChangeCallback)
	m.subMutex.Unlock()

	return nil
}

// notifySubscribers 通知所有订阅者
func (m *ConfigManager) notifySubscribers(oldConfig, newConfig *Config) {
	m.subMutex.RLock()
	subscribers := make(map[string]ChangeCallback)
	for id, callback := range m.subscribers {
		subscribers[id] = callback
	}
	m.subMutex.RUnlock()

	// 异步通知订阅者
	for _, callback := range subscribers {
		go func(cb ChangeCallback) {
			defer func() {
				if r := recover(); r != nil {
					// 记录panic，但不影响其他订阅者
					// 这里可以添加日志记录
				}
			}()
			cb(oldConfig, newConfig)
		}(callback)
	}
}

// GetString 获取字符串配置值
func (m *ConfigManager) GetString(key string) string {
	config := m.Get()
	if config == nil {
		return ""
	}

	// 简单的键值获取实现
	switch key {
	case "app.name":
		return config.App.Name
	case "app.version":
		return config.App.Version
	case "app.environment":
		return config.App.Environment
	case "server.host":
		return config.Server.Host
	case "server.mode":
		return config.Server.Mode
	case "database.driver":
		return config.Database.Driver
	case "database.host":
		return config.Database.Host
	case "database.database":
		return config.Database.Database
	case "database.username":
		return config.Database.Username
	case "dragonflydb.host":
		return config.DragonflyDB.Host
	case "logger.level":
		return config.Logger.Level
	case "logger.format":
		return config.Logger.Format
	default:
		return ""
	}
}

// GetInt 获取整数配置值
func (m *ConfigManager) GetInt(key string) int {
	config := m.Get()
	if config == nil {
		return 0
	}

	switch key {
	case "server.port":
		return config.Server.Port
	case "database.port":
		return config.Database.Port
	case "database.max_open_conns":
		return config.Database.MaxOpenConns
	case "database.max_idle_conns":
		return config.Database.MaxIdleConns
	case "dragonflydb.port":
		return config.DragonflyDB.Port
	case "dragonflydb.database":
		return config.DragonflyDB.Database
	case "dragonflydb.pool_size":
		return config.DragonflyDB.PoolSize
	case "redis.port": // 兼容性保留
		return config.DragonflyDB.Port
	default:
		return 0
	}
}

// GetBool 获取布尔配置值
func (m *ConfigManager) GetBool(key string) bool {
	config := m.Get()
	if config == nil {
		return false
	}

	switch key {
	case "app.debug":
		return config.App.Debug
	case "auth.cookie_secure":
		return config.Auth.CookieSecure
	case "auth.cookie_http_only":
		return config.Auth.CookieHttpOnly
	case "logger.compress":
		return config.Logger.Compress
	default:
		return false
	}
}

// GetDuration 获取时间间隔配置值
func (m *ConfigManager) GetDuration(key string) time.Duration {
	config := m.Get()
	if config == nil {
		return 0
	}

	switch key {
	case "server.read_timeout":
		return config.Server.ReadTimeout
	case "server.write_timeout":
		return config.Server.WriteTimeout
	case "server.idle_timeout":
		return config.Server.IdleTimeout
	case "database.conn_max_lifetime":
		return config.Database.ConnMaxLifetime
	case "dragonflydb.dial_timeout":
		return config.DragonflyDB.DialTimeout
	case "dragonflydb.read_timeout":
		return config.DragonflyDB.ReadTimeout
	case "dragonflydb.write_timeout":
		return config.DragonflyDB.WriteTimeout
	case "redis.dial_timeout": // 兼容性保留
		return config.DragonflyDB.DialTimeout
	case "redis.read_timeout": // 兼容性保留
		return config.DragonflyDB.ReadTimeout
	case "redis.write_timeout": // 兼容性保留
		return config.DragonflyDB.WriteTimeout
	case "auth.session_timeout":
		return config.Auth.SessionTimeout
	default:
		return 0
	}
}

// 全局配置管理器实例
var (
	globalManager Manager
	globalOnce    sync.Once
)

// InitGlobalManager 初始化全局配置管理器
func InitGlobalManager(loader Loader, paths ...string) error {
	var err error
	globalOnce.Do(func() {
		globalManager = NewConfigManager(loader)
		err = globalManager.Load(paths...)
	})
	return err
}

// GetGlobalManager 获取全局配置管理器
func GetGlobalManager() Manager {
	return globalManager
}

// GetGlobalConfig 获取全局配置
func GetGlobalConfig() *Config {
	if globalManager == nil {
		return nil
	}
	return globalManager.Get()
}
