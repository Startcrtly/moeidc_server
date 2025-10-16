package infrastructure

import (
	"context"
	"fmt"
	"sync"

	"moeserver/shared/domain"
	"moeserver/shared/infrastructure/container"
	"moeserver/shared/infrastructure/events"
	"moeserver/shared/infrastructure/logging"
)

// Type aliases for cleaner code
type (
	Container    = container.Container
	EventBus     = events.EventBus
	EventHandler = events.EventHandler
	Logger       = logging.Logger
)

// AntiCorruptionLayer 防腐层接口
type AntiCorruptionLayer interface {
	SourceContext() string
	TargetContext() string
	Transform(ctx context.Context, request interface{}) (interface{}, error)
}

// ContextBridge 上下文桥接器
type ContextBridge struct {
	acls   map[string]AntiCorruptionLayer
	logger Logger
	mutex  sync.RWMutex
}

// NewContextBridge 创建上下文桥接器
func NewContextBridge(logger Logger) *ContextBridge {
	return &ContextBridge{
		acls:   make(map[string]AntiCorruptionLayer),
		logger: logger,
	}
}

// RegisterACL 注册防腐层
func (bridge *ContextBridge) RegisterACL(acl AntiCorruptionLayer) {
	bridge.mutex.Lock()
	defer bridge.mutex.Unlock()

	key := fmt.Sprintf("%s->%s", acl.SourceContext(), acl.TargetContext())
	bridge.acls[key] = acl

	bridge.logger.Info("ACL registered",
		logging.NewField("source", acl.SourceContext()),
		logging.NewField("target", acl.TargetContext()),
	)
}

// CallService 跨上下文服务调用
func (bridge *ContextBridge) CallService(ctx context.Context, sourceContext, targetContext string, request interface{}) (interface{}, error) {
	bridge.mutex.RLock()
	defer bridge.mutex.RUnlock()

	key := fmt.Sprintf("%s->%s", sourceContext, targetContext)
	acl, exists := bridge.acls[key]
	if !exists {
		return nil, fmt.Errorf("no ACL found for %s", key)
	}

	return acl.Transform(ctx, request)
}

// BaseACL 基础防腐层实现
type BaseACL struct {
	sourceContext string
	targetContext string
	logger        Logger
}

// NewBaseACL 创建基础防腐层
func NewBaseACL(sourceContext, targetContext string, logger Logger) *BaseACL {
	return &BaseACL{
		sourceContext: sourceContext,
		targetContext: targetContext,
		logger:        logger,
	}
}

// SourceContext 返回源上下文
func (acl *BaseACL) SourceContext() string {
	return acl.sourceContext
}

// TargetContext 返回目标上下文
func (acl *BaseACL) TargetContext() string {
	return acl.targetContext
}

// UserToRBACACL User到RBAC的防腐层
type UserToRBACACL struct {
	*BaseACL
	rbacService interface{}
}

// NewUserToRBACACL 创建User到RBAC的防腐层
func NewUserToRBACACL(rbacService interface{}, logger Logger) *UserToRBACACL {
	return &UserToRBACACL{
		BaseACL:     NewBaseACL("user", "rbac", logger),
		rbacService: rbacService,
	}
}

// Transform 转换请求
func (acl *UserToRBACACL) Transform(ctx context.Context, request interface{}) (interface{}, error) {
	// 实现User到RBAC的数据转换逻辑
	acl.logger.Debug("Transforming user request to RBAC",
		logging.NewField("request_type", fmt.Sprintf("%T", request)),
	)
	return request, nil
}

// RBACToAuthACL RBAC到Auth的防腐层
type RBACToAuthACL struct {
	*BaseACL
	authService interface{}
}

// NewRBACToAuthACL 创建RBAC到Auth的防腐层
func NewRBACToAuthACL(authService interface{}, logger Logger) *RBACToAuthACL {
	return &RBACToAuthACL{
		BaseACL:     NewBaseACL("rbac", "auth", logger),
		authService: authService,
	}
}

// Transform 转换请求
func (acl *RBACToAuthACL) Transform(ctx context.Context, request interface{}) (interface{}, error) {
	// 实现RBAC到Auth的数据转换逻辑
	acl.logger.Debug("Transforming RBAC request to Auth",
		logging.NewField("request_type", fmt.Sprintf("%T", request)),
	)
	return request, nil
}

// ContextCommunicationManager 上下文间通信管理器
type ContextCommunicationManager struct {
	container     Container
	eventBus      EventBus
	contextBridge *ContextBridge
	services      map[string]interface{}
	mutex         sync.RWMutex
	logger        Logger
}

// NewContextCommunicationManager 创建上下文间通信管理器
func NewContextCommunicationManager(container Container, eventBus EventBus, logger Logger) *ContextCommunicationManager {
	return &ContextCommunicationManager{
		container:     container,
		eventBus:      eventBus,
		contextBridge: NewContextBridge(logger),
		services:      make(map[string]interface{}),
		logger:        logger,
	}
}

// RegisterContextService 注册上下文服务
func (manager *ContextCommunicationManager) RegisterContextService(contextName string, service interface{}) {
	manager.mutex.Lock()
	defer manager.mutex.Unlock()

	manager.services[contextName] = service
	manager.logger.Info("Context service registered",
		logging.NewField("context", contextName),
		logging.NewField("service_type", fmt.Sprintf("%T", service)),
	)
}

