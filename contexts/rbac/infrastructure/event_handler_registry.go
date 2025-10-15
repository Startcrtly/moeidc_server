package infrastructure

import (
	"context"
	"fmt"

	"moeserver/contexts/rbac/application"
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
	if err := registry.eventBus.Subscribe(
		registry.userCreatedEventHandler.GetEventType(),
		registry.createEventHandler(registry.userCreatedEventHandler.Handle),
	); err != nil {
		return fmt.Errorf("failed to register user created event handler: %w", err)
	}

	// 注册用户角色分配事件处理器
	if err := registry.eventBus.Subscribe(
		registry.userRoleAssignedEventHandler.GetEventType(),
		registry.createEventHandler(registry.userRoleAssignedEventHandler.Handle),
	); err != nil {
		return fmt.Errorf("failed to register user role assigned event handler: %w", err)
	}

	// 注册用户角色移除事件处理器
	if err := registry.eventBus.Subscribe(
		registry.userRoleRemovedEventHandler.GetEventType(),
		registry.createEventHandler(registry.userRoleRemovedEventHandler.Handle),
	); err != nil {
		return fmt.Errorf("failed to register user role removed event handler: %w", err)
	}

	registry.logger.Info("All RBAC event handlers registered successfully")
	return nil
}

// createEventHandler 创建事件处理器包装器
func (registry *EventHandlerRegistry) createEventHandler(handler func(context.Context, interface{}) error) infrastructure.EventHandler {
	return func(ctx context.Context, event interface{}) error {
		registry.logger.Debug("Processing event",
			infrastructure.NewField("event_type", fmt.Sprintf("%T", event)),
		)

		if err := handler(ctx, event); err != nil {
			registry.logger.Error("Event handler failed",
				infrastructure.NewField("event_type", fmt.Sprintf("%T", event)),
				infrastructure.NewField("error", err.Error()),
			)
			return err
		}

		registry.logger.Debug("Event processed successfully",
			infrastructure.NewField("event_type", fmt.Sprintf("%T", event)),
		)
		return nil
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