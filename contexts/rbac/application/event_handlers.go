package application

import (
	"context"
	"fmt"
	"time"

	"moeserver/shared/infrastructure"
	sharedlogging "moeserver/shared/infrastructure/logging"
)

// UserCreatedEventHandler 用户创建事件处理器
type UserCreatedEventHandler struct {
	rbacService    RBACApplicationService
	roleService    RoleService
	auditLogger    AuditLogger
	logger         infrastructure.Logger
	defaultRoleIDs []string // 默认角色ID列表
}

// NewUserCreatedEventHandler 创建用户创建事件处理器
func NewUserCreatedEventHandler(
	rbacService RBACApplicationService,
	roleService RoleService,
	auditLogger AuditLogger,
	logger infrastructure.Logger,
	defaultRoleIDs []string,
) *UserCreatedEventHandler {
	return &UserCreatedEventHandler{
		rbacService:    rbacService,
		roleService:    roleService,
		auditLogger:    auditLogger,
		logger:         logger,
		defaultRoleIDs: defaultRoleIDs,
	}
}

// Handle 处理用户创建事件
func (h *UserCreatedEventHandler) Handle(ctx context.Context, event interface{}) error {
	userCreatedEvent, ok := event.(*UserCreatedEvent)
	if !ok {
		return fmt.Errorf("invalid event type: expected *UserCreatedEvent, got %T", event)
	}

	h.logger.Info("Processing user created event for role assignment",
		sharedlogging.NewField("user_id", userCreatedEvent.UserID),
		sharedlogging.NewField("username", userCreatedEvent.Username),
		sharedlogging.NewField("email", userCreatedEvent.Email),
	)

	// 为新用户分配默认角色
	if err := h.assignDefaultRoles(ctx, userCreatedEvent.UserID, userCreatedEvent.Username); err != nil {
		h.logger.Error("Failed to assign default roles to new user",
			sharedlogging.NewField("user_id", userCreatedEvent.UserID),
			sharedlogging.NewField("username", userCreatedEvent.Username),
			sharedlogging.NewField("error", err.Error()),
		)
		return fmt.Errorf("failed to assign default roles: %w", err)
	}

	h.logger.Info("Successfully assigned default roles to new user",
		sharedlogging.NewField("user_id", userCreatedEvent.UserID),
		sharedlogging.NewField("username", userCreatedEvent.Username),
		sharedlogging.NewField("assigned_roles", len(h.defaultRoleIDs)),
	)

	return nil
}

// assignDefaultRoles 为新用户分配默认角色
func (h *UserCreatedEventHandler) assignDefaultRoles(ctx context.Context, userID, username string) error {
	if len(h.defaultRoleIDs) == 0 {
		h.logger.Info("No default roles configured, skipping role assignment",
			sharedlogging.NewField("user_id", userID),
		)
		return nil
	}

	// 系统用户ID，用于标识是系统自动分配的角色
	systemUserID := "system"

	for _, roleID := range h.defaultRoleIDs {
		// 验证角色是否存在且有效
		role, err := h.roleService.GetRoleByID(ctx, roleID)
		if err != nil {
			h.logger.Warn("Default role not found, skipping",
				sharedlogging.NewField("user_id", userID),
				sharedlogging.NewField("role_id", roleID),
				sharedlogging.NewField("error", err.Error()),
			)
			continue
		}

		if !role.IsActive {
			h.logger.Warn("Default role is inactive, skipping",
				sharedlogging.NewField("user_id", userID),
				sharedlogging.NewField("role_id", roleID),
				sharedlogging.NewField("role_name", role.Name),
			)
			continue
		}

		// 分配角色给用户
		assignRequest := &AssignRoleRequest{
			UserID:     userID,
			RoleID:     roleID,
			AssignedBy: systemUserID,
			ExpiresAt:  nil, // 默认角色不设置过期时间
		}

		if err := h.roleService.AssignRoleToUser(ctx, assignRequest); err != nil {
			h.logger.Error("Failed to assign default role to user",
				sharedlogging.NewField("user_id", userID),
				sharedlogging.NewField("role_id", roleID),
				sharedlogging.NewField("role_name", role.Name),
				sharedlogging.NewField("error", err.Error()),
			)
			// 记录审计日志但不中断流程
			h.auditLogger.LogRoleAssignment(ctx, userID, roleID, systemUserID,
				fmt.Sprintf("Failed to auto-assign default role: %v", err))
			continue
		}

		// 记录成功的角色分配审计日志
		h.auditLogger.LogRoleAssignment(ctx, userID, roleID, systemUserID,
			fmt.Sprintf("Auto-assigned default role '%s' to new user '%s'", role.Name, username))

		h.logger.Debug("Successfully assigned default role to user",
			sharedlogging.NewField("user_id", userID),
			sharedlogging.NewField("role_id", roleID),
			sharedlogging.NewField("role_name", role.Name),
		)
	}

	return nil
}

