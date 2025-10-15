package interfaces

import (
	"moeserver/contexts/user/application"
	"moeserver/shared/infrastructure"

	"github.com/gin-gonic/gin"
)

// UserInterfaceServiceProvider 用户接口层服务提供者
type UserInterfaceServiceProvider struct {
	logger      infrastructure.Logger
	userService application.UserApplicationService
	userRoutes  *UserRoutes
}

// NewUserInterfaceServiceProvider 创建用户接口层服务提供者
func NewUserInterfaceServiceProvider(
	logger infrastructure.Logger,
	userService application.UserApplicationService,
) *UserInterfaceServiceProvider {
	return &UserInterfaceServiceProvider{
		logger:      logger,
		userService: userService,
		userRoutes:  NewUserRoutes(logger, userService),
	}
}

// RegisterRoutes 注册路由到路由组
func (p *UserInterfaceServiceProvider) RegisterRoutes(router *gin.RouterGroup) {
	p.userRoutes.RegisterRoutes(router)
	
	p.logger.Info("User interface layer initialized successfully",
		infrastructure.NewField("component", "UserInterfaceServiceProvider"))
}

// GetUserHandler 获取用户处理器（用于测试或其他用途）
func (p *UserInterfaceServiceProvider) GetUserHandler() *UserHandler {
	return p.userRoutes.userHandler
}