package domain

import (
	"moeserver/shared/domain"
	"time"
)

// UserRoleAssignedEvent 用户角色分配事件
type UserRoleAssignedEvent struct {
	*domain.BaseDomainEvent
	UserID     string     `json:"user_id"`
	RoleID     string     `json:"role_id"`
	AssignedBy string     `json:"assigned_by"`
	AssignedAt time.Time  `json:"assigned_at"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty"`
}

// NewUserRoleAssignedEvent 创建用户角色分配事件
func NewUserRoleAssignedEvent(userID, roleID, assignedBy string, assignedAt time.Time, expiresAt *time.Time) *UserRoleAssignedEvent {
	return &UserRoleAssignedEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("rbac.user_role.assigned", userID, "UserRole", 1),
		UserID:          userID,
		RoleID:          roleID,
		AssignedBy:      assignedBy,
		AssignedAt:      assignedAt,
		ExpiresAt:       expiresAt,
	}
}

// UserRoleRemovedEvent 用户角色移除事件
type UserRoleRemovedEvent struct {
	*domain.BaseDomainEvent
	UserID    string    `json:"user_id"`
	RoleID    string    `json:"role_id"`
	RemovedBy string    `json:"removed_by"`
	RemovedAt time.Time `json:"removed_at"`
}

// NewUserRoleRemovedEvent 创建用户角色移除事件
func NewUserRoleRemovedEvent(userID, roleID, removedBy string, removedAt time.Time) *UserRoleRemovedEvent {
	return &UserRoleRemovedEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("rbac.user_role.removed", userID, "UserRole", 1),
		UserID:          userID,
		RoleID:          roleID,
		RemovedBy:       removedBy,
		RemovedAt:       removedAt,
	}
}

// RoleCreatedEvent 角色创建事件
type RoleCreatedEvent struct {
	*domain.BaseDomainEvent
	RoleID      string `json:"role_id"`
	RoleName    string `json:"role_name"`
	Description string `json:"description"`
	CreatedBy   string `json:"created_by"`
}

// NewRoleCreatedEvent 创建角色创建事件
func NewRoleCreatedEvent(roleID, roleName, description, createdBy string) *RoleCreatedEvent {
	return &RoleCreatedEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("rbac.role.created", roleID, "Role", 1),
		RoleID:          roleID,
		RoleName:        roleName,
		Description:     description,
		CreatedBy:       createdBy,
	}
}

// RoleUpdatedEvent 角色更新事件
type RoleUpdatedEvent struct {
	*domain.BaseDomainEvent
	RoleID      string `json:"role_id"`
	RoleName    string `json:"role_name"`
	Description string `json:"description"`
	UpdatedBy   string `json:"updated_by"`
}

// NewRoleUpdatedEvent 创建角色更新事件
func NewRoleUpdatedEvent(roleID, roleName, description, updatedBy string) *RoleUpdatedEvent {
	return &RoleUpdatedEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("rbac.role.updated", roleID, "Role", 1),
		RoleID:          roleID,
		RoleName:        roleName,
		Description:     description,
		UpdatedBy:       updatedBy,
	}
}

// RoleDeletedEvent 角色删除事件
type RoleDeletedEvent struct {
	*domain.BaseDomainEvent
	RoleID    string `json:"role_id"`
	RoleName  string `json:"role_name"`
	DeletedBy string `json:"deleted_by"`
}

// NewRoleDeletedEvent 创建角色删除事件
func NewRoleDeletedEvent(roleID, roleName, deletedBy string) *RoleDeletedEvent {
	return &RoleDeletedEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("rbac.role.deleted", roleID, "Role", 1),
		RoleID:          roleID,
		RoleName:        roleName,
		DeletedBy:       deletedBy,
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
		BaseDomainEvent: domain.NewBaseDomainEvent("rbac.role.activated", roleID, "Role", 1),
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
		BaseDomainEvent: domain.NewBaseDomainEvent("rbac.role.deactivated", roleID, "Role", 1),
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
		BaseDomainEvent: domain.NewBaseDomainEvent("rbac.permission.assigned_to_role", roleID, "Role", 1),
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
		BaseDomainEvent: domain.NewBaseDomainEvent("rbac.permission.removed_from_role", roleID, "Role", 1),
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
		BaseDomainEvent: domain.NewBaseDomainEvent("rbac.role.permissions_cleared", roleID, "Role", 1),
		RoleID:          roleID,
		PermissionIDs:   permissionIDs,
	}
}

