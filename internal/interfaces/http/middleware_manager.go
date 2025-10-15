package http

import (
	"moeserver/internal/application"
	"moeserver/internal/domain"
	"moeserver/internal/infrastructure/logging"

	"github.com/gin-gonic/gin"
)

// MiddlewareConfig 中间件配置
type MiddlewareConfig struct {
	// CORS配置
	CORS *CORSConfig

	// 限流配置
	RateLimit *RateLimitConfig

	// 认证配置
	Auth *AuthConfig

	// JWT权限配置
	JWTPermission *JWTPermissionConfig

	// 权限配置
	Permission *PermissionMiddlewareConfig

	// 集成权限配置
	IntegratedPermission *IntegratedPermissionConfig

	// 启用的中间件
	EnableCORS                 bool
	EnableRateLimit            bool
	EnableAuth                 bool
	EnableJWTAuth              bool
	EnablePermissions          bool
	EnableIntegratedPermission bool
}

// DefaultMiddlewareConfig 默认中间件配置
func DefaultMiddlewareConfig() *MiddlewareConfig {
	return &MiddlewareConfig{
		CORS:                 DefaultCORSConfig(),
		RateLimit:            DefaultRateLimitConfig(),
		Auth:                 DefaultAuthConfig(),
		JWTPermission:        DefaultJWTPermissionConfig(),
		Permission:           DefaultPermissionMiddlewareConfig(),
		IntegratedPermission: DefaultIntegratedPermissionConfig(),

		EnableCORS:                 true,
		EnableRateLimit:            true,
		EnableAuth:                 true, // 默认不启用认证，需要手动启用
		EnableJWTAuth:              true, // 默认不启用JWT认证，需要手动启用
		EnablePermissions:          true, // 默认不启用权限验证，需要手动启用
		EnableIntegratedPermission: true,  // 默认启用集成权限验证
	}
}

// MiddlewareManager 中间件管理器
type MiddlewareManager struct {
	logger logging.Logger

	// 中间件实例
	cors                 *CORSMiddleware
	rateLimit            *RateLimitMiddleware
	auth                 *AuthMiddleware
	jwtPermission        *JWTPermissionMiddleware
	permission           *PermissionMiddleware
	integratedPermission *IntegratedPermissionMiddleware
	sessionStore         SessionStore
	authService          application.AuthorizationService
}

// NewMiddlewareManager 创建中间件管理器
func NewMiddlewareManager(config *MiddlewareConfig, logger logging.Logger, authService application.AuthorizationService, sessionRepo domain.SessionRepository, userRepo domain.UserRepository) *MiddlewareManager {
	if config == nil {
		config = DefaultMiddlewareConfig()
	}

	manager := &MiddlewareManager{
		logger:      logger,
		authService: authService,
	}

	// 初始化会话存储 - 使用数据库会话存储
	manager.sessionStore = NewDatabaseSessionStore(sessionRepo, userRepo, logger)

	// 初始化中间件
	if config.EnableCORS {
		manager.cors = NewCORSMiddleware(config.CORS)
	}

	if config.EnableRateLimit {
		manager.rateLimit = NewRateLimitMiddleware(config.RateLimit, logger)
	}

	if config.EnableAuth {
		manager.auth = NewAuthMiddleware(config.Auth, manager.sessionStore, logger)
	}

	if config.EnableJWTAuth && authService != nil {
		manager.jwtPermission = NewJWTPermissionMiddleware(config.JWTPermission, authService, logger)
	}

	if config.EnablePermissions && authService != nil {
		manager.permission = NewPermissionMiddleware(authService, logger)
	}

	if config.EnableIntegratedPermission && authService != nil && manager.auth != nil {
		manager.integratedPermission = NewIntegratedPermissionMiddleware(authService, manager.auth, logger, config.IntegratedPermission)
	}

	return manager
}

// SetupGlobalMiddlewares 设置全局中间件
func (m *MiddlewareManager) SetupGlobalMiddlewares(engine *gin.Engine) {
	// CORS中间件应该最先注册
	if m.cors != nil {
		engine.Use(m.cors.Handler())
	}

	// 限流中间件
	if m.rateLimit != nil {
		engine.Use(m.rateLimit.Handler())
	}
}

// SetupAuthMiddlewares 设置认证中间件
func (m *MiddlewareManager) SetupAuthMiddlewares(group *gin.RouterGroup) {
	if m.auth != nil {
		group.Use(m.auth.RequireAuth())
	}
}

// GetCORSMiddleware 获取CORS中间件
func (m *MiddlewareManager) GetCORSMiddleware() gin.HandlerFunc {
	if m.cors != nil {
		return m.cors.Handler()
	}
	return nil
}

// GetRateLimitMiddleware 获取限流中间件
func (m *MiddlewareManager) GetRateLimitMiddleware() gin.HandlerFunc {
	if m.rateLimit != nil {
		return m.rateLimit.Handler()
	}
	return nil
}

