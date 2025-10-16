package interfaces

import (
	"net/http"
	"strconv"
	"time"

	"moeserver/shared/infrastructure/logging"
	"moeserver/shared/infrastructure/totp"

	"github.com/gin-gonic/gin"
)

// TOTPMonitoringHandler TOTP监控处理器
type TOTPMonitoringHandler struct {
	totpService totp.TOTPService
	logger      logging.Logger
}

// NewTOTPMonitoringHandler 创建TOTP监控处理器
func NewTOTPMonitoringHandler(totpService totp.TOTPService, logger logging.Logger) *TOTPMonitoringHandler {
	return &TOTPMonitoringHandler{
		totpService: totpService,
		logger:      logger,
	}
}

// GetMetrics 获取Prometheus格式的指标
func (h *TOTPMonitoringHandler) GetMetrics(c *gin.Context) {
	ctx := c.Request.Context()

	metrics, err := h.totpService.GetMonitoringService().GetPrometheusMetrics(ctx)
	if err != nil {
		h.logger.Error("Failed to get Prometheus metrics", 
			logging.NewField("error", err.Error()))
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to get metrics",
		})
		return
	}

	c.Header("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	c.String(http.StatusOK, metrics)
}

// GetRuntimeStats 获取运行时统计
func (h *TOTPMonitoringHandler) GetRuntimeStats(c *gin.Context) {
	stats := h.totpService.GetMonitoringService().GetRuntimeStats()
	c.JSON(http.StatusOK, stats)
}

// GetUsageStats 获取使用统计
func (h *TOTPMonitoringHandler) GetUsageStats(c *gin.Context) {
	ctx := c.Request.Context()
	
	// 获取查询参数
	daysStr := c.DefaultQuery("days", "7")
	days, err := strconv.Atoi(daysStr)
	if err != nil || days <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Invalid days parameter",
		})
		return
	}

	stats, err := h.totpService.GetMonitoringService().GetTOTPUsageStats(ctx, days)
	if err != nil {
		h.logger.Error("Failed to get usage stats", 
			logging.NewField("error", err.Error()),
			logging.NewField("days", days))
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to get usage statistics",
		})
		return
	}

	c.JSON(http.StatusOK, stats)
}

// GetSuccessRateMetrics 获取成功率指标
func (h *TOTPMonitoringHandler) GetSuccessRateMetrics(c *gin.Context) {
	ctx := c.Request.Context()
	
	// 获取时间范围参数
	hoursStr := c.DefaultQuery("hours", "24")
	hours, err := strconv.Atoi(hoursStr)
	if err != nil || hours <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Invalid hours parameter",
		})
		return
	}

	timeRange := time.Duration(hours) * time.Hour
	metrics, err := h.totpService.GetMonitoringService().GetSuccessRateMetrics(ctx, timeRange)
	if err != nil {
		h.logger.Error("Failed to get success rate metrics", 
			logging.NewField("error", err.Error()),
			logging.NewField("hours", hours))
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to get success rate metrics",
		})
		return
	}

	c.JSON(http.StatusOK, metrics)
}

// GetSecurityReport 获取安全报告
func (h *TOTPMonitoringHandler) GetSecurityReport(c *gin.Context) {
	ctx := c.Request.Context()
	
	// 获取时间范围参数
	hoursStr := c.DefaultQuery("hours", "24")
	hours, err := strconv.Atoi(hoursStr)
	if err != nil || hours <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Invalid hours parameter",
		})
		return
	}

	timeRange := time.Duration(hours) * time.Hour
	report, err := h.totpService.GetMonitoringService().GenerateSecurityReport(ctx, timeRange)
	if err != nil {
		h.logger.Error("Failed to generate security report", 
			logging.NewField("error", err.Error()),
			logging.NewField("hours", hours))
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to generate security report",
		})
		return
	}

	c.JSON(http.StatusOK, report)
}

