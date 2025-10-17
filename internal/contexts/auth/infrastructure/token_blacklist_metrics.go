package infrastructure

import (
	"fmt"
	"sync"
	"time"
)

// TokenBlacklistMetrics 令牌黑名单性能指标
type TokenBlacklistMetrics struct {
	// 缓存指标
	L1HitRate    float64 `json:"l1_hit_rate"`
	L2HitRate    float64 `json:"l2_hit_rate"`
	CacheHitRate float64 `json:"cache_hit_rate"`
	CacheSize    int64   `json:"cache_size"`

	// 性能指标
	AvgResponseTime time.Duration `json:"avg_response_time"`
	P95ResponseTime time.Duration `json:"p95_response_time"`
	P99ResponseTime time.Duration `json:"p99_response_time"`

	// 业务指标
	TotalRequests   int64 `json:"total_requests"`
	CacheHits       int64 `json:"cache_hits"`
	CacheMisses     int64 `json:"cache_misses"`
	DatabaseQueries int64 `json:"database_queries"`
	DatabaseErrors  int64 `json:"database_errors"`

	// 统计时间范围
	StartTime time.Time `json:"start_time"`
	LastReset time.Time `json:"last_reset"`
}

// TokenBlacklistMetricsCollector 令牌黑名单指标收集器
type TokenBlacklistMetricsCollector struct {
	mutex sync.RWMutex

	// 基础计数器
	totalRequests   int64
	cacheHits       int64
	cacheMisses     int64
	databaseQueries int64
	databaseErrors  int64

	// 响应时间统计
	responseTimes []time.Duration
	maxSamples    int

	// 时间戳
	startTime time.Time
	lastReset time.Time
}

// NewTokenBlacklistMetricsCollector 创建指标收集器
func NewTokenBlacklistMetricsCollector() *TokenBlacklistMetricsCollector {
	now := time.Now()
	return &TokenBlacklistMetricsCollector{
		responseTimes: make([]time.Duration, 0, 1000), // 保留最近1000次请求的响应时间
		maxSamples:    1000,
		startTime:     now,
		lastReset:     now,
	}
}

// RecordRequest 记录请求
func (c *TokenBlacklistMetricsCollector) RecordRequest() {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	c.totalRequests++
}

// RecordCacheHit 记录缓存命中
func (c *TokenBlacklistMetricsCollector) RecordCacheHit() {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	c.cacheHits++
}

// RecordCacheMiss 记录缓存未命中
func (c *TokenBlacklistMetricsCollector) RecordCacheMiss() {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	c.cacheMisses++
}

// RecordDatabaseQuery 记录数据库查询
func (c *TokenBlacklistMetricsCollector) RecordDatabaseQuery() {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	c.databaseQueries++
}

// RecordDatabaseError 记录数据库错误
func (c *TokenBlacklistMetricsCollector) RecordDatabaseError() {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	c.databaseErrors++
}

// RecordResponseTime 记录响应时间
func (c *TokenBlacklistMetricsCollector) RecordResponseTime(duration time.Duration) {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	// 如果样本数量超过最大值，移除最旧的样本
	if len(c.responseTimes) >= c.maxSamples {
		c.responseTimes = c.responseTimes[1:]
	}

	c.responseTimes = append(c.responseTimes, duration)
}

// GetMetrics 获取当前指标
func (c *TokenBlacklistMetricsCollector) GetMetrics() *TokenBlacklistMetrics {
	c.mutex.RLock()
	defer c.mutex.RUnlock()

	metrics := &TokenBlacklistMetrics{
		TotalRequests:   c.totalRequests,
		CacheHits:       c.cacheHits,
		CacheMisses:     c.cacheMisses,
		DatabaseQueries: c.databaseQueries,
		DatabaseErrors:  c.databaseErrors,
		StartTime:       c.startTime,
		LastReset:       c.lastReset,
	}

	// 计算缓存命中率
	totalCacheRequests := c.cacheHits + c.cacheMisses
	if totalCacheRequests > 0 {
		metrics.CacheHitRate = float64(c.cacheHits) / float64(totalCacheRequests)
	}

	// 计算响应时间统计
	if len(c.responseTimes) > 0 {
		metrics.AvgResponseTime = c.calculateAverage()
		metrics.P95ResponseTime = c.calculatePercentile(0.95)
		metrics.P99ResponseTime = c.calculatePercentile(0.99)
	}

	return metrics
}