// GetAuthMiddleware 获取认证中间件
func (m *MiddlewareManager) GetAuthMiddleware() gin.HandlerFunc {
	if m.auth != nil {
		return m.auth.RequireAuth()
	}
	return nil
}

// GetRoleMiddleware 获取角色中间件
func (m *MiddlewareManager) GetRoleMiddleware(roles ...string) gin.HandlerFunc {
	if m.auth != nil {
		return m.auth.RequireRole(roles...)
	}
	return nil
}

// GetOptionalAuthMiddleware 获取可选认证中间件
func (m *MiddlewareManager) GetOptionalAuthMiddleware() gin.HandlerFunc {
	if m.auth != nil {
		return m.auth.OptionalAuth()
	}
	return nil
}

// GetAuthManager 获取认证管理器
func (m *MiddlewareManager) GetAuthManager() *AuthMiddleware {
	return m.auth
}

// GetSessionStore 获取会话存储
func (m *MiddlewareManager) GetSessionStore() SessionStore {
	return m.sessionStore
}

// GetJWTPermissionMiddleware 获取JWT权限中间件
func (m *MiddlewareManager) GetJWTPermissionMiddleware() *JWTPermissionMiddleware {
	return m.jwtPermission
}

// GetPermissionMiddleware 获取权限中间件
func (m *MiddlewareManager) GetPermissionMiddleware() *PermissionMiddleware {
	return m.permission
}

// GetJWTAuthMiddleware 获取JWT认证中间件
func (m *MiddlewareManager) GetJWTAuthMiddleware() gin.HandlerFunc {
	if m.jwtPermission != nil {
		return m.jwtPermission.RequireJWTAuth()
	}
	return nil
}

// GetJWTPermissionMiddlewareFunc 获取JWT权限验证中间件函数
func (m *MiddlewareManager) GetJWTPermissionMiddlewareFunc(permission string) gin.HandlerFunc {
	if m.jwtPermission != nil {
		return m.jwtPermission.RequireJWTPermission(permission)
	}
	return nil
}

// GetPermissionMiddlewareFunc 获取权限验证中间件函数
func (m *MiddlewareManager) GetPermissionMiddlewareFunc(permission string) gin.HandlerFunc {
	if m.permission != nil {
		return m.permission.RequirePermission(permission)
	}
	return nil
}

// GetAnyPermissionMiddleware 获取任意权限验证中间件
func (m *MiddlewareManager) GetAnyPermissionMiddleware(permissions ...string) gin.HandlerFunc {
	if m.permission != nil {
		return m.permission.RequireAnyPermission(permissions...)
	}
	return nil
}

// GetAllPermissionsMiddleware 获取所有权限验证中间件
func (m *MiddlewareManager) GetAllPermissionsMiddleware(permissions ...string) gin.HandlerFunc {
	if m.permission != nil {
		return m.permission.RequireAllPermissions(permissions...)
	}
	return nil
}

// GetAPIAccessMiddleware 获取API访问权限中间件
func (m *MiddlewareManager) GetAPIAccessMiddleware(resource, action string) gin.HandlerFunc {
	if m.permission != nil {
		return m.permission.RequireAPIAccess(resource, action)
	}
	return nil
}

// GetIntegratedPermissionMiddleware 获取集成权限中间件
func (m *MiddlewareManager) GetIntegratedPermissionMiddleware() *IntegratedPermissionMiddleware {
	return m.integratedPermission
}

// GetIntegratedPermissionMiddlewareFunc 获取集成权限验证中间件函数
func (m *MiddlewareManager) GetIntegratedPermissionMiddlewareFunc(permission string) gin.HandlerFunc {
	if m.integratedPermission != nil {
		return m.integratedPermission.RequirePermission(permission)
	}
	return nil
}

// GetIntegratedAnyPermissionMiddleware 获取集成任意权限验证中间件
func (m *MiddlewareManager) GetIntegratedAnyPermissionMiddleware(permissions ...string) gin.HandlerFunc {
	if m.integratedPermission != nil {
		return m.integratedPermission.RequireAnyPermission(permissions...)
	}
	return nil
}

// GetIntegratedAllPermissionsMiddleware 获取集成所有权限验证中间件
func (m *MiddlewareManager) GetIntegratedAllPermissionsMiddleware(permissions ...string) gin.HandlerFunc {
	if m.integratedPermission != nil {
		return m.integratedPermission.RequireAllPermissions(permissions...)
	}
	return nil
}

// GetIntegratedAPIAccessMiddleware 获取集成API访问权限中间件
func (m *MiddlewareManager) GetIntegratedAPIAccessMiddleware(resource, action string) gin.HandlerFunc {
	if m.integratedPermission != nil {
		return m.integratedPermission.RequireAPIAccess(resource, action)
	}
	return nil
}

