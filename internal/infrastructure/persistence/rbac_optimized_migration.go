package persistence

import (
	"gorm.io/gorm"
)

// RBACOptimizedMigration RBAC系统优化迁移
type RBACOptimizedMigration struct {
	*BaseMigration
}

// NewRBACOptimizedMigration 创建RBAC优化迁移
func NewRBACOptimizedMigration() *RBACOptimizedMigration {
	return &RBACOptimizedMigration{
		BaseMigration: NewBaseMigration("20241004_002_optimize_rbac_indexes", "优化RBAC权限控制系统索引和查询性能"),
	}
}

// Up 执行优化迁移
func (m *RBACOptimizedMigration) Up(db *gorm.DB) error {
	// 添加复合索引以优化用户权限查询
	// 优化 FindUserPermissions 查询
	if err := db.Exec(`
		CREATE INDEX IF NOT EXISTS idx_user_roles_user_expires 
		ON user_roles (user_id, expires_at) 
		WHERE expires_at IS NULL OR expires_at > EXTRACT(EPOCH FROM NOW()) * 1000
	`).Error; err != nil {
		return err
	}

	// 优化角色权限关联查询
	if err := db.Exec(`
		CREATE INDEX IF NOT EXISTS idx_role_permissions_composite 
		ON role_permissions (role_id, permission_id)
	`).Error; err != nil {
		return err
	}

	// 优化权限代码查询
	if err := db.Exec(`
		CREATE INDEX IF NOT EXISTS idx_permissions_code_hash 
		ON permissions USING HASH (code)
	`).Error; err != nil {
		return err
	}

	// 添加覆盖索引以减少回表查询
	if err := db.Exec(`
		CREATE INDEX IF NOT EXISTS idx_user_roles_covering 
		ON user_roles (user_id, role_id, expires_at) 
		INCLUDE (assigned_at, assigned_by)
	`).Error; err != nil {
		return err
	}

	// 优化权限统计查询
	if err := db.Exec(`
		CREATE INDEX IF NOT EXISTS idx_permissions_resource_action_code 
		ON permissions (resource, action, code)
	`).Error; err != nil {
		return err
	}

	// 添加部分索引以优化活跃用户角色查询
	if err := db.Exec(`
		CREATE INDEX IF NOT EXISTS idx_user_roles_active 
		ON user_roles (user_id, role_id) 
		WHERE expires_at IS NULL OR expires_at > EXTRACT(EPOCH FROM NOW()) * 1000
	`).Error; err != nil {
		return err
	}

	// 优化审计日志查询性能
	if err := db.Exec(`
		CREATE INDEX IF NOT EXISTS idx_audit_logs_user_time 
		ON permission_audit_logs (user_id, created_at DESC)
	`).Error; err != nil {
		return err
	}

	// 添加权限使用统计索引
	if err := db.Exec(`
		CREATE INDEX IF NOT EXISTS idx_audit_logs_permission_result 
		ON permission_audit_logs (permission_code, result, created_at)
	`).Error; err != nil {
		return err
	}

	// 创建物化视图以优化用户权限汇总查询
	if err := db.Exec(`
		CREATE MATERIALIZED VIEW IF NOT EXISTS user_permission_summary AS
		SELECT 
			ur.user_id,
			array_agg(DISTINCT p.code) as permission_codes,
			array_agg(DISTINCT ur.role_id) as role_ids,
			count(DISTINCT p.id) as permission_count,
			count(DISTINCT ur.role_id) as role_count,
			max(ur.assigned_at) as last_role_assigned_at
		FROM user_roles ur
		JOIN role_permissions rp ON ur.role_id = rp.role_id
		JOIN permissions p ON rp.permission_id = p.id
		WHERE ur.expires_at IS NULL OR ur.expires_at > EXTRACT(EPOCH FROM NOW()) * 1000
		GROUP BY ur.user_id
	`).Error; err != nil {
		return err
	}

	// 为物化视图创建索引
	if err := db.Exec(`
		CREATE UNIQUE INDEX IF NOT EXISTS idx_user_permission_summary_user_id 
		ON user_permission_summary (user_id)
	`).Error; err != nil {
		return err
	}

	// 创建刷新物化视图的函数
	if err := db.Exec(`
		CREATE OR REPLACE FUNCTION refresh_user_permission_summary()
		RETURNS VOID AS $$
		BEGIN
			REFRESH MATERIALIZED VIEW CONCURRENTLY user_permission_summary;
		END;
		$$ LANGUAGE plpgsql;
	`).Error; err != nil {
		return err
	}

	// 创建触发器以自动刷新物化视图
	if err := db.Exec(`
		CREATE OR REPLACE FUNCTION trigger_refresh_user_permission_summary()
		RETURNS TRIGGER AS $$
		BEGIN
			-- 异步刷新物化视图
			PERFORM pg_notify('refresh_materialized_view', 'user_permission_summary');
			RETURN COALESCE(NEW, OLD);
		END;
		$$ LANGUAGE plpgsql;
	`).Error; err != nil {
		return err
	}

	// 在相关表上创建触发器
	triggerTables := []string{"user_roles", "role_permissions", "permissions"}
	for _, table := range triggerTables {
		if err := db.Exec(`
			DROP TRIGGER IF EXISTS trigger_refresh_summary_` + table + ` ON ` + table + `;
			CREATE TRIGGER trigger_refresh_summary_` + table + `
			AFTER INSERT OR UPDATE OR DELETE ON ` + table + `
			FOR EACH ROW EXECUTE FUNCTION trigger_refresh_user_permission_summary();
		`).Error; err != nil {
			return err
		}
	}

	// 添加表分区以优化审计日志性能（按月分区）
	if err := db.Exec(`
		-- 将现有审计日志表重命名
		ALTER TABLE IF EXISTS permission_audit_logs RENAME TO permission_audit_logs_old;
		
		-- 创建分区表
		CREATE TABLE permission_audit_logs (
			id VARCHAR(36) NOT NULL,
			user_id VARCHAR(36) NOT NULL,
			action VARCHAR(50) NOT NULL,
			resource VARCHAR(100) NOT NULL,
			permission_code VARCHAR(100),
			result VARCHAR(10) NOT NULL CHECK (result IN ('GRANTED', 'DENIED')),
			ip_address VARCHAR(45),
			user_agent TEXT,
			created_at BIGINT NOT NULL,
			PRIMARY KEY (id, created_at)
		) PARTITION BY RANGE (created_at);
	`).Error; err != nil {
		return err
	}

	// 创建当前月份的分区
	if err := db.Exec(`
		CREATE TABLE IF NOT EXISTS permission_audit_logs_current PARTITION OF permission_audit_logs
		FOR VALUES FROM (EXTRACT(EPOCH FROM date_trunc('month', CURRENT_DATE)) * 1000)
		TO (EXTRACT(EPOCH FROM date_trunc('month', CURRENT_DATE + INTERVAL '1 month')) * 1000);
	`).Error; err != nil {
		return err
	}

	// 迁移旧数据到新分区表
	if err := db.Exec(`
		INSERT INTO permission_audit_logs 
		SELECT * FROM permission_audit_logs_old 
		ON CONFLICT DO NOTHING;
	`).Error; err != nil {
		return err
	}

	// 删除旧表
	if err := db.Exec(`DROP TABLE IF EXISTS permission_audit_logs_old`).Error; err != nil {
		return err
	}

	return nil
}

