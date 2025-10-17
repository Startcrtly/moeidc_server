package domain

import (
	"time"

	"moeserver/shared/domain"
)

// PermissionGroupCreatedEvent 权限组创建事件
type PermissionGroupCreatedEvent struct {
	*domain.BaseDomainEvent
	PermissionGroupID string `json:"permission_group_id"`
	Name              string `json:"name"`
	Description       string `json:"description"`
}

// NewPermissionGroupCreatedEvent 创建权限组创建事件
func NewPermissionGroupCreatedEvent(permissionGroupID, name, description string) *PermissionGroupCreatedEvent {
	return &PermissionGroupCreatedEvent{
		BaseDomainEvent:   domain.NewBaseDomainEvent("rbac.permission_group.created", permissionGroupID, "PermissionGroup", 1),
		PermissionGroupID: permissionGroupID,
		Name:              name,
		Description:       description,
	}
}

// PermissionGroupUpdatedEvent 权限组更新事件
type PermissionGroupUpdatedEvent struct {
	*domain.BaseDomainEvent
	PermissionGroupID string `json:"permission_group_id"`
	Name              string `json:"name"`
	Description       string `json:"description"`
}

// NewPermissionGroupUpdatedEvent 创建权限组更新事件
func NewPermissionGroupUpdatedEvent(permissionGroupID, name, description string) *PermissionGroupUpdatedEvent {
	return &PermissionGroupUpdatedEvent{
		BaseDomainEvent:   domain.NewBaseDomainEvent("rbac.permission_group.updated", permissionGroupID, "PermissionGroup", 1),
		PermissionGroupID: permissionGroupID,
		Name:              name,
		Description:       description,
	}
}

// PermissionGroupActivatedEvent 权限组激活事件
type PermissionGroupActivatedEvent struct {
	*domain.BaseDomainEvent
	PermissionGroupID string `json:"permission_group_id"`
	Name              string `json:"name"`
}

// NewPermissionGroupActivatedEvent 创建权限组激活事件
func NewPermissionGroupActivatedEvent(permissionGroupID, name string) *PermissionGroupActivatedEvent {
	return &PermissionGroupActivatedEvent{
		BaseDomainEvent:   domain.NewBaseDomainEvent("rbac.permission_group.activated", permissionGroupID, "PermissionGroup", 1),
		PermissionGroupID: permissionGroupID,
		Name:              name,
	}
}

// PermissionGroupDeactivatedEvent 权限组停用事件
type PermissionGroupDeactivatedEvent struct {
	*domain.BaseDomainEvent
	PermissionGroupID string `json:"permission_group_id"`
	Name              string `json:"name"`
}

// NewPermissionGroupDeactivatedEvent 创建权限组停用事件
func NewPermissionGroupDeactivatedEvent(permissionGroupID, name string) *PermissionGroupDeactivatedEvent {
	return &PermissionGroupDeactivatedEvent{
		BaseDomainEvent:   domain.NewBaseDomainEvent("rbac.permission_group.deactivated", permissionGroupID, "PermissionGroup", 1),
		PermissionGroupID: permissionGroupID,
		Name:              name,
	}
}

// RoleAssignedToPermissionGroupEvent 角色分配到权限组事件
type RoleAssignedToPermissionGroupEvent struct {
	*domain.BaseDomainEvent
	PermissionGroupID string `json:"permission_group_id"`
	RoleID            string `json:"role_id"`
}

// NewRoleAssignedToPermissionGroupEvent 创建角色分配到权限组事件
func NewRoleAssignedToPermissionGroupEvent(permissionGroupID, roleID string) *RoleAssignedToPermissionGroupEvent {
	return &RoleAssignedToPermissionGroupEvent{
		BaseDomainEvent:   domain.NewBaseDomainEvent("rbac.permission_group.role_assigned", permissionGroupID, "PermissionGroup", 1),
		PermissionGroupID: permissionGroupID,
		RoleID:            roleID,
	}
}

// RoleRemovedFromPermissionGroupEvent 角色从权限组移除事件
type RoleRemovedFromPermissionGroupEvent struct {
	*domain.BaseDomainEvent
	PermissionGroupID string `json:"permission_group_id"`
	RoleID            string `json:"role_id"`
}

// NewRoleRemovedFromPermissionGroupEvent 创建角色从权限组移除事件
func NewRoleRemovedFromPermissionGroupEvent(permissionGroupID, roleID string) *RoleRemovedFromPermissionGroupEvent {
	return &RoleRemovedFromPermissionGroupEvent{
		BaseDomainEvent:   domain.NewBaseDomainEvent("rbac.permission_group.role_removed", permissionGroupID, "PermissionGroup", 1),
		PermissionGroupID: permissionGroupID,
		RoleID:            roleID,
	}
}

// PermissionGroupRolesClearedEvent 权限组角色清空事件
type PermissionGroupRolesClearedEvent struct {
	*domain.BaseDomainEvent
	PermissionGroupID string   `json:"permission_group_id"`
	RoleIDs           []string `json:"role_ids"`
}

