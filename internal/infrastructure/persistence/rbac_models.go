package persistence

import (
	"time"
)

// RoleModel 角色数据模型
type RoleModel struct {
	ID          string `gorm:"primaryKey;type:varchar(36)"`
	Name        string `gorm:"uniqueIndex;type:varchar(100);not null"`
	Description string `gorm:"type:text"`
	IsActive    bool   `gorm:"default:true"`
	CreatedAt   int64  `gorm:"autoCreateTime:milli"`
	UpdatedAt   int64  `gorm:"autoUpdateTime:milli"`

	// 关联关系
	Permissions []PermissionModel `gorm:"many2many:role_permissions;"`
}

// TableName 指定表名
func (RoleModel) TableName() string {
	return "roles"
}

// PermissionModel 权限数据模型
type PermissionModel struct {
	ID          string `gorm:"primaryKey;type:varchar(36)"`
	Code        string `gorm:"uniqueIndex;type:varchar(100);not null"`
	Name        string `gorm:"type:varchar(100);not null"`
	Resource    string `gorm:"type:varchar(50);not null;index:idx_resource"`
	Action      string `gorm:"type:varchar(50);not null;index:idx_resource_action"`
	Description string `gorm:"type:text"`
	CreatedAt   int64  `gorm:"autoCreateTime:milli"`

	// 关联关系
	Roles []RoleModel `gorm:"many2many:role_permissions;"`
}

// TableName 指定表名
func (PermissionModel) TableName() string {
	return "permissions"
}

// RolePermissionModel 角色权限关联数据模型
type RolePermissionModel struct {
	RoleID       string `gorm:"primaryKey;type:varchar(36)"`
	PermissionID string `gorm:"primaryKey;type:varchar(36)"`
	AssignedAt   int64  `gorm:"autoCreateTime:milli"`

	// 关联关系
	Role       RoleModel       `gorm:"foreignKey:RoleID"`
	Permission PermissionModel `gorm:"foreignKey:PermissionID"`
}

// TableName 指定表名
func (RolePermissionModel) TableName() string {
	return "role_permissions"
}

// UserRoleModel 用户角色关联数据模型
type UserRoleModel struct {
	ID         string `gorm:"primaryKey;type:varchar(36)"`
	UserID     string `gorm:"type:varchar(36);not null;index:idx_user_id;uniqueIndex:uk_user_role"`
	RoleID     string `gorm:"type:varchar(36);not null;index:idx_role_id;uniqueIndex:uk_user_role"`
	AssignedBy string `gorm:"type:varchar(36);not null"`
	AssignedAt int64  `gorm:"autoCreateTime:milli"`
	ExpiresAt  *int64 `gorm:"type:bigint;index:idx_expires_at"`

	// 关联关系
	Role RoleModel `gorm:"foreignKey:RoleID"`
}

// TableName 指定表名
func (UserRoleModel) TableName() string {
	return "user_roles"
}

// IsExpired 检查角色是否过期
func (ur *UserRoleModel) IsExpired() bool {
	if ur.ExpiresAt == nil {
		return false
	}
	return time.Now().UnixMilli() > *ur.ExpiresAt
}

// PermissionAuditLogModel 权限审计日志数据模型
type PermissionAuditLogModel struct {
	ID             string `gorm:"primaryKey;type:varchar(36)"`
	UserID         string `gorm:"type:varchar(36);not null;index:idx_user_id"`
	Action         string `gorm:"type:varchar(50);not null;index:idx_action"`
	Resource       string `gorm:"type:varchar(100);not null;index:idx_resource"`
	PermissionCode string `gorm:"type:varchar(100)"`
	Result         string `gorm:"type:enum('GRANTED','DENIED');not null;index:idx_result"`
	IPAddress      string `gorm:"type:varchar(45)"`
	UserAgent      string `gorm:"type:text"`
	CreatedAt      int64  `gorm:"autoCreateTime:milli;index:idx_created_at"`
}

// TableName 指定表名
func (PermissionAuditLogModel) TableName() string {
	return "permission_audit_logs"
}

// AuditResult 审计结果枚举
type AuditResult string

const (
	AuditResultGranted AuditResult = "GRANTED"
	AuditResultDenied  AuditResult = "DENIED"
)

// String 返回字符串表示
func (ar AuditResult) String() string {
	return string(ar)
}