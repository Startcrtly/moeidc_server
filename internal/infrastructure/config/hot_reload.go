package config

import (
	"context"
	"fmt"
	"sync"
	"time"

	"moeserver/internal/infrastructure/logging"
)

// HotReloadConfig 热重载配置
type HotReloadConfig struct {
	Enabled          bool          `yaml:"enabled" json:"enabled" default:"false"`
	WatchInterval    time.Duration `yaml:"watch_interval" json:"watch_interval" default:"5s"`
	ReloadDelay      time.Duration `yaml:"reload_delay" json:"reload_delay" default:"1s"`
	MaxRetries       int           `yaml:"max_retries" json:"max_retries" default:"3"`
	RetryInterval    time.Duration `yaml:"retry_interval" json:"retry_interval" default:"5s"`
	ValidateOnReload bool          `yaml:"validate_on_reload" json:"validate_on_reload" default:"true"`
}

// IntegratedHotReloadManager 集成热重载管理器
type IntegratedHotReloadManager struct {
	config    *HotReloadConfig
	manager   Manager
	watcher   FileWatcher
	validator *EnhancedValidator
	notifier  *ChangeNotifier
	logger    logging.Logger

	// 状态管理
	enabled     bool
	configPaths []string
	lastReload  time.Time
	reloadCount int64
	errorCount  int64

	// 并发控制
	reloadMutex sync.Mutex
	stateMutex  sync.RWMutex

	// 上下文控制
	ctx    context.Context
	cancel context.CancelFunc
}

// NewIntegratedHotReloadManager 创建集成热重载管理器
func NewIntegratedHotReloadManager(
	config *HotReloadConfig,
	manager Manager,
	logger logging.Logger,
) *IntegratedHotReloadManager {
	if config == nil {
		config = &HotReloadConfig{
			Enabled:          false,
			WatchInterval:    5 * time.Second,
			ReloadDelay:      1 * time.Second,
			MaxRetries:       3,
			RetryInterval:    5 * time.Second,
			ValidateOnReload: true,
		}
	}

	ctx, cancel := context.WithCancel(context.Background())

	// 创建文件监听器
	watcher := NewPollingFileWatcher(config.WatchInterval, logger)

	// 创建验证器
	validator := NewEnhancedValidator()

	// 创建变更通知器
	notifier := NewChangeNotifier(logger)

	hrm := &IntegratedHotReloadManager{
		config:    config,
		manager:   manager,
		watcher:   watcher,
		validator: validator,
		notifier:  notifier,
		logger:    logger,
		ctx:       ctx,
		cancel:    cancel,
	}

	// 添加默认变更处理器
	hrm.setupDefaultHandlers()

	return hrm
}

// setupDefaultHandlers 设置默认变更处理器
func (h *IntegratedHotReloadManager) setupDefaultHandlers() {
	// 日志处理器
	h.notifier.AddHandler(NewLoggingChangeHandler(h.logger))

	// 验证处理器
	if h.config.ValidateOnReload {
		h.notifier.AddHandler(NewValidationChangeHandler(h.validator, h.logger))
	}

	// 指标处理器
	h.notifier.AddHandler(NewMetricsChangeHandler(h.logger))
}

// Enable 启用热重载
func (h *IntegratedHotReloadManager) Enable(configPaths []string) error {
	h.stateMutex.Lock()
	defer h.stateMutex.Unlock()

	if !h.config.Enabled {
		return fmt.Errorf("hot reload is disabled in configuration")
	}

	if h.enabled {
		return fmt.Errorf("hot reload is already enabled")
	}

	if len(configPaths) == 0 {
		return fmt.Errorf("no configuration paths provided")
	}

	h.configPaths = configPaths

	// 启动文件监听
	err := h.watcher.Watch(configPaths, h.onFileChanged)
	if err != nil {
		return fmt.Errorf("failed to start file watcher: %w", err)
	}

	h.enabled = true
	h.logger.Info("Hot reload enabled",
		logging.NewField("config_paths", configPaths),
		logging.NewField("watch_interval", h.config.WatchInterval),
		logging.NewField("validate_on_reload", h.config.ValidateOnReload))

	return nil
}