// NewPermissionGroupRolesClearedEvent 创建权限组角色清空事件
func NewPermissionGroupRolesClearedEvent(permissionGroupID string, roleIDs []string) *PermissionGroupRolesClearedEvent {
	return &PermissionGroupRolesClearedEvent{
		BaseDomainEvent:   domain.NewBaseDomainEvent("rbac.permission_group.roles_cleared", permissionGroupID, "PermissionGroup", 1),
		PermissionGroupID: permissionGroupID,
		RoleIDs:           roleIDs,
	}
}

// UserPermissionGroupAssignedEvent 用户权限组分配事件
type UserPermissionGroupAssignedEvent struct {
	*domain.BaseDomainEvent
	UserID            string     `json:"user_id"`
	PermissionGroupID string     `json:"permission_group_id"`
	AssignedBy        string     `json:"assigned_by"`
	AssignedAt        time.Time  `json:"assigned_at"`
	ExpiresAt         *time.Time `json:"expires_at"`
}

// NewUserPermissionGroupAssignedEvent 创建用户权限组分配事件
func NewUserPermissionGroupAssignedEvent(userID, permissionGroupID, assignedBy string, assignedAt time.Time, expiresAt *time.Time) *UserPermissionGroupAssignedEvent {
	return &UserPermissionGroupAssignedEvent{
		BaseDomainEvent:   domain.NewBaseDomainEvent("rbac.user_permission_group.assigned", userID, "UserPermissionGroup", 1),
		UserID:            userID,
		PermissionGroupID: permissionGroupID,
		AssignedBy:        assignedBy,
		AssignedAt:        assignedAt,
		ExpiresAt:         expiresAt,
	}
}

// UserPermissionGroupRemovedEvent 用户权限组移除事件
type UserPermissionGroupRemovedEvent struct {
	*domain.BaseDomainEvent
	UserID            string    `json:"user_id"`
	PermissionGroupID string    `json:"permission_group_id"`
	RemovedBy         string    `json:"removed_by"`
	RemovedAt         time.Time `json:"removed_at"`
}

// NewUserPermissionGroupRemovedEvent 创建用户权限组移除事件
func NewUserPermissionGroupRemovedEvent(userID, permissionGroupID, removedBy string, removedAt time.Time) *UserPermissionGroupRemovedEvent {
	return &UserPermissionGroupRemovedEvent{
		BaseDomainEvent:   domain.NewBaseDomainEvent("rbac.user_permission_group.removed", userID, "UserPermissionGroup", 1),
		UserID:            userID,
		PermissionGroupID: permissionGroupID,
		RemovedBy:         removedBy,
		RemovedAt:         removedAt,
	}
}

// UserPermissionGroupExpiredEvent 用户权限组过期事件
type UserPermissionGroupExpiredEvent struct {
	*domain.BaseDomainEvent
	UserID            string    `json:"user_id"`
	PermissionGroupID string    `json:"permission_group_id"`
	ExpiredAt         time.Time `json:"expired_at"`
}

// NewUserPermissionGroupExpiredEvent 创建用户权限组过期事件
func NewUserPermissionGroupExpiredEvent(userID, permissionGroupID string, expiredAt time.Time) *UserPermissionGroupExpiredEvent {
	return &UserPermissionGroupExpiredEvent{
		BaseDomainEvent:   domain.NewBaseDomainEvent("rbac.user_permission_group.expired", userID, "UserPermissionGroup", 1),
		UserID:            userID,
		PermissionGroupID: permissionGroupID,
		ExpiredAt:         expiredAt,
	}
}

// UserPermissionGroupActivatedEvent 用户权限组激活事件
type UserPermissionGroupActivatedEvent struct {
	*domain.BaseDomainEvent
	UserID            string    `json:"user_id"`
	PermissionGroupID string    `json:"permission_group_id"`
	ActivatedAt       time.Time `json:"activated_at"`
}

// NewUserPermissionGroupActivatedEvent 创建用户权限组激活事件
func NewUserPermissionGroupActivatedEvent(userID, permissionGroupID string, activatedAt time.Time) *UserPermissionGroupActivatedEvent {
	return &UserPermissionGroupActivatedEvent{
		BaseDomainEvent:   domain.NewBaseDomainEvent("rbac.user_permission_group.activated", userID, "UserPermissionGroup", 1),
		UserID:            userID,
		PermissionGroupID: permissionGroupID,
		ActivatedAt:       activatedAt,
	}
}

// UserPermissionGroupDeactivatedEvent 用户权限组停用事件
type UserPermissionGroupDeactivatedEvent struct {
	*domain.BaseDomainEvent
	UserID            string    `json:"user_id"`
	PermissionGroupID string    `json:"permission_group_id"`
	DeactivatedAt     time.Time `json:"deactivated_at"`
}

// NewUserPermissionGroupDeactivatedEvent 创建用户权限组停用事件
func NewUserPermissionGroupDeactivatedEvent(userID, permissionGroupID string, deactivatedAt time.Time) *UserPermissionGroupDeactivatedEvent {
	return &UserPermissionGroupDeactivatedEvent{
		BaseDomainEvent:   domain.NewBaseDomainEvent("rbac.user_permission_group.deactivated", userID, "UserPermissionGroup", 1),
		UserID:            userID,
		PermissionGroupID: permissionGroupID,
		DeactivatedAt:     deactivatedAt,
	}
}
