package infrastructure

import (
	"fmt"
	"reflect"
)

// BaseServiceProvider 服务提供者基类
type BaseServiceProvider struct {
	name        string
	description string
}

// NewBaseServiceProvider 创建基础服务提供者
func NewBaseServiceProvider(name, description string) *BaseServiceProvider {
	return &BaseServiceProvider{
		name:        name,
		description: description,
	}
}

// Name 返回提供者名称
func (p *BaseServiceProvider) Name() string {
	return p.name
}

// Description 返回提供者描述
func (p *BaseServiceProvider) Description() string {
	return p.description
}

// Register 默认注册实现（空实现）
func (p *BaseServiceProvider) Register(container Container) error {
	return nil
}

// Boot 默认启动实现（空实现）
func (p *BaseServiceProvider) Boot(container Container) error {
	return nil
}

// ServiceProviderManager 服务提供者管理器
type ServiceProviderManager struct {
	providers []ServiceProvider
	container Container
}

// NewServiceProviderManager 创建服务提供者管理器
func NewServiceProviderManager(container Container) *ServiceProviderManager {
	return &ServiceProviderManager{
		providers: make([]ServiceProvider, 0),
		container: container,
	}
}

// AddProvider 添加服务提供者
func (m *ServiceProviderManager) AddProvider(provider ServiceProvider) {
	m.providers = append(m.providers, provider)
}

// RegisterAll 注册所有服务提供者
func (m *ServiceProviderManager) RegisterAll() error {
	for _, provider := range m.providers {
		if err := provider.Register(m.container); err != nil {
			return fmt.Errorf("failed to register provider: %w", err)
		}
	}
	return nil
}

// BootAll 启动所有服务提供者
func (m *ServiceProviderManager) BootAll() error {
	for _, provider := range m.providers {
		if err := provider.Boot(m.container); err != nil {
			return fmt.Errorf("failed to boot provider: %w", err)
		}
	}
	return nil
}

// GetProviders 获取所有提供者
func (m *ServiceProviderManager) GetProviders() []ServiceProvider {
	return m.providers
}

// AutoRegisterServices 自动注册服务（基于反射）
func AutoRegisterServices(container Container, services ...interface{}) error {
	for _, service := range services {
		serviceType := reflect.TypeOf(service)
		serviceName := serviceType.String()

		err := container.RegisterTransient(serviceName, func() interface{} {
			return service
		})
		if err != nil {
			return fmt.Errorf("failed to auto-register service %s: %w", serviceName, err)
		}
	}
	return nil
}

// RegisterByInterface 按接口注册服务
func RegisterByInterface[T any](container Container, name string, implementation T, lifetime Lifetime) error {
	return container.Register(name, func() T {
		return implementation
	}, WithLifetime(lifetime))
}