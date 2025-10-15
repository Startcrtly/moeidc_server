package config

import (
	"context"
	"fmt"
	"sync"
	"time"

	"moeserver/internal/infrastructure/logging"
)

// ChangeEvent 配置变更事件
type ChangeEvent struct {
	Type      ChangeType `json:"type"`
	Path      string     `json:"path"`
	OldConfig *Config    `json:"old_config,omitempty"`
	NewConfig *Config    `json:"new_config,omitempty"`
	Timestamp time.Time  `json:"timestamp"`
	Error     error      `json:"error,omitempty"`
}

// ChangeType 变更类型
type ChangeType string

const (
	ChangeTypeReload   ChangeType = "reload"
	ChangeTypeValidate ChangeType = "validate"
	ChangeTypeError    ChangeType = "error"
)

// ChangeHandler 变更处理器
type ChangeHandler interface {
	Handle(ctx context.Context, event ChangeEvent) error
	Name() string
}

// ChangeNotifier 配置变更通知器
type ChangeNotifier struct {
	handlers []ChangeHandler
	logger   logging.Logger
	mutex    sync.RWMutex
}

// NewChangeNotifier 创建配置变更通知器
func NewChangeNotifier(logger logging.Logger) *ChangeNotifier {
	return &ChangeNotifier{
		handlers: make([]ChangeHandler, 0),
		logger:   logger,
	}
}

// AddHandler 添加变更处理器
func (n *ChangeNotifier) AddHandler(handler ChangeHandler) {
	n.mutex.Lock()
	defer n.mutex.Unlock()

	n.handlers = append(n.handlers, handler)
	n.logger.Info("Added config change handler",
		logging.NewField("handler", handler.Name()))
}

// RemoveHandler 移除变更处理器
func (n *ChangeNotifier) RemoveHandler(handlerName string) {
	n.mutex.Lock()
	defer n.mutex.Unlock()

	for i, handler := range n.handlers {
		if handler.Name() == handlerName {
			n.handlers = append(n.handlers[:i], n.handlers[i+1:]...)
			n.logger.Info("Removed config change handler",
				logging.NewField("handler", handlerName))
			break
		}
	}
}

// Notify 通知所有处理器
func (n *ChangeNotifier) Notify(ctx context.Context, event ChangeEvent) {
	n.mutex.RLock()
	handlers := make([]ChangeHandler, len(n.handlers))
	copy(handlers, n.handlers)
	n.mutex.RUnlock()

	n.logger.Info("Notifying config change handlers",
		logging.NewField("event_type", string(event.Type)),
		logging.NewField("path", event.Path),
		logging.NewField("handler_count", len(handlers)))

	// 并发通知所有处理器
	var wg sync.WaitGroup
	for _, handler := range handlers {
		wg.Add(1)
		go func(h ChangeHandler) {
			defer wg.Done()
			n.notifyHandler(ctx, h, event)
		}(handler)
	}

	wg.Wait()
}

// notifyHandler 通知单个处理器
func (n *ChangeNotifier) notifyHandler(ctx context.Context, handler ChangeHandler, event ChangeEvent) {
	defer func() {
		if r := recover(); r != nil {
			n.logger.Error("Config change handler panicked",
				logging.NewField("handler", handler.Name()),
				logging.NewField("panic", r))
		}
	}()

	// 设置超时上下文
	timeoutCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	start := time.Now()
	err := handler.Handle(timeoutCtx, event)
	duration := time.Since(start)

	if err != nil {
		n.logger.Error("Config change handler failed",
			logging.NewField("handler", handler.Name()),
			logging.NewField("error", err.Error()),
			logging.NewField("duration", duration))
	} else {
		n.logger.Debug("Config change handler completed",
			logging.NewField("handler", handler.Name()),
			logging.NewField("duration", duration))
	}
}

// GetHandlers 获取所有处理器名称
func (n *ChangeNotifier) GetHandlers() []string {
	n.mutex.RLock()
	defer n.mutex.RUnlock()

	names := make([]string, len(n.handlers))
	for i, handler := range n.handlers {
		names[i] = handler.Name()
	}
	return names
}

// 预定义的变更处理器

// LoggingChangeHandler 日志记录变更处理器
type LoggingChangeHandler struct {
	logger logging.Logger
}

// NewLoggingChangeHandler 创建日志记录变更处理器
func NewLoggingChangeHandler(logger logging.Logger) *LoggingChangeHandler {
	return &LoggingChangeHandler{logger: logger}
}

// Handle 处理变更事件
func (h *LoggingChangeHandler) Handle(ctx context.Context, event ChangeEvent) error {
	switch event.Type {
	case ChangeTypeReload:
		h.logger.Info("Configuration reloaded",
			logging.NewField("path", event.Path),
			logging.NewField("timestamp", event.Timestamp))
	case ChangeTypeValidate:
		h.logger.Info("Configuration validated",
			logging.NewField("path", event.Path),
			logging.NewField("timestamp", event.Timestamp))
	case ChangeTypeError:
		h.logger.Error("Configuration error",
			logging.NewField("path", event.Path),
			logging.NewField("error", event.Error),
			logging.NewField("timestamp", event.Timestamp))
	}
	return nil
}

// Name 返回处理器名称
func (h *LoggingChangeHandler) Name() string {
	return "logging"
}

// ValidationChangeHandler 验证变更处理器
type ValidationChangeHandler struct {
	validator *EnhancedValidator
	logger    logging.Logger
}

