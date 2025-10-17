package infrastructure

import (
	"time"
)

// RoleModel 角色数据模型
type RoleModel struct {
	ID          string    `gorm:"column:id;primaryKey;type:varchar(36)" json:"id"`
	Name        string    `gorm:"column:name;type:varchar(100);uniqueIndex;not null" json:"name"`
	Description string    `gorm:"column:description;type:text" json:"description"`
	IsActive    bool      `gorm:"column:is_active;default:true" json:"is_active"`
	CreatedAt   time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
	UpdatedAt   time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
	Version     int       `gorm:"column:version;default:1" json:"version"`
}

// TableName 指定表名
func (RoleModel) TableName() string {
	return "rbac_roles"
}

// PermissionModel 权限数据模型
type PermissionModel struct {
	ID          string    `gorm:"column:id;primaryKey;type:varchar(36)" json:"id"`
	Code        string    `gorm:"column:code;type:varchar(100);uniqueIndex;not null" json:"code"`
	Name        string    `gorm:"column:name;type:varchar(100);not null" json:"name"`
	Description string    `gorm:"column:description;type:text" json:"description"`
	Resource    string    `gorm:"column:resource;type:varchar(50);not null" json:"resource"`
	Action      string    `gorm:"column:action;type:varchar(50);not null" json:"action"`
	CreatedAt   time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
}

// TableName 指定表名
func (PermissionModel) TableName() string {
	return "rbac_permissions"
}

// RolePermissionModel 角色权限关联数据模型
type RolePermissionModel struct {
	RoleID       string `gorm:"column:role_id;type:varchar(36);primaryKey" json:"role_id"`
	PermissionID string `gorm:"column:permission_id;type:varchar(36);primaryKey" json:"permission_id"`
	AssignedAt   int64  `gorm:"column:assigned_at;not null" json:"assigned_at"`
}

// TableName 指定表名
func (RolePermissionModel) TableName() string {
	return "rbac_role_permissions"
}

// UserRoleModel 用户角色关联数据模型
type UserRoleModel struct {
	ID         string `gorm:"column:id;primaryKey;type:varchar(36)" json:"id"`
	UserID     string `gorm:"column:user_id;type:varchar(36);not null;index" json:"user_id"`
	RoleID     string `gorm:"column:role_id;type:varchar(36);not null;index" json:"role_id"`
	AssignedBy string `gorm:"column:assigned_by;type:varchar(36);not null" json:"assigned_by"`
	AssignedAt int64  `gorm:"column:assigned_at;not null" json:"assigned_at"`
	ExpiresAt  *int64 `gorm:"column:expires_at" json:"expires_at"`
	IsActive   bool   `gorm:"column:is_active;default:true" json:"is_active"`
	CreatedAt  int64  `gorm:"column:created_at;autoCreateTime" json:"created_at"`
}

// TableName 指定表名
func (UserRoleModel) TableName() string {
	return "rbac_user_roles"
}

// IsExpired 检查用户角色是否已过期
func (ur *UserRoleModel) IsExpired() bool {
	if ur.ExpiresAt == nil {
		return false
	}
	return time.Now().UnixMilli() > *ur.ExpiresAt
}

// GetExpiresAtTime 获取过期时间
func (ur *UserRoleModel) GetExpiresAtTime() *time.Time {
	if ur.ExpiresAt == nil {
		return nil
	}
	t := time.UnixMilli(*ur.ExpiresAt)
	return &t
}

// SetExpiresAtTime 设置过期时间
func (ur *UserRoleModel) SetExpiresAtTime(t *time.Time) {
	if t == nil {
		ur.ExpiresAt = nil
	} else {
		timestamp := t.UnixMilli()
		ur.ExpiresAt = &timestamp
	}
}

// GetAssignedAtTime 获取分配时间
func (ur *UserRoleModel) GetAssignedAtTime() time.Time {
	return time.UnixMilli(ur.AssignedAt)
}

