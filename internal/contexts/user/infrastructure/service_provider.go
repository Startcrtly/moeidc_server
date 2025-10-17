package infrastructure

import (
	"fmt"

	"moeserver/internal/contexts/user/application"
	"moeserver/internal/contexts/user/application/service"
	"moeserver/internal/contexts/user/domain"
	"moeserver/shared/infrastructure"
	"moeserver/shared/infrastructure/container"
	"moeserver/shared/infrastructure/database"
	"moeserver/shared/infrastructure/logging"

	"gorm.io/gorm"
)

// UserServiceProvider User上下文服务提供者
type UserServiceProvider struct {
	*container.BaseServiceProvider
}

// NewUserServiceProvider 创建User服务提供者
func NewUserServiceProvider() *UserServiceProvider {
	return &UserServiceProvider{
		BaseServiceProvider: container.NewBaseServiceProvider("user", "User context service provider"),
	}
}

// Register 注册User上下文相关服务
func (p *UserServiceProvider) Register(c container.Container) error {
	// 注册密码哈希器
	err := c.RegisterSingleton("user.password_hasher", func() interface{} {
		return NewArgon2PasswordHasher()
	})
	if err != nil {
		return fmt.Errorf("failed to register password hasher: %w", err)
	}

	// 注册User仓储
	err = c.RegisterSingleton("user.user_repository", func() interface{} {
		db := c.Get("database").(*gorm.DB)
		cache := c.Get("cache").(infrastructure.Cache)
		return NewUserRepository(db, cache)
	})
	if err != nil {
		return fmt.Errorf("failed to register user repository: %w", err)
	}

	// 注册UID映射仓储
	err = c.RegisterSingleton("user.uid_repository", func() interface{} {
		db := c.Get("database").(database.Database)
		logger := c.Get("logger").(logging.Logger)
		baseRepo := NewUIDMappingRepository(db, logger)

		cache := c.Get("cache").(infrastructure.Cache)
		return NewCachedUIDMappingRepository(baseRepo, cache, logger)
	})
	if err != nil {
		return fmt.Errorf("failed to register uid repository: %w", err)
	}

	// 注册用户应用服务
	err = c.RegisterSingleton("user.user_service", func() interface{} {
		userRepo := c.Get("user.user_repository").(domain.UserRepository)
		eventBus := c.Get("event_bus").(infrastructure.EventBus)
		passwordHasher := c.Get("user.password_hasher").(application.PasswordHasher)
		logger := c.Get("logger").(infrastructure.Logger)
		return application.NewUserService(userRepo, eventBus, passwordHasher, logger)
	})
	if err != nil {
		return fmt.Errorf("failed to register user service: %w", err)
	}

	// 注册UID服务
	err = c.RegisterSingleton("user.uid_service", func() interface{} {
		uidRepo := c.Get("user.uid_repository").(domain.UIDMappingRepository)
		cache := c.Get("cache").(infrastructure.Cache)
		logger := c.Get("logger").(logging.Logger)
		return service.NewUIDService(uidRepo, cache, logger)
	})
	if err != nil {
		return fmt.Errorf("failed to register uid service: %w", err)
	}

	// 注册UID查询服务
	err = c.RegisterSingleton("user.uid_query_service", func() interface{} {
		uidRepo := c.Get("user.uid_repository").(domain.UIDMappingRepository)
		cache := c.Get("cache").(infrastructure.Cache)
		logger := c.Get("logger").(logging.Logger)
		return service.NewUIDQueryService(uidRepo, cache, logger)
	})
	if err != nil {
		return fmt.Errorf("failed to register uid query service: %w", err)
	}

	// 注册UserProfile仓储 - 暂时注释掉，等待具体实现
	// err = c.RegisterSingleton("user.profile_repository", func() interface{} {
	// 	db := c.Get("database").(*gorm.DB)
	// 	return persistence.NewUserProfileRepository(db)
	// })
	// if err != nil {
	// 	return fmt.Errorf("failed to register user profile repository: %w", err)
	// }

	// 注册用户档案服务 - 暂时注释掉，等待具体实现
	// err = c.RegisterSingleton("user.profile_service", func() interface{} {
	// 	profileRepo := c.Get("user.profile_repository").(domain.UserProfileRepository)
	// 	uow := c.Get("shared.unit_of_work").(infrastructure.UnitOfWork)
	// 	logger := c.Get("logger").(infrastructure.Logger)
	// 	return application.NewUserProfileService(profileRepo, uow, logger)
	// })
	// if err != nil {
	// 	return fmt.Errorf("failed to register user profile service: %w", err)
	// }

	return nil
}

// Boot 启动User上下文服务
func (p *UserServiceProvider) Boot(c container.Container) error {
	// 这里可以添加启动时的初始化逻辑
	// 例如：验证用户数据完整性、初始化默认用户等
	return nil
}
