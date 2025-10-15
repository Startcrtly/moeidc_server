package monitoring

import (
	"context"
	"fmt"
	"log"
	"time"

	"moeserver/internal/infrastructure/persistence"
)

// CacheMonitor DragonflyDB缓存监控器
type CacheMonitor struct {
	cache  persistence.RBACCache
	logger *log.Logger
}

// NewCacheMonitor 创建新的缓存监控器
func NewCacheMonitor(cache persistence.RBACCache, logger *log.Logger) *CacheMonitor {
	return &CacheMonitor{
		cache:  cache,
		logger: logger,
	}
}

// StartMonitoring 开始监控缓存状态
func (m *CacheMonitor) StartMonitoring(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			m.logger.Println("Cache monitoring stopped")
			return
		case <-ticker.C:
			m.collectMetrics(ctx)
		}
	}
}

// collectMetrics 收集缓存指标
func (m *CacheMonitor) collectMetrics(ctx context.Context) {
	// 获取缓存统计信息
	stats, err := m.cache.GetCacheStats(ctx)
	if err != nil {
		m.logger.Printf("Failed to get cache stats: %v", err)
		return
	}

	// 记录缓存指标
	m.logger.Printf("Cache Stats - Hit Rate: %.2f%%, Total Keys: %d, Memory Usage: %d bytes",
		stats.HitRate*100, stats.TotalKeys, stats.MemoryUsage)

	// 检查缓存健康状态
	if dragonflyCache, ok := m.cache.(*persistence.DragonflyDBRBACCache); ok {
		if err := dragonflyCache.HealthCheck(ctx); err != nil {
			m.logger.Printf("Cache health check failed: %v", err)
		} else {
			m.logger.Println("Cache health check passed")
		}
	}

	// 检查命中率是否过低
	if stats.HitRate < 0.8 {
		m.logger.Printf("Warning: Cache hit rate is low (%.2f%%)", stats.HitRate*100)
	}

	// 检查内存使用是否过高
	if stats.MemoryUsage > 1024*1024*1024 { // 1GB
		m.logger.Printf("Warning: Cache memory usage is high (%d bytes)", stats.MemoryUsage)
	}
}

// GetCacheMetrics 获取当前缓存指标
func (m *CacheMonitor) GetCacheMetrics(ctx context.Context) (*CacheMetrics, error) {
	stats, err := m.cache.GetCacheStats(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get cache stats: %w", err)
	}

	// 执行健康检查
	var healthStatus string = "unknown"
	if dragonflyCache, ok := m.cache.(*persistence.DragonflyDBRBACCache); ok {
		if err := dragonflyCache.HealthCheck(ctx); err != nil {
			healthStatus = "unhealthy"
		} else {
			healthStatus = "healthy"
		}
	}

	return &CacheMetrics{
		HitRate:      stats.HitRate,
		TotalKeys:    stats.TotalKeys,
		MemoryUsage:  stats.MemoryUsage,
		HealthStatus: healthStatus,
		Timestamp:    time.Now(),
	}, nil
}

// CacheMetrics 缓存指标结构
type CacheMetrics struct {
	HitRate      float64   `json:"hit_rate"`
	TotalKeys    int64     `json:"total_keys"`
	MemoryUsage  int64     `json:"memory_usage"`
	HealthStatus string    `json:"health_status"`
	Timestamp    time.Time `json:"timestamp"`
}

// AlertThresholds 告警阈值配置
type AlertThresholds struct {
	MinHitRate       float64 // 最小命中率
	MaxMemoryUsage   int64   // 最大内存使用量（字节）
	MaxResponseTime  time.Duration // 最大响应时间
}

// DefaultAlertThresholds 默认告警阈值
func DefaultAlertThresholds() *AlertThresholds {
	return &AlertThresholds{
		MinHitRate:      0.8,  // 80%
		MaxMemoryUsage:  1024 * 1024 * 1024, // 1GB
		MaxResponseTime: 100 * time.Millisecond,
	}
}

// CheckAlerts 检查告警条件
func (m *CacheMonitor) CheckAlerts(ctx context.Context, thresholds *AlertThresholds) []string {
	var alerts []string

	metrics, err := m.GetCacheMetrics(ctx)
	if err != nil {
		alerts = append(alerts, fmt.Sprintf("Failed to get cache metrics: %v", err))
		return alerts
	}

	// 检查命中率
	if metrics.HitRate < thresholds.MinHitRate {
		alerts = append(alerts, fmt.Sprintf("Cache hit rate is below threshold: %.2f%% < %.2f%%",
			metrics.HitRate*100, thresholds.MinHitRate*100))
	}

	// 检查内存使用
	if metrics.MemoryUsage > thresholds.MaxMemoryUsage {
		alerts = append(alerts, fmt.Sprintf("Cache memory usage is above threshold: %d bytes > %d bytes",
			metrics.MemoryUsage, thresholds.MaxMemoryUsage))
	}

	// 检查健康状态
	if metrics.HealthStatus == "unhealthy" {
		alerts = append(alerts, "Cache health check failed")
	}

	return alerts
}