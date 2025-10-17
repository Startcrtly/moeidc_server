package interfaces

import (
	"github.com/gin-gonic/gin"
)

// RegisterUIDRoutes 注册UID相关路由
func (sp *ServiceProvider) RegisterUIDRoutes(router *gin.RouterGroup, uidHandler *UIDHandler) {
	// UID管理路由组
	uidGroup := router.Group("/uid")
	{
		// 基础查询路由
		uidGroup.GET("/uuid/:uid", uidHandler.GetUUIDByUID)           // 通过UID获取UUID
		uidGroup.GET("/:uuid", uidHandler.GetUIDByUUID)               // 通过UUID获取UID
		uidGroup.GET("/:uid/validate", uidHandler.ValidateUID)        // 验证UID是否存在
		uidGroup.GET("/:uid/mapping", uidHandler.GetMappingDetails)   // 获取映射详细信息
		
		// 生成路由
		uidGroup.POST("/generate", uidHandler.GenerateUID)            // 生成UID
		uidGroup.POST("/batch-generate", uidHandler.BatchGenerateUIDs) // 批量生成UID
		
		// 批量查询路由
		uidGroup.POST("/batch-lookup", uidHandler.BatchLookupUIDs)    // 批量查询
		
		// 搜索和统计路由
		uidGroup.GET("/search", uidHandler.SearchUIDs)                // 搜索UID
		uidGroup.GET("/stats", uidHandler.GetUIDStats)                // 获取统计信息
	}
}

// RegisterPublicUIDRoutes 注册公开的UID路由（不需要认证）
func (sp *ServiceProvider) RegisterPublicUIDRoutes(router *gin.RouterGroup, uidHandler *UIDHandler) {
	// 公开的UID查询路由（只读操作）
	publicUIDGroup := router.Group("/public/uid")
	{
		publicUIDGroup.GET("/uuid/:uid", uidHandler.GetUUIDByUID)     // 通过UID获取UUID
		publicUIDGroup.GET("/:uuid", uidHandler.GetUIDByUUID)         // 通过UUID获取UID
		publicUIDGroup.GET("/:uid/validate", uidHandler.ValidateUID)  // 验证UID是否存在
	}
}

// RegisterAdminUIDRoutes 注册管理员UID路由（需要管理员权限）
func (sp *ServiceProvider) RegisterAdminUIDRoutes(router *gin.RouterGroup, uidHandler *UIDHandler) {
	// 管理员UID路由组
	adminUIDGroup := router.Group("/admin/uid")
	{
		// 批量操作（管理员专用）
		adminUIDGroup.POST("/batch-generate", uidHandler.BatchGenerateUIDs) // 批量生成UID
		adminUIDGroup.POST("/batch-lookup", uidHandler.BatchLookupUIDs)     // 批量查询
		
		// 统计和搜索（管理员专用）
		adminUIDGroup.GET("/stats", uidHandler.GetUIDStats)                 // 获取统计信息
		adminUIDGroup.GET("/search", uidHandler.SearchUIDs)                 // 搜索UID
		adminUIDGroup.GET("/:uid/mapping", uidHandler.GetMappingDetails)    // 获取映射详细信息
	}
}