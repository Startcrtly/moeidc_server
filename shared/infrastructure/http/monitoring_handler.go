package http

import (
	"fmt"
	"net/http"
	"runtime"
	"time"

	"moeserver/shared/infrastructure/logging"

	"github.com/gin-gonic/gin"
)

// MonitoringHandler 监控处理器
type MonitoringHandler struct {
	logger    logging.Logger
	startTime time.Time
}

// NewMonitoringHandler 创建监控处理器
func NewMonitoringHandler(logger logging.Logger) *MonitoringHandler {
	return &MonitoringHandler{
		logger:    logger,
		startTime: time.Now(),
	}
}

// MetricsResponse 指标响应
type MetricsResponse struct {
	Timestamp time.Time              `json:"timestamp"`
	Uptime    string                 `json:"uptime"`
	Memory    MemoryMetrics          `json:"memory"`
	Runtime   RuntimeMetrics         `json:"runtime"`
	System    SystemMetrics          `json:"system"`
}

// MemoryMetrics 内存指标
type MemoryMetrics struct {
	AllocMB      uint64  `json:"alloc_mb"`
	TotalAllocMB uint64  `json:"total_alloc_mb"`
	SysMB        uint64  `json:"sys_mb"`
	HeapAllocMB  uint64  `json:"heap_alloc_mb"`
	HeapSysMB    uint64  `json:"heap_sys_mb"`
	HeapIdleMB   uint64  `json:"heap_idle_mb"`
	HeapInuseMB  uint64  `json:"heap_inuse_mb"`
	StackInuseMB uint64  `json:"stack_inuse_mb"`
	StackSysMB   uint64  `json:"stack_sys_mb"`
	GCCPUPercent float64 `json:"gc_cpu_percent"`
}

// RuntimeMetrics 运行时指标
type RuntimeMetrics struct {
	Version      string `json:"version"`
	Goroutines   int    `json:"goroutines"`
	GOMAXPROCS   int    `json:"gomaxprocs"`
	NumCPU       int    `json:"num_cpu"`
	NumGC        uint32 `json:"num_gc"`
	LastGC       string `json:"last_gc"`
	NextGC       uint64 `json:"next_gc_mb"`
}

// SystemMetrics 系统指标
type SystemMetrics struct {
	OS           string `json:"os"`
	Architecture string `json:"architecture"`
}

// Metrics 获取应用指标
func (h *MonitoringHandler) Metrics(c *gin.Context) {
	var memStats runtime.MemStats
	runtime.ReadMemStats(&memStats)

	// 计算运行时间
	uptime := time.Since(h.startTime)

	// 构建响应
	response := MetricsResponse{
		Timestamp: time.Now(),
		Uptime:    uptime.String(),
		Memory: MemoryMetrics{
			AllocMB:      memStats.Alloc / 1024 / 1024,
			TotalAllocMB: memStats.TotalAlloc / 1024 / 1024,
			SysMB:        memStats.Sys / 1024 / 1024,
			HeapAllocMB:  memStats.HeapAlloc / 1024 / 1024,
			HeapSysMB:    memStats.HeapSys / 1024 / 1024,
			HeapIdleMB:   memStats.HeapIdle / 1024 / 1024,
			HeapInuseMB:  memStats.HeapInuse / 1024 / 1024,
			StackInuseMB: memStats.StackInuse / 1024 / 1024,
			StackSysMB:   memStats.StackSys / 1024 / 1024,
			GCCPUPercent: memStats.GCCPUFraction * 100,
		},
		Runtime: RuntimeMetrics{
			Version:    runtime.Version(),
			Goroutines: runtime.NumGoroutine(),
			GOMAXPROCS: runtime.GOMAXPROCS(0),
			NumCPU:     runtime.NumCPU(),
			NumGC:      memStats.NumGC,
			LastGC:     time.Unix(0, int64(memStats.LastGC)).Format(time.RFC3339),
			NextGC:     memStats.NextGC / 1024 / 1024,
		},
		System: SystemMetrics{
			OS:           runtime.GOOS,
			Architecture: runtime.GOARCH,
		},
	}

	c.JSON(http.StatusOK, response)
}

