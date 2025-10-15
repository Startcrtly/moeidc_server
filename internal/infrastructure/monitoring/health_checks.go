package monitoring

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"runtime"
	"strings"
	"time"

	"github.com/elastic/go-elasticsearch/v8"
	"github.com/redis/go-redis/v9" // DragonflyDB is Redis-compatible, so we use the Redis client
)

// DatabaseHealthCheck 数据库健康检查
type DatabaseHealthCheck struct {
	name string
	db   *sql.DB
}

// NewDatabaseHealthCheck 创建数据库健康检查
func NewDatabaseHealthCheck(name string, db *sql.DB) *DatabaseHealthCheck {
	return &DatabaseHealthCheck{
		name: name,
		db:   db,
	}
}

// Name 返回检查名称
func (d *DatabaseHealthCheck) Name() string {
	return d.name
}

// Check 执行健康检查
func (d *DatabaseHealthCheck) Check(ctx context.Context) HealthCheckResult {
	start := time.Now()

	// 执行简单的ping查询
	err := d.db.PingContext(ctx)
	if err != nil {
		return HealthCheckResult{
			Status:    HealthStatusUnhealthy,
			Message:   "Database connection failed",
			Error:     err,
			Timestamp: time.Now(),
			Duration:  time.Since(start),
		}
	}

	// 获取数据库统计信息
	stats := d.db.Stats()
	details := map[string]interface{}{
		"open_connections":     stats.OpenConnections,
		"in_use":              stats.InUse,
		"idle":                stats.Idle,
		"wait_count":          stats.WaitCount,
		"wait_duration":       stats.WaitDuration.String(),
		"max_idle_closed":     stats.MaxIdleClosed,
		"max_idle_time_closed": stats.MaxIdleTimeClosed,
		"max_lifetime_closed": stats.MaxLifetimeClosed,
	}

	status := HealthStatusHealthy
	message := "Database is healthy"

	// 检查连接池状态
	if stats.OpenConnections > 20 { // 假设最大连接数为25
		status = HealthStatusDegraded
		message = "Database connection pool is under pressure"
	}

	return HealthCheckResult{
		Status:    status,
		Message:   message,
		Details:   details,
		Timestamp: time.Now(),
		Duration:  time.Since(start),
	}
}

// DragonflyHealthCheck DragonflyDB健康检查
// DragonflyDB是Redis的高性能替代品，保持完全的Redis协议兼容性
// 因此我们可以使用Redis客户端来连接DragonflyDB
type DragonflyHealthCheck struct {
	name   string
	client *redis.Client // Redis客户端，用于连接DragonflyDB
}

// NewDragonflyHealthCheck 创建DragonflyDB健康检查
// DragonflyDB与Redis协议兼容，所以使用redis.Client
func NewDragonflyHealthCheck(name string, client *redis.Client) *DragonflyHealthCheck {
	return &DragonflyHealthCheck{
		name:   name,
		client: client,
	}
}

// Name 返回检查名称
func (d *DragonflyHealthCheck) Name() string {
	return d.name
}

// Check 执行健康检查
func (d *DragonflyHealthCheck) Check(ctx context.Context) HealthCheckResult {
	start := time.Now()

	// 执行ping命令
	pong, err := d.client.Ping(ctx).Result()
	if err != nil {
		return HealthCheckResult{
			Status:    HealthStatusUnhealthy,
			Message:   "DragonflyDB connection failed",
			Error:     err,
			Timestamp: time.Now(),
			Duration:  time.Since(start),
		}
	}

	// 获取DragonflyDB信息
	info, err := d.client.Info(ctx, "memory", "clients", "server").Result()
	if err != nil {
		return HealthCheckResult{
			Status:    HealthStatusDegraded,
			Message:   "DragonflyDB is reachable but info command failed",
			Details:   map[string]interface{}{"ping": pong},
			Error:     err,
			Timestamp: time.Now(),
			Duration:  time.Since(start),
		}
	}

	// 检查DragonflyDB特有的配置
	serverInfo, err := d.client.Info(ctx, "server").Result()
	details := map[string]interface{}{
		"ping":         pong,
		"info_length": len(info),
	}

	if err == nil {
		// 解析服务器信息，检查是否为DragonflyDB
		if strings.Contains(serverInfo, "dragonfly") || strings.Contains(serverInfo, "Dragonfly") {
			details["is_dragonfly"] = true
			// 提取DragonflyDB版本信息
			lines := strings.Split(serverInfo, "\n")
			for _, line := range lines {
				if strings.HasPrefix(line, "redis_version:") {
					details["dragonfly_version"] = strings.TrimPrefix(line, "redis_version:")
					break
				}
			}
		} else {
			details["is_dragonfly"] = false
			details["note"] = "Connected to Redis instead of DragonflyDB"
		}
	}

	return HealthCheckResult{
		Status:    HealthStatusHealthy,
		Message:   "DragonflyDB is healthy",
		Details:   details,
		Timestamp: time.Now(),
		Duration:  time.Since(start),
	}
}

