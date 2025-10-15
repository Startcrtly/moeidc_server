package monitoring

import (
	"context"
	"database/sql"
	"runtime"
	"sync"
	"time"

	"github.com/elastic/go-elasticsearch/v8"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

// Monitor 监控系统
type Monitor struct {
	healthChecker *HealthChecker
	metrics       *MetricsCollector
	config        *MonitorConfig

	// 系统监控
	systemMonitor *SystemMonitor

	// HTTP处理器
	healthHandler  *HealthHandler
	metricsHandler *MetricsHandler
	statusHandler  *StatusHandler

	// 控制
	stopCh chan struct{}
	wg     sync.WaitGroup
}

// MonitorConfig 监控配置
type MonitorConfig struct {
	AppName    string `yaml:"app_name" json:"app_name"`
	AppVersion string `yaml:"app_version" json:"app_version"`
	Namespace  string `yaml:"namespace" json:"namespace" default:"app"`
	Subsystem  string `yaml:"subsystem" json:"subsystem" default:""`

	// 健康检查配置
	HealthCheckTimeout time.Duration `yaml:"health_check_timeout" json:"health_check_timeout" default:"30s"`
	HealthCheckCache   time.Duration `yaml:"health_check_cache" json:"health_check_cache" default:"10s"`

	// 系统监控配置
	SystemMonitorInterval time.Duration `yaml:"system_monitor_interval" json:"system_monitor_interval" default:"15s"`
	EnableSystemMonitor   bool          `yaml:"enable_system_monitor" json:"enable_system_monitor" default:"true"`

	// 内存监控配置
	MemoryWarningThreshold  float64 `yaml:"memory_warning_threshold" json:"memory_warning_threshold" default:"0.8"`
	MemoryCriticalThreshold float64 `yaml:"memory_critical_threshold" json:"memory_critical_threshold" default:"0.9"`
	MaxMemoryMB             uint64  `yaml:"max_memory_mb" json:"max_memory_mb" default:"512"`
}

// NewMonitor 创建监控系统
func NewMonitor(config *MonitorConfig) *Monitor {
	if config == nil {
		config = &MonitorConfig{
			AppName:                 "app",
			AppVersion:              "1.0.0",
			Namespace:               "app",
			HealthCheckTimeout:      30 * time.Second,
			HealthCheckCache:        10 * time.Second,
			SystemMonitorInterval:   15 * time.Second,
			EnableSystemMonitor:     true,
			MemoryWarningThreshold:  0.8,
			MemoryCriticalThreshold: 0.9,
			MaxMemoryMB:             512,
		}
	}

	// 创建健康检查器
	healthChecker := NewHealthChecker(config.HealthCheckTimeout)
	healthChecker.cacheTTL = config.HealthCheckCache

	// 创建指标收集器
	metrics := NewMetricsCollector(config.Namespace, config.Subsystem)

	// 创建系统监控器
	var systemMonitor *SystemMonitor
	if config.EnableSystemMonitor {
		systemMonitor = NewSystemMonitor(metrics, config.SystemMonitorInterval)
	}

	// 创建HTTP处理器
	healthHandler := NewHealthHandler(healthChecker, metrics)
	metricsHandler := NewMetricsHandler(metrics)
	statusHandler := NewStatusHandler(config.AppName, config.AppVersion, metrics)

	return &Monitor{
		healthChecker:  healthChecker,
		metrics:        metrics,
		config:         config,
		systemMonitor:  systemMonitor,
		healthHandler:  healthHandler,
		metricsHandler: metricsHandler,
		statusHandler:  statusHandler,
		stopCh:         make(chan struct{}),
	}
}

// RegisterDatabaseHealthCheck 注册数据库健康检查
func (m *Monitor) RegisterDatabaseHealthCheck(name string, db *sql.DB) {
	check := NewDatabaseHealthCheck(name, db)
	m.healthChecker.RegisterCheck(check)
}

// RegisterDragonflyHealthCheck 注册DragonflyDB健康检查
func (m *Monitor) RegisterDragonflyHealthCheck(name string, client *redis.Client) {
	check := NewDragonflyHealthCheck(name, client)
	m.healthChecker.RegisterCheck(check)
}

// RegisterElasticsearchHealthCheck 注册Elasticsearch健康检查
func (m *Monitor) RegisterElasticsearchHealthCheck(name string, client *elasticsearch.Client) {
	check := NewElasticsearchHealthCheck(name, client)
	m.healthChecker.RegisterCheck(check)
}

// RegisterHTTPHealthCheck 注册HTTP健康检查
func (m *Monitor) RegisterHTTPHealthCheck(name, url string, timeout time.Duration) {
	check := NewHTTPHealthCheck(name, url, timeout)
	m.healthChecker.RegisterCheck(check)
}

// RegisterMemoryHealthCheck 注册内存健康检查
func (m *Monitor) RegisterMemoryHealthCheck() {
	check := NewMemoryHealthCheck(
		"memory",
		m.config.MaxMemoryMB,
		m.config.MemoryWarningThreshold,
		m.config.MemoryCriticalThreshold,
	)
	m.healthChecker.RegisterCheck(check)
}

// RegisterCustomHealthCheck 注册自定义健康检查
func (m *Monitor) RegisterCustomHealthCheck(check HealthCheck) {
	m.healthChecker.RegisterCheck(check)
}

// RegisterRoutes 注册监控路由
func (m *Monitor) RegisterRoutes(router *gin.Engine) {
	m.healthHandler.RegisterRoutes(router)
	m.metricsHandler.RegisterRoutes(router)
	m.statusHandler.RegisterRoutes(router)
}

// Start 启动监控系统
func (m *Monitor) Start() error {
	// 启动系统监控
	if m.systemMonitor != nil {
		m.wg.Add(1)
		go func() {
			defer m.wg.Done()
			m.systemMonitor.Start(m.stopCh)
		}()
	}

	return nil
}

// Stop 停止监控系统
func (m *Monitor) Stop() error {
	close(m.stopCh)
	m.wg.Wait()

	if m.systemMonitor != nil {
		m.systemMonitor.Stop()
	}

	return nil
}

// GetHealthChecker 获取健康检查器
func (m *Monitor) GetHealthChecker() *HealthChecker {
	return m.healthChecker
}

// GetMetrics 获取指标收集器
func (m *Monitor) GetMetrics() *MetricsCollector {
	return m.metrics
}

// CheckHealth 执行健康检查
func (m *Monitor) CheckHealth(ctx context.Context) OverallHealthResult {
	return m.healthChecker.CheckHealth(ctx)
}

// SystemMonitor 系统监控器
type SystemMonitor struct {
	metrics  *MetricsCollector
	interval time.Duration
	stopCh   chan struct{}
}

// NewSystemMonitor 创建系统监控器
func NewSystemMonitor(metrics *MetricsCollector, interval time.Duration) *SystemMonitor {
	if interval <= 0 {
		interval = 15 * time.Second
	}

	return &SystemMonitor{
		metrics:  metrics,
		interval: interval,
		stopCh:   make(chan struct{}),
	}
}

// Start 启动系统监控
func (s *SystemMonitor) Start(stopCh <-chan struct{}) {
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()

	// 立即执行一次
	s.collectSystemMetrics()

	for {
		select {
		case <-ticker.C:
			s.collectSystemMetrics()
		case <-stopCh:
			return
		case <-s.stopCh:
			return
		}
	}
}

// Stop 停止系统监控
func (s *SystemMonitor) Stop() {
	close(s.stopCh)
}

// collectSystemMetrics 收集系统指标
func (s *SystemMonitor) collectSystemMetrics() {
	var memStats runtime.MemStats
	runtime.ReadMemStats(&memStats)

	// 更新内存使用指标
	s.metrics.UpdateMemoryUsage(memStats.Alloc)

	// 更新协程数量
	s.metrics.UpdateGoroutinesCount(runtime.NumGoroutine())

	// 更新GC时间
	s.metrics.UpdateGCDuration(time.Duration(memStats.PauseTotalNs))
}

// MonitoringMiddleware 监控中间件
func (m *Monitor) MonitoringMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()

		// 增加正在处理的请求数
		m.metrics.IncHTTPRequestsInFlight()
		defer m.metrics.DecHTTPRequestsInFlight()

		// 处理请求
		c.Next()

		// 记录请求指标
		duration := time.Since(start)
		statusCode := c.Writer.Status()
		responseSize := c.Writer.Size()

		m.metrics.RecordHTTPRequest(
			c.Request.Method,
			c.FullPath(),
			string(rune(statusCode)),
			duration,
			int64(responseSize),
		)
	}
}

// 全局监控实例
var (
	globalMonitor *Monitor
	monitorOnce   sync.Once
)

// InitGlobalMonitor 初始化全局监控系统
func InitGlobalMonitor(config *MonitorConfig) *Monitor {
	monitorOnce.Do(func() {
		globalMonitor = NewMonitor(config)
	})
	return globalMonitor
}

// GetGlobalMonitor 获取全局监控系统
func GetGlobalMonitor() *Monitor {
	if globalMonitor == nil {
		return InitGlobalMonitor(nil)
	}
	return globalMonitor
}
