package infrastructure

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
	Status    HealthStatus           `json:"status"`
	Message   string                 `json:"message,omitempty"`
	Details   map[string]any         `json:"details,omitempty"`
	Timestamp time.Time              `json:"timestamp"`
	Duration  time.Duration          `json:"duration"`
	Error     error                  `json:"error,omitempty"`
}

// HealthStatus 健康状态
type HealthStatus string

const (
	HealthStatusHealthy   HealthStatus = "healthy"
	HealthStatusUnhealthy HealthStatus = "unhealthy"
	HealthStatusWarning   HealthStatus = "warning"
	HealthStatusUnknown   HealthStatus = "unknown"
)

// HealthChecker 健康检查器接口
type HealthChecker interface {
	RegisterCheck(check HealthCheck)
	UnregisterCheck(name string)
	CheckHealth(ctx context.Context) OverallHealthResult
	CheckSingle(ctx context.Context, name string) (HealthResult, error)
	GetRegisteredChecks() []string
}

// OverallHealthResult 整体健康检查结果
type OverallHealthResult struct {
	Status    HealthStatus             `json:"status"`
	Checks    map[string]HealthResult  `json:"checks"`
	Timestamp time.Time                `json:"timestamp"`
	Duration  time.Duration            `json:"duration"`
}

// MetricsCollector 指标收集器接口
type MetricsCollector interface {
	// 计数器
	IncCounter(name string, labels map[string]string)
	AddCounter(name string, value float64, labels map[string]string)

	// 直方图
	RecordHistogram(name string, value float64, labels map[string]string)

	// 仪表盘
	SetGauge(name string, value float64, labels map[string]string)

	// HTTP指标
	RecordHTTPRequest(method, path, status string, duration time.Duration, size int64)
	IncHTTPRequestsInFlight()
	DecHTTPRequestsInFlight()

	// 系统指标
	UpdateMemoryUsage(bytes uint64)
	UpdateGoroutinesCount(count int)
	UpdateGCDuration(duration time.Duration)

	// 自定义指标
	RecordCustomMetric(name string, value float64, labels map[string]string)
}

// Monitor 监控系统接口
type Monitor interface {
	// 健康检查
	RegisterHealthCheck(check HealthCheck)
	CheckHealth(ctx context.Context) OverallHealthResult

	// 指标收集
	GetMetrics() MetricsCollector
	RecordMetric(name string, value float64, labels map[string]string)

	// 启动和停止
	Start() error
	Stop() error

	// 中间件
	HTTPMiddleware() any // 返回HTTP中间件函数
}