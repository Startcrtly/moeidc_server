package monitoring

import (
	"context"
	"time"
)

// HealthCheck 健康检查接口
type HealthCheck interface {
	Name() string
	Check(ctx context.Context) HealthResult
}

// HealthResult 健康检查结果
type HealthResult struct {
	Status    HealthStatus   `json:"status"`
	Message   string         `json:"message,omitempty"`
	Details   map[string]any `json:"details,omitempty"`
	Timestamp time.Time      `json:"timestamp"`
	Duration  time.Duration  `json:"duration"`
	Error     error          `json:"error,omitempty"`
}

// HealthStatus 健康状态
type HealthStatus string

const (
	HealthStatusHealthy   HealthStatus = "healthy"
	HealthStatusUnhealthy HealthStatus = "unhealthy"
	HealthStatusWarning   HealthStatus = "warning"
	HealthStatusUnknown   HealthStatus = "unknown"
)

// OverallHealthResult 整体健康检查结果
type OverallHealthResult struct {
	Status    HealthStatus            `json:"status"`
	Checks    map[string]HealthResult `json:"checks"`
	Timestamp time.Time               `json:"timestamp"`
	Duration  time.Duration           `json:"duration"`
}

// MetricsCollector 指标收集器接口
type MetricsCollector interface {
	// IncCounter 计数器
	IncCounter(name string, labels map[string]string)
	AddCounter(name string, value float64, labels map[string]string)

	// RecordHistogram 直方图
	RecordHistogram(name string, value float64, labels map[string]string)

	// SetGauge 仪表盘
	SetGauge(name string, value float64, labels map[string]string)

	// RecordHTTPRequest HTTP指标
	RecordHTTPRequest(method, path, status string, duration time.Duration, size int64)
	IncHTTPRequestsInFlight()
	DecHTTPRequestsInFlight()

	// UpdateMemoryUsage 系统指标
	UpdateMemoryUsage(bytes uint64)
	UpdateGoroutinesCount(count int)
	UpdateGCDuration(duration time.Duration)

	// RecordCustomMetric 自定义指标
	RecordCustomMetric(name string, value float64, labels map[string]string)
}

// Monitor 监控系统接口
type Monitor interface {
	// RegisterHealthCheck 健康检查
	RegisterHealthCheck(check HealthCheck)
	CheckHealth(ctx context.Context) OverallHealthResult

	// GetMetrics 指标收集
	GetMetrics() MetricsCollector
	RecordMetric(name string, value float64, labels map[string]string)

	// PostgreSQL 18 增强监控
	GetPostgreSQL18Metrics(ctx context.Context) (*PostgreSQL18Metrics, error)
	CollectPostgreSQL18Metrics(ctx context.Context) error

	// PostgreSQL 18 增强监控数据收集 (Task 2.2)
	GetVacuumTimingStats(ctx context.Context, tableName string) (*VacuumTimingStats, error)
	GetAnalyzeTimingStats(ctx context.Context, tableName string) (*AnalyzeTimingStats, error)
	GetEnhancedMemoryContextInfo(ctx context.Context) ([]MemoryContextInfo, error)
	GetEnhancedExplainOutput(ctx context.Context, query string) (*EnhancedExplainOutput, error)

	// Start 启动和停止
	Start() error
	Stop() error

	// HTTPMiddleware 中间件
	HTTPMiddleware() any // 返回HTTP中间件函数
}