// ElasticsearchHealthCheck Elasticsearch健康检查
type ElasticsearchHealthCheck struct {
	name   string
	client *elasticsearch.Client
}

// NewElasticsearchHealthCheck 创建Elasticsearch健康检查
func NewElasticsearchHealthCheck(name string, client *elasticsearch.Client) *ElasticsearchHealthCheck {
	return &ElasticsearchHealthCheck{
		name:   name,
		client: client,
	}
}

// Name 返回检查名称
func (e *ElasticsearchHealthCheck) Name() string {
	return e.name
}

// Check 执行健康检查
func (e *ElasticsearchHealthCheck) Check(ctx context.Context) HealthCheckResult {
	start := time.Now()

	// 检查集群健康状态
	res, err := e.client.Cluster.Health()
	if err != nil {
		return HealthCheckResult{
			Status:    HealthStatusUnhealthy,
			Message:   "Elasticsearch connection failed",
			Error:     err,
			Timestamp: time.Now(),
			Duration:  time.Since(start),
		}
	}
	defer res.Body.Close()

	if res.IsError() {
		return HealthCheckResult{
			Status:    HealthStatusUnhealthy,
			Message:   fmt.Sprintf("Elasticsearch cluster health check failed: %s", res.Status()),
			Timestamp: time.Now(),
			Duration:  time.Since(start),
		}
	}

	return HealthCheckResult{
		Status:    HealthStatusHealthy,
		Message:   "Elasticsearch is healthy",
		Details:   map[string]interface{}{"status_code": res.StatusCode},
		Timestamp: time.Now(),
		Duration:  time.Since(start),
	}
}

// HTTPHealthCheck HTTP服务健康检查
type HTTPHealthCheck struct {
	name   string
	url    string
	client *http.Client
}

// NewHTTPHealthCheck 创建HTTP健康检查
func NewHTTPHealthCheck(name, url string, timeout time.Duration) *HTTPHealthCheck {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}

	return &HTTPHealthCheck{
		name: name,
		url:  url,
		client: &http.Client{
			Timeout: timeout,
		},
	}
}

// Name 返回检查名称
func (h *HTTPHealthCheck) Name() string {
	return h.name
}

// Check 执行健康检查
func (h *HTTPHealthCheck) Check(ctx context.Context) HealthCheckResult {
	start := time.Now()

	req, err := http.NewRequestWithContext(ctx, "GET", h.url, nil)
	if err != nil {
		return HealthCheckResult{
			Status:    HealthStatusUnhealthy,
			Message:   "Failed to create HTTP request",
			Error:     err,
			Timestamp: time.Now(),
			Duration:  time.Since(start),
		}
	}

	resp, err := h.client.Do(req)
	if err != nil {
		return HealthCheckResult{
			Status:    HealthStatusUnhealthy,
			Message:   "HTTP request failed",
			Error:     err,
			Timestamp: time.Now(),
			Duration:  time.Since(start),
		}
	}
	defer resp.Body.Close()

	details := map[string]interface{}{
		"status_code": resp.StatusCode,
		"url":         h.url,
	}

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return HealthCheckResult{
			Status:    HealthStatusHealthy,
			Message:   "HTTP service is healthy",
			Details:   details,
			Timestamp: time.Now(),
			Duration:  time.Since(start),
		}
	}

	status := HealthStatusDegraded
	if resp.StatusCode >= 500 {
		status = HealthStatusUnhealthy
	}

	return HealthCheckResult{
		Status:    status,
		Message:   fmt.Sprintf("HTTP service returned status %d", resp.StatusCode),
		Details:   details,
		Timestamp: time.Now(),
		Duration:  time.Since(start),
	}
}

// MemoryHealthCheck 内存使用健康检查
type MemoryHealthCheck struct {
	name              string
	maxMemoryMB       uint64
	warningThreshold  float64 // 警告阈值（百分比）
	criticalThreshold float64 // 严重阈值（百分比）
}

