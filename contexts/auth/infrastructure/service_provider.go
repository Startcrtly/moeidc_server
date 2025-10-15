package infrastructure

import (
	"fmt"
	"time"

	"moeserver/contexts/auth/application"
	"moeserver/contexts/auth/domain"
	"moeserver/shared/infrastructure"

	"gorm.io/gorm"
)

// AuthServiceProvider Auth上下文服务提供者
type AuthServiceProvider struct {
	*infrastructure.BaseServiceProvider
}

// NewAuthServiceProvider 创建Auth服务提供者
func NewAuthServiceProvider() *AuthServiceProvider {
	return &AuthServiceProvider{
		BaseServiceProvider: infrastructure.NewBaseServiceProvider("auth", "Authentication context service provider"),
	}
}

// Register 注册Auth上下文相关服务
func (p *AuthServiceProvider) Register(c infrastructure.Container) error {
	// 注册Session仓储
	err := c.RegisterSingleton("auth.session_repository", func(db *gorm.DB) domain.SessionRepository {
		return NewSessionRepository(db)
	})
	if err != nil {
		return fmt.Errorf("failed to register session repository: %w", err)
	}

	// 注册TokenBlacklist仓储
	err = c.RegisterSingleton("auth.token_blacklist_repository", func(cache infrastructure.Cache) domain.TokenBlacklistRepository {
		return NewTokenBlacklistRepository(cache)
	})
	if err != nil {
		return fmt.Errorf("failed to register token blacklist repository: %w", err)
	}

	// 注册JWT服务
	err = c.RegisterSingleton("auth.jwt_service", func() application.JWTService {
		// 使用默认配置，实际应用中应该从配置文件读取
		secretKey := "your-secret-key-here" // 应该从配置中读取
		issuer := "moeserver"
		tokenDuration := 24 * time.Hour
		return NewJWTService(secretKey, issuer, tokenDuration)
	})
	if err != nil {
		return fmt.Errorf("failed to register JWT service: %w", err)
	}

	// 注册认证应用服务
	err = c.RegisterSingleton("auth.auth_service", func(
		sessionRepo domain.SessionRepository,
		tokenBlacklistRepo domain.TokenBlacklistRepository,
		jwtService application.JWTService,
		uow infrastructure.UnitOfWork,
		eventBus infrastructure.EventBus,
		cache infrastructure.Cache,
	) *application.AuthService {
		return application.NewAuthService(sessionRepo, tokenBlacklistRepo, jwtService, uow, eventBus, cache)
	})
	if err != nil {
		return fmt.Errorf("failed to register auth service: %w", err)
	}

	// 注册会话管理服务
	err = c.RegisterSingleton("auth.session_service", func(
		sessionRepo domain.SessionRepository,
		uow infrastructure.UnitOfWork,
		eventBus infrastructure.EventBus,
	) *application.SessionService {
		return application.NewSessionService(sessionRepo, uow, eventBus)
	})
	if err != nil {
		return fmt.Errorf("failed to register session service: %w", err)
	}

	return nil
}

// Boot 启动Auth上下文服务
func (p *AuthServiceProvider) Boot(c infrastructure.Container) error {
	// 这里可以添加启动时的初始化逻辑
	// 例如：验证JWT密钥配置、初始化会话清理任务等
	return nil
}