// PermissionCreatedEvent 权限创建事件
type PermissionCreatedEvent struct {
	*domain.BaseDomainEvent
	PermissionID   string       `json:"permission_id"`
	PermissionCode string       `json:"permission_code"`
	Name           string       `json:"name"`
	Resource       ResourceType `json:"resource"`
	Action         ActionType   `json:"action"`
	CreatedBy      string       `json:"created_by"`
}

// NewPermissionCreatedEvent 创建权限创建事件
func NewPermissionCreatedEvent(permissionID, permissionCode, name string, resource ResourceType, action ActionType, createdBy string) *PermissionCreatedEvent {
	return &PermissionCreatedEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("rbac.permission.created", permissionID, "Permission", 1),
		PermissionID:    permissionID,
		PermissionCode:  permissionCode,
		Name:            name,
		Resource:        resource,
		Action:          action,
		CreatedBy:       createdBy,
	}
}

// PermissionUpdatedEvent 权限更新事件
type PermissionUpdatedEvent struct {
	*domain.BaseDomainEvent
	PermissionID string `json:"permission_id"`
	OldName      string `json:"old_name"`
	NewName      string `json:"new_name"`
	UpdatedBy    string `json:"updated_by"`
}

// NewPermissionUpdatedEvent 创建权限更新事件
func NewPermissionUpdatedEvent(permissionID, oldName, newName, updatedBy string) *PermissionUpdatedEvent {
	return &PermissionUpdatedEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("rbac.permission.updated", permissionID, "Permission", 1),
		PermissionID:    permissionID,
		OldName:         oldName,
		NewName:         newName,
		UpdatedBy:       updatedBy,
	}
}

// PermissionDeletedEvent 权限删除事件
type PermissionDeletedEvent struct {
	*domain.BaseDomainEvent
	PermissionID   string       `json:"permission_id"`
	PermissionCode string       `json:"permission_code"`
	Name           string       `json:"name"`
	Resource       ResourceType `json:"resource"`
	Action         ActionType   `json:"action"`
	DeletedBy      string       `json:"deleted_by"`
}

// NewPermissionDeletedEvent 创建权限删除事件
func NewPermissionDeletedEvent(permissionID, permissionCode, name string, resource ResourceType, action ActionType, deletedBy string) *PermissionDeletedEvent {
	return &PermissionDeletedEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("rbac.permission.deleted", permissionID, "Permission", 1),
		PermissionID:    permissionID,
		PermissionCode:  permissionCode,
		Name:            name,
		Resource:        resource,
		Action:          action,
		DeletedBy:       deletedBy,
	}
}

// RolePermissionAssignedEvent 角色权限分配事件
type RolePermissionAssignedEvent struct {
	*domain.BaseDomainEvent
	RoleID       string `json:"role_id"`
	PermissionID string `json:"permission_id"`
	AssignedBy   string `json:"assigned_by"`
}

// NewRolePermissionAssignedEvent 创建角色权限分配事件
func NewRolePermissionAssignedEvent(roleID, permissionID, assignedBy string) *RolePermissionAssignedEvent {
	return &RolePermissionAssignedEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("rbac.role_permission.assigned", roleID, "RolePermission", 1),
		RoleID:          roleID,
		PermissionID:    permissionID,
		AssignedBy:      assignedBy,
	}
}

// RolePermissionRemovedEvent 角色权限移除事件
type RolePermissionRemovedEvent struct {
	*domain.BaseDomainEvent
	RoleID       string `json:"role_id"`
	PermissionID string `json:"permission_id"`
	RemovedBy    string `json:"removed_by"`
}

// NewRolePermissionRemovedEvent 创建角色权限移除事件
func NewRolePermissionRemovedEvent(roleID, permissionID, removedBy string) *RolePermissionRemovedEvent {
	return &RolePermissionRemovedEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("rbac.role_permission.removed", roleID, "RolePermission", 1),
		RoleID:          roleID,
		PermissionID:    permissionID,
		RemovedBy:       removedBy,
	}
}

// UserRoleExpiredEvent 用户角色过期事件
type UserRoleExpiredEvent struct {
	*domain.BaseDomainEvent
	UserID    string    `json:"user_id"`
	RoleID    string    `json:"role_id"`
	ExpiredAt time.Time `json:"expired_at"`
}

// NewUserRoleExpiredEvent 创建用户角色过期事件
func NewUserRoleExpiredEvent(userID, roleID string, expiredAt time.Time) *UserRoleExpiredEvent {
	return &UserRoleExpiredEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("rbac.user_role.expired", userID, "UserRole", 1),
		UserID:          userID,
		RoleID:          roleID,
		ExpiredAt:       expiredAt,
	}
}
