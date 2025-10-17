package interfaces

import (
	"moeserver/internal/contexts/user/application"
	"moeserver/internal/contexts/user/application/service"
	"moeserver/shared/infrastructure/logging"

	"github.com/gin-gonic/gin"
)

// ServiceProvider 简单的服务提供者结构体，用于路由注册
type ServiceProvider struct{}

// NewServiceProvider 创建服务提供者
func NewServiceProvider() *ServiceProvider {
	return &ServiceProvider{}
}

// UserInterfaceServiceProvider 用户接口层服务提供者
type UserInterfaceServiceProvider struct {
	logger          logging.Logger
	userService     application.UserApplicationService
	uidService      *service.UIDService
	uidQueryService *service.UIDQueryService
	userRoutes      *UserRoutes
	uidHandler      *UIDHandler
}

// NewUserInterfaceServiceProvider 创建用户接口层服务提供者
func NewUserInterfaceServiceProvider(
	logger logging.Logger,
	userService application.UserApplicationService,
	uidService *service.UIDService,
	uidQueryService *service.UIDQueryService,
) *UserInterfaceServiceProvider {
	uidHandler := NewUIDHandler(uidService, uidQueryService, logger)

	return &UserInterfaceServiceProvider{
		logger:          logger,
		userService:     userService,
		uidService:      uidService,
		uidQueryService: uidQueryService,
		userRoutes:      NewUserRoutes(logger, userService),
		uidHandler:      uidHandler,
	}
}

// RegisterRoutes 注册路由到路由组
func (p *UserInterfaceServiceProvider) RegisterRoutes(router *gin.RouterGroup) {
	p.userRoutes.RegisterRoutes(router)

	// 注册UID相关路由
	serviceProvider := &ServiceProvider{}
	serviceProvider.RegisterUIDRoutes(router, p.uidHandler)

	p.logger.Info("User interface layer initialized successfully",
		logging.NewField("component", "UserInterfaceServiceProvider"))
}

// RegisterPublicRoutes 注册公开路由
func (p *UserInterfaceServiceProvider) RegisterPublicRoutes(router *gin.RouterGroup) {
	serviceProvider := &ServiceProvider{}
	serviceProvider.RegisterPublicUIDRoutes(router, p.uidHandler)
}

// RegisterAdminRoutes 注册管理员路由
func (p *UserInterfaceServiceProvider) RegisterAdminRoutes(router *gin.RouterGroup) {
	serviceProvider := &ServiceProvider{}
	serviceProvider.RegisterAdminUIDRoutes(router, p.uidHandler)
}

// GetUserHandler 获取用户处理器（用于测试或其他用途）
func (p *UserInterfaceServiceProvider) GetUserHandler() *UserHandler {
	return p.userRoutes.userHandler
}

// GetUIDHandler 获取UID处理器（用于测试或其他用途）
func (p *UserInterfaceServiceProvider) GetUIDHandler() *UIDHandler {
	return p.uidHandler
}