// NewValidationChangeHandler 创建验证变更处理器
func NewValidationChangeHandler(validator *EnhancedValidator, logger logging.Logger) *ValidationChangeHandler {
	return &ValidationChangeHandler{
		validator: validator,
		logger:    logger,
	}
}

// Handle 处理变更事件
func (h *ValidationChangeHandler) Handle(ctx context.Context, event ChangeEvent) error {
	if event.Type != ChangeTypeReload || event.NewConfig == nil {
		return nil
	}

	// 验证新配置
	result := h.validator.ValidateWithDetails(event.NewConfig)
	if !result.IsValid {
		h.logger.Warn("Configuration validation failed after reload",
			logging.NewField("path", event.Path),
			logging.NewField("error_count", len(result.Errors)))

		for _, err := range result.Errors {
			h.logger.Warn("Configuration validation error",
				logging.NewField("field", err.Field),
				logging.NewField("message", err.Message),
				logging.NewField("code", err.Code))
		}

		return fmt.Errorf("configuration validation failed: %d errors", len(result.Errors))
	}

	h.logger.Info("Configuration validation passed after reload",
		logging.NewField("path", event.Path))

	return nil
}

// Name 返回处理器名称
func (h *ValidationChangeHandler) Name() string {
	return "validation"
}

// MetricsChangeHandler 指标收集变更处理器
type MetricsChangeHandler struct {
	reloadCount   int64
	validateCount int64
	errorCount    int64
	mutex         sync.RWMutex
	logger        logging.Logger
}

// NewMetricsChangeHandler 创建指标收集变更处理器
func NewMetricsChangeHandler(logger logging.Logger) *MetricsChangeHandler {
	return &MetricsChangeHandler{logger: logger}
}

// Handle 处理变更事件
func (h *MetricsChangeHandler) Handle(ctx context.Context, event ChangeEvent) error {
	h.mutex.Lock()
	defer h.mutex.Unlock()

	switch event.Type {
	case ChangeTypeReload:
		h.reloadCount++
	case ChangeTypeValidate:
		h.validateCount++
	case ChangeTypeError:
		h.errorCount++
	}

	h.logger.Debug("Config change metrics updated",
		logging.NewField("reload_count", h.reloadCount),
		logging.NewField("validate_count", h.validateCount),
		logging.NewField("error_count", h.errorCount))

	return nil
}

// Name 返回处理器名称
func (h *MetricsChangeHandler) Name() string {
	return "metrics"
}

// GetMetrics 获取指标
func (h *MetricsChangeHandler) GetMetrics() (reloadCount, validateCount, errorCount int64) {
	h.mutex.RLock()
	defer h.mutex.RUnlock()
	return h.reloadCount, h.validateCount, h.errorCount
}

// CacheInvalidationHandler 缓存失效处理器
type CacheInvalidationHandler struct {
	cacheKeys []string
	logger    logging.Logger
}

// NewCacheInvalidationHandler 创建缓存失效处理器
func NewCacheInvalidationHandler(cacheKeys []string, logger logging.Logger) *CacheInvalidationHandler {
	return &CacheInvalidationHandler{
		cacheKeys: cacheKeys,
		logger:    logger,
	}
}

// Handle 处理变更事件
func (h *CacheInvalidationHandler) Handle(ctx context.Context, event ChangeEvent) error {
	if event.Type != ChangeTypeReload {
		return nil
	}

	// 模拟缓存失效逻辑
	h.logger.Info("Invalidating cache after config reload",
		logging.NewField("cache_keys", h.cacheKeys),
		logging.NewField("path", event.Path))

	// 这里可以集成实际的缓存系统
	// 例如: Redis, Memcached, 或内存缓存

	return nil
}

// Name 返回处理器名称
func (h *CacheInvalidationHandler) Name() string {
	return "cache_invalidation"
}

// ServiceRestartHandler 服务重启处理器
type ServiceRestartHandler struct {
	services []string
	logger   logging.Logger
}

// NewServiceRestartHandler 创建服务重启处理器
func NewServiceRestartHandler(services []string, logger logging.Logger) *ServiceRestartHandler {
	return &ServiceRestartHandler{
		services: services,
		logger:   logger,
	}
}

// Handle 处理变更事件
func (h *ServiceRestartHandler) Handle(ctx context.Context, event ChangeEvent) error {
	if event.Type != ChangeTypeReload {
		return nil
	}

	// 检查是否需要重启服务
	needsRestart := h.checkIfRestartNeeded(event.OldConfig, event.NewConfig)
	if !needsRestart {
		return nil
	}

	h.logger.Warn("Configuration changes require service restart",
		logging.NewField("services", h.services),
		logging.NewField("path", event.Path))

	// 这里可以实现实际的服务重启逻辑
	// 例如: 发送信号、调用重启API等

	return nil
}

// checkIfRestartNeeded 检查是否需要重启
func (h *ServiceRestartHandler) checkIfRestartNeeded(oldConfig, newConfig *Config) bool {
	if oldConfig == nil || newConfig == nil {
		return true
	}

	// 检查关键配置是否发生变化
	if oldConfig.Server.Port != newConfig.Server.Port ||
		oldConfig.Server.Host != newConfig.Server.Host ||
		oldConfig.Database.GetDSN() != newConfig.Database.GetDSN() ||
		oldConfig.DragonflyDB.GetDragonflyDBAddr() != newConfig.DragonflyDB.GetDragonflyDBAddr() {
		return true
	}

	return false
}

// Name 返回处理器名称
func (h *ServiceRestartHandler) Name() string {
	return "service_restart"
}
