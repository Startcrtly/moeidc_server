package domain

import (
	"time"

	"moeserver/shared/domain"
)

// RBAC相关的领域事件

// RoleCreatedEvent 角色创建事件
type RoleCreatedEvent struct {
	*domain.BaseDomainEvent
	RoleID   string `json:"role_id"`
	RoleName string `json:"role_name"`
}

// NewRoleCreatedEvent 创建角色创建事件
func NewRoleCreatedEvent(roleID, roleName string) *RoleCreatedEvent {
	return &RoleCreatedEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("role.created", roleID, "Role", 1),
		RoleID:          roleID,
		RoleName:        roleName,
	}
}

// RoleUpdatedEvent 角色更新事件
type RoleUpdatedEvent struct {
	*domain.BaseDomainEvent
	RoleID      string `json:"role_id"`
	OldRoleName string `json:"old_role_name"`
	NewRoleName string `json:"new_role_name"`
}

// NewRoleUpdatedEvent 创建角色更新事件
func NewRoleUpdatedEvent(roleID, oldRoleName, newRoleName string) *RoleUpdatedEvent {
	return &RoleUpdatedEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("role.updated", roleID, "Role", 1),
		RoleID:          roleID,
		OldRoleName:     oldRoleName,
		NewRoleName:     newRoleName,
	}
}

// RoleActivatedEvent 角色激活事件
type RoleActivatedEvent struct {
	*domain.BaseDomainEvent
	RoleID   string `json:"role_id"`
	RoleName string `json:"role_name"`
}

// NewRoleActivatedEvent 创建角色激活事件
func NewRoleActivatedEvent(roleID, roleName string) *RoleActivatedEvent {
	return &RoleActivatedEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("role.activated", roleID, "Role", 1),
		RoleID:          roleID,
		RoleName:        roleName,
	}
}

// RoleDeactivatedEvent 角色停用事件
type RoleDeactivatedEvent struct {
	*domain.BaseDomainEvent
	RoleID   string `json:"role_id"`
	RoleName string `json:"role_name"`
}

// NewRoleDeactivatedEvent 创建角色停用事件
func NewRoleDeactivatedEvent(roleID, roleName string) *RoleDeactivatedEvent {
	return &RoleDeactivatedEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("role.deactivated", roleID, "Role", 1),
		RoleID:          roleID,
		RoleName:        roleName,
	}
}

// PermissionAssignedToRoleEvent 权限分配给角色事件
type PermissionAssignedToRoleEvent struct {
	*domain.BaseDomainEvent
	RoleID       string `json:"role_id"`
	PermissionID string `json:"permission_id"`
}

// NewPermissionAssignedToRoleEvent 创建权限分配给角色事件
func NewPermissionAssignedToRoleEvent(roleID, permissionID string) *PermissionAssignedToRoleEvent {
	return &PermissionAssignedToRoleEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("permission.assigned_to_role", roleID, "Role", 1),
		RoleID:          roleID,
		PermissionID:    permissionID,
	}
}

// PermissionRemovedFromRoleEvent 权限从角色移除事件
type PermissionRemovedFromRoleEvent struct {
	*domain.BaseDomainEvent
	RoleID       string `json:"role_id"`
	PermissionID string `json:"permission_id"`
}

// NewPermissionRemovedFromRoleEvent 创建权限从角色移除事件
func NewPermissionRemovedFromRoleEvent(roleID, permissionID string) *PermissionRemovedFromRoleEvent {
	return &PermissionRemovedFromRoleEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("permission.removed_from_role", roleID, "Role", 1),
		RoleID:          roleID,
		PermissionID:    permissionID,
	}
}

// RolePermissionsClearedEvent 角色权限清空事件
type RolePermissionsClearedEvent struct {
	*domain.BaseDomainEvent
	RoleID        string   `json:"role_id"`
	PermissionIDs []string `json:"permission_ids"`
}