// GetEventType 获取处理的事件类型
func (h *UserCreatedEventHandler) GetEventType() string {
	return "user.created"
}

// UserCreatedEvent 用户创建事件（从User上下文接收）
type UserCreatedEvent struct {
	UserID   string `json:"user_id"`
	Username string `json:"username"`
	Email    string `json:"email"`
}

// UserRoleAssignedEventHandler 用户角色分配事件处理器
type UserRoleAssignedEventHandler struct {
	authorizationService AuthorizationService
	logger               infrastructure.Logger
}

// NewUserRoleAssignedEventHandler 创建用户角色分配事件处理器
func NewUserRoleAssignedEventHandler(
	authorizationService AuthorizationService,
	logger infrastructure.Logger,
) *UserRoleAssignedEventHandler {
	return &UserRoleAssignedEventHandler{
		authorizationService: authorizationService,
		logger:               logger,
	}
}

// Handle 处理用户角色分配事件
func (h *UserRoleAssignedEventHandler) Handle(ctx context.Context, event interface{}) error {
	roleAssignedEvent, ok := event.(*UserRoleAssignedEvent)
	if !ok {
		return fmt.Errorf("invalid event type: expected *UserRoleAssignedEvent, got %T", event)
	}

	h.logger.Info("Processing user role assigned event",
		sharedlogging.NewField("user_id", roleAssignedEvent.UserID),
		sharedlogging.NewField("role_id", roleAssignedEvent.RoleID),
		sharedlogging.NewField("assigned_by", roleAssignedEvent.AssignedBy),
	)

	// 清除用户权限缓存，确保新权限生效
	if err := h.authorizationService.InvalidateUserPermissionCache(ctx, roleAssignedEvent.UserID); err != nil {
		h.logger.Warn("Failed to invalidate user permission cache",
			sharedlogging.NewField("user_id", roleAssignedEvent.UserID),
			sharedlogging.NewField("error", err.Error()),
		)
		// 不因缓存清除失败而中断流程
	}

	h.logger.Info("Successfully processed user role assigned event",
		sharedlogging.NewField("user_id", roleAssignedEvent.UserID),
		sharedlogging.NewField("role_id", roleAssignedEvent.RoleID),
	)

	return nil
}

// GetEventType 获取处理的事件类型
func (h *UserRoleAssignedEventHandler) GetEventType() string {
	return "rbac.user_role.assigned"
}

// UserRoleAssignedEvent 用户角色分配事件
type UserRoleAssignedEvent struct {
	UserID     string     `json:"user_id"`
	RoleID     string     `json:"role_id"`
	AssignedBy string     `json:"assigned_by"`
	AssignedAt time.Time  `json:"assigned_at"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty"`
}

// UserRoleRemovedEventHandler 用户角色移除事件处理器
type UserRoleRemovedEventHandler struct {
	authorizationService AuthorizationService
	logger               infrastructure.Logger
}

// NewUserRoleRemovedEventHandler 创建用户角色移除事件处理器
func NewUserRoleRemovedEventHandler(
	authorizationService AuthorizationService,
	logger infrastructure.Logger,
) *UserRoleRemovedEventHandler {
	return &UserRoleRemovedEventHandler{
		authorizationService: authorizationService,
		logger:               logger,
	}
}

// Handle 处理用户角色移除事件
func (h *UserRoleRemovedEventHandler) Handle(ctx context.Context, event interface{}) error {
	roleRemovedEvent, ok := event.(*UserRoleRemovedEvent)
	if !ok {
		return fmt.Errorf("invalid event type: expected *UserRoleRemovedEvent, got %T", event)
	}

	h.logger.Info("Processing user role removed event",
		sharedlogging.NewField("user_id", roleRemovedEvent.UserID),
		sharedlogging.NewField("role_id", roleRemovedEvent.RoleID),
		sharedlogging.NewField("removed_by", roleRemovedEvent.RemovedBy),
	)

	// 清除用户权限缓存，确保权限变更生效
	if err := h.authorizationService.InvalidateUserPermissionCache(ctx, roleRemovedEvent.UserID); err != nil {
		h.logger.Warn("Failed to invalidate user permission cache",
			sharedlogging.NewField("user_id", roleRemovedEvent.UserID),
			sharedlogging.NewField("error", err.Error()),
		)
		// 不因缓存清除失败而中断流程
	}

	h.logger.Info("Successfully processed user role removed event",
		sharedlogging.NewField("user_id", roleRemovedEvent.UserID),
		sharedlogging.NewField("role_id", roleRemovedEvent.RoleID),
	)

	return nil
}

// GetEventType 获取处理的事件类型
func (h *UserRoleRemovedEventHandler) GetEventType() string {
	return "rbac.user_role.removed"
}

// UserRoleRemovedEvent 用户角色移除事件
type UserRoleRemovedEvent struct {
	UserID    string    `json:"user_id"`
	RoleID    string    `json:"role_id"`
	RemovedBy string    `json:"removed_by"`
	RemovedAt time.Time `json:"removed_at"`
}
