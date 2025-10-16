package container

import (
	"fmt"
	"reflect"
	"sync"
)

// Lifetime 服务生命周期
type Lifetime int

const (
	Transient Lifetime = iota
	Singleton
	Scoped
)

// String 返回生命周期字符串表示
func (l Lifetime) String() string {
	switch l {
	case Transient:
		return "Transient"
	case Singleton:
		return "Singleton"
	case Scoped:
		return "Scoped"
	default:
		return "Unknown"
	}
}

// ServiceDescriptor 服务描述符
type ServiceDescriptor struct {
	Name         string
	ServiceType  reflect.Type
	Factory      interface{}
	Lifetime     Lifetime
	Instance     interface{}
	Dependencies []string
}

// Container 依赖注入容器接口
type Container interface {
	Register(name string, factory interface{}, options ...Option) error
	RegisterSingleton(name string, factory interface{}) error
	RegisterTransient(name string, factory interface{}) error
	RegisterScoped(name string, factory interface{}) error
	RegisterType(serviceType reflect.Type, factory interface{}, options ...Option) error
	Resolve(name string, target interface{}) error
	ResolveByType(target interface{}) error
	MustResolve(name string, target interface{})
	MustResolveByType(target interface{})
	Get(name string) interface{} // 添加Get方法用于简单获取服务
	Build() error
	IsRegistered(name string) bool
	GetServices() map[string]*ServiceDescriptor
}

// ServiceProvider 服务提供者接口
type ServiceProvider interface {
	Register(container Container) error
	Boot(container Container) error
}

// Option 容器选项
type Option func(*ServiceDescriptor)

// WithLifetime 设置服务生命周期
func WithLifetime(lifetime Lifetime) Option {
	return func(desc *ServiceDescriptor) {
		desc.Lifetime = lifetime
	}
}

// WithDependencies 设置服务依赖
func WithDependencies(deps ...string) Option {
	return func(desc *ServiceDescriptor) {
		desc.Dependencies = deps
	}
}

// DefaultContainer 默认容器实现
type DefaultContainer struct {
	services    map[string]*ServiceDescriptor
	typeMapping map[reflect.Type]string
	mutex       sync.RWMutex
	built       bool
	scoped      map[string]interface{} // 作用域实例缓存
}

// NewContainer 创建新的容器
func NewContainer() Container {
	return &DefaultContainer{
		services:    make(map[string]*ServiceDescriptor),
		typeMapping: make(map[reflect.Type]string),
		mutex:       sync.RWMutex{},
		built:       false,
		scoped:      make(map[string]interface{}),
	}
}

// Register 注册服务
func (c *DefaultContainer) Register(name string, factory interface{}, options ...Option) error {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	if c.built {
		return fmt.Errorf("cannot register service after container is built")
	}

	if name == "" {
		return fmt.Errorf("service name cannot be empty")
	}

	if factory == nil {
		return fmt.Errorf("factory cannot be nil")
	}

	// 检查工厂函数类型
	factoryType := reflect.TypeOf(factory)
	if factoryType.Kind() != reflect.Func {
		return fmt.Errorf("factory must be a function")
	}

	// 获取返回类型
	var serviceType reflect.Type
	if factoryType.NumOut() > 0 {
		serviceType = factoryType.Out(0)
	}

	desc := &ServiceDescriptor{
		Name:        name,
		ServiceType: serviceType,
		Factory:     factory,
		Lifetime:    Transient,
	}

	for _, option := range options {
		option(desc)
	}

	c.services[name] = desc

	// 如果有服务类型，建立类型映射
	if serviceType != nil {
		c.typeMapping[serviceType] = name
	}

	return nil
}

// RegisterSingleton 注册单例服务
func (c *DefaultContainer) RegisterSingleton(name string, factory interface{}) error {
	return c.Register(name, factory, WithLifetime(Singleton))
}

// RegisterTransient 注册瞬态服务
func (c *DefaultContainer) RegisterTransient(name string, factory interface{}) error {
	return c.Register(name, factory, WithLifetime(Transient))
}

// RegisterScoped 注册作用域服务
func (c *DefaultContainer) RegisterScoped(name string, factory interface{}) error {
	return c.Register(name, factory, WithLifetime(Scoped))
}

// RegisterType 按类型注册服务
func (c *DefaultContainer) RegisterType(serviceType reflect.Type, factory interface{}, options ...Option) error {
	typeName := serviceType.String()
	return c.Register(typeName, factory, options...)
}

// Resolve 解析服务
func (c *DefaultContainer) Resolve(name string, target interface{}) error {
	c.mutex.RLock()
	defer c.mutex.RUnlock()

	desc, exists := c.services[name]
	if !exists {
		return fmt.Errorf("service '%s' not found", name)
	}

	instance, err := c.createInstance(desc)
	if err != nil {
		return err
	}

	return c.assignInstance(instance, target)
}

// ResolveByType 按类型解析服务
func (c *DefaultContainer) ResolveByType(target interface{}) error {
	targetType := reflect.TypeOf(target)
	if targetType.Kind() != reflect.Ptr {
		return fmt.Errorf("target must be a pointer")
	}

	// 查找类型映射
	elemType := targetType.Elem()
	if serviceName, exists := c.typeMapping[elemType]; exists {
		return c.Resolve(serviceName, target)
	}

	// 如果没有找到精确匹配，尝试按类型名查找
	typeName := elemType.String()
	return c.Resolve(typeName, target)
}

// MustResolve 解析服务，失败时panic
func (c *DefaultContainer) MustResolve(name string, target interface{}) {
	if err := c.Resolve(name, target); err != nil {
		panic(fmt.Sprintf("failed to resolve service '%s': %v", name, err))
	}
}

