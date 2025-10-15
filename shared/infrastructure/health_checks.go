package infrastructure

import (
	"context"
	"fmt"
	"time"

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
func (checker *DatabaseHealthChecker) Check(ctx context.Context) error {
	// 创建带超时的上下文
	checkCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	// 执行简单的查询来检查数据库连接
	var result int
	err := checker.db.WithContext(checkCtx).Raw("SELECT 1").Scan(&result).Error
	if err != nil {
		return fmt.Errorf("database health check failed: %w", err)
	}

	if result != 1 {
		return fmt.Errorf("database health check returned unexpected result: %d", result)
	}

	return nil
}

// EventBusHealthChecker 事件总线健康检查器
type EventBusHealthChecker struct {
	eventBus EventBus
	name     string
}

// NewEventBusHealthChecker 创建事件总线健康检查器
func NewEventBusHealthChecker(eventBus EventBus) *EventBusHealthChecker {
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
func (checker *EventBusHealthChecker) Check(ctx context.Context) error {
	// 对于事件总线，我们可以检查它是否正在运行
	// 这里是一个简单的实现，实际可能需要更复杂的检查
	if checker.eventBus == nil {
		return fmt.Errorf("event bus is not initialized")
	}

	// 可以尝试发布一个测试事件来检查事件总线是否正常工作
	// 但这里我们只做基本检查
	return nil
}

// CacheHealthChecker 缓存健康检查器
type CacheHealthChecker struct {
	cache Cache
	name  string
}

// NewCacheHealthChecker 创建缓存健康检查器
func NewCacheHealthChecker(cache Cache) *CacheHealthChecker {
	return &CacheHealthChecker{
		cache: cache,
		name:  "cache",
	}
}

// Name 返回检查器名称
func (checker *CacheHealthChecker) Name() string {
	return checker.name
}

// Check 执行缓存健康检查
func (checker *CacheHealthChecker) Check(ctx context.Context) error {
	if checker.cache == nil {
		return fmt.Errorf("cache is not initialized")
	}

	// 尝试设置和获取一个测试值
	testKey := "health_check_test"
	testValue := "test_value"

	// 设置测试值
	err := checker.cache.Set(ctx, testKey, testValue, 10*time.Second)
	if err != nil {
		return fmt.Errorf("cache set operation failed: %w", err)
	}

	// 获取测试值
	value, err := checker.cache.Get(ctx, testKey)
	if err != nil {
		return fmt.Errorf("cache get operation failed: %w", err)
	}

	if value != testValue {
		return fmt.Errorf("cache returned unexpected value: expected %s, got %v", testValue, value)
	}

	// 清理测试值
	_ = checker.cache.Delete(ctx, testKey)

	return nil
}

// ContextServiceHealthChecker 上下文服务健康检查器
type ContextServiceHealthChecker struct {
	serviceName string
	container   Container
	name        string
}

// NewContextServiceHealthChecker 创建上下文服务健康检查器
func NewContextServiceHealthChecker(serviceName string, container Container) *ContextServiceHealthChecker {
	return &ContextServiceHealthChecker{
		serviceName: serviceName,
		container:   container,
		name:        fmt.Sprintf("context_service_%s", serviceName),
	}
}

// Name 返回检查器名称
func (checker *ContextServiceHealthChecker) Name() string {
	return checker.name
}

// Check 执行上下文服务健康检查
func (checker *ContextServiceHealthChecker) Check(ctx context.Context) error {
	// 检查服务是否已注册
	if !checker.container.IsRegistered(checker.serviceName) {
		return fmt.Errorf("service %s is not registered", checker.serviceName)
	}

	// 尝试解析服务
	var service interface{}
	err := checker.container.Resolve(checker.serviceName, &service)
	if err != nil {
		return fmt.Errorf("failed to resolve service %s: %w", checker.serviceName, err)
	}

	if service == nil {
		return fmt.Errorf("service %s resolved to nil", checker.serviceName)
	}

	return nil
}

// CompositeHealthChecker 复合健康检查器
type CompositeHealthChecker struct {
	checkers []HealthChecker
	name     string
}

// NewCompositeHealthChecker 创建复合健康检查器
func NewCompositeHealthChecker(name string, checkers ...HealthChecker) *CompositeHealthChecker {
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
func (checker *CompositeHealthChecker) Check(ctx context.Context) error {
	for _, subChecker := range checker.checkers {
		if err := subChecker.Check(ctx); err != nil {
			return fmt.Errorf("sub-checker %s failed: %w", subChecker.Name(), err)
		}
	}
	return nil
}