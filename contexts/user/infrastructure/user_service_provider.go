package infrastructure

import (
	"time"

	"moeserver/contexts/user/domain"
	"moeserver/shared/infrastructure"

	"gorm.io/gorm"
)

// UserServiceProvider 用户上下文基础设施服务提供者
type UserServiceProvider struct {
	db    *gorm.DB
	cache infrastructure.Cache
}

// NewUserServiceProvider 创建用户服务提供者
func NewUserServiceProvider(db *gorm.DB, cache infrastructure.Cache) *UserServiceProvider {
	return &UserServiceProvider{
		db:    db,
		cache: cache,
	}
}

// ProvideUserRepository 提供用户仓储
func (p *UserServiceProvider) ProvideUserRepository() domain.UserRepository {
	baseRepo := NewUserRepository(p.db, p.cache)
	
	// 如果有缓存，使用缓存装饰器
	if p.cache != nil {
		return NewCachedUserRepository(baseRepo, p.cache, 30*time.Minute)
	}
	
	return baseRepo
}

// ProvideUserMigration 提供用户迁移
func (p *UserServiceProvider) ProvideUserMigration() infrastructure.Migration {
	return NewUserMigration(p.db)
}

// RegisterMigrations 注册迁移
func (p *UserServiceProvider) RegisterMigrations(migrationManager infrastructure.MigrationManager) {
	migrationManager.RegisterMigration(p.ProvideUserMigration())
}

// Initialize 初始化基础设施组件
func (p *UserServiceProvider) Initialize() error {
	// 这里可以添加初始化逻辑，比如预热缓存等
	return nil
}

// Cleanup 清理资源
func (p *UserServiceProvider) Cleanup() error {
	// 这里可以添加清理逻辑
	return nil
}