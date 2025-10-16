package infrastructure

import (
	"context"
	"fmt"

	"moeserver/internal/contexts/rbac/application"
	"moeserver/shared/domain"
	"moeserver/shared/infrastructure"
)

// EventHandlerRegistry RBAC事件处理器注册表
type EventHandlerRegistry struct {
	eventBus                     infrastructure.EventBus
	userCreatedEventHandler      *application.UserCreatedEventHandler
	userRoleAssignedEventHandler *application.UserRoleAssignedEventHandler
	userRoleRemovedEventHandler  *application.UserRoleRemovedEventHandler
	logger                       infrastructure.Logger
}

// NewEventHandlerRegistry 创建事件处理器注册表
func NewEventHandlerRegistry(
	eventBus infrastructure.EventBus,
	rbacService application.RBACApplicationService,
	roleService application.RoleService,
	authorizationService application.AuthorizationService,
	auditLogger application.AuditLogger,
	logger infrastructure.Logger,
	defaultRoleIDs []string,
) *EventHandlerRegistry {
	return &EventHandlerRegistry{
		eventBus: eventBus,
		userCreatedEventHandler: application.NewUserCreatedEventHandler(
			rbacService,
			roleService,
			auditLogger,
			logger,
			defaultRoleIDs,
		),
		userRoleAssignedEventHandler: application.NewUserRoleAssignedEventHandler(
			authorizationService,
			logger,
		),
		userRoleRemovedEventHandler: application.NewUserRoleRemovedEventHandler(
			authorizationService,
			logger,
		),
		logger: logger,
	}
}

// RegisterEventHandlers 注册所有事件处理器
func (registry *EventHandlerRegistry) RegisterEventHandlers() error {
	// 注册用户创建事件处理器
	userCreatedEventType := registry.userCreatedEventHandler.GetEventType()
	if err := registry.eventBus.Subscribe(
		userCreatedEventType,
		registry.createEventHandler(registry.userCreatedEventHandler.Handle, userCreatedEventType),
	); err != nil {
		return fmt.Errorf("failed to register user created event handler: %w", err)
	}

	// 注册用户角色分配事件处理器
	userRoleAssignedEventType := registry.userRoleAssignedEventHandler.GetEventType()
	if err := registry.eventBus.Subscribe(
		userRoleAssignedEventType,
		registry.createEventHandler(registry.userRoleAssignedEventHandler.Handle, userRoleAssignedEventType),
	); err != nil {
		return fmt.Errorf("failed to register user role assigned event handler: %w", err)
	}

	// 注册用户角色移除事件处理器
	userRoleRemovedEventType := registry.userRoleRemovedEventHandler.GetEventType()
	if err := registry.eventBus.Subscribe(
		userRoleRemovedEventType,
		registry.createEventHandler(registry.userRoleRemovedEventHandler.Handle, userRoleRemovedEventType),
	); err != nil {
		return fmt.Errorf("failed to register user role removed event handler: %w", err)
	}

	registry.logger.Info("All RBAC event handlers registered successfully")
	return nil
}

// eventHandlerWrapper 事件处理器包装器
type eventHandlerWrapper struct {
	handler   func(context.Context, interface{}) error
	eventType string
	logger    infrastructure.Logger
}

// Handle 实现EventHandler接口
func (w *eventHandlerWrapper) Handle(ctx context.Context, event domain.Event) error {
	w.logger.Debug(fmt.Sprintf("Processing event: %s (ID: %s)", event.EventType(), event.EventID()))

	if err := w.handler(ctx, event); err != nil {
		w.logger.Error(fmt.Sprintf("Event handler failed for %s (ID: %s): %v", event.EventType(), event.EventID(), err))
		return err
	}

	w.logger.Debug(fmt.Sprintf("Event processed successfully: %s (ID: %s)", event.EventType(), event.EventID()))
	return nil
}

// CanHandle 实现EventHandler接口
func (w *eventHandlerWrapper) CanHandle(event domain.Event) bool {
	return event.EventType() == w.eventType
}

// createEventHandler 创建事件处理器包装器
func (registry *EventHandlerRegistry) createEventHandler(handler func(context.Context, interface{}) error, eventType string) infrastructure.EventHandler {
	return &eventHandlerWrapper{
		handler:   handler,
		eventType: eventType,
		logger:    registry.logger,
	}
}

// UnregisterEventHandlers 取消注册所有事件处理器
func (registry *EventHandlerRegistry) UnregisterEventHandlers() error {
	// 这里可以实现取消注册逻辑，如果事件总线支持的话
	registry.logger.Info("RBAC event handlers unregistered")
	return nil
}

// GetRegisteredEventTypes 获取已注册的事件类型
func (registry *EventHandlerRegistry) GetRegisteredEventTypes() []string {
	return []string{
		registry.userCreatedEventHandler.GetEventType(),
		registry.userRoleAssignedEventHandler.GetEventType(),
		registry.userRoleRemovedEventHandler.GetEventType(),
	}
}
