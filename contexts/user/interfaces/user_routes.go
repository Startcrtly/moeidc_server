package interfaces

import (
	"moeserver/contexts/user/application"
	"moeserver/shared/infrastructure"

	"github.com/gin-gonic/gin"
)

// UserRoutes 用户路由
type UserRoutes struct {
	logger      infrastructure.Logger
	userHandler *UserHandler
}

// NewUserRoutes 创建用户路由
func NewUserRoutes(
	logger infrastructure.Logger,
	userService application.UserApplicationService,
) *UserRoutes {
	return &UserRoutes{
		logger:      logger,
		userHandler: NewUserHandler(logger, userService),
	}
}

// RegisterRoutes 注册路由
func (r *UserRoutes) RegisterRoutes(router *gin.RouterGroup) {
	// 用户管理路由组
	users := router.Group("/users")
	{
		// 基本CRUD操作
		users.POST("", r.userHandler.CreateUser)       // 创建用户
		users.GET("", r.userHandler.ListUsers)         // 获取用户列表
		users.GET("/:id", r.userHandler.GetUser)       // 获取用户信息
		users.PUT("/:id", r.userHandler.UpdateUser)    // 更新用户信息
		users.DELETE("/:id", r.userHandler.DeleteUser) // 删除用户

		// 用户名查询
		users.GET("/username/:username", r.userHandler.GetUserByUsername) // 根据用户名获取用户

		// 密码管理
		users.PUT("/:id/password", r.userHandler.ChangePassword) // 修改密码

		// 用户状态管理
		users.POST("/:id/activate", r.userHandler.ActivateUser)     // 激活用户
		users.POST("/:id/deactivate", r.userHandler.DeactivateUser) // 停用用户

		// 登录记录（内部使用）
		users.POST("/:id/login", r.userHandler.RecordUserLogin) // 记录用户登录
	}

	r.logger.Info("User routes registered successfully",
		infrastructure.NewField("routes_count", 9),
		infrastructure.NewField("base_path", "/users"))
}
