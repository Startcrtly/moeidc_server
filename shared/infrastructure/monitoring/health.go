package monitoring

import (
	"context"
	"sync"
	"time"

	"moeserver/shared/infrastructure/logging"
)

// Note: HealthStatus, HealthCheck, and HealthResult are defined in monitor.go

// HealthCheckManager 健康检查管理器
type HealthCheckManager struct {
	checks  map[string]HealthCheck
	mutex   sync.RWMutex
	logger  logging.Logger
	timeout time.Duration
}

// NewHealthCheckManager 创建健康检查管理器
func NewHealthCheckManager(logger logging.Logger) *HealthCheckManager {
	return &HealthCheckManager{
		checks:  make(map[string]HealthCheck),
		logger:  logger,
		timeout: 30 * time.Second,
	}
}

// AddChecker 添加健康检查器
func (manager *HealthCheckManager) AddChecker(checker HealthCheck) {
	manager.mutex.Lock()
	defer manager.mutex.Unlock()

	manager.checks[checker.Name()] = checker
	manager.logger.Info("Health checker added", logging.NewField("checker", checker.Name()))
}

// RemoveChecker 移除健康检查器
func (manager *HealthCheckManager) RemoveChecker(name string) {
	manager.mutex.Lock()
	defer manager.mutex.Unlock()

	delete(manager.checks, name)
	manager.logger.Info("Health checker removed", logging.NewField("checker", name))
}

// CheckAll 执行所有健康检查
func (manager *HealthCheckManager) CheckAll(ctx context.Context) map[string]HealthResult {
	manager.mutex.RLock()
	checkers := make(map[string]HealthCheck)
	for name, checker := range manager.checks {
		checkers[name] = checker
	}
	manager.mutex.RUnlock()

	results := make(map[string]HealthResult)
	var wg sync.WaitGroup
	var resultMutex sync.Mutex

	// 并发执行所有健康检查
	for name, checker := range checkers {
		wg.Add(1)
		go func(checkName string, healthChecker HealthCheck) {
			defer wg.Done()

			// 创建带超时的上下文
			checkCtx, cancel := context.WithTimeout(ctx, manager.timeout)
			defer cancel()

			// 执行检查
			result := manager.executeCheck(checkCtx, healthChecker)

			resultMutex.Lock()
			results[checkName] = result
			resultMutex.Unlock()
		}(name, checker)
	}

	wg.Wait()
	return results
}

// CheckSingle 执行单个健康检查
func (manager *HealthCheckManager) CheckSingle(ctx context.Context, name string) (HealthResult, bool) {
	manager.mutex.RLock()
	checker, exists := manager.checks[name]
	manager.mutex.RUnlock()

	if !exists {
		return HealthResult{
			Status:    HealthStatusUnknown,
			Message:   "Health checker not found",
			Timestamp: time.Now(),
		}, false
	}

	// 创建带超时的上下文
	checkCtx, cancel := context.WithTimeout(ctx, manager.timeout)
	defer cancel()

	result := manager.executeCheck(checkCtx, checker)
	return result, true
}

// executeCheck 执行健康检查
func (manager *HealthCheckManager) executeCheck(ctx context.Context, checker HealthCheck) HealthResult {
	start := time.Now()

	// 执行检查
	result := checker.Check(ctx)

	// 确保时间戳和持续时间被设置
	if result.Timestamp.IsZero() {
		result.Timestamp = time.Now()
	}
	if result.Duration == 0 {
		result.Duration = time.Since(start)
	}

	// 记录检查结果
	if result.Status == HealthStatusUnhealthy {
		manager.logger.Error("Health check failed",
			logging.NewField("checker", checker.Name()),
			logging.NewField("message", result.Message),
			logging.NewField("duration", result.Duration.String()),
		)
	} else {
		manager.logger.Debug("Health check completed",
			logging.NewField("checker", checker.Name()),
			logging.NewField("status", string(result.Status)),
			logging.NewField("duration", result.Duration.String()),
		)
	}

	return result
}

// IsHealthy 检查整体健康状态
func (manager *HealthCheckManager) IsHealthy(ctx context.Context) bool {
	results := manager.CheckAll(ctx)

	for _, result := range results {
		if result.Status == HealthStatusUnhealthy {
			return false
		}
	}

	return true
}

// GetCheckerNames 获取所有检查器名称
func (manager *HealthCheckManager) GetCheckerNames() []string {
	manager.mutex.RLock()
	defer manager.mutex.RUnlock()

	names := make([]string, 0, len(manager.checks))
	for name := range manager.checks {
		names = append(names, name)
	}

	return names
}

// SetTimeout 设置检查超时时间
func (manager *HealthCheckManager) SetTimeout(timeout time.Duration) {
	manager.mutex.Lock()
	defer manager.mutex.Unlock()

	manager.timeout = timeout
	manager.logger.Info("Health check timeout updated", logging.NewField("timeout", timeout.String()))
}
