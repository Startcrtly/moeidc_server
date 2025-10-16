package infrastructure

import (
	"fmt"

	"moeserver/internal/contexts/auth/application"
	"moeserver/internal/contexts/auth/domain"
	"moeserver/internal/contexts/auth/interfaces"
	rbacApp "moeserver/internal/contexts/rbac/application"
	userApp "moeserver/internal/contexts/user/application"
	userDomain "moeserver/internal/contexts/user/domain"
	"moeserver/shared/infrastructure"
	aclInfra "moeserver/shared/infrastructure/acl"
	"moeserver/shared/infrastructure/config"
	"moeserver/shared/infrastructure/container"
	"moeserver/shared/infrastructure/events"
	"moeserver/shared/infrastructure/persistence"
	"moeserver/shared/infrastructure/totp"

	"gorm.io/gorm"
)

// AuthServiceProvider Auth上下文服务提供者
type AuthServiceProvider struct {
	container container.Container
	logger    aclInfra.Logger
}

// NewAuthServiceProvider 创建Auth服务提供者
func NewAuthServiceProvider(cont container.Container, logger aclInfra.Logger) *AuthServiceProvider {
	return &AuthServiceProvider{
		container: cont,
		logger:    logger,
	}
}

// RegisterServices 注册服务
func (provider *AuthServiceProvider) RegisterServices() error {
	// 首先注册TOTP服务提供者
	totpProvider := NewTOTPServiceProvider(provider.container, provider.logger)
	if err := totpProvider.RegisterServices(); err != nil {
		return fmt.Errorf("failed to register TOTP services: %w", err)
	}

	// 注册会话仓储
	err := provider.container.RegisterSingleton("auth.session_repository", func() interface{} {
		db := provider.container.Get("database").(*gorm.DB)
		return NewSessionRepository(db)
	})
	if err != nil {
		return fmt.Errorf("failed to register session repository: %w", err)
	}

	// 注册双因子认证会话仓储
	err = provider.container.RegisterSingleton("auth.two_factor_session_repository", func() interface{} {
		db := provider.container.Get("database").(*gorm.DB)
		return NewTwoFactorSessionRepository(db)
	})
	if err != nil {
		return fmt.Errorf("failed to register two factor session repository: %w", err)
	}

	// 注册令牌黑名单仓储
	err = provider.container.RegisterSingleton("auth.token_blacklist_repository", func() interface{} {
		db := provider.container.Get("database").(*gorm.DB)
		logger := provider.container.Get("shared.logger").(aclInfra.Logger)
		return NewTokenBlacklistRepository(db, logger)
	})
	if err != nil {
		return fmt.Errorf("failed to register token blacklist repository: %w", err)
	}

	// 注册JWT服务
	err = provider.container.RegisterSingleton("auth.jwt_service", func() interface{} {
		configManager := provider.container.Get("shared.config").(*config.Manager)
		logger := provider.container.Get("shared.logger").(aclInfra.Logger)

		// 从配置中获取JWT参数
		secretKey := configManager.GetString("security.jwtsecret")
		issuer := configManager.GetString("security.jwtissuer")
		tokenDuration := configManager.GetDuration("security.jwtexpiration")

		return NewJWTService(secretKey, issuer, tokenDuration, logger)
	})
	if err != nil {
		return fmt.Errorf("failed to register JWT service: %w", err)
	}

	// 注册RBAC权限服务（防腐层）
	err = provider.container.RegisterSingleton("auth.rbac_permission_service", func() interface{} {
		// 尝试获取RBAC应用服务
		var rbacAppService rbacApp.RBACApplicationService
		if provider.container.IsRegistered("rbac.application_service") {
			rbacAppService = provider.container.Get("rbac.application_service").(rbacApp.RBACApplicationService)
		}

		// 使用新的适配器
		return NewRBACPermissionAdapter(rbacAppService)
	})
	if err != nil {
		return fmt.Errorf("failed to register RBAC permission service: %w", err)
	}

	// 注册用户认证服务
	err = provider.container.RegisterSingleton("auth.user_authentication_service", func() interface{} {
		userRepo := provider.container.Get("user.user_repository").(userDomain.UserRepository)
		passwordHasher := provider.container.Get("user.password_hasher").(userApp.PasswordHasher)
		logger := provider.container.Get("shared.logger").(aclInfra.Logger)
		return application.NewUserAuthenticationService(userRepo, passwordHasher, logger)
	})
	if err != nil {
		return fmt.Errorf("failed to register user authentication service: %w", err)
	}

	// 注册TOTP认证服务
	err = provider.container.RegisterSingleton("auth.totp_auth_service", func() interface{} {
		totpService := provider.container.Get("shared.totp_service").(totp.TOTPService)
		twoFactorSessionRepo := provider.container.Get("auth.two_factor_session_repository").(domain.TwoFactorSessionRepository)
		uow := provider.container.Get("shared.unit_of_work").(persistence.UnitOfWork)
		eventBus := provider.container.Get("event_bus").(events.EventBus)
		rbacACL := provider.container.Get("auth.rbac_permission_service").(application.RBACPermissionService)
		totpPolicyService := provider.container.Get("rbac.totp_policy_service").(rbacApp.TOTPPolicyService)

		return application.NewTOTPAuthService(
			totpService,
			twoFactorSessionRepo,
			uow,
			eventBus,
			rbacACL,
			totpPolicyService,
		)
	})
	if err != nil {
		return fmt.Errorf("failed to register TOTP auth service: %w", err)
	}

	// 注册认证服务
	err = provider.container.RegisterSingleton("auth.auth_service", func() interface{} {
		sessionRepo := provider.container.Get("auth.session_repository").(domain.SessionRepository)
		twoFactorSessionRepo := provider.container.Get("auth.two_factor_session_repository").(domain.TwoFactorSessionRepository)
		tokenBlacklistRepo := provider.container.Get("auth.token_blacklist_repository").(domain.TokenBlacklistRepository)
		jwtService := provider.container.Get("auth.jwt_service").(application.JWTService)
		totpAuthService := provider.container.Get("auth.totp_auth_service").(*application.TOTPAuthService)
		uow := provider.container.Get("shared.unit_of_work").(persistence.UnitOfWork)
		eventBus := provider.container.Get("event_bus").(events.EventBus)
		cache := provider.container.Get("cache").(infrastructure.Cache)
		rbacACL := provider.container.Get("auth.rbac_permission_service").(application.RBACPermissionService)
		userAuthService := provider.container.Get("auth.user_authentication_service").(application.UserAuthenticationService)
		totpPolicyService := provider.container.Get("rbac.totp_policy_service").(rbacApp.TOTPPolicyService)

		return application.NewAuthService(
			sessionRepo,
			twoFactorSessionRepo,
			tokenBlacklistRepo,
			jwtService,
			totpAuthService,
			uow,
			eventBus,
			cache,
			rbacACL,
			userAuthService,
			totpPolicyService,
		)
	})
	if err != nil {
		return fmt.Errorf("failed to register auth service: %w", err)
	}

	// 注册RBAC权限检查器（用于接口层）
	err = provider.container.RegisterSingleton("auth.rbac_permission_helper", func() interface{} {
		rbacService := provider.container.Get("auth.rbac_permission_service").(application.RBACPermissionService)
		return interfaces.NewRBACPermissionHelper(rbacService)
	})
	if err != nil {
		return fmt.Errorf("failed to register RBAC permission helper: %w", err)
	}

	provider.logger.Info("Auth services registered successfully")
	return nil
}

// GetServiceName 获取服务提供者名称
func (provider *AuthServiceProvider) GetServiceName() string {
	return "auth"
}

// GetDependencies 获取依赖的服务提供者
func (provider *AuthServiceProvider) GetDependencies() []string {
	return []string{"shared", "rbac", "cache"}
}

// Boot 启动服务
func (provider *AuthServiceProvider) Boot() error {
	// 启动TOTP服务提供者
	totpProvider := NewTOTPServiceProvider(provider.container, provider.logger)
	if err := totpProvider.Boot(); err != nil {
		return fmt.Errorf("failed to boot TOTP services: %w", err)
	}

	provider.logger.Info("Auth service provider booted successfully")
	return nil
}
