package container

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

// ConfigServiceProvider 配置服务提供者
type ConfigServiceProvider struct {
	*BaseServiceProvider
}

// NewConfigServiceProvider 创建配置服务提供者
func NewConfigServiceProvider() *ConfigServiceProvider {
	return &ConfigServiceProvider{
		BaseServiceProvider: NewBaseServiceProvider("config", "Configuration service provider"),
	}
}

// Register 注册配置相关服务
func (p *ConfigServiceProvider) Register(container Container) error {
	// 注册配置加载器
	err := container.RegisterSingleton("config.loader", func() interface{} {
		return &ConfigLoader{}
	})
	if err != nil {
		return fmt.Errorf("failed to register config loader: %w", err)
	}

	// 注册配置管理器
	err = container.RegisterSingleton("config.manager", func(loader *ConfigLoader) interface{} {
		return &ConfigManager{loader: loader}
	})
	if err != nil {
		return fmt.Errorf("failed to register config manager: %w", err)
	}

	return nil
}

// LoggingServiceProvider 日志服务提供者
type LoggingServiceProvider struct {
	*BaseServiceProvider
}

// NewLoggingServiceProvider 创建日志服务提供者
func NewLoggingServiceProvider() *LoggingServiceProvider {
	return &LoggingServiceProvider{
		BaseServiceProvider: NewBaseServiceProvider("logging", "Logging service provider"),
	}
}

// Register 注册日志相关服务
func (p *LoggingServiceProvider) Register(container Container) error {
	// 注册日志工厂
	err := container.RegisterSingleton("logger.factory", func() interface{} {
		return &LoggerFactory{}
	})
	if err != nil {
		return fmt.Errorf("failed to register logger factory: %w", err)
	}

	// 注册默认日志器
	err = container.RegisterSingleton("logger", func(factory *LoggerFactory) interface{} {
		return factory.CreateLogger("default")
	})
	if err != nil {
		return fmt.Errorf("failed to register logger: %w", err)
	}

	return nil
}

// DatabaseServiceProvider 数据库服务提供者
type DatabaseServiceProvider struct {
	*BaseServiceProvider
}

// NewDatabaseServiceProvider 创建数据库服务提供者
func NewDatabaseServiceProvider() *DatabaseServiceProvider {
	return &DatabaseServiceProvider{
		BaseServiceProvider: NewBaseServiceProvider("database", "Database service provider"),
	}
}

// Register 注册数据库相关服务
func (p *DatabaseServiceProvider) Register(container Container) error {
	// 注册数据库连接工厂
	err := container.RegisterSingleton("db.factory", func(config *ConfigManager) interface{} {
		return &DatabaseFactory{config: config}
	})
	if err != nil {
		return fmt.Errorf("failed to register database factory: %w", err)
	}

	// 注册数据库连接
	err = container.RegisterSingleton("db.connection", func(factory *DatabaseFactory) interface{} {
		conn, connErr := factory.CreateConnection()
		if connErr != nil {
			panic(fmt.Sprintf("failed to create database connection: %v", connErr))
		}
		return conn
	})
	if err != nil {
		return fmt.Errorf("failed to register database connection: %w", err)
	}

	// 注册工作单元 - 移除参数依赖以避免循环依赖
	err = container.RegisterScoped("unit_of_work", func() (*DatabaseUnitOfWork, error) {
		return &DatabaseUnitOfWork{}, nil
	})
	if err != nil {
		return fmt.Errorf("failed to register unit of work: %w", err)
	}

	return nil
}

// 临时占位符类型，实际实现会在后续任务中完成
type ConfigLoader struct{}
type ConfigManager struct{ loader *ConfigLoader }
type LoggerFactory struct{}
type DatabaseFactory struct{ config *ConfigManager }
type DatabaseUnitOfWork struct {
	connection interface{}
}

// SetConnection 设置数据库连接（延迟注入）
func (uow *DatabaseUnitOfWork) SetConnection(conn interface{}) {
	uow.connection = conn
}

func (f *LoggerFactory) CreateLogger(name string) interface{} {
	return &struct{ name string }{name: name}
}

func (f *DatabaseFactory) CreateConnection() (interface{}, error) {
	return &struct{ dsn string }{dsn: "placeholder"}, nil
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
