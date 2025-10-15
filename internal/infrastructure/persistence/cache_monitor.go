package persistence

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"
)

// CacheMonitor 缓存监控器
type CacheMonitor struct {
	cache         RBACCache
	config        *CacheMonitorConfig
	alertHandlers []AlertHandler
	mu            sync.RWMutex
	running       bool
	stopCh        chan struct{}
}

// CacheMonitorConfig 缓存监控配置
type CacheMonitorConfig struct {
	// 监控间隔
	MonitorInterval time.Duration
	// 缓存命中率阈值（低于此值触发警报）
	HitRateThreshold float64
	// 响应时间阈值（超过此值触发警报，单位：毫秒）
	ResponseTimeThreshold float64
	// 一致性错误阈值（超过此值触发警报）
	ConsistencyErrorThreshold int64
	// 内存使用率阈值（超过此值触发警报，单位：字节）
	MemoryUsageThreshold int64
}

// AlertLevel 警报级别
type AlertLevel int

const (
	AlertLevelInfo AlertLevel = iota
	AlertLevelWarning
	AlertLevelError
	AlertLevelCritical
)

// Alert 警报信息
type Alert struct {
	Level     AlertLevel
	Message   string
	Timestamp time.Time
	Metrics   *CacheStats
}

// AlertHandler 警报处理器接口
type AlertHandler interface {
	HandleAlert(ctx context.Context, alert *Alert) error
}

// LogAlertHandler 日志警报处理器
type LogAlertHandler struct{}

func (h *LogAlertHandler) HandleAlert(ctx context.Context, alert *Alert) error {
	levelStr := map[AlertLevel]string{
		AlertLevelInfo:     "INFO",
		AlertLevelWarning:  "WARNING",
		AlertLevelError:    "ERROR",
		AlertLevelCritical: "CRITICAL",
	}[alert.Level]
	
	log.Printf("[CACHE ALERT %s] %s - Time: %s", levelStr, alert.Message, alert.Timestamp.Format(time.RFC3339))
	return nil
}

// DefaultCacheMonitorConfig 默认缓存监控配置
func DefaultCacheMonitorConfig() *CacheMonitorConfig {
	return &CacheMonitorConfig{
		MonitorInterval:           30 * time.Second,
		HitRateThreshold:         0.8,  // 80%
		ResponseTimeThreshold:    100,  // 100毫秒
		ConsistencyErrorThreshold: 10,
		MemoryUsageThreshold:     1024 * 1024 * 100,  // 100MB
	}
}

// NewCacheMonitor 创建新的缓存监控器
func NewCacheMonitor(cache RBACCache, config *CacheMonitorConfig) *CacheMonitor {
	if config == nil {
		config = DefaultCacheMonitorConfig()
	}
	
	monitor := &CacheMonitor{
		cache:         cache,
		config:        config,
		alertHandlers: []AlertHandler{&LogAlertHandler{}},
		stopCh:        make(chan struct{}),
	}
	
	return monitor
}

// AddAlertHandler 添加警报处理器
func (m *CacheMonitor) AddAlertHandler(handler AlertHandler) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.alertHandlers = append(m.alertHandlers, handler)
}

// Start 启动监控
func (m *CacheMonitor) Start(ctx context.Context) error {
	m.mu.Lock()
	if m.running {
		m.mu.Unlock()
		return fmt.Errorf("cache monitor is already running")
	}
	m.running = true
	m.mu.Unlock()
	
	go m.monitorLoop(ctx)
	log.Println("Cache monitor started")
	return nil
}

// Stop 停止监控
func (m *CacheMonitor) Stop() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	
	if !m.running {
		return fmt.Errorf("cache monitor is not running")
	}
	
	close(m.stopCh)
	m.running = false
	log.Println("Cache monitor stopped")
	return nil
}

// IsRunning 检查监控是否正在运行
func (m *CacheMonitor) IsRunning() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.running
}

// monitorLoop 监控循环
func (m *CacheMonitor) monitorLoop(ctx context.Context) {
	ticker := time.NewTicker(m.config.MonitorInterval)
	defer ticker.Stop()
	
	for {
		select {
		case <-ctx.Done():
			return
		case <-m.stopCh:
			return
		case <-ticker.C:
			if err := m.checkCacheHealth(ctx); err != nil {
				log.Printf("Error checking cache health: %v", err)
			}
		}
	}
}

