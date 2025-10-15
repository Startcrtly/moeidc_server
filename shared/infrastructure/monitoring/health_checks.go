package monitoring

import (
	"context"
	"fmt"
	"time"

	"moeserver/shared/infrastructure/cache"
	"moeserver/shared/infrastructure/container"
	"moeserver/shared/infrastructure/events"

	"gorm.io/gorm"
)

// DatabaseHealthChecker 数据库健康检查器
type DatabaseHealthChecker struct {
	db   *gorm.DB
	name string
}

// NewDatabaseHealthChecker 创建数据库健康检查器
func NewDatabaseHealthChecker(db *gorm.DB) *DatabaseHealthChecker {
	return &DatabaseHealthChecker{
		db:   db,
		name: "database",
	}
}

// Name 返回检查器名称
func (checker *DatabaseHealthChecker) Name() string {
	return checker.name
}

// Check 执行数据库健康检查
func (checker *DatabaseHealthChecker) Check(ctx context.Context) HealthResult {
	start := time.Now()
	
	// 创建带超时的上下文
	checkCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	// 执行简单的查询来检查数据库连接
	var result int
	err := checker.db.WithContext(checkCtx).Raw("SELECT 1").Scan(&result).Error
	
	duration := time.Since(start)
	
	if err != nil {
		return HealthResult{
			Status:    HealthStatusUnhealthy,
			Message:   "Database connection failed",
			Error:     err,
			Timestamp: time.Now(),
			Duration:  duration,
		}
	}

	if result != 1 {
		return HealthResult{
			Status:    HealthStatusUnhealthy,
			Message:   fmt.Sprintf("Database returned unexpected result: %d", result),
			Timestamp: time.Now(),
			Duration:  duration,
		}
	}

	return HealthResult{
		Status:    HealthStatusHealthy,
		Message:   "Database connection is healthy",
		Timestamp: time.Now(),
		Duration:  duration,
	}
}

// EventBusHealthChecker 事件总线健康检查器
type EventBusHealthChecker struct {
	eventBus events.EventBus
	name     string
}

// NewEventBusHealthChecker 创建事件总线健康检查器
func NewEventBusHealthChecker(eventBus events.EventBus) *EventBusHealthChecker {
	return &EventBusHealthChecker{
		eventBus: eventBus,
		name:     "event_bus",
	}
}

// Name 返回检查器名称
func (checker *EventBusHealthChecker) Name() string {
	return checker.name
}

// Check 执行事件总线健康检查
func (checker *EventBusHealthChecker) Check(ctx context.Context) HealthResult {
	start := time.Now()
	
	if checker.eventBus == nil {
		return HealthResult{
			Status:    HealthStatusUnhealthy,
			Message:   "Event bus is not initialized",
			Timestamp: time.Now(),
			Duration:  time.Since(start),
		}
	}

	return HealthResult{
		Status:    HealthStatusHealthy,
		Message:   "Event bus is healthy",
		Timestamp: time.Now(),
		Duration:  time.Since(start),
	}
}

// CacheHealthChecker 缓存健康检查器
type CacheHealthChecker struct {
	cacheRepo *cache.CacheRepository
	name      string
}

// NewCacheHealthChecker 创建缓存健康检查器
func NewCacheHealthChecker(cacheRepo *cache.CacheRepository) *CacheHealthChecker {
	return &CacheHealthChecker{
		cacheRepo: cacheRepo,
		name:      "cache",
	}
}

// Name 返回检查器名称
func (checker *CacheHealthChecker) Name() string {
	return checker.name
}

// Check 执行缓存健康检查
func (checker *CacheHealthChecker) Check(ctx context.Context) HealthResult {
	start := time.Now()
	
	if checker.cacheRepo == nil {
		return HealthResult{
			Status:    HealthStatusUnhealthy,
			Message:   "Cache is not initialized",
			Timestamp: time.Now(),
			Duration:  time.Since(start),
		}
	}

	// 尝试设置和获取一个测试值
	testKey := "health_check_test"
	testValue := "test_value"

	// 设置测试值
	err := checker.cacheRepo.Set(ctx, testKey, testValue, 10*time.Second)
	if err != nil {
		return HealthResult{
			Status:    HealthStatusUnhealthy,
			Message:   "Cache set operation failed",
			Error:     err,
			Timestamp: time.Now(),
			Duration:  time.Since(start),
		}
	}

	// 获取测试值
	value, err := checker.cacheRepo.Get(ctx, testKey)
	if err != nil {
		return HealthResult{
			Status:    HealthStatusUnhealthy,
			Message:   "Cache get operation failed",
			Error:     err,
			Timestamp: time.Now(),
			Duration:  time.Since(start),
		}
	}

	if value != testValue {
		return HealthResult{
			Status:    HealthStatusUnhealthy,
			Message:   fmt.Sprintf("Cache returned unexpected value: expected %s, got %v", testValue, value),
			Timestamp: time.Now(),
			Duration:  time.Since(start),
		}
	}

	// 清理测试值
	_ = checker.cacheRepo.Delete(ctx, testKey)

	return HealthResult{
		Status:    HealthStatusHealthy,
		Message:   "Cache is healthy",
		Timestamp: time.Now(),
		Duration:  time.Since(start),
	}
}