// GetDetailedUsageStats 获取详细使用统计
func (h *TOTPMonitoringHandler) GetDetailedUsageStats(c *gin.Context) {
	ctx := c.Request.Context()
	
	// 获取时间范围参数
	hoursStr := c.DefaultQuery("hours", "24")
	hours, err := strconv.Atoi(hoursStr)
	if err != nil || hours <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Invalid hours parameter",
		})
		return
	}

	timeRange := time.Duration(hours) * time.Hour
	stats, err := h.totpService.GetMonitoringService().GetDetailedUsageStats(ctx, timeRange)
	if err != nil {
		h.logger.Error("Failed to get detailed usage stats", 
			logging.NewField("error", err.Error()),
			logging.NewField("hours", hours))
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to get detailed usage statistics",
		})
		return
	}

	c.JSON(http.StatusOK, stats)
}

// GetHealthStatus 获取健康状态
func (h *TOTPMonitoringHandler) GetHealthStatus(c *gin.Context) {
	ctx := c.Request.Context()

	status, err := h.totpService.GetMonitoringService().GetHealthStatus(ctx)
	if err != nil {
		h.logger.Error("Failed to get health status", 
			logging.NewField("error", err.Error()))
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to get health status",
		})
		return
	}

	// 根据健康状态设置HTTP状态码
	httpStatus := http.StatusOK
	switch status.Status {
	case "warning":
		httpStatus = http.StatusOK // 警告仍然返回200
	case "unhealthy":
		httpStatus = http.StatusServiceUnavailable
	}

	c.JSON(httpStatus, status)
}

// GetMetricsSnapshot 获取指标快照
func (h *TOTPMonitoringHandler) GetMetricsSnapshot(c *gin.Context) {
	ctx := c.Request.Context()

	snapshot, err := h.totpService.GetMonitoringService().GetMetricsSnapshot(ctx)
	if err != nil {
		h.logger.Error("Failed to get metrics snapshot", 
			logging.NewField("error", err.Error()))
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to get metrics snapshot",
		})
		return
	}

	c.JSON(http.StatusOK, snapshot)
}

// ResetStats 重置统计数据（仅限管理员）
func (h *TOTPMonitoringHandler) ResetStats(c *gin.Context) {
	// 这里应该添加管理员权限检查
	// 暂时省略权限检查逻辑

	h.totpService.GetMonitoringService().ResetStats()
	
	h.logger.Info("TOTP monitoring stats reset", 
		logging.NewField("admin_user", "system")) // 实际应该从上下文获取用户信息

	c.JSON(http.StatusOK, gin.H{
		"message": "Statistics reset successfully",
		"timestamp": time.Now(),
	})
}

// GetAlertRules 获取告警规则（管理员功能）
func (h *TOTPMonitoringHandler) GetAlertRules(c *gin.Context) {
	// 这里可以返回当前配置的告警规则
	// 由于告警规则在代码中定义，这里返回一个描述性的响应
	
	rules := []map[string]interface{}{
		{
			"name":        "LOW_SUCCESS_RATE",
			"description": "TOTP validation success rate is below 80%",
			"severity":    "medium",
			"enabled":     true,
		},
		{
			"name":        "HIGH_FAILURE_RATE", 
			"description": "High number of failed TOTP validation attempts",
			"severity":    "high",
			"enabled":     true,
		},
		{
			"name":        "SECURITY_ALERTS_SPIKE",
			"description": "Unusual number of security alerts detected",
			"severity":    "critical",
			"enabled":     true,
		},
		{
			"name":        "MULTIPLE_LOCKED_ACCOUNTS",
			"description": "Multiple user accounts are locked due to failed attempts",
			"severity":    "high",
			"enabled":     true,
		},
		{
			"name":        "HIGH_MEMORY_USAGE",
			"description": "TOTP service memory usage is high",
			"severity":    "medium",
			"enabled":     true,
		},
		{
			"name":        "GOROUTINE_LEAK",
			"description": "Potential goroutine leak detected",
			"severity":    "high",
			"enabled":     true,
		},
	}

	c.JSON(http.StatusOK, gin.H{
		"alert_rules": rules,
		"total_rules": len(rules),
	})
}