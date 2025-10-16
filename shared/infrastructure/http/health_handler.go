package http

import (
	"context"
	"net/http"
	"time"

	"moeserver/shared/infrastructure/logging"
	"moeserver/shared/infrastructure/monitoring"

	"github.com/gin-gonic/gin"
)

// HealthHandler 健康检查处理器
type HealthHandler struct {
	healthManager *monitoring.HealthCheckManager
	logger        logging.Logger
}

// NewHealthHandler 创建健康检查处理器
func NewHealthHandler(healthManager *monitoring.HealthCheckManager, logger logging.Logger) *HealthHandler {
	return &HealthHandler{
		healthManager: healthManager,
		logger:        logger,
	}
}

// HealthResponse 健康检查响应
type HealthResponse struct {
	Status    string                                `json:"status"`
	Timestamp time.Time                             `json:"timestamp"`
	Checks    map[string]monitoring.HealthResult    `json:"checks,omitempty"`
	Summary   *HealthSummary                        `json:"summary,omitempty"`
}

// HealthSummary 健康检查摘要
type HealthSummary struct {
	Total     int `json:"total"`
	Healthy   int `json:"healthy"`
	Unhealthy int `json:"unhealthy"`
	Warning   int `json:"warning"`
}

// LivenessProbe 存活性探针
func (h *HealthHandler) LivenessProbe(c *gin.Context) {
	// 简单的存活性检查，只要应用程序在运行就返回成功
	c.JSON(http.StatusOK, gin.H{
		"status":    "alive",
		"timestamp": time.Now(),
		"message":   "Application is running",
	})
}

// ReadinessProbe 就绪性探针
func (h *HealthHandler) ReadinessProbe(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()

	// 执行关键服务的健康检查
	results := h.healthManager.CheckAll(ctx)
	
	// 检查是否所有关键服务都健康
	isReady := true
	for _, result := range results {
		if result.Status == monitoring.HealthStatusUnhealthy {
			isReady = false
			break
		}
	}

	status := http.StatusOK
	if !isReady {
		status = http.StatusServiceUnavailable
	}

	response := HealthResponse{
		Status:    getOverallStatus(results),
		Timestamp: time.Now(),
		Checks:    results,
		Summary:   calculateSummary(results),
	}

	c.JSON(status, response)
}

// HealthCheck 完整健康检查
func (h *HealthHandler) HealthCheck(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
	defer cancel()

	// 执行所有健康检查
	results := h.healthManager.CheckAll(ctx)
	
	// 确定HTTP状态码
	status := http.StatusOK
	overallStatus := getOverallStatus(results)
	
	switch overallStatus {
	case "unhealthy":
		status = http.StatusServiceUnavailable
	case "warning":
		status = http.StatusOK // 警告状态仍然返回200，但在响应中标明
	}

	response := HealthResponse{
		Status:    overallStatus,
		Timestamp: time.Now(),
		Checks:    results,
		Summary:   calculateSummary(results),
	}

	h.logger.Debug("Health check completed",
		logging.NewField("status", overallStatus),
		logging.NewField("checks_count", len(results)),
	)

	c.JSON(status, response)
}

// DetailedHealthCheck 详细健康检查（包含更多信息）
func (h *HealthHandler) DetailedHealthCheck(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
	defer cancel()

	// 执行所有健康检查
	results := h.healthManager.CheckAll(ctx)
	
	// 构建详细响应
	response := gin.H{
		"status":    getOverallStatus(results),
		"timestamp": time.Now(),
		"checks":    results,
		"summary":   calculateSummary(results),
		"metadata": gin.H{
			"version":     "1.0.0", // 可以从配置中获取
			"environment": "development", // 可以从配置中获取
			"uptime":      time.Since(time.Now()), // 可以记录应用启动时间
		},
	}

	status := http.StatusOK
	if getOverallStatus(results) == "unhealthy" {
		status = http.StatusServiceUnavailable
	}

	c.JSON(status, response)
}

// getOverallStatus 计算整体状态
func getOverallStatus(results map[string]monitoring.HealthResult) string {
	if len(results) == 0 {
		return "unknown"
	}

	hasUnhealthy := false
	hasWarning := false

	for _, result := range results {
		switch result.Status {
		case monitoring.HealthStatusUnhealthy:
			hasUnhealthy = true
		case monitoring.HealthStatusWarning:
			hasWarning = true
		}
	}

	if hasUnhealthy {
		return "unhealthy"
	}
	if hasWarning {
		return "warning"
	}
	return "healthy"
}

// calculateSummary 计算健康检查摘要
func calculateSummary(results map[string]monitoring.HealthResult) *HealthSummary {
	summary := &HealthSummary{
		Total: len(results),
	}

	for _, result := range results {
		switch result.Status {
		case monitoring.HealthStatusHealthy:
			summary.Healthy++
		case monitoring.HealthStatusUnhealthy:
			summary.Unhealthy++
		case monitoring.HealthStatusWarning:
			summary.Warning++
		}
	}

	return summary
}

// HealthRoutes 健康检查路由
type HealthRoutes struct {
	handler *HealthHandler
}

// NewHealthRoutes 创建健康检查路由
func NewHealthRoutes(healthManager *monitoring.HealthCheckManager, logger logging.Logger) *HealthRoutes {
	return &HealthRoutes{
		handler: NewHealthHandler(healthManager, logger),
	}
}

// RegisterRoutes 注册健康检查路由
func (r *HealthRoutes) RegisterRoutes(router *gin.RouterGroup) {
	health := router.Group("/health")
	{
		health.GET("/live", r.handler.LivenessProbe)      // 存活性探针
		health.GET("/ready", r.handler.ReadinessProbe)    // 就绪性探针
		health.GET("", r.handler.HealthCheck)             // 基本健康检查
		health.GET("/detailed", r.handler.DetailedHealthCheck) // 详细健康检查
	}
}