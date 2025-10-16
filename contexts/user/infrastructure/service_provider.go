package infrastructure

import (
	"fmt"

	"moeserver/contexts/user/domain"
	"moeserver/internal/infrastructure/container"
	"moeserver/shared/infrastructure"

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
	// 注册User仓储
	err := c.RegisterSingleton("user.user_repository", func(db *gorm.DB, cache infrastructure.Cache) domain.UserRepository {
		return NewUserRepository(db, cache)
	})
	if err != nil {
		return fmt.Errorf("failed to register user repository: %w", err)
	}

	// 注册UserProfile仓储 - 暂时注释掉，等待具体实现
	// err = c.RegisterSingleton("user.profile_repository", func(db *gorm.DB) domain.UserProfileRepository {
	// 	return persistence.NewUserProfileRepository(db)
	// })
	// if err != nil {
	// 	return fmt.Errorf("failed to register user profile repository: %w", err)
	// }

	// 注册用户管理应用服务 - 暂时注释掉，等待具体实现
	// err = c.RegisterSingleton("user.user_service", func(
	// 	userRepo domain.UserRepository,
	// 	eventBus infrastructure.EventBus,
	// 	passwordHasher application.PasswordHasher,
	// ) *application.UserService {
	// 	return application.NewUserService(userRepo, eventBus, passwordHasher)
	// })
	// if err != nil {
	// 	return fmt.Errorf("failed to register user service: %w", err)
	// }

	// 注册用户档案服务 - 暂时注释掉，等待具体实现
	// err = c.RegisterSingleton("user.profile_service", func(
	// 	profileRepo domain.UserProfileRepository,
	// 	uow infrastructure.UnitOfWork,
	// 	logger infrastructure.Logger,
	// ) application.UserProfileService {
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