// GetContextService 获取上下文服务
func (manager *ContextCommunicationManager) GetContextService(contextName string) (interface{}, error) {
	manager.mutex.RLock()
	defer manager.mutex.RUnlock()

	service, exists := manager.services[contextName]
	if !exists {
		return nil, fmt.Errorf("context service not found: %s", contextName)
	}

	return service, nil
}

// RegisterACL 注册防腐层
func (manager *ContextCommunicationManager) RegisterACL(acl AntiCorruptionLayer) {
	manager.contextBridge.RegisterACL(acl)
}

// CallContextService 跨上下文服务调用
func (manager *ContextCommunicationManager) CallContextService(ctx context.Context, sourceContext, targetContext string, request interface{}) (interface{}, error) {
	return manager.contextBridge.CallService(ctx, sourceContext, targetContext, request)
}

// PublishEvent 发布领域事件
func (manager *ContextCommunicationManager) PublishEvent(ctx context.Context, events ...interface{}) error {
	// 将interface{}转换为domain.Event
	domainEvents := make([]domain.Event, len(events))
	for i, event := range events {
		if domainEvent, ok := event.(domain.Event); ok {
			domainEvents[i] = domainEvent
		} else {
			return fmt.Errorf("event at index %d is not a domain.Event", i)
		}
	}
	return manager.eventBus.Publish(ctx, domainEvents...)
}

// SubscribeToEvent 订阅领域事件
func (manager *ContextCommunicationManager) SubscribeToEvent(eventType string, handler EventHandler) error {
	return manager.eventBus.Subscribe(eventType, handler)
}

// Start 启动通信管理器
func (manager *ContextCommunicationManager) Start(ctx context.Context) error {
	manager.logger.Info("Starting context communication manager")

	// 启动事件总线
	if err := manager.eventBus.Start(ctx); err != nil {
		return fmt.Errorf("failed to start event bus: %w", err)
	}

	// 设置上下文间的防腐层
	if err := manager.setupACLs(); err != nil {
		return fmt.Errorf("failed to setup ACLs: %w", err)
	}

	manager.logger.Info("Context communication manager started successfully")
	return nil
}

// Stop 停止通信管理器
func (manager *ContextCommunicationManager) Stop(ctx context.Context) error {
	manager.logger.Info("Stopping context communication manager")

	// 停止事件总线
	if err := manager.eventBus.Stop(ctx); err != nil {
		return fmt.Errorf("failed to stop event bus: %w", err)
	}

	manager.logger.Info("Context communication manager stopped successfully")
	return nil
}

// setupACLs 设置防腐层
func (manager *ContextCommunicationManager) setupACLs() error {
	// 设置User到RBAC的防腐层
	rbacService, err := manager.GetContextService("rbac")
	if err == nil {
		userToRBACACL := NewUserToRBACACL(rbacService, manager.logger)
		manager.RegisterACL(userToRBACACL)
	}

	// 设置RBAC到Auth的防腐层
	authService, err := manager.GetContextService("auth")
	if err == nil {
		rbacToAuthACL := NewRBACToAuthACL(authService, manager.logger)
		manager.RegisterACL(rbacToAuthACL)
	}

	return nil
}

// ContextServiceRegistry 上下文服务注册表
type ContextServiceRegistry struct {
	registry map[string]map[string]interface{}
	mutex    sync.RWMutex
	logger   Logger
}

// NewContextServiceRegistry 创建上下文服务注册表
func NewContextServiceRegistry(logger Logger) *ContextServiceRegistry {
	return &ContextServiceRegistry{
		registry: make(map[string]map[string]interface{}),
		logger:   logger,
	}
}

// RegisterService 注册服务
func (registry *ContextServiceRegistry) RegisterService(contextName, serviceName string, service interface{}) {
	registry.mutex.Lock()
	defer registry.mutex.Unlock()

	if registry.registry[contextName] == nil {
		registry.registry[contextName] = make(map[string]interface{})
	}

	registry.registry[contextName][serviceName] = service
	registry.logger.Info("Service registered in context",
		logging.NewField("context", contextName),
		logging.NewField("service", serviceName),
		logging.NewField("service_type", fmt.Sprintf("%T", service)),
	)
}

// GetService 获取服务
func (registry *ContextServiceRegistry) GetService(contextName, serviceName string) (interface{}, error) {
	registry.mutex.RLock()
	defer registry.mutex.RUnlock()

	contextServices, exists := registry.registry[contextName]
	if !exists {
		return nil, fmt.Errorf("context not found: %s", contextName)
	}

	service, exists := contextServices[serviceName]
	if !exists {
		return nil, fmt.Errorf("service not found: %s in context %s", serviceName, contextName)
	}

	return service, nil
}

// GetContextServices 获取上下文的所有服务
func (registry *ContextServiceRegistry) GetContextServices(contextName string) (map[string]interface{}, error) {
	registry.mutex.RLock()
	defer registry.mutex.RUnlock()

	contextServices, exists := registry.registry[contextName]
	if !exists {
		return nil, fmt.Errorf("context not found: %s", contextName)
	}

	// 返回副本以避免并发修改
	result := make(map[string]interface{})
	for k, v := range contextServices {
		result[k] = v
	}

	return result, nil
}

// ListContexts 列出所有上下文
func (registry *ContextServiceRegistry) ListContexts() []string {
	registry.mutex.RLock()
	defer registry.mutex.RUnlock()

	contexts := make([]string, 0, len(registry.registry))
	for contextName := range registry.registry {
		contexts = append(contexts, contextName)
	}

	return contexts
}