// Disable 禁用热重载
func (h *IntegratedHotReloadManager) Disable() error {
	h.stateMutex.Lock()
	defer h.stateMutex.Unlock()

	if !h.enabled {
		return nil
	}

	// 停止文件监听
	if err := h.watcher.Stop(); err != nil {
		h.logger.Warn("Failed to stop file watcher",
			logging.NewField("error", err.Error()))
	}

	h.enabled = false
	h.logger.Info("Hot reload disabled")

	return nil
}

// onFileChanged 文件变化回调
func (h *IntegratedHotReloadManager) onFileChanged(path string) {
	h.reloadMutex.Lock()
	defer h.reloadMutex.Unlock()

	// 防止频繁重载
	if time.Since(h.lastReload) < h.config.ReloadDelay {
		h.logger.Debug("Skipping reload due to reload delay",
			logging.NewField("path", path),
			logging.NewField("last_reload", h.lastReload),
			logging.NewField("delay", h.config.ReloadDelay))
		return
	}

	h.logger.Info("Configuration file changed, starting reload",
		logging.NewField("path", path))

	// 获取当前配置
	oldConfig := h.manager.Get()

	// 执行重载
	err := h.reloadWithRetry(path)
	if err != nil {
		h.errorCount++
		h.notifier.Notify(h.ctx, ChangeEvent{
			Type:      ChangeTypeError,
			Path:      path,
			OldConfig: oldConfig,
			Timestamp: time.Now(),
			Error:     err,
		})
		return
	}

	// 获取新配置
	newConfig := h.manager.Get()

	h.reloadCount++
	h.lastReload = time.Now()

	// 通知变更
	h.notifier.Notify(h.ctx, ChangeEvent{
		Type:      ChangeTypeReload,
		Path:      path,
		OldConfig: oldConfig,
		NewConfig: newConfig,
		Timestamp: h.lastReload,
	})

	h.logger.Info("Configuration reloaded successfully",
		logging.NewField("path", path),
		logging.NewField("reload_count", h.reloadCount))
}

// reloadWithRetry 带重试的重载
func (h *IntegratedHotReloadManager) reloadWithRetry(path string) error {
	var lastErr error

	for i := 0; i < h.config.MaxRetries; i++ {
		if i > 0 {
			h.logger.Warn("Retrying configuration reload",
				logging.NewField("attempt", i+1),
				logging.NewField("max_retries", h.config.MaxRetries),
				logging.NewField("path", path))

			// 等待重试间隔
			select {
			case <-h.ctx.Done():
				return h.ctx.Err()
			case <-time.After(h.config.RetryInterval):
			}
		}

		// 尝试重载
		err := h.manager.Reload()
		if err == nil {
			if i > 0 {
				h.logger.Info("Configuration reload succeeded after retry",
					logging.NewField("attempt", i+1),
					logging.NewField("path", path))
			}
			return nil
		}

		lastErr = err
		h.logger.Warn("Configuration reload failed",
			logging.NewField("attempt", i+1),
			logging.NewField("error", err.Error()),
			logging.NewField("path", path))
	}

	return fmt.Errorf("configuration reload failed after %d attempts: %w",
		h.config.MaxRetries, lastErr)
}

// AddChangeHandler 添加变更处理器
func (h *IntegratedHotReloadManager) AddChangeHandler(handler ChangeHandler) {
	h.notifier.AddHandler(handler)
}

// RemoveChangeHandler 移除变更处理器
func (h *IntegratedHotReloadManager) RemoveChangeHandler(handlerName string) {
	h.notifier.RemoveHandler(handlerName)
}

// ValidateConfiguration 验证配置
func (h *IntegratedHotReloadManager) ValidateConfiguration(config *Config) *ValidationResult {
	result := h.validator.ValidateWithDetails(config)

	// 通知验证事件
	h.notifier.Notify(h.ctx, ChangeEvent{
		Type:      ChangeTypeValidate,
		NewConfig: config,
		Timestamp: time.Now(),
	})

	return result
}

// GetStatus 获取热重载状态
func (h *IntegratedHotReloadManager) GetStatus() HotReloadStatus {
	h.stateMutex.RLock()
	defer h.stateMutex.RUnlock()

	return HotReloadStatus{
		Enabled:       h.enabled,
		ConfigPaths:   h.configPaths,
		LastReload:    h.lastReload,
		ReloadCount:   h.reloadCount,
		ErrorCount:    h.errorCount,
		WatchInterval: h.config.WatchInterval,
		Handlers:      h.notifier.GetHandlers(),
	}
}