// GetTotalRequests 获取总请求数
func (c *TokenBlacklistMetricsCollector) GetTotalRequests() int64 {
	c.mutex.RLock()
	defer c.mutex.RUnlock()
	return c.totalRequests
}

// Reset 重置指标
func (c *TokenBlacklistMetricsCollector) Reset() {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	c.totalRequests = 0
	c.cacheHits = 0
	c.cacheMisses = 0
	c.databaseQueries = 0
	c.databaseErrors = 0
	c.responseTimes = c.responseTimes[:0]
	c.lastReset = time.Now()
}

// calculateAverage 计算平均响应时间
func (c *TokenBlacklistMetricsCollector) calculateAverage() time.Duration {
	if len(c.responseTimes) == 0 {
		return 0
	}

	var total time.Duration
	for _, duration := range c.responseTimes {
		total += duration
	}

	return total / time.Duration(len(c.responseTimes))
}

// calculatePercentile 计算百分位数
func (c *TokenBlacklistMetricsCollector) calculatePercentile(percentile float64) time.Duration {
	if len(c.responseTimes) == 0 {
		return 0
	}

	// 创建副本并排序
	times := make([]time.Duration, len(c.responseTimes))
	copy(times, c.responseTimes)

	// 简单的冒泡排序（对于小数据集足够）
	for i := 0; i < len(times)-1; i++ {
		for j := 0; j < len(times)-i-1; j++ {
			if times[j] > times[j+1] {
				times[j], times[j+1] = times[j+1], times[j]
			}
		}
	}

	// 计算百分位数索引
	index := int(float64(len(times)-1) * percentile)
	if index >= len(times) {
		index = len(times) - 1
	}

	return times[index]
}

// GetPrometheusMetrics 获取Prometheus格式的指标
func (c *TokenBlacklistMetricsCollector) GetPrometheusMetrics() string {
	metrics := c.GetMetrics()

	return fmt.Sprintf(`# HELP token_blacklist_requests_total Total number of token blacklist requests
# TYPE token_blacklist_requests_total counter
token_blacklist_requests_total %d

# HELP token_blacklist_cache_hits_total Total number of cache hits
# TYPE token_blacklist_cache_hits_total counter
token_blacklist_cache_hits_total %d

# HELP token_blacklist_cache_misses_total Total number of cache misses
# TYPE token_blacklist_cache_misses_total counter
token_blacklist_cache_misses_total %d

# HELP token_blacklist_database_queries_total Total number of database queries
# TYPE token_blacklist_database_queries_total counter
token_blacklist_database_queries_total %d

# HELP token_blacklist_database_errors_total Total number of database errors
# TYPE token_blacklist_database_errors_total counter
token_blacklist_database_errors_total %d

# HELP token_blacklist_cache_hit_rate Cache hit rate
# TYPE token_blacklist_cache_hit_rate gauge
token_blacklist_cache_hit_rate %f

# HELP token_blacklist_avg_response_time_seconds Average response time in seconds
# TYPE token_blacklist_avg_response_time_seconds gauge
token_blacklist_avg_response_time_seconds %f

# HELP token_blacklist_p95_response_time_seconds P95 response time in seconds
# TYPE token_blacklist_p95_response_time_seconds gauge
token_blacklist_p95_response_time_seconds %f

# HELP token_blacklist_p99_response_time_seconds P99 response time in seconds
# TYPE token_blacklist_p99_response_time_seconds gauge
token_blacklist_p99_response_time_seconds %f
`,
		metrics.TotalRequests,
		metrics.CacheHits,
		metrics.CacheMisses,
		metrics.DatabaseQueries,
		metrics.DatabaseErrors,
		metrics.CacheHitRate,
		metrics.AvgResponseTime.Seconds(),
		metrics.P95ResponseTime.Seconds(),
		metrics.P99ResponseTime.Seconds(),
	)
}
