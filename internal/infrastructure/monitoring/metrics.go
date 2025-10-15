package monitoring

import (
	"fmt"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// MetricsCollector 指标收集器
type MetricsCollector struct {
	// HTTP指标
	httpRequestsTotal    *prometheus.CounterVec
	httpRequestDuration  *prometheus.HistogramVec
	httpRequestsInFlight prometheus.Gauge
	httpResponseSize     *prometheus.HistogramVec

	// 数据库指标
	dbConnectionsOpen  prometheus.Gauge
	dbConnectionsInUse prometheus.Gauge
	dbConnectionsIdle  prometheus.Gauge
	dbQueryDuration    *prometheus.HistogramVec
	dbQueriesTotal     *prometheus.CounterVec

	// 缓存指标
	cacheHitsTotal         *prometheus.CounterVec
	cacheMissesTotal       *prometheus.CounterVec
	cacheOperationDuration *prometheus.HistogramVec

	// 业务指标
	businessOperationsTotal   *prometheus.CounterVec
	businessOperationDuration *prometheus.HistogramVec

	// 系统指标
	memoryUsage     prometheus.Gauge
	goroutinesCount prometheus.Gauge
	gcDuration      prometheus.Gauge

	// 健康检查指标
	healthCheckStatus   *prometheus.GaugeVec
	healthCheckDuration *prometheus.HistogramVec

	// 自定义指标注册表
	customMetrics map[string]prometheus.Collector
	mutex         sync.RWMutex
}

func (mc *MetricsCollector) GetMetrics(metricName string, start time.Time, end time.Time) (any, any) {
	panic("unimplemented")
}

// NewMetricsCollector 创建指标收集器
func NewMetricsCollector(namespace, subsystem string) *MetricsCollector {
	if namespace == "" {
		namespace = "app"
	}

	mc := &MetricsCollector{
		customMetrics: make(map[string]prometheus.Collector),
	}

	// HTTP指标
	mc.httpRequestsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: namespace,
			Subsystem: "http",
			Name:      "requests_total",
			Help:      "Total number of HTTP requests",
		},
		[]string{"method", "endpoint", "status_code"},
	)

	mc.httpRequestDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: namespace,
			Subsystem: "http",
			Name:      "request_duration_seconds",
			Help:      "HTTP request duration in seconds",
			Buckets:   prometheus.DefBuckets,
		},
		[]string{"method", "endpoint"},
	)

	mc.httpRequestsInFlight = promauto.NewGauge(
		prometheus.GaugeOpts{
			Namespace: namespace,
			Subsystem: "http",
			Name:      "requests_in_flight",
			Help:      "Number of HTTP requests currently being processed",
		},
	)

	mc.httpResponseSize = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: namespace,
			Subsystem: "http",
			Name:      "response_size_bytes",
			Help:      "HTTP response size in bytes",
			Buckets:   prometheus.ExponentialBuckets(100, 10, 8),
		},
		[]string{"method", "endpoint"},
	)

	// 数据库指标
	mc.dbConnectionsOpen = promauto.NewGauge(
		prometheus.GaugeOpts{
			Namespace: namespace,
			Subsystem: "database",
			Name:      "connections_open",
			Help:      "Number of open database connections",
		},
	)

	mc.dbConnectionsInUse = promauto.NewGauge(
		prometheus.GaugeOpts{
			Namespace: namespace,
			Subsystem: "database",
			Name:      "connections_in_use",
			Help:      "Number of database connections in use",
		},
	)

	mc.dbConnectionsIdle = promauto.NewGauge(
		prometheus.GaugeOpts{
			Namespace: namespace,
			Subsystem: "database",
			Name:      "connections_idle",
			Help:      "Number of idle database connections",
		},
	)

	mc.dbQueryDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: namespace,
			Subsystem: "database",
			Name:      "query_duration_seconds",
			Help:      "Database query duration in seconds",
			Buckets:   []float64{0.001, 0.005, 0.01, 0.05, 0.1, 0.5, 1, 5},
		},
		[]string{"operation", "table"},
	)

	mc.dbQueriesTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: namespace,
			Subsystem: "database",
			Name:      "queries_total",
			Help:      "Total number of database queries",
		},
		[]string{"operation", "table", "status"},
	)

	// 缓存指标
	mc.cacheHitsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: namespace,
			Subsystem: "cache",
			Name:      "hits_total",
			Help:      "Total number of cache hits",
		},
		[]string{"cache_name"},
	)

	mc.cacheMissesTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: namespace,
			Subsystem: "cache",
			Name:      "misses_total",
			Help:      "Total number of cache misses",
		},
		[]string{"cache_name"},
	)

	mc.cacheOperationDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: namespace,
			Subsystem: "cache",
			Name:      "operation_duration_seconds",
			Help:      "Cache operation duration in seconds",
			Buckets:   []float64{0.0001, 0.0005, 0.001, 0.005, 0.01, 0.05, 0.1},
		},
		[]string{"operation", "cache_name"},
	)

	// 业务指标
	mc.businessOperationsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: namespace,
			Subsystem: "business",
			Name:      "operations_total",
			Help:      "Total number of business operations",
		},
		[]string{"operation", "status"},
	)

	mc.businessOperationDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: namespace,
			Subsystem: "business",
			Name:      "operation_duration_seconds",
			Help:      "Business operation duration in seconds",
			Buckets:   prometheus.DefBuckets,
		},
		[]string{"operation"},
	)

	// 系统指标
	mc.memoryUsage = promauto.NewGauge(
		prometheus.GaugeOpts{
			Namespace: namespace,
			Subsystem: "system",
			Name:      "memory_usage_bytes",
			Help:      "Current memory usage in bytes",
		},
	)

	mc.goroutinesCount = promauto.NewGauge(
		prometheus.GaugeOpts{
			Namespace: namespace,
			Subsystem: "system",
			Name:      "goroutines_count",
			Help:      "Current number of goroutines",
		},
	)

	mc.gcDuration = promauto.NewGauge(
		prometheus.GaugeOpts{
			Namespace: namespace,
			Subsystem: "system",
			Name:      "gc_duration_seconds",
			Help:      "Time spent in garbage collection",
		},
	)

	// 健康检查指标
	mc.healthCheckStatus = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Namespace: namespace,
			Subsystem: "health",
			Name:      "check_status",
			Help:      "Health check status (1=healthy, 0=unhealthy)",
		},
		[]string{"check_name"},
	)

	mc.healthCheckDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: namespace,
			Subsystem: "health",
			Name:      "check_duration_seconds",
			Help:      "Health check duration in seconds",
			Buckets:   []float64{0.001, 0.005, 0.01, 0.05, 0.1, 0.5, 1, 5, 10},
		},
		[]string{"check_name"},
	)

	return mc
}

