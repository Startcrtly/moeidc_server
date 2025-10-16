package interfaces

import (
	"moeserver/shared/infrastructure/logging"
	"moeserver/shared/infrastructure/totp"

	"github.com/gin-gonic/gin"
)

// TOTPMonitoringRoutes TOTP监控路由
type TOTPMonitoringRoutes struct {
	handler *TOTPMonitoringHandler
}

// NewTOTPMonitoringRoutes 创建TOTP监控路由
func NewTOTPMonitoringRoutes(totpService totp.TOTPService, logger logging.Logger) *TOTPMonitoringRoutes {
	return &TOTPMonitoringRoutes{
		handler: NewTOTPMonitoringHandler(totpService, logger),
	}
}

// RegisterRoutes 注册监控路由
func (r *TOTPMonitoringRoutes) RegisterRoutes(router *gin.RouterGroup) {
	// Prometheus指标端点
	router.GET("/metrics", r.handler.GetMetrics)
	
	// TOTP监控端点
	monitoring := router.Group("/totp/monitoring")
	{
		// 基础统计
		monitoring.GET("/stats/runtime", r.handler.GetRuntimeStats)
		monitoring.GET("/stats/usage", r.handler.GetUsageStats)
		monitoring.GET("/stats/detailed", r.handler.GetDetailedUsageStats)
		monitoring.GET("/stats/success-rate", r.handler.GetSuccessRateMetrics)
		
		// 安全监控
		monitoring.GET("/security/report", r.handler.GetSecurityReport)
		monitoring.GET("/health", r.handler.GetHealthStatus)
		monitoring.GET("/snapshot", r.handler.GetMetricsSnapshot)
		
		// 管理员功能
		admin := monitoring.Group("/admin")
		{
			admin.POST("/stats/reset", r.handler.ResetStats)
			admin.GET("/alerts/rules", r.handler.GetAlertRules)
		}
	}
}

// RegisterPrometheusRoute 注册Prometheus指标路由（独立端点）
func (r *TOTPMonitoringRoutes) RegisterPrometheusRoute(router *gin.Engine) {
	// 标准Prometheus指标端点
	router.GET("/metrics", r.handler.GetMetrics)
}