// NewRolePermissionsClearedEvent 创建角色权限清空事件
func NewRolePermissionsClearedEvent(roleID string, permissionIDs []string) *RolePermissionsClearedEvent {
	return &RolePermissionsClearedEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("role.permissions_cleared", roleID, "Role", 1),
		RoleID:          roleID,
		PermissionIDs:   permissionIDs,
	}
}

// PermissionCreatedEvent 权限创建事件
type PermissionCreatedEvent struct {
	*domain.BaseDomainEvent
	PermissionID   string `json:"permission_id"`
	PermissionCode string `json:"permission_code"`
	Resource       string `json:"resource"`
	Action         string `json:"action"`
}

// NewPermissionCreatedEvent 创建权限创建事件
func NewPermissionCreatedEvent(permissionID, permissionCode, resource, action string) *PermissionCreatedEvent {
	return &PermissionCreatedEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("permission.created", permissionID, "Permission", 1),
		PermissionID:    permissionID,
		PermissionCode:  permissionCode,
		Resource:        resource,
		Action:          action,
	}
}

// PermissionUpdatedEvent 权限更新事件
type PermissionUpdatedEvent struct {
	*domain.BaseDomainEvent
	PermissionID string `json:"permission_id"`
	OldName      string `json:"old_name"`
	NewName      string `json:"new_name"`
}

// NewPermissionUpdatedEvent 创建权限更新事件
func NewPermissionUpdatedEvent(permissionID, oldName, newName string) *PermissionUpdatedEvent {
	return &PermissionUpdatedEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("permission.updated", permissionID, "Permission", 1),
		PermissionID:    permissionID,
		OldName:         oldName,
		NewName:         newName,
	}
}

// UserRoleAssignedEvent 用户角色分配事件
type UserRoleAssignedEvent struct {
	*domain.BaseDomainEvent
	UserRoleID string     `json:"user_role_id"`
	UserID     string     `json:"user_id"`
	RoleID     string     `json:"role_id"`
	AssignedBy string     `json:"assigned_by"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty"`
}

// NewUserRoleAssignedEvent 创建用户角色分配事件
func NewUserRoleAssignedEvent(userRoleID, userID, roleID, assignedBy string, expiresAt *time.Time) *UserRoleAssignedEvent {
	return &UserRoleAssignedEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("user_role.assigned", userRoleID, "UserRole", 1),
		UserRoleID:      userRoleID,
		UserID:          userID,
		RoleID:          roleID,
		AssignedBy:      assignedBy,
		ExpiresAt:       expiresAt,
	}
}

// UserRoleRemovedEvent 用户角色移除事件
type UserRoleRemovedEvent struct {
	*domain.BaseDomainEvent
	UserRoleID string `json:"user_role_id"`
	UserID     string `json:"user_id"`
	RoleID     string `json:"role_id"`
	RemovedBy  string `json:"removed_by"`
}

// NewUserRoleRemovedEvent 创建用户角色移除事件
func NewUserRoleRemovedEvent(userRoleID, userID, roleID, removedBy string) *UserRoleRemovedEvent {
	return &UserRoleRemovedEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("user_role.removed", userRoleID, "UserRole", 1),
		UserRoleID:      userRoleID,
		UserID:          userID,
		RoleID:          roleID,
		RemovedBy:       removedBy,
	}
}

// UserRoleExpiredEvent 用户角色过期事件
type UserRoleExpiredEvent struct {
	*domain.BaseDomainEvent
	UserRoleID string `json:"user_role_id"`
	UserID     string `json:"user_id"`
	RoleID     string `json:"role_id"`
}

// NewUserRoleExpiredEvent 创建用户角色过期事件
func NewUserRoleExpiredEvent(userRoleID, userID, roleID string) *UserRoleExpiredEvent {
	return &UserRoleExpiredEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("user_role.expired", userRoleID, "UserRole", 1),
		UserRoleID:      userRoleID,
		UserID:          userID,
		RoleID:          roleID,
	}
}
