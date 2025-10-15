package events

import (
	"context"
	"fmt"
	"reflect"
	"sync"

	"moeserver/internal/domain"
	"moeserver/internal/infrastructure/logging"
)

// BaseEventHandler 基础事件处理器
type BaseEventHandler struct {
	name   string
	logger logging.Logger
}

// NewBaseEventHandler 创建基础事件处理器
func NewBaseEventHandler(name string, logger logging.Logger) *BaseEventHandler {
	return &BaseEventHandler{
		name:   name,
		logger: logger,
	}
}

// Name 返回处理器名称
func (h *BaseEventHandler) Name() string {
	return h.name
}

// Handle 处理事件（需要子类实现）
func (h *BaseEventHandler) Handle(ctx context.Context, event domain.DomainEvent) error {
	return fmt.Errorf("handle method not implemented for handler: %s", h.name)
}

// LogEvent 记录事件日志
func (h *BaseEventHandler) LogEvent(event domain.DomainEvent, message string, fields ...logging.Field) {
	allFields := []logging.Field{
		logging.NewField("event_id", event.EventID()),
		logging.NewField("event_type", reflect.TypeOf(event).String()),
		logging.NewField("occurred_at", event.OccurredOn()),
		logging.NewField("handler", h.name),
	}
	allFields = append(allFields, fields...)

	h.logger.Info(message, allFields...)
}

// LogError 记录错误日志
func (h *BaseEventHandler) LogError(event domain.DomainEvent, err error, message string, fields ...logging.Field) {
	allFields := []logging.Field{
		logging.NewField("event_id", event.EventID()),
		logging.NewField("event_type", reflect.TypeOf(event).String()),
		logging.NewField("occurred_at", event.OccurredOn()),
		logging.NewField("handler", h.name),
		logging.NewField("error", err.Error()),
	}
	allFields = append(allFields, fields...)

	h.logger.Error(message, allFields...)
}

// FunctionEventHandler 函数式事件处理器
type FunctionEventHandler struct {
	*BaseEventHandler
	handlerFunc func(ctx context.Context, event domain.DomainEvent) error
}

// NewFunctionEventHandler 创建函数式事件处理器
func NewFunctionEventHandler(name string, handlerFunc func(ctx context.Context, event domain.DomainEvent) error, logger logging.Logger) *FunctionEventHandler {
	return &FunctionEventHandler{
		BaseEventHandler: NewBaseEventHandler(name, logger),
		handlerFunc:      handlerFunc,
	}
}

// Handle 处理事件
func (h *FunctionEventHandler) Handle(ctx context.Context, event domain.DomainEvent) error {
	if h.handlerFunc == nil {
		return fmt.Errorf("handler function is nil for handler: %s", h.name)
	}

	h.LogEvent(event, "Processing event")

	err := h.handlerFunc(ctx, event)
	if err != nil {
		h.LogError(event, err, "Event processing failed")
		return err
	}

	h.LogEvent(event, "Event processed successfully")
	return nil
}

// EventHandlerRegistry 事件处理器注册表
type EventHandlerRegistry struct {
	eventBus EventBus
	handlers map[reflect.Type][]EventHandler
	mutex    sync.RWMutex
	logger   logging.Logger
}

// NewEventHandlerRegistry 创建事件处理器注册表
func NewEventHandlerRegistry(eventBus EventBus, logger logging.Logger) *EventHandlerRegistry {
	return &EventHandlerRegistry{
		eventBus: eventBus,
		handlers: make(map[reflect.Type][]EventHandler),
		logger:   logger,
	}
}

// RegisterHandler 注册事件处理器（同步）
func (r *EventHandlerRegistry) RegisterHandler(eventType reflect.Type, handler EventHandler) error {
	if eventType == nil {
		return fmt.Errorf("event type cannot be nil")
	}
	if handler == nil {
		return fmt.Errorf("handler cannot be nil")
	}

	r.mutex.Lock()
	defer r.mutex.Unlock()

	// 检查是否已经注册
	if r.isHandlerRegistered(eventType, handler) {
		return fmt.Errorf("handler %s is already registered for event type %s",
			handler.Name(), eventType.String())
	}

	// 注册到事件总线
	if err := r.eventBus.Subscribe(eventType, handler); err != nil {
		return fmt.Errorf("failed to subscribe to event bus: %w", err)
	}

	// 添加到本地注册表
	r.handlers[eventType] = append(r.handlers[eventType], handler)

	r.logger.Info("Event handler registered",
		logging.NewField("event_type", eventType.String()),
		logging.NewField("handler_name", handler.Name()),
		logging.NewField("sync", true))

	return nil
}