// checkCacheHealth 检查缓存健康状态
func (m *CacheMonitor) checkCacheHealth(ctx context.Context) error {
	stats, err := m.cache.GetCacheStats(ctx)
	if err != nil {
		return fmt.Errorf("failed to get cache stats: %w", err)
	}
	
	// 检查缓存命中率
	if stats.HitRate < m.config.HitRateThreshold {
		alert := &Alert{
			Level:     AlertLevelWarning,
			Message:   fmt.Sprintf("Cache hit rate is low: %.2f%% (threshold: %.2f%%)", stats.HitRate*100, m.config.HitRateThreshold*100),
			Timestamp: time.Now(),
			Metrics:   stats,
		}
		m.sendAlert(ctx, alert)
	}
	
	// 检查平均响应时间
	if stats.AverageResponseTime > m.config.ResponseTimeThreshold {
		alert := &Alert{
			Level:     AlertLevelWarning,
			Message:   fmt.Sprintf("Average response time is high: %.2fms (threshold: %.2fms)", stats.AverageResponseTime, m.config.ResponseTimeThreshold),
			Timestamp: time.Now(),
			Metrics:   stats,
		}
		m.sendAlert(ctx, alert)
	}
	
	// 检查一致性错误
	if stats.ConsistencyErrors > m.config.ConsistencyErrorThreshold {
		alert := &Alert{
			Level:     AlertLevelError,
			Message:   fmt.Sprintf("Consistency errors detected: %d (threshold: %d)", stats.ConsistencyErrors, m.config.ConsistencyErrorThreshold),
			Timestamp: time.Now(),
			Metrics:   stats,
		}
		m.sendAlert(ctx, alert)
	}
	
	// 检查内存使用率
	if stats.MemoryUsage > m.config.MemoryUsageThreshold {
		alert := &Alert{
			Level:     AlertLevelCritical,
			Message:   fmt.Sprintf("Memory usage is critical: %d bytes (threshold: %d bytes)", stats.MemoryUsage, m.config.MemoryUsageThreshold),
			Timestamp: time.Now(),
			Metrics:   stats,
		}
		m.sendAlert(ctx, alert)
	}
	
	return nil
}

// sendAlert 发送警报
func (m *CacheMonitor) sendAlert(ctx context.Context, alert *Alert) {
	m.mu.RLock()
	handlers := make([]AlertHandler, len(m.alertHandlers))
	copy(handlers, m.alertHandlers)
	m.mu.RUnlock()
	
	for _, handler := range handlers {
		if err := handler.HandleAlert(ctx, alert); err != nil {
			log.Printf("Error handling alert: %v", err)
		}
	}
}

// GetMonitorStatus 获取监控状态
func (m *CacheMonitor) GetMonitorStatus(ctx context.Context) (*MonitorStatus, error) {
	stats, err := m.cache.GetCacheStats(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get cache stats: %w", err)
	}
	
	status := &MonitorStatus{
		IsRunning:     m.IsRunning(),
		LastCheckTime: time.Now(),
		CacheStats:    stats,
		Alerts:        m.generateCurrentAlerts(stats),
	}
	
	return status, nil
}

// MonitorStatus 监控状态
type MonitorStatus struct {
	IsRunning     bool         `json:"is_running"`
	LastCheckTime time.Time    `json:"last_check_time"`
	CacheStats    *CacheStats  `json:"cache_stats"`
	Alerts        []*Alert     `json:"alerts"`
}

// generateCurrentAlerts 生成当前警报
func (m *CacheMonitor) generateCurrentAlerts(stats *CacheStats) []*Alert {
	var alerts []*Alert
	
	if stats.HitRate < m.config.HitRateThreshold {
		alerts = append(alerts, &Alert{
			Level:     AlertLevelWarning,
			Message:   fmt.Sprintf("Low cache hit rate: %.2f%%", stats.HitRate*100),
			Timestamp: time.Now(),
			Metrics:   stats,
		})
	}
	
	if stats.AverageResponseTime > m.config.ResponseTimeThreshold {
		alerts = append(alerts, &Alert{
			Level:     AlertLevelWarning,
			Message:   fmt.Sprintf("High response time: %v", stats.AverageResponseTime),
			Timestamp: time.Now(),
			Metrics:   stats,
		})
	}
	
	if stats.ConsistencyErrors > m.config.ConsistencyErrorThreshold {
		alerts = append(alerts, &Alert{
			Level:     AlertLevelError,
			Message:   fmt.Sprintf("Consistency errors: %d", stats.ConsistencyErrors),
			Timestamp: time.Now(),
			Metrics:   stats,
		})
	}
	
	if stats.MemoryUsage > m.config.MemoryUsageThreshold {
		alerts = append(alerts, &Alert{
			Level:     AlertLevelCritical,
			Message:   fmt.Sprintf("High memory usage: %d bytes (threshold: %d bytes)", stats.MemoryUsage, m.config.MemoryUsageThreshold),
			Timestamp: time.Now(),
			Metrics:   stats,
		})
	}
	
	return alerts
}