// HTTP指标方法
func (mc *MetricsCollector) RecordHTTPRequest(method, endpoint, statusCode string, duration time.Duration, responseSize int64) {
	mc.httpRequestsTotal.WithLabelValues(method, endpoint, statusCode).Inc()
	mc.httpRequestDuration.WithLabelValues(method, endpoint).Observe(duration.Seconds())
	mc.httpResponseSize.WithLabelValues(method, endpoint).Observe(float64(responseSize))
}

func (mc *MetricsCollector) IncHTTPRequestsInFlight() {
	mc.httpRequestsInFlight.Inc()
}

func (mc *MetricsCollector) DecHTTPRequestsInFlight() {
	mc.httpRequestsInFlight.Dec()
}

// 数据库指标方法
func (mc *MetricsCollector) UpdateDBConnectionStats(open, inUse, idle int) {
	mc.dbConnectionsOpen.Set(float64(open))
	mc.dbConnectionsInUse.Set(float64(inUse))
	mc.dbConnectionsIdle.Set(float64(idle))
}

func (mc *MetricsCollector) RecordDBQuery(operation, table, status string, duration time.Duration) {
	mc.dbQueriesTotal.WithLabelValues(operation, table, status).Inc()
	mc.dbQueryDuration.WithLabelValues(operation, table).Observe(duration.Seconds())
}

// 缓存指标方法
func (mc *MetricsCollector) RecordCacheHit(cacheName string) {
	mc.cacheHitsTotal.WithLabelValues(cacheName).Inc()
}