// RegisterAsyncHandler 注册异步事件处理器
func (r *EventHandlerRegistry) RegisterAsyncHandler(eventType reflect.Type, handler EventHandler) error {
	if eventType == nil {
		return fmt.Errorf("event type cannot be nil")
	}
	if handler == nil {
		return fmt.Errorf("handler cannot be nil")
	}

	r.mutex.Lock()
	defer r.mutex.Unlock()

	// 检查是否已经注册
	if r.isHandlerRegistered(eventType, handler) {
		return fmt.Errorf("handler %s is already registered for event type %s",
			handler.Name(), eventType.String())
	}

	// 注册到事件总线
	if err := r.eventBus.SubscribeAsync(eventType, handler); err != nil {
		return fmt.Errorf("failed to subscribe to event bus: %w", err)
	}

	// 添加到本地注册表
	r.handlers[eventType] = append(r.handlers[eventType], handler)

	r.logger.Info("Event handler registered",
		logging.NewField("event_type", eventType.String()),
		logging.NewField("handler_name", handler.Name()),
		logging.NewField("sync", false))

	return nil
}

// RegisterFunctionHandler 注册函数式处理器（同步）
func (r *EventHandlerRegistry) RegisterFunctionHandler(eventType reflect.Type, name string,
	handlerFunc func(ctx context.Context, event domain.DomainEvent) error) error {

	handler := NewFunctionEventHandler(name, handlerFunc, r.logger)
	return r.RegisterHandler(eventType, handler)
}

// RegisterAsyncFunctionHandler 注册异步函数式处理器
func (r *EventHandlerRegistry) RegisterAsyncFunctionHandler(eventType reflect.Type, name string,
	handlerFunc func(ctx context.Context, event domain.DomainEvent) error) error {

	handler := NewFunctionEventHandler(name, handlerFunc, r.logger)
	return r.RegisterAsyncHandler(eventType, handler)
}

// UnregisterHandler 取消注册事件处理器
func (r *EventHandlerRegistry) UnregisterHandler(eventType reflect.Type, handler EventHandler) error {
	if eventType == nil {
		return fmt.Errorf("event type cannot be nil")
	}
	if handler == nil {
		return fmt.Errorf("handler cannot be nil")
	}

	r.mutex.Lock()
	defer r.mutex.Unlock()

	// 从事件总线取消订阅
	if err := r.eventBus.Unsubscribe(eventType, handler); err != nil {
		return fmt.Errorf("failed to unsubscribe from event bus: %w", err)
	}

	// 从本地注册表移除
	if handlers, exists := r.handlers[eventType]; exists {
		r.handlers[eventType] = r.removeHandler(handlers, handler)
		if len(r.handlers[eventType]) == 0 {
			delete(r.handlers, eventType)
		}
	}

	r.logger.Info("Event handler unregistered",
		logging.NewField("event_type", eventType.String()),
		logging.NewField("handler_name", handler.Name()))

	return nil
}

// GetHandlers 获取指定事件类型的所有处理器
func (r *EventHandlerRegistry) GetHandlers(eventType reflect.Type) []EventHandler {
	r.mutex.RLock()
	defer r.mutex.RUnlock()

	if handlers, exists := r.handlers[eventType]; exists {
		// 返回副本
		result := make([]EventHandler, len(handlers))
		copy(result, handlers)
		return result
	}

	return nil
}

// GetAllHandlers 获取所有注册的处理器
func (r *EventHandlerRegistry) GetAllHandlers() map[reflect.Type][]EventHandler {
	r.mutex.RLock()
	defer r.mutex.RUnlock()

	result := make(map[reflect.Type][]EventHandler)
	for eventType, handlers := range r.handlers {
		handlersCopy := make([]EventHandler, len(handlers))
		copy(handlersCopy, handlers)
		result[eventType] = handlersCopy
	}

	return result
}