// Down 回滚优化迁移
func (m *RBACOptimizedMigration) Down(db *gorm.DB) error {
	// 删除触发器
	triggerTables := []string{"user_roles", "role_permissions", "permissions"}
	for _, table := range triggerTables {
		if err := db.Exec(`DROP TRIGGER IF EXISTS trigger_refresh_summary_` + table + ` ON ` + table).Error; err != nil {
			return err
		}
	}

	// 删除函数
	if err := db.Exec(`DROP FUNCTION IF EXISTS trigger_refresh_user_permission_summary()`).Error; err != nil {
		return err
	}
	if err := db.Exec(`DROP FUNCTION IF EXISTS refresh_user_permission_summary()`).Error; err != nil {
		return err
	}

	// 删除物化视图
	if err := db.Exec(`DROP MATERIALIZED VIEW IF EXISTS user_permission_summary`).Error; err != nil {
		return err
	}

	// 删除优化索引
	indexes := []string{
		"idx_user_roles_user_expires",
		"idx_role_permissions_composite",
		"idx_permissions_code_hash",
		"idx_user_roles_covering",
		"idx_permissions_resource_action_code",
		"idx_user_roles_active",
		"idx_audit_logs_user_time",
		"idx_audit_logs_permission_result",
	}

	for _, index := range indexes {
		if err := db.Exec(`DROP INDEX IF EXISTS ` + index).Error; err != nil {
			return err
		}
	}

	return nil
}