// MustResolveByType 按类型解析服务，失败时panic
func (c *DefaultContainer) MustResolveByType(target interface{}) {
	if err := c.ResolveByType(target); err != nil {
		panic(fmt.Sprintf("failed to resolve service by type: %v", err))
	}
}

// Get 获取服务实例（简化版本，直接返回interface{}）
func (c *DefaultContainer) Get(name string) interface{} {
	c.mutex.RLock()
	defer c.mutex.RUnlock()

	desc, exists := c.services[name]
	if !exists {
		return nil
	}

	instance, err := c.createInstance(desc)
	if err != nil {
		return nil
	}

	return instance
}

// IsRegistered 检查服务是否已注册
func (c *DefaultContainer) IsRegistered(name string) bool {
	c.mutex.RLock()
	defer c.mutex.RUnlock()
	_, exists := c.services[name]
	return exists
}

// GetServices 获取所有服务描述符
func (c *DefaultContainer) GetServices() map[string]*ServiceDescriptor {
	c.mutex.RLock()
	defer c.mutex.RUnlock()

	// 返回副本以避免并发修改
	result := make(map[string]*ServiceDescriptor)
	for k, v := range c.services {
		result[k] = v
	}
	return result
}

// Build 构建容器
func (c *DefaultContainer) Build() error {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	if c.built {
		return fmt.Errorf("container is already built")
	}

	// 验证依赖关系
	if err := c.validateDependencies(); err != nil {
		return fmt.Errorf("dependency validation failed: %w", err)
	}

	c.built = true
	return nil
}

// createInstance 创建服务实例
func (c *DefaultContainer) createInstance(desc *ServiceDescriptor) (interface{}, error) {
	// 检查单例实例
	if desc.Lifetime == Singleton && desc.Instance != nil {
		return desc.Instance, nil
	}

	// 检查作用域实例
	if desc.Lifetime == Scoped {
		if instance, exists := c.scoped[desc.Name]; exists {
			return instance, nil
		}
	}

	factoryValue := reflect.ValueOf(desc.Factory)
	if factoryValue.Kind() != reflect.Func {
		return nil, fmt.Errorf("factory must be a function")
	}

	factoryType := factoryValue.Type()

	// 准备工厂函数参数
	args := make([]reflect.Value, factoryType.NumIn())
	for i := 0; i < factoryType.NumIn(); i++ {
		paramType := factoryType.In(i)

		// 尝试解析参数
		paramValue := reflect.New(paramType)
		if err := c.ResolveByType(paramValue.Interface()); err != nil {
			return nil, fmt.Errorf("failed to resolve dependency %s: %w", paramType.String(), err)
		}
		args[i] = paramValue.Elem()
	}

	// 调用工厂函数
	results := factoryValue.Call(args)
	if len(results) == 0 {
		return nil, fmt.Errorf("factory must return at least one value")
	}

	// 检查是否返回错误
	if len(results) > 1 {
		if err, ok := results[1].Interface().(error); ok && err != nil {
			return nil, fmt.Errorf("factory returned error: %w", err)
		}
	}

	instance := results[0].Interface()

	// 缓存实例
	switch desc.Lifetime {
	case Singleton:
		desc.Instance = instance
	case Scoped:
		c.scoped[desc.Name] = instance
	}

	return instance, nil
}

// assignInstance 分配实例到目标
func (c *DefaultContainer) assignInstance(instance, target interface{}) error {
	targetValue := reflect.ValueOf(target)
	if targetValue.Kind() != reflect.Ptr {
		return fmt.Errorf("target must be a pointer")
	}

	instanceValue := reflect.ValueOf(instance)
	targetElemType := targetValue.Type().Elem()

	// 检查类型兼容性
	if !instanceValue.Type().AssignableTo(targetElemType) {
		return fmt.Errorf("cannot assign %s to %s", instanceValue.Type(), targetElemType)
	}

	targetValue.Elem().Set(instanceValue)
	return nil
}

// validateDependencies 验证依赖关系
func (c *DefaultContainer) validateDependencies() error {
	visited := make(map[string]bool)
	visiting := make(map[string]bool)

	for name := range c.services {
		if err := c.checkCircularDependency(name, visited, visiting); err != nil {
			return err
		}
	}

	return nil
}

// checkCircularDependency 检查循环依赖
func (c *DefaultContainer) checkCircularDependency(serviceName string, visited, visiting map[string]bool) error {
	if visiting[serviceName] {
		return fmt.Errorf("circular dependency detected for service '%s'", serviceName)
	}

	if visited[serviceName] {
		return nil
	}

	visiting[serviceName] = true

	desc, exists := c.services[serviceName]
	if !exists {
		return fmt.Errorf("service '%s' not found", serviceName)
	}

	// 检查显式依赖
	for _, dep := range desc.Dependencies {
		if err := c.checkCircularDependency(dep, visited, visiting); err != nil {
			return err
		}
	}

	// 检查工厂函数参数依赖
	if desc.Factory != nil {
		factoryType := reflect.TypeOf(desc.Factory)
		if factoryType.Kind() == reflect.Func {
			for i := 0; i < factoryType.NumIn(); i++ {
				paramType := factoryType.In(i)
				if depName, exists := c.typeMapping[paramType]; exists {
					if err := c.checkCircularDependency(depName, visited, visiting); err != nil {
						return err
					}
				}
			}
		}
	}

	visiting[serviceName] = false
	visited[serviceName] = true

	return nil
}

// ClearScoped 清除作用域实例缓存
func (c *DefaultContainer) ClearScoped() {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	c.scoped = make(map[string]interface{})
}
