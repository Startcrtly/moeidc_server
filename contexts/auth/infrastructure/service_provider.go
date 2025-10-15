package infrastructure

import (
	"moeserver/contexts/auth/application"
	rbacApp "moeserver/contexts/rbac/application"
	"moeserver/shared/infrastructure"
)

// AuthServiceProvider Auth上下文服务提供者
type AuthServiceProvider struct {
	container infrastructure.Container
	logger    infrastructure.Logger
}

// NewAuthServiceProvider 创建Auth服务提供者
func NewAuthServiceProvider(container infrastructure.Container, logger infrastructure.Logger) *AuthServiceProvider {
	return &AuthServiceProvider{
		container: container,
		logger:    logger,
	}
}

// RegisterServices 注册服务
func (provider *AuthServiceProvider) RegisterServices() error {
	// 注册Auth到RBAC的防腐层
	provider.container.RegisterSingleton("auth.rbac_acl", func() interface{} {
		rbacService := provider.container.Get("rbac.application_service").(rbacApp.RBACApplicationService)
		cache := provider.container.Get("shared.cache").(infrastructure.Cache)
		
		return NewAuthToRBACACL(rbacService, cache, provider.logger)
	})

	// 注册AuthService（更新构造函数以包含RBAC ACL）
	provider.container.RegisterSingleton("auth.service", func() interface{} {
		sessionRepo := provider.container.Get("auth.session_repository")
		tokenBlacklistRepo := provider.container.Get("auth.token_blacklist_repository")
		jwtService := provider.container.Get("auth.jwt_service").(application.JWTService)
		uow := provider.container.Get("shared.unit_of_work").(infrastructure.UnitOfWork)
		eventBus := provider.container.Get("shared.event_bus").(infrastructure.EventBus)
		cache := provider.container.Get("shared.cache").(infrastructure.Cache)
		rbacACL := provider.container.Get("auth.rbac_acl").(application.RBACPermissionService)

		return application.NewAuthService(
			sessionRepo,
			tokenBlacklistRepo,
			jwtService,
			uow,
			eventBus,
			cache,
			rbacACL,
		)
	})

	provider.logger.Info("Auth services registered successfully")
	return nil
}

// GetServiceName 获取服务提供者名称
func (provider *AuthServiceProvider) GetServiceName() string {
	return "auth"
}

// GetDependencies 获取依赖的服务提供者
func (provider *AuthServiceProvider) GetDependencies() []string {
	return []string{"shared", "rbac"}
}