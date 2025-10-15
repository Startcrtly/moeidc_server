package container

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
)

// Application 应用程序接口
type Application interface {
	RegisterServices() error
	Configure() error
	Start(ctx context.Context) error
	Stop(ctx context.Context) error
}

// ApplicationBuilder 应用程序构建器
type ApplicationBuilder struct {
	container Container
	manager   *ServiceProviderManager
	services  []func(Container) error
}

// NewApplicationBuilder 创建应用程序构建器
func NewApplicationBuilder() *ApplicationBuilder {
	container := New()
	return &ApplicationBuilder{
		container: container,
		manager:   NewServiceProviderManager(container),
		services:  make([]func(Container) error, 0),
	}
}

// AddServiceProvider 添加服务提供者
func (b *ApplicationBuilder) AddServiceProvider(provider ServiceProvider) *ApplicationBuilder {
	b.manager.AddProvider(provider)
	return b
}

// AddService 添加服务注册函数
func (b *ApplicationBuilder) AddService(serviceFunc func(Container) error) *ApplicationBuilder {
	b.services = append(b.services, serviceFunc)
	return b
}

// ConfigureServices 配置服务
func (b *ApplicationBuilder) ConfigureServices(configFunc func(Container) error) *ApplicationBuilder {
	return b.AddService(configFunc)
}

// Build 构建应用程序
func (b *ApplicationBuilder) Build() (*DefaultApplication, error) {
	// 注册所有服务提供者
	if err := b.manager.RegisterAll(); err != nil {
		return nil, fmt.Errorf("failed to register service providers: %w", err)
	}

	// 执行自定义服务注册
	for _, serviceFunc := range b.services {
		if err := serviceFunc(b.container); err != nil {
			return nil, fmt.Errorf("failed to register custom services: %w", err)
		}
	}

	// 构建容器
	if err := b.container.Build(); err != nil {
		return nil, fmt.Errorf("failed to build container: %w", err)
	}

	// 启动所有服务提供者
	if err := b.manager.BootAll(); err != nil {
		return nil, fmt.Errorf("failed to boot service providers: %w", err)
	}

	return &DefaultApplication{
		container: b.container,
		manager:   b.manager,
	}, nil
}

// DefaultApplication 默认应用程序实现
type DefaultApplication struct {
	container Container
	manager   *ServiceProviderManager
}

// GetContainer 获取容器
func (a *DefaultApplication) GetContainer() Container {
	return a.container
}

// RegisterServices 注册服务（已在构建时完成）
func (a *DefaultApplication) RegisterServices() error {
	return nil
}

// Configure 配置应用程序
func (a *DefaultApplication) Configure() error {
	// 可以在这里添加额外的配置逻辑
	return nil
}

// Start 启动应用程序
func (a *DefaultApplication) Start(ctx context.Context) error {
	log.Println("Application starting...")
	
	// 这里可以启动各种服务，如HTTP服务器、消息队列消费者等
	// 具体实现会在后续任务中完成
	
	log.Println("Application started successfully")
	return nil
}

// Stop 停止应用程序
func (a *DefaultApplication) Stop(ctx context.Context) error {
	log.Println("Application stopping...")
	
	// 这里可以优雅关闭各种服务
	// 清理资源等
	
	log.Println("Application stopped")
	return nil
}

// Run 运行应用程序（包含优雅关闭）
func (a *DefaultApplication) Run() error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// 启动应用程序
	if err := a.Start(ctx); err != nil {
		return fmt.Errorf("failed to start application: %w", err)
	}

	// 等待中断信号
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Received shutdown signal")

	// 停止应用程序
	if err := a.Stop(ctx); err != nil {
		return fmt.Errorf("failed to stop application: %w", err)
	}

	return nil
}

// ApplicationHost 应用程序主机
type ApplicationHost struct {
	app Application
}

// NewApplicationHost 创建应用程序主机
func NewApplicationHost(app Application) *ApplicationHost {
	return &ApplicationHost{app: app}
}

// Run 运行应用程序
func (h *ApplicationHost) Run() error {
	// 注册服务
	if err := h.app.RegisterServices(); err != nil {
		return fmt.Errorf("failed to register services: %w", err)
	}

	// 配置应用程序
	if err := h.app.Configure(); err != nil {
		return fmt.Errorf("failed to configure application: %w", err)
	}

	// 启动应用程序
	ctx := context.Background()
	if err := h.app.Start(ctx); err != nil {
		return fmt.Errorf("failed to start application: %w", err)
	}

	// 等待关闭信号
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	// 停止应用程序
	if err := h.app.Stop(ctx); err != nil {
		return fmt.Errorf("failed to stop application: %w", err)
	}

	return nil
}