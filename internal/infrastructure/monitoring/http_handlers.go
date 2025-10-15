package monitoring

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// HealthHandler 健康检查HTTP处理器
type HealthHandler struct {
	checker *HealthChecker
	metrics *MetricsCollector
}

// NewHealthHandler 创建健康检查处理器
func NewHealthHandler(checker *HealthChecker, metrics *MetricsCollector) *HealthHandler {
	return &HealthHandler{
		checker: checker,
		metrics: metrics,
	}
}

// RegisterRoutes 注册健康检查路由
func (h *HealthHandler) RegisterRoutes(router *gin.Engine) {
	health := router.Group("/health")
	{
		health.GET("/", h.OverallHealth)
		health.GET("/live", h.Liveness)
		health.GET("/ready", h.Readiness)
		health.GET("/check/:name", h.SingleCheck)
		health.GET("/checks", h.ListChecks)
	}
}

// OverallHealth 整体健康检查端点
func (h *HealthHandler) OverallHealth(c *gin.Context) {
	start := time.Now()
	defer func() {
		duration := time.Since(start)
		if h.metrics != nil {
			h.metrics.RecordHTTPRequest(c.Request.Method, "/health", strconv.Itoa(c.Writer.Status()), duration, int64(c.Writer.Size()))
		}
	}()

	ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
	defer cancel()

	result := h.checker.CheckHealth(ctx)

	// 记录健康检查指标
	if h.metrics != nil {
		for name, checkResult := range result.Checks {
			h.metrics.RecordHealthCheck(name, checkResult.Status, checkResult.Duration)
		}
	}

	// 根据健康状态设置HTTP状态码
	statusCode := http.StatusOK
	switch result.Status {
	case HealthStatusUnhealthy:
		statusCode = http.StatusServiceUnavailable
	case HealthStatusDegraded:
		statusCode = http.StatusOK // 降级状态仍返回200，但在响应体中标明
	}

	c.JSON(statusCode, gin.H{
		"status":    result.Status,
		"timestamp": result.Timestamp,
		"checks":    result.Checks,
		"summary": gin.H{
			"total":     len(result.Checks),
			"healthy":   countByStatus(result.Checks, HealthStatusHealthy),
			"degraded":  countByStatus(result.Checks, HealthStatusDegraded),
			"unhealthy": countByStatus(result.Checks, HealthStatusUnhealthy),
		},
	})
}

// Liveness 存活检查端点（Kubernetes liveness probe）
func (h *HealthHandler) Liveness(c *gin.Context) {
	// 存活检查通常只检查应用程序是否还在运行
	// 不检查外部依赖
	c.JSON(http.StatusOK, gin.H{
		"status":    "alive",
		"timestamp": time.Now(),
		"message":   "Application is running",
	})
}

// Readiness 就绪检查端点（Kubernetes readiness probe）
func (h *HealthHandler) Readiness(c *gin.Context) {
	start := time.Now()
	defer func() {
		duration := time.Since(start)
		if h.metrics != nil {
			h.metrics.RecordHTTPRequest(c.Request.Method, "/health/ready", strconv.Itoa(c.Writer.Status()), duration, int64(c.Writer.Size()))
		}
	}()

	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()

	result := h.checker.CheckHealth(ctx)

	// 就绪检查：只有所有检查都健康才认为就绪
	if result.Status == HealthStatusHealthy {
		c.JSON(http.StatusOK, gin.H{
			"status":    "ready",
			"timestamp": result.Timestamp,
			"message":   "Application is ready to serve traffic",
		})
	} else {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"status":    "not_ready",
			"timestamp": result.Timestamp,
			"message":   "Application is not ready to serve traffic",
			"issues":    getUnhealthyChecks(result.Checks),
		})
	}
}

// SingleCheck 单个健康检查端点
func (h *HealthHandler) SingleCheck(c *gin.Context) {
	checkName := c.Param("name")
	if checkName == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Check name is required",
		})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
	defer cancel()

	result, err := h.checker.CheckSingle(ctx, checkName)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"error": err.Error(),
		})
		return
	}

	// 记录健康检查指标
	if h.metrics != nil {
		h.metrics.RecordHealthCheck(checkName, result.Status, result.Duration)
	}

	statusCode := http.StatusOK
	if result.Status == HealthStatusUnhealthy {
		statusCode = http.StatusServiceUnavailable
	}

	c.JSON(statusCode, result)
}

