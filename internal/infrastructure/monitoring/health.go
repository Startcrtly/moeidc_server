package monitoring

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// HealthStatus 健康状态
type HealthStatus string

const (
	HealthStatusHealthy   HealthStatus = "healthy"
	HealthStatusUnhealthy HealthStatus = "unhealthy"
	HealthStatusDegraded  HealthStatus = "degraded"
	HealthStatusUnknown   HealthStatus = "unknown"
)

// HealthCheck 健康检查接口
type HealthCheck interface {
	Name() string
	Check(ctx context.Context) HealthCheckResult
}

// HealthCheckResult 健康检查结果
type HealthCheckResult struct {
	Status    HealthStatus           `json:"status"`
	Message   string                 `json:"message,omitempty"`
	Details   map[string]interface{} `json:"details,omitempty"`
	Timestamp time.Time              `json:"timestamp"`
	Duration  time.Duration          `json:"duration"`
	Error     error                  `json:"error,omitempty"`
}

// HealthChecker 健康检查器
type HealthChecker struct {
	checks   map[string]HealthCheck
	mutex    sync.RWMutex
	timeout  time.Duration
	cache    map[string]HealthCheckResult
	cacheTTL time.Duration
}

// NewHealthChecker 创建健康检查器
func NewHealthChecker(timeout time.Duration) *HealthChecker {
	if timeout <= 0 {
		timeout = 30 * time.Second
	}

	return &HealthChecker{
		checks:   make(map[string]HealthCheck),
		timeout:  timeout,
		cache:    make(map[string]HealthCheckResult),
		cacheTTL: 10 * time.Second, // 缓存10秒
	}
}

// RegisterCheck 注册健康检查
func (h *HealthChecker) RegisterCheck(check HealthCheck) {
	h.mutex.Lock()
	defer h.mutex.Unlock()
	h.checks[check.Name()] = check
}

// UnregisterCheck 取消注册健康检查
func (h *HealthChecker) UnregisterCheck(name string) {
	h.mutex.Lock()
	defer h.mutex.Unlock()
	delete(h.checks, name)
	delete(h.cache, name)
}

// CheckHealth 执行健康检查
func (h *HealthChecker) CheckHealth(ctx context.Context) OverallHealthResult {
	h.mutex.RLock()
	checks := make(map[string]HealthCheck)
	for name, check := range h.checks {
		checks[name] = check
	}
	h.mutex.RUnlock()

	results := make(map[string]HealthCheckResult)
	var wg sync.WaitGroup
	var resultMutex sync.Mutex

	// 并发执行所有健康检查
	for name, check := range checks {
		wg.Add(1)
		go func(checkName string, healthCheck HealthCheck) {
			defer wg.Done()

			// 检查缓存
			if cached, ok := h.getCachedResult(checkName); ok {
				resultMutex.Lock()
				results[checkName] = cached
				resultMutex.Unlock()
				return
			}

			// 执行检查
			result := h.executeCheck(ctx, healthCheck)

			// 缓存结果
			h.setCachedResult(checkName, result)

			resultMutex.Lock()
			results[checkName] = result
			resultMutex.Unlock()
		}(name, check)
	}

	wg.Wait()

	// 计算整体状态
	overallStatus := h.calculateOverallStatus(results)

	return OverallHealthResult{
		Status:    overallStatus,
		Timestamp: time.Now(),
		Checks:    results,
	}
}

// CheckSingle 执行单个健康检查
func (h *HealthChecker) CheckSingle(ctx context.Context, name string) (HealthCheckResult, error) {
	h.mutex.RLock()
	check, exists := h.checks[name]
	h.mutex.RUnlock()

	if !exists {
		return HealthCheckResult{}, fmt.Errorf("health check '%s' not found", name)
	}

	// 检查缓存
	if cached, ok := h.getCachedResult(name); ok {
		return cached, nil
	}

	// 执行检查
	result := h.executeCheck(ctx, check)

	// 缓存结果
	h.setCachedResult(name, result)

	return result, nil
}

// executeCheck 执行健康检查
func (h *HealthChecker) executeCheck(ctx context.Context, check HealthCheck) HealthCheckResult {
	// 设置超时上下文
	timeoutCtx, cancel := context.WithTimeout(ctx, h.timeout)
	defer cancel()

	start := time.Now()

	// 执行检查
	result := check.Check(timeoutCtx)
	result.Duration = time.Since(start)
	result.Timestamp = time.Now()

	return result
}

// calculateOverallStatus 计算整体健康状态
func (h *HealthChecker) calculateOverallStatus(results map[string]HealthCheckResult) HealthStatus {
	if len(results) == 0 {
		return HealthStatusUnknown
	}

	hasUnhealthy := false
	hasDegraded := false

	for _, result := range results {
		switch result.Status {
		case HealthStatusUnhealthy:
			hasUnhealthy = true
		case HealthStatusDegraded:
			hasDegraded = true
		case HealthStatusUnknown:
			hasDegraded = true
		}
	}

	if hasUnhealthy {
		return HealthStatusUnhealthy
	}
	if hasDegraded {
		return HealthStatusDegraded
	}

	return HealthStatusHealthy
}

// getCachedResult 获取缓存的结果
func (h *HealthChecker) getCachedResult(name string) (HealthCheckResult, bool) {
	h.mutex.RLock()
	defer h.mutex.RUnlock()

	if result, exists := h.cache[name]; exists {
		if time.Since(result.Timestamp) < h.cacheTTL {
			return result, true
		}
	}

	return HealthCheckResult{}, false
}

// setCachedResult 设置缓存结果
func (h *HealthChecker) setCachedResult(name string, result HealthCheckResult) {
	h.mutex.Lock()
	defer h.mutex.Unlock()
	h.cache[name] = result
}

// GetRegisteredChecks 获取已注册的检查名称
func (h *HealthChecker) GetRegisteredChecks() []string {
	h.mutex.RLock()
	defer h.mutex.RUnlock()

	names := make([]string, 0, len(h.checks))
	for name := range h.checks {
		names = append(names, name)
	}

	return names
}

// OverallHealthResult 整体健康检查结果
type OverallHealthResult struct {
	Status    HealthStatus                    `json:"status"`
	Timestamp time.Time                       `json:"timestamp"`
	Checks    map[string]HealthCheckResult    `json:"checks"`
}

// IsHealthy 检查是否健康
func (r *OverallHealthResult) IsHealthy() bool {
	return r.Status == HealthStatusHealthy
}

// GetUnhealthyChecks 获取不健康的检查
func (r *OverallHealthResult) GetUnhealthyChecks() map[string]HealthCheckResult {
	unhealthy := make(map[string]HealthCheckResult)
	for name, result := range r.Checks {
		if result.Status == HealthStatusUnhealthy {
			unhealthy[name] = result
		}
	}
	return unhealthy
}

// GetDegradedChecks 获取降级的检查
func (r *OverallHealthResult) GetDegradedChecks() map[string]HealthCheckResult {
	degraded := make(map[string]HealthCheckResult)
	for name, result := range r.Checks {
		if result.Status == HealthStatusDegraded {
			degraded[name] = result
		}
	}
	return degraded
}