// Info 获取应用信息
func (h *MonitoringHandler) Info(c *gin.Context) {
	response := gin.H{
		"name":        "moeserver",
		"version":     "1.0.0", // 可以从配置或构建信息中获取
		"description": "DDD Architecture Migration Project",
		"uptime":      time.Since(h.startTime).String(),
		"timestamp":   time.Now(),
		"environment": "development", // 可以从配置中获取
		"build": gin.H{
			"go_version": runtime.Version(),
			"os":         runtime.GOOS,
			"arch":       runtime.GOARCH,
		},
	}

	c.JSON(http.StatusOK, response)
}

// Status 获取应用状态
func (h *MonitoringHandler) Status(c *gin.Context) {
	response := gin.H{
		"status":    "running",
		"timestamp": time.Now(),
		"uptime":    time.Since(h.startTime).String(),
		"message":   "Application is running normally",
	}

	c.JSON(http.StatusOK, response)
}

// MonitoringRoutes 监控路由
type MonitoringRoutes struct {
	handler *MonitoringHandler
}

// NewMonitoringRoutes 创建监控路由
func NewMonitoringRoutes(logger logging.Logger) *MonitoringRoutes {
	return &MonitoringRoutes{
		handler: NewMonitoringHandler(logger),
	}
}

// RegisterRoutes 注册监控路由
func (r *MonitoringRoutes) RegisterRoutes(router *gin.RouterGroup) {
	monitoring := router.Group("/monitoring")
	{
		monitoring.GET("/metrics", r.handler.Metrics)   // 应用指标
		monitoring.GET("/info", r.handler.Info)         // 应用信息
		monitoring.GET("/status", r.handler.Status)     // 应用状态
	}
}

// RegisterSystemMetricsRoute 注册系统指标路由（用于Prometheus）
func (r *MonitoringRoutes) RegisterSystemMetricsRoute(router *gin.Engine) {
	// 系统级Prometheus指标端点
	router.GET("/system/metrics", r.handler.SystemMetrics)
}

// SystemMetrics 系统级Prometheus指标
func (h *MonitoringHandler) SystemMetrics(c *gin.Context) {
	var memStats runtime.MemStats
	runtime.ReadMemStats(&memStats)

	uptime := time.Since(h.startTime).Seconds()

	metrics := `# HELP system_uptime_seconds System uptime in seconds
# TYPE system_uptime_seconds gauge
system_uptime_seconds ` + fmt.Sprintf("%.0f", uptime) + `

# HELP system_memory_alloc_bytes Currently allocated memory in bytes
# TYPE system_memory_alloc_bytes gauge
system_memory_alloc_bytes ` + fmt.Sprintf("%d", memStats.Alloc) + `

# HELP system_memory_sys_bytes Total memory obtained from system in bytes
# TYPE system_memory_sys_bytes gauge
system_memory_sys_bytes ` + fmt.Sprintf("%d", memStats.Sys) + `

# HELP system_goroutines_total Current number of goroutines
# TYPE system_goroutines_total gauge
system_goroutines_total ` + fmt.Sprintf("%d", runtime.NumGoroutine()) + `

# HELP system_gc_runs_total Total number of GC runs
# TYPE system_gc_runs_total counter
system_gc_runs_total ` + fmt.Sprintf("%d", memStats.NumGC) + `

# HELP system_gc_pause_seconds Last GC pause duration in seconds
# TYPE system_gc_pause_seconds gauge
system_gc_pause_seconds ` + fmt.Sprintf("%.6f", float64(memStats.PauseNs[(memStats.NumGC+255)%256])/1e9) + `
`

	c.Header("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	c.String(http.StatusOK, metrics)
}