// ContainerHealthChecker 容器健康检查器
type ContainerHealthChecker struct {
	serviceName string
	container   container.Container
	name        string
}

// NewContainerHealthChecker 创建容器健康检查器
func NewContainerHealthChecker(serviceName string, cont container.Container) *ContainerHealthChecker {
	return &ContainerHealthChecker{
		serviceName: serviceName,
		container:   cont,
		name:        fmt.Sprintf("container_service_%s", serviceName),
	}
}

// Name 返回检查器名称
func (checker *ContainerHealthChecker) Name() string {
	return checker.name
}

// Check 执行容器健康检查
func (checker *ContainerHealthChecker) Check(ctx context.Context) HealthResult {
	start := time.Now()
	
	// 检查服务是否已注册
	if !checker.container.IsRegistered(checker.serviceName) {
		return HealthResult{
			Status:    HealthStatusUnhealthy,
			Message:   fmt.Sprintf("Service %s is not registered", checker.serviceName),
			Timestamp: time.Now(),
			Duration:  time.Since(start),
		}
	}

	// 尝试解析服务
	var service interface{}
	err := checker.container.Resolve(checker.serviceName, &service)
	if err != nil {
		return HealthResult{
			Status:    HealthStatusUnhealthy,
			Message:   fmt.Sprintf("Failed to resolve service %s", checker.serviceName),
			Error:     err,
			Timestamp: time.Now(),
			Duration:  time.Since(start),
		}
	}

	if service == nil {
		return HealthResult{
			Status:    HealthStatusUnhealthy,
			Message:   fmt.Sprintf("Service %s resolved to nil", checker.serviceName),
			Timestamp: time.Now(),
			Duration:  time.Since(start),
		}
	}

	return HealthResult{
		Status:    HealthStatusHealthy,
		Message:   fmt.Sprintf("Service %s is healthy", checker.serviceName),
		Timestamp: time.Now(),
		Duration:  time.Since(start),
	}
}

// CompositeHealthChecker 复合健康检查器
type CompositeHealthChecker struct {
	checkers []HealthCheck
	name     string
}

// NewCompositeHealthChecker 创建复合健康检查器
func NewCompositeHealthChecker(name string, checkers ...HealthCheck) *CompositeHealthChecker {
	return &CompositeHealthChecker{
		checkers: checkers,
		name:     name,
	}
}

// Name 返回检查器名称
func (checker *CompositeHealthChecker) Name() string {
	return checker.name
}

// Check 执行所有子检查器的健康检查
func (checker *CompositeHealthChecker) Check(ctx context.Context) HealthResult {
	start := time.Now()
	
	results := make(map[string]HealthResult)
	overallStatus := HealthStatusHealthy
	
	for _, subChecker := range checker.checkers {
		result := subChecker.Check(ctx)
		results[subChecker.Name()] = result
		
		// 如果有任何子检查器不健康，整体状态就不健康
		if result.Status == HealthStatusUnhealthy {
			overallStatus = HealthStatusUnhealthy
		} else if result.Status == HealthStatusWarning && overallStatus == HealthStatusHealthy {
			overallStatus = HealthStatusWarning
		}
	}
	
	message := fmt.Sprintf("Composite check completed with %d sub-checks", len(checker.checkers))
	if overallStatus != HealthStatusHealthy {
		message = fmt.Sprintf("Composite check failed: %s", overallStatus)
	}
	
	return HealthResult{
		Status:    overallStatus,
		Message:   message,
		Details:   map[string]any{"sub_checks": results},
		Timestamp: time.Now(),
		Duration:  time.Since(start),
	}
}