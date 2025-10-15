package infrastructure

import (
	"errors"

	"gorm.io/gorm"
)

// AutoMigrate 自动迁移RBAC相关表结构
func AutoMigrate(db *gorm.DB) error {
	// 迁移所有RBAC相关的表
	return db.AutoMigrate(
		&RoleModel{},
		&PermissionModel{},
		&RolePermissionModel{},
		&UserRoleModel{},
		&AuditLogModel{},
	)
}

// CreateIndexes 创建索引
func CreateIndexes(db *gorm.DB) error {
	// 为审计日志表创建复合索引
	if err := db.Exec(`
		CREATE INDEX IF NOT EXISTS idx_rbac_audit_logs_user_time 
		ON rbac_audit_logs(user_id, timestamp DESC)
	`).Error; err != nil {
		return err
	}

	if err := db.Exec(`
		CREATE INDEX IF NOT EXISTS idx_rbac_audit_logs_event_time 
		ON rbac_audit_logs(event_type, timestamp DESC)
	`).Error; err != nil {
		return err
	}

	if err := db.Exec(`
		CREATE INDEX IF NOT EXISTS idx_rbac_audit_logs_resource_action 
		ON rbac_audit_logs(resource, action, timestamp DESC)
	`).Error; err != nil {
		return err
	}

	// 为用户角色表创建复合索引
	if err := db.Exec(`
		CREATE INDEX IF NOT EXISTS idx_rbac_user_roles_user_active 
		ON rbac_user_roles(user_id, is_active, expires_at)
	`).Error; err != nil {
		return err
	}

	if err := db.Exec(`
		CREATE INDEX IF NOT EXISTS idx_rbac_user_roles_role_active 
		ON rbac_user_roles(role_id, is_active, expires_at)
	`).Error; err != nil {
		return err
	}

	return nil
}

// DropTables 删除所有RBAC相关表（用于测试或重置）
func DropTables(db *gorm.DB) error {
	return db.Migrator().DropTable(
		&AuditLogModel{},
		&UserRoleModel{},
		&RolePermissionModel{},
		&PermissionModel{},
		&RoleModel{},
	)
}

// SeedData 初始化基础数据
func SeedData(db *gorm.DB) error {
	// 创建基础权限
	permissions := []PermissionModel{
		{
			ID:          "perm-user-create",
			Code:        "user:create",
			Name:        "创建用户",
			Description: "创建新用户的权限",
			Resource:    "user",
			Action:      "create",
		},
		{
			ID:          "perm-user-read",
			Code:        "user:read",
			Name:        "查看用户",
			Description: "查看用户信息的权限",
			Resource:    "user",
			Action:      "read",
		},
		{
			ID:          "perm-user-update",
			Code:        "user:update",
			Name:        "更新用户",
			Description: "更新用户信息的权限",
			Resource:    "user",
			Action:      "update",
		},
		{
			ID:          "perm-user-delete",
			Code:        "user:delete",
			Name:        "删除用户",
			Description: "删除用户的权限",
			Resource:    "user",
			Action:      "delete",
		},
		{
			ID:          "perm-role-create",
			Code:        "role:create",
			Name:        "创建角色",
			Description: "创建新角色的权限",
			Resource:    "role",
			Action:      "create",
		},
		{
			ID:          "perm-role-read",
			Code:        "role:read",
			Name:        "查看角色",
			Description: "查看角色信息的权限",
			Resource:    "role",
			Action:      "read",
		},
		{
			ID:          "perm-role-update",
			Code:        "role:update",
			Name:        "更新角色",
			Description: "更新角色信息的权限",
			Resource:    "role",
			Action:      "update",
		},
		{
			ID:          "perm-role-delete",
			Code:        "role:delete",
			Name:        "删除角色",
			Description: "删除角色的权限",
			Resource:    "role",
			Action:      "delete",
		},
		{
			ID:          "perm-system-manage",
			Code:        "system:manage",
			Name:        "系统管理",
			Description: "系统管理权限",
			Resource:    "system",
			Action:      "manage",
		},
	}

	// 批量创建权限（如果不存在）
	for _, perm := range permissions {
		var existing PermissionModel
		if err := db.Where("code = ?", perm.Code).First(&existing).Error; errors.Is(err, gorm.ErrRecordNotFound) {
			if err := db.Create(&perm).Error; err != nil {
				return err
			}
		}
	}

	// 创建基础角色
	roles := []RoleModel{
		{
			ID:          "role-admin",
			Name:        "管理员",
			Description: "系统管理员角色，拥有所有权限",
			IsActive:    true,
		},
		{
			ID:          "role-user",
			Name:        "普通用户",
			Description: "普通用户角色，拥有基本权限",
			IsActive:    true,
		},
	}

	// 批量创建角色（如果不存在）
	for _, role := range roles {
		var existing RoleModel
		if err := db.Where("name = ?", role.Name).First(&existing).Error; errors.Is(err, gorm.ErrRecordNotFound) {
			if err := db.Create(&role).Error; err != nil {
				return err
			}
		}
	}

	// 为管理员角色分配所有权限
	adminRolePermissions := []RolePermissionModel{
		{RoleID: "role-admin", PermissionID: "perm-user-create"},
		{RoleID: "role-admin", PermissionID: "perm-user-read"},
		{RoleID: "role-admin", PermissionID: "perm-user-update"},
		{RoleID: "role-admin", PermissionID: "perm-user-delete"},
		{RoleID: "role-admin", PermissionID: "perm-role-create"},
		{RoleID: "role-admin", PermissionID: "perm-role-read"},
		{RoleID: "role-admin", PermissionID: "perm-role-update"},
		{RoleID: "role-admin", PermissionID: "perm-role-delete"},
		{RoleID: "role-admin", PermissionID: "perm-system-manage"},
	}

	for _, rp := range adminRolePermissions {
		var existing RolePermissionModel
		if err := db.Where("role_id = ? AND permission_id = ?", rp.RoleID, rp.PermissionID).
			First(&existing).Error; errors.Is(err, gorm.ErrRecordNotFound) {
			if err := db.Create(&rp).Error; err != nil {
				return err
			}
		}
	}

	// 为普通用户角色分配基本权限
	userRolePermissions := []RolePermissionModel{
		{RoleID: "role-user", PermissionID: "perm-user-read"},
	}

	for _, rp := range userRolePermissions {
		var existing RolePermissionModel
		if err := db.Where("role_id = ? AND permission_id = ?", rp.RoleID, rp.PermissionID).
			First(&existing).Error; errors.Is(err, gorm.ErrRecordNotFound) {
			if err := db.Create(&rp).Error; err != nil {
				return err
			}
		}
	}

	return nil
}