func (mc *MetricsCollector) RecordCacheMiss(cacheName string) {
	mc.cacheMissesTotal.WithLabelValues(cacheName).Inc()
}

func (mc *MetricsCollector) RecordCacheOperation(operation, cacheName string, duration time.Duration) {
	mc.cacheOperationDuration.WithLabelValues(operation, cacheName).Observe(duration.Seconds())
}

// 业务指标方法
func (mc *MetricsCollector) RecordBusinessOperation(operation, status string, duration time.Duration) {
	mc.businessOperationsTotal.WithLabelValues(operation, status).Inc()
	mc.businessOperationDuration.WithLabelValues(operation).Observe(duration.Seconds())
}

// 系统指标方法
func (mc *MetricsCollector) UpdateMemoryUsage(bytes uint64) {
	mc.memoryUsage.Set(float64(bytes))
}

func (mc *MetricsCollector) UpdateGoroutinesCount(count int) {
	mc.goroutinesCount.Set(float64(count))
}

func (mc *MetricsCollector) UpdateGCDuration(duration time.Duration) {
	mc.gcDuration.Set(duration.Seconds())
}

// 健康检查指标方法
func (mc *MetricsCollector) RecordHealthCheck(checkName string, status HealthStatus, duration time.Duration) {
	var statusValue float64
	switch status {
	case HealthStatusHealthy:
		statusValue = 1
	case HealthStatusDegraded:
		statusValue = 0.5
	case HealthStatusUnhealthy:
		statusValue = 0
	default:
		statusValue = -1
	}

	mc.healthCheckStatus.WithLabelValues(checkName).Set(statusValue)
	mc.healthCheckDuration.WithLabelValues(checkName).Observe(duration.Seconds())
}

// 自定义指标方法
func (mc *MetricsCollector) RegisterCustomMetric(name string, metric prometheus.Collector) error {
	mc.mutex.Lock()
	defer mc.mutex.Unlock()

	if _, exists := mc.customMetrics[name]; exists {
		return fmt.Errorf("metric %s already registered", name)
	}

	err := prometheus.Register(metric)
	if err != nil {
		return err
	}

	mc.customMetrics[name] = metric
	return nil
}

func (mc *MetricsCollector) UnregisterCustomMetric(name string) bool {
	mc.mutex.Lock()
	defer mc.mutex.Unlock()

	if metric, exists := mc.customMetrics[name]; exists {
		prometheus.Unregister(metric)
		delete(mc.customMetrics, name)
		return true
	}

	return false
}

func (mc *MetricsCollector) GetCustomMetric(name string) (prometheus.Collector, bool) {
	mc.mutex.RLock()
	defer mc.mutex.RUnlock()

	metric, exists := mc.customMetrics[name]
	return metric, exists
}

// 获取所有自定义指标名称
func (mc *MetricsCollector) GetCustomMetricNames() []string {
	mc.mutex.RLock()
	defer mc.mutex.RUnlock()

	names := make([]string, 0, len(mc.customMetrics))
	for name := range mc.customMetrics {
		names = append(names, name)
	}

	return names
}

// Timer 计时器辅助结构
type Timer struct {
	start time.Time
}

// NewTimer 创建计时器
func NewTimer() *Timer {
	return &Timer{start: time.Now()}
}

// Duration 获取持续时间
func (t *Timer) Duration() time.Duration {
	return time.Since(t.start)
}

// ObserveDuration 观察持续时间并记录到直方图
func (t *Timer) ObserveDuration(observer prometheus.Observer) {
	observer.Observe(t.Duration().Seconds())
}

// 全局指标收集器
var (
	globalMetrics *MetricsCollector
	metricsOnce   sync.Once
)

// InitGlobalMetrics 初始化全局指标收集器
func InitGlobalMetrics(namespace, subsystem string) *MetricsCollector {
	metricsOnce.Do(func() {
		globalMetrics = NewMetricsCollector(namespace, subsystem)
	})
	return globalMetrics
}

// GetGlobalMetrics 获取全局指标收集器
func GetGlobalMetrics() *MetricsCollector {
	if globalMetrics == nil {
		return InitGlobalMetrics("app", "")
	}
	return globalMetrics
}
