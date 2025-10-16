package interfaces

import (
	"moeserver/internal/contexts/rbac/application"
	"moeserver/shared/infrastructure"

	"github.com/gin-gonic/gin"
)

// RBACInterfacesServiceProvider RBAC接口层服务提供者
type RBACInterfacesServiceProvider struct {
	logger      infrastructure.Logger
	rbacService application.RBACApplicationService
	routes      *RBACRoutes
	middleware  *PermissionMiddleware
}

// NewRBACInterfacesServiceProvider 创建RBAC接口层服务提供者
func NewRBACInterfacesServiceProvider(
	logger infrastructure.Logger,
	rbacService application.RBACApplicationService,
) *RBACInterfacesServiceProvider {
	routes := NewRBACRoutes(logger, rbacService)
	middleware := NewPermissionMiddleware(rbacService, logger)

	return &RBACInterfacesServiceProvider{
		logger:      logger,
		rbacService: rbacService,
		routes:      routes,
		middleware:  middleware,
	}
}

// RegisterRoutes 注册路由
func (p *RBACInterfacesServiceProvider) RegisterRoutes(router *gin.RouterGroup) {
	p.routes.RegisterRoutes(router)
}

// RegisterPublicRoutes 注册公共路由
func (p *RBACInterfacesServiceProvider) RegisterPublicRoutes(router *gin.RouterGroup) {
	p.routes.RegisterPublicRoutes(router)
}

// GetPermissionMiddleware 获取权限中间件
func (p *RBACInterfacesServiceProvider) GetPermissionMiddleware() *PermissionMiddleware {
	return p.middleware
}

// GetRoutes 获取路由实例
func (p *RBACInterfacesServiceProvider) GetRoutes() *RBACRoutes {
	return p.routes
}

// Shutdown 关闭服务
func (p *RBACInterfacesServiceProvider) Shutdown() error {
	p.logger.Info("RBAC interfaces service provider shutting down")
	return nil
}
