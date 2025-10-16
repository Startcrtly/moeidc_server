package infrastructure

import (
	"context"
	"fmt"
	"moeserver/internal/infrastructure/persistence"

	"gorm.io/gorm"
)

// UserMigration 用户表迁移
type UserMigration struct {
	db *gorm.DB
}

// NewUserMigration 创建用户迁移
func NewUserMigration(db *gorm.DB) *UserMigration {
	return &UserMigration{db: db}
}

// Version 返回迁移版本
func (m *UserMigration) Version() string {
	return "20241016_001_create_users_table"
}

// Description 返回迁移描述
func (m *UserMigration) Description() string {
	return "Create users table for user context"
}

// Up 执行向上迁移
func (m *UserMigration) Up(ctx context.Context, db persistence.Database) error {
	// 创建用户表
	if err := m.db.WithContext(ctx).AutoMigrate(&UserModel{}); err != nil {
		return fmt.Errorf("failed to create users table: %w", err)
	}

	// 创建索引
	if err := m.createIndexes(ctx); err != nil {
		return fmt.Errorf("failed to create indexes: %w", err)
	}

	return nil
}

// Down 执行向下迁移
func (m *UserMigration) Down(ctx context.Context, db persistence.Database) error {
	// 删除用户表
	if err := m.db.WithContext(ctx).Migrator().DropTable(&UserModel{}); err != nil {
		return fmt.Errorf("failed to drop users table: %w", err)
	}

	return nil
}

// createIndexes 创建索引
func (m *UserMigration) createIndexes(ctx context.Context) error {
	// 用户名索引
	if !m.db.Migrator().HasIndex(&UserModel{}, "username") {
		if err := m.db.WithContext(ctx).Exec("CREATE UNIQUE INDEX idx_users_username ON users(username)").Error; err != nil {
			return fmt.Errorf("failed to create username index: %w", err)
		}
	}

	// 邮箱索引
	if !m.db.Migrator().HasIndex(&UserModel{}, "email") {
		if err := m.db.WithContext(ctx).Exec("CREATE UNIQUE INDEX idx_users_email ON users(email)").Error; err != nil {
			return fmt.Errorf("failed to create email index: %w", err)
		}
	}

	// 激活状态索引
	if !m.db.Migrator().HasIndex(&UserModel{}, "is_active") {
		if err := m.db.WithContext(ctx).Exec("CREATE INDEX idx_users_is_active ON users(is_active)").Error; err != nil {
			return fmt.Errorf("failed to create is_active index: %w", err)
		}
	}

	// 创建时间索引
	if !m.db.Migrator().HasIndex(&UserModel{}, "created_at") {
		if err := m.db.WithContext(ctx).Exec("CREATE INDEX idx_users_created_at ON users(created_at)").Error; err != nil {
			return fmt.Errorf("failed to create created_at index: %w", err)
		}
	}

	return nil
}

// Validate 验证迁移
func (m *UserMigration) Validate(ctx context.Context) error {
	// 检查表是否存在
	if !m.db.Migrator().HasTable(&UserModel{}) {
		return fmt.Errorf("users table does not exist")
	}

	// 检查必要的列是否存在
	requiredColumns := []string{"id", "username", "email", "password_hash", "is_active", "created_at", "updated_at"}
	for _, column := range requiredColumns {
		if !m.db.Migrator().HasColumn(&UserModel{}, column) {
			return fmt.Errorf("column %s does not exist in users table", column)
		}
	}

	return nil
}