// GetUserContextEnhancementMiddleware 获取用户上下文增强中间件
func (m *MiddlewareManager) GetUserContextEnhancementMiddleware() gin.HandlerFunc {
	if m.integratedPermission != nil {
		return m.integratedPermission.EnhanceUserContext()
	}
	return nil
}

// CreateCustomRateLimitMiddleware 创建自定义限流中间件
func (m *MiddlewareManager) CreateCustomRateLimitMiddleware(config *RateLimitConfig) gin.HandlerFunc {
	middleware := NewRateLimitMiddleware(config, m.logger)
	return middleware.Handler()
}

// MiddlewareChain 中间件链
type MiddlewareChain struct {
	middlewares []gin.HandlerFunc
}

// NewMiddlewareChain 创建中间件链
func NewMiddlewareChain() *MiddlewareChain {
	return &MiddlewareChain{
		middlewares: make([]gin.HandlerFunc, 0),
	}
}

// Add 添加中间件
func (c *MiddlewareChain) Add(middleware gin.HandlerFunc) *MiddlewareChain {
	if middleware != nil {
		c.middlewares = append(c.middlewares, middleware)
	}
	return c
}

// Build 构建中间件链
func (c *MiddlewareChain) Build() []gin.HandlerFunc {
	return c.middlewares
}

// Apply 应用中间件链到路由组
func (c *MiddlewareChain) Apply(group *gin.RouterGroup) {
	for _, middleware := range c.middlewares {
		group.Use(middleware)
	}
}

// CreateAPIMiddlewareChain 创建API中间件链
func (m *MiddlewareManager) CreateAPIMiddlewareChain() *MiddlewareChain {
	chain := NewMiddlewareChain()

	// 添加基础中间件
	if m.cors != nil {
		chain.Add(m.cors.Handler())
	}

	if m.rateLimit != nil {
		chain.Add(m.rateLimit.Handler())
	}

	return chain
}

// CreateAuthAPIMiddlewareChain 创建需要认证的API中间件链
func (m *MiddlewareManager) CreateAuthAPIMiddlewareChain() *MiddlewareChain {
	chain := m.CreateAPIMiddlewareChain()

	// 添加认证中间件
	if m.auth != nil {
		chain.Add(m.auth.RequireAuth())
	}

	return chain
}

// CreateAdminAPIMiddlewareChain 创建管理员API中间件链
func (m *MiddlewareManager) CreateAdminAPIMiddlewareChain() *MiddlewareChain {
	chain := m.CreateAuthAPIMiddlewareChain()

	// 添加管理员角色检查
	if m.auth != nil {
		chain.Add(m.auth.RequireRole("Manager (管理员)"))
	}

	return chain
}

// CreateJWTAPIMiddlewareChain 创建JWT API中间件链
func (m *MiddlewareManager) CreateJWTAPIMiddlewareChain() *MiddlewareChain {
	chain := m.CreateAPIMiddlewareChain()

	// 添加JWT认证中间件
	if m.jwtPermission != nil {
		chain.Add(m.jwtPermission.RequireJWTAuth())
	}

	return chain
}

// CreatePermissionAPIMiddlewareChain 创建权限API中间件链
func (m *MiddlewareManager) CreatePermissionAPIMiddlewareChain(permissions ...string) *MiddlewareChain {
	chain := m.CreateJWTAPIMiddlewareChain()

	// 添加权限验证中间件
	if m.permission != nil && len(permissions) > 0 {
		chain.Add(m.permission.RequireAnyPermission(permissions...))
	}

	return chain
}

// CreateIntegratedAuthAPIMiddlewareChain 创建集成认证API中间件链
func (m *MiddlewareManager) CreateIntegratedAuthAPIMiddlewareChain() *MiddlewareChain {
	chain := m.CreateAPIMiddlewareChain()

	// 添加现有的认证中间件
	if m.auth != nil {
		chain.Add(m.auth.RequireAuth())
	}

	// 添加用户上下文增强中间件
	if m.integratedPermission != nil {
		chain.Add(m.integratedPermission.EnhanceUserContext())
	}

	return chain
}

// CreateIntegratedPermissionAPIMiddlewareChain 创建集成权限API中间件链
func (m *MiddlewareManager) CreateIntegratedPermissionAPIMiddlewareChain(permissions ...string) *MiddlewareChain {
	chain := m.CreateIntegratedAuthAPIMiddlewareChain()

	// 添加集成权限验证中间件
	if m.integratedPermission != nil && len(permissions) > 0 {
		chain.Add(m.integratedPermission.RequireAnyPermission(permissions...))
	}

	return chain
}

// Close 关闭中间件管理器
func (m *MiddlewareManager) Close() {
	if m.rateLimit != nil {
		m.rateLimit.Close()
	}

	if store, ok := m.sessionStore.(*MemorySessionStore); ok {
		store.Close()
	}
}