// Close 关闭热重载管理器
func (h *IntegratedHotReloadManager) Close() error {
	h.cancel()

	// 禁用热重载
	if err := h.Disable(); err != nil {
		h.logger.Warn("Failed to disable hot reload during close",
			logging.NewField("error", err.Error()))
	}

	h.logger.Info("Hot reload manager closed")
	return nil
}

// IsEnabled 检查是否启用
func (h *IntegratedHotReloadManager) IsEnabled() bool {
	h.stateMutex.RLock()
	defer h.stateMutex.RUnlock()
	return h.enabled
}

// GetWatchedPaths 获取监听的路径
func (h *IntegratedHotReloadManager) GetWatchedPaths() []string {
	h.stateMutex.RLock()
	defer h.stateMutex.RUnlock()
	return h.configPaths
}

// HotReloadStatus 热重载状态
type HotReloadStatus struct {
	Enabled       bool          `json:"enabled"`
	ConfigPaths   []string      `json:"config_paths"`
	LastReload    time.Time     `json:"last_reload"`
	ReloadCount   int64         `json:"reload_count"`
	ErrorCount    int64         `json:"error_count"`
	WatchInterval time.Duration `json:"watch_interval"`
	Handlers      []string      `json:"handlers"`
}

// ConfigHealthChecker 配置健康检查器
type ConfigHealthChecker struct {
	manager   Manager
	validator *EnhancedValidator
	logger    logging.Logger
}

// NewConfigHealthChecker 创建配置健康检查器
func NewConfigHealthChecker(manager Manager, validator *EnhancedValidator, logger logging.Logger) *ConfigHealthChecker {
	return &ConfigHealthChecker{
		manager:   manager,
		validator: validator,
		logger:    logger,
	}
}

// CheckHealth 检查配置健康状态
func (c *ConfigHealthChecker) CheckHealth() HealthCheckResult {
	result := HealthCheckResult{
		Healthy:   true,
		Timestamp: time.Now(),
		Checks:    make(map[string]CheckResult),
	}

	// 检查配置是否存在
	config := c.manager.Get()
	if config == nil {
		result.Healthy = false
		result.Checks["config_exists"] = CheckResult{
			Healthy: false,
			Message: "Configuration not loaded",
		}
		return result
	}

	result.Checks["config_exists"] = CheckResult{
		Healthy: true,
		Message: "Configuration loaded successfully",
	}

	// 验证配置
	validationResult := c.validator.ValidateWithDetails(config)
	if !validationResult.IsValid {
		result.Healthy = false
		result.Checks["config_valid"] = CheckResult{
			Healthy: false,
			Message: fmt.Sprintf("Configuration validation failed: %d errors", len(validationResult.Errors)),
			Details: validationResult.GetErrorMessages(),
		}
	} else {
		result.Checks["config_valid"] = CheckResult{
			Healthy: true,
			Message: "Configuration validation passed",
		}
	}

	// 检查数据库连接配置
	if config.Database.GetDSN() == "" {
		result.Healthy = false
		result.Checks["database_config"] = CheckResult{
			Healthy: false,
			Message: "Database DSN is empty",
		}
	} else {
		result.Checks["database_config"] = CheckResult{
			Healthy: true,
			Message: "Database configuration is valid",
		}
	}

	// 检查DragonflyDB连接配置
	if config.DragonflyDB.GetDragonflyDBAddr() == "" {
		result.Healthy = false
		result.Checks["dragonflydb_config"] = CheckResult{
			Healthy: false,
			Message: "DragonflyDB address is empty",
		}
	} else {
		result.Checks["dragonflydb_config"] = CheckResult{
			Healthy: true,
			Message: "DragonflyDB configuration is valid",
		}
	}

	return result
}

// HealthCheckResult 健康检查结果
type HealthCheckResult struct {
	Healthy   bool                   `json:"healthy"`
	Timestamp time.Time              `json:"timestamp"`
	Checks    map[string]CheckResult `json:"checks"`
}

// CheckResult 单项检查结果
type CheckResult struct {
	Healthy bool     `json:"healthy"`
	Message string   `json:"message"`
	Details []string `json:"details,omitempty"`
}