// NewMemoryHealthCheck 创建内存健康检查
func NewMemoryHealthCheck(name string, maxMemoryMB uint64, warningThreshold, criticalThreshold float64) *MemoryHealthCheck {
	if warningThreshold <= 0 {
		warningThreshold = 0.8 // 80%
	}
	if criticalThreshold <= 0 {
		criticalThreshold = 0.9 // 90%
	}

	return &MemoryHealthCheck{
		name:              name,
		maxMemoryMB:       maxMemoryMB,
		warningThreshold:  warningThreshold,
		criticalThreshold: criticalThreshold,
	}
}

// Name 返回检查名称
func (m *MemoryHealthCheck) Name() string {
	return m.name
}

// Check 执行健康检查
func (m *MemoryHealthCheck) Check(ctx context.Context) HealthCheckResult {
	start := time.Now()

	var memStats runtime.MemStats
	runtime.ReadMemStats(&memStats)

	// 转换为MB
	allocMB := memStats.Alloc / 1024 / 1024
	sysMB := memStats.Sys / 1024 / 1024
	heapAllocMB := memStats.HeapAlloc / 1024 / 1024
	heapSysMB := memStats.HeapSys / 1024 / 1024

	details := map[string]interface{}{
		"alloc_mb":       allocMB,
		"sys_mb":         sysMB,
		"heap_alloc_mb":  heapAllocMB,
		"heap_sys_mb":    heapSysMB,
		"num_gc":         memStats.NumGC,
		"gc_cpu_percent": memStats.GCCPUFraction * 100,
	}

	// 计算使用率
	var usagePercent float64
	var currentMB uint64

	if m.maxMemoryMB > 0 {
		currentMB = allocMB
		usagePercent = float64(currentMB) / float64(m.maxMemoryMB)
	} else {
		// 如果没有设置最大内存，使用系统内存作为参考
		currentMB = sysMB
		usagePercent = float64(heapAllocMB) / float64(heapSysMB)
	}

	details["usage_percent"] = usagePercent * 100
	details["current_mb"] = currentMB
	details["max_mb"] = m.maxMemoryMB

	var status HealthStatus
	var message string

	if usagePercent >= m.criticalThreshold {
		status = HealthStatusUnhealthy
		message = fmt.Sprintf("Memory usage is critical: %.1f%%", usagePercent*100)
	} else if usagePercent >= m.warningThreshold {
		status = HealthStatusDegraded
		message = fmt.Sprintf("Memory usage is high: %.1f%%", usagePercent*100)
	} else {
		status = HealthStatusHealthy
		message = fmt.Sprintf("Memory usage is normal: %.1f%%", usagePercent*100)
	}

	return HealthCheckResult{
		Status:    status,
		Message:   message,
		Details:   details,
		Timestamp: time.Now(),
		Duration:  time.Since(start),
	}
}

// DiskSpaceHealthCheck 磁盘空间健康检查
type DiskSpaceHealthCheck struct {
	name              string
	path              string
	warningThreshold  float64 // 警告阈值（百分比）
	criticalThreshold float64 // 严重阈值（百分比）
}

// NewDiskSpaceHealthCheck 创建磁盘空间健康检查
func NewDiskSpaceHealthCheck(name, path string, warningThreshold, criticalThreshold float64) *DiskSpaceHealthCheck {
	if warningThreshold <= 0 {
		warningThreshold = 0.8 // 80%
	}
	if criticalThreshold <= 0 {
		criticalThreshold = 0.9 // 90%
	}

	return &DiskSpaceHealthCheck{
		name:              name,
		path:              path,
		warningThreshold:  warningThreshold,
		criticalThreshold: criticalThreshold,
	}
}

// Name 返回检查名称
func (d *DiskSpaceHealthCheck) Name() string {
	return d.name
}

// Check 执行健康检查
func (d *DiskSpaceHealthCheck) Check(ctx context.Context) HealthCheckResult {
	start := time.Now()

	// 这里简化实现，实际应该使用系统调用获取磁盘使用情况
	// 在Windows和Linux上的实现会有所不同
	details := map[string]interface{}{
		"path": d.path,
		"note": "Disk space check not implemented for this platform",
	}

	return HealthCheckResult{
		Status:    HealthStatusHealthy,
		Message:   "Disk space check placeholder",
		Details:   details,
		Timestamp: time.Now(),
		Duration:  time.Since(start),
	}
}