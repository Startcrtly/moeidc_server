package persistence

import (
	"gorm.io/gorm"
)

// RBACMigration RBAC系统数据库迁移
type RBACMigration struct {
	*BaseMigration
}

// NewRBACMigration 创建RBAC迁移
func NewRBACMigration() *RBACMigration {
	return &RBACMigration{
		BaseMigration: NewBaseMigration("20241004_001_create_rbac_tables", "创建RBAC权限控制系统表结构"),
	}
}

// Up 执行迁移
func (m *RBACMigration) Up(db *gorm.DB) error {
	// 创建角色表
	if err := db.Exec(`
		CREATE TABLE IF NOT EXISTS roles (
			id VARCHAR(36) PRIMARY KEY,
			name VARCHAR(100) NOT NULL UNIQUE,
			description TEXT,
			is_active BOOLEAN DEFAULT true,
			created_at BIGINT NOT NULL,
			updated_at BIGINT NOT NULL
		)
	`).Error; err != nil {
		return err
	}

	// 创建角色表索引
	if err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_roles_name ON roles (name)`).Error; err != nil {
		return err
	}
	if err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_roles_is_active ON roles (is_active)`).Error; err != nil {
		return err
	}

	// 创建权限表
	if err := db.Exec(`
		CREATE TABLE IF NOT EXISTS permissions (
			id VARCHAR(36) PRIMARY KEY,
			code VARCHAR(100) NOT NULL UNIQUE,
			name VARCHAR(100) NOT NULL,
			resource VARCHAR(50) NOT NULL,
			action VARCHAR(50) NOT NULL,
			description TEXT,
			created_at BIGINT NOT NULL
		)
	`).Error; err != nil {
		return err
	}

	// 创建权限表索引
	if err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_permissions_code ON permissions (code)`).Error; err != nil {
		return err
	}
	if err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_permissions_resource ON permissions (resource)`).Error; err != nil {
		return err
	}
	if err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_permissions_resource_action ON permissions (resource, action)`).Error; err != nil {
		return err
	}

	// 创建角色权限关联表
	if err := db.Exec(`
		CREATE TABLE IF NOT EXISTS role_permissions (
			role_id VARCHAR(36) NOT NULL,
			permission_id VARCHAR(36) NOT NULL,
			assigned_at BIGINT NOT NULL,
			PRIMARY KEY (role_id, permission_id)
		)
	`).Error; err != nil {
		return err
	}

	// 创建角色权限关联表索引
	if err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_role_permissions_role_id ON role_permissions (role_id)`).Error; err != nil {
		return err
	}
	if err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_role_permissions_permission_id ON role_permissions (permission_id)`).Error; err != nil {
		return err
	}

	// 创建用户角色关联表
	if err := db.Exec(`
		CREATE TABLE IF NOT EXISTS user_roles (
			id VARCHAR(36) PRIMARY KEY,
			user_id VARCHAR(36) NOT NULL,
			role_id VARCHAR(36) NOT NULL,
			assigned_by VARCHAR(36) NOT NULL,
			assigned_at BIGINT NOT NULL,
			expires_at BIGINT NULL,
			CONSTRAINT uk_user_role UNIQUE (user_id, role_id)
		)
	`).Error; err != nil {
		return err
	}

	// 创建用户角色关联表索引
	if err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_user_roles_user_id ON user_roles (user_id)`).Error; err != nil {
		return err
	}
	if err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_user_roles_role_id ON user_roles (role_id)`).Error; err != nil {
		return err
	}
	if err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_user_roles_expires_at ON user_roles (expires_at)`).Error; err != nil {
		return err
	}

	// 创建权限审计日志表
	if err := db.Exec(`
		CREATE TABLE IF NOT EXISTS permission_audit_logs (
			id VARCHAR(36) PRIMARY KEY,
			user_id VARCHAR(36) NOT NULL,
			action VARCHAR(50) NOT NULL,
			resource VARCHAR(100) NOT NULL,
			permission_code VARCHAR(100),
			result VARCHAR(10) NOT NULL CHECK (result IN ('GRANTED', 'DENIED')),
			ip_address VARCHAR(45),
			user_agent TEXT,
			created_at BIGINT NOT NULL
		)
	`).Error; err != nil {
		return err
	}

	// 创建权限审计日志表索引
	if err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_audit_logs_user_id ON permission_audit_logs (user_id)`).Error; err != nil {
		return err
	}
	if err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_audit_logs_created_at ON permission_audit_logs (created_at)`).Error; err != nil {
		return err
	}
	if err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_audit_logs_result ON permission_audit_logs (result)`).Error; err != nil {
		return err
	}
	if err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_audit_logs_action ON permission_audit_logs (action)`).Error; err != nil {
		return err
	}
	if err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_audit_logs_resource ON permission_audit_logs (resource)`).Error; err != nil {
		return err
	}

	return nil
}

// Down 回滚迁移
func (m *RBACMigration) Down(db *gorm.DB) error {
	// 按依赖关系逆序删除表
	tables := []string{
		"permission_audit_logs",
		"user_roles",
		"role_permissions",
		"permissions",
		"roles",
	}

	for _, table := range tables {
		if err := db.Exec("DROP TABLE IF EXISTS " + table).Error; err != nil {
			return err
		}
	}

	return nil
}