// ListChecks 列出所有已注册的健康检查
func (h *HealthHandler) ListChecks(c *gin.Context) {
	checks := h.checker.GetRegisteredChecks()
	c.JSON(http.StatusOK, gin.H{
		"checks": checks,
		"count":  len(checks),
	})
}

// MetricsHandler Prometheus指标处理器
type MetricsHandler struct {
	metrics *MetricsCollector
}

// NewMetricsHandler 创建指标处理器
func NewMetricsHandler(metrics *MetricsCollector) *MetricsHandler {
	return &MetricsHandler{
		metrics: metrics,
	}
}

// RegisterRoutes 注册指标路由
func (m *MetricsHandler) RegisterRoutes(router *gin.Engine) {
	// Prometheus指标端点
	router.GET("/metrics", gin.WrapH(promhttp.Handler()))
	
	// 自定义指标信息端点
	router.GET("/metrics/info", m.MetricsInfo)
}

// MetricsInfo 指标信息端点
func (m *MetricsHandler) MetricsInfo(c *gin.Context) {
	customMetrics := m.metrics.GetCustomMetricNames()
	
	c.JSON(http.StatusOK, gin.H{
		"prometheus_endpoint": "/metrics",
		"custom_metrics":      customMetrics,
		"custom_metrics_count": len(customMetrics),
		"standard_metrics": []string{
			"http_requests_total",
			"http_request_duration_seconds",
			"database_connections_open",
			"health_check_status",
		},
	})
}

// StatusHandler 应用状态处理器
type StatusHandler struct {
	appName    string
	appVersion string
	startTime  time.Time
	metrics    *MetricsCollector
}

// NewStatusHandler 创建状态处理器
func NewStatusHandler(appName, appVersion string, metrics *MetricsCollector) *StatusHandler {
	return &StatusHandler{
		appName:    appName,
		appVersion: appVersion,
		startTime:  time.Now(),
		metrics:    metrics,
	}
}

// RegisterRoutes 注册状态路由
func (s *StatusHandler) RegisterRoutes(router *gin.Engine) {
	router.GET("/status", s.Status)
	router.GET("/info", s.Info)
	router.GET("/version", s.Version)
}

// Status 应用状态端点
func (s *StatusHandler) Status(c *gin.Context) {
	uptime := time.Since(s.startTime)
	
	c.JSON(http.StatusOK, gin.H{
		"status":     "running",
		"name":       s.appName,
		"version":    s.appVersion,
		"uptime":     uptime.String(),
		"start_time": s.startTime,
		"timestamp":  time.Now(),
	})
}

// Info 应用信息端点
func (s *StatusHandler) Info(c *gin.Context) {
	uptime := time.Since(s.startTime)
	
	c.JSON(http.StatusOK, gin.H{
		"application": gin.H{
			"name":       s.appName,
			"version":    s.appVersion,
			"uptime":     uptime.String(),
			"start_time": s.startTime,
		},
		"endpoints": gin.H{
			"health":  "/health",
			"metrics": "/metrics",
			"status":  "/status",
			"info":    "/info",
			"version": "/version",
		},
		"timestamp": time.Now(),
	})
}

// Version 版本信息端点
func (s *StatusHandler) Version(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"name":      s.appName,
		"version":   s.appVersion,
		"timestamp": time.Now(),
	})
}

// 辅助函数
func countByStatus(checks map[string]HealthCheckResult, status HealthStatus) int {
	count := 0
	for _, check := range checks {
		if check.Status == status {
			count++
		}
	}
	return count
}

func getUnhealthyChecks(checks map[string]HealthCheckResult) []string {
	var unhealthy []string
	for name, check := range checks {
		if check.Status == HealthStatusUnhealthy || check.Status == HealthStatusDegraded {
			unhealthy = append(unhealthy, name)
		}
	}
	return unhealthy
}