// SetAssignedAtTime 设置分配时间
func (ur *UserRoleModel) SetAssignedAtTime(t time.Time) {
	ur.AssignedAt = t.UnixMilli()
}

// PermissionGroupModel 权限组数据模型
type PermissionGroupModel struct {
	ID          string  `gorm:"column:id;primaryKey;type:varchar(36)" json:"id"`
	Name        string  `gorm:"column:name;type:varchar(100);uniqueIndex;not null" json:"name"`
	Description string  `gorm:"column:description;type:text" json:"description"`
	ParentID    *string `gorm:"column:parent_id;type:varchar(36);index" json:"parent_id"`
	IsActive    bool    `gorm:"column:is_active;default:true" json:"is_active"`
	CreatedAt   int64   `gorm:"column:created_at;not null" json:"created_at"`
	UpdatedAt   int64   `gorm:"column:updated_at;not null" json:"updated_at"`
	Version     int     `gorm:"column:version;default:1" json:"version"`
}

// TableName 指定表名
func (PermissionGroupModel) TableName() string {
	return "rbac_permission_groups"
}

// PermissionGroupRoleModel 权限组角色关联数据模型
type PermissionGroupRoleModel struct {
	PermissionGroupID string `gorm:"column:permission_group_id;type:varchar(36);primaryKey" json:"permission_group_id"`
	RoleID            string `gorm:"column:role_id;type:varchar(36);primaryKey" json:"role_id"`
	AssignedAt        int64  `gorm:"column:assigned_at;not null" json:"assigned_at"`
}

// TableName 指定表名
func (PermissionGroupRoleModel) TableName() string {
	return "rbac_permission_group_roles"
}

// UserPermissionGroupModel 用户权限组关联数据模型
type UserPermissionGroupModel struct {
	ID                string `gorm:"column:id;primaryKey;type:varchar(36)" json:"id"`
	UserID            string `gorm:"column:user_id;type:varchar(36);not null;index" json:"user_id"`
	PermissionGroupID string `gorm:"column:permission_group_id;type:varchar(36);not null;index" json:"permission_group_id"`
	AssignedBy        string `gorm:"column:assigned_by;type:varchar(36);not null" json:"assigned_by"`
	AssignedAt        int64  `gorm:"column:assigned_at;not null" json:"assigned_at"`
	ExpiresAt         *int64 `gorm:"column:expires_at" json:"expires_at"`
	IsActive          bool   `gorm:"column:is_active;default:true" json:"is_active"`
}

// TableName 指定表名
func (UserPermissionGroupModel) TableName() string {
	return "rbac_user_permission_groups"
}

// IsExpired 检查用户权限组是否已过期
func (upg *UserPermissionGroupModel) IsExpired() bool {
	if upg.ExpiresAt == nil {
		return false
	}
	return time.Now().UnixMilli() > *upg.ExpiresAt
}

// GetExpiresAtTime 获取过期时间
func (upg *UserPermissionGroupModel) GetExpiresAtTime() *time.Time {
	if upg.ExpiresAt == nil {
		return nil
	}
	t := time.UnixMilli(*upg.ExpiresAt)
	return &t
}

// SetExpiresAtTime 设置过期时间
func (upg *UserPermissionGroupModel) SetExpiresAtTime(t *time.Time) {
	if t == nil {
		upg.ExpiresAt = nil
	} else {
		timestamp := t.UnixMilli()
		upg.ExpiresAt = &timestamp
	}
}

// GetAssignedAtTime 获取分配时间
func (upg *UserPermissionGroupModel) GetAssignedAtTime() time.Time {
	return time.UnixMilli(upg.AssignedAt)
}

// SetAssignedAtTime 设置分配时间
func (upg *UserPermissionGroupModel) SetAssignedAtTime(t time.Time) {
	upg.AssignedAt = t.UnixMilli()
}