// GetRegisteredEventTypes 获取所有已注册的事件类型
func (r *EventHandlerRegistry) GetRegisteredEventTypes() []reflect.Type {
	r.mutex.RLock()
	defer r.mutex.RUnlock()

	types := make([]reflect.Type, 0, len(r.handlers))
	for eventType := range r.handlers {
		types = append(types, eventType)
	}

	return types
}

// GetHandlerCount 获取处理器总数
func (r *EventHandlerRegistry) GetHandlerCount() int {
	r.mutex.RLock()
	defer r.mutex.RUnlock()

	count := 0
	for _, handlers := range r.handlers {
		count += len(handlers)
	}

	return count
}

// isHandlerRegistered 检查处理器是否已注册
func (r *EventHandlerRegistry) isHandlerRegistered(eventType reflect.Type, handler EventHandler) bool {
	if handlers, exists := r.handlers[eventType]; exists {
		for _, h := range handlers {
			if h == handler {
				return true
			}
		}
	}
	return false
}

// removeHandler 从处理器列表中移除指定处理器
func (r *EventHandlerRegistry) removeHandler(handlers []EventHandler, target EventHandler) []EventHandler {
	for i, handler := range handlers {
		if handler == target {
			return append(handlers[:i], handlers[i+1:]...)
		}
	}
	return handlers
}

// EventHandlerBuilder 事件处理器构建器
type EventHandlerBuilder struct {
	registry  *EventHandlerRegistry
	eventType reflect.Type
	name      string
	async     bool
	logger    logging.Logger
}

// NewEventHandlerBuilder 创建事件处理器构建器
func NewEventHandlerBuilder(registry *EventHandlerRegistry) *EventHandlerBuilder {
	return &EventHandlerBuilder{
		registry: registry,
		logger:   registry.logger,
	}
}

// ForEvent 指定事件类型
func (b *EventHandlerBuilder) ForEvent(eventType reflect.Type) *EventHandlerBuilder {
	b.eventType = eventType
	return b
}

// WithName 设置处理器名称
func (b *EventHandlerBuilder) WithName(name string) *EventHandlerBuilder {
	b.name = name
	return b
}

// Async 设置为异步处理
func (b *EventHandlerBuilder) Async() *EventHandlerBuilder {
	b.async = true
	return b
}

// Sync 设置为同步处理
func (b *EventHandlerBuilder) Sync() *EventHandlerBuilder {
	b.async = false
	return b
}

// Handle 设置处理函数并注册
func (b *EventHandlerBuilder) Handle(handlerFunc func(ctx context.Context, event domain.DomainEvent) error) error {
	if b.eventType == nil {
		return fmt.Errorf("event type must be specified")
	}
	if b.name == "" {
		return fmt.Errorf("handler name must be specified")
	}
	if handlerFunc == nil {
		return fmt.Errorf("handler function cannot be nil")
	}

	if b.async {
		return b.registry.RegisterAsyncFunctionHandler(b.eventType, b.name, handlerFunc)
	} else {
		return b.registry.RegisterFunctionHandler(b.eventType, b.name, handlerFunc)
	}
}

// 全局事件处理器注册表
var (
	globalRegistry *EventHandlerRegistry
	registryOnce   sync.Once
)

// InitGlobalRegistry 初始化全局事件处理器注册表
func InitGlobalRegistry(eventBus EventBus, logger logging.Logger) *EventHandlerRegistry {
	registryOnce.Do(func() {
		globalRegistry = NewEventHandlerRegistry(eventBus, logger)
	})
	return globalRegistry
}

// GetGlobalRegistry 获取全局事件处理器注册表
func GetGlobalRegistry() *EventHandlerRegistry {
	return globalRegistry
}

// RegisterHandler 注册事件处理器到全局注册表
func RegisterHandler(eventType reflect.Type, handler EventHandler) error {
	if globalRegistry == nil {
		return fmt.Errorf("global registry not initialized")
	}
	return globalRegistry.RegisterHandler(eventType, handler)
}

// RegisterAsyncHandler 注册异步事件处理器到全局注册表
func RegisterAsyncHandler(eventType reflect.Type, handler EventHandler) error {
	if globalRegistry == nil {
		return fmt.Errorf("global registry not initialized")
	}
	return globalRegistry.RegisterAsyncHandler(eventType, handler)
}
