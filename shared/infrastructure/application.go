package infrastructure

import (
	"context"
	"fmt"
	"moeserver/shared/infrastructure/container"
	"moeserver/shared/infrastructure/events"
	"moeserver/shared/infrastructure/logging"
	"os"
	"os/signal"
	"syscall"
	"time"
)

// Application 应用程序接口
type Application interface {
	RegisterServices() error
	Configure() error
	Start(ctx context.Context) error
	Stop(ctx context.Context) error
	GetContainer() container.Container
}

// ApplicationBuilder 应用程序构建器
type ApplicationBuilder struct {
	container container.Container
	manager   *container.ServiceProviderManager
	services  []func(container.Container) error
	config    Config
	logger    logging.Logger
}

// NewApplicationBuilder 创建应用程序构建器
func NewApplicationBuilder() *ApplicationBuilder {
	cont := container.NewContainer()
	return &ApplicationBuilder{
		container: cont,
		manager:   container.NewServiceProviderManager(cont),
		services:  make([]func(container.Container) error, 0),
	}
}

// AddServiceProvider 添加服务提供者
func (b *ApplicationBuilder) AddServiceProvider(provider container.ServiceProvider) *ApplicationBuilder {
	b.manager.AddProvider(provider)
	return b
}

// AddService 添加服务注册函数
func (b *ApplicationBuilder) AddService(serviceFunc func(container.Container) error) *ApplicationBuilder {
	b.services = append(b.services, serviceFunc)
	return b
}

// ConfigureServices 配置服务
func (b *ApplicationBuilder) ConfigureServices(configFunc func(container.Container) error) *ApplicationBuilder {
	return b.AddService(configFunc)
}

// WithConfig 设置配置
func (b *ApplicationBuilder) WithConfig(config Config) *ApplicationBuilder {
	b.config = config
	return b
}

// WithLogger 设置日志器
func (b *ApplicationBuilder) WithLogger(logger logging.Logger) *ApplicationBuilder {
	b.logger = logger
	return b
}

// Build 构建应用程序
func (b *ApplicationBuilder) Build() (*DefaultApplication, error) {
	// 注册基础服务
	if err := b.registerBaseServices(); err != nil {
		return nil, fmt.Errorf("failed to register base services: %w", err)
	}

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
		config:    b.config,
		logger:    b.logger,
	}, nil
}

// registerBaseServices 注册基础服务
func (b *ApplicationBuilder) registerBaseServices() error {
	// 注册配置服务
	if b.config != nil {
		err := b.container.RegisterSingleton("config", func() Config {
			return b.config
		})
		if err != nil {
			return fmt.Errorf("failed to register config: %w", err)
		}
	}

	// 注册日志服务
	if b.logger != nil {
		err := b.container.RegisterSingleton("logger", func() logging.Logger {
			return b.logger
		})
		if err != nil {
			return fmt.Errorf("failed to register logger: %w", err)
		}
	}

	return nil
}

// DefaultApplication 默认应用程序实现
type DefaultApplication struct {
	container container.Container
	manager   *container.ServiceProviderManager
	config    Config
	logger    logging.Logger
	running   bool
}

// GetContainer 获取容器
func (a *DefaultApplication) GetContainer() container.Container {
	return a.container
}

// RegisterServices 注册服务（已在构建时完成）
func (a *DefaultApplication) RegisterServices() error {
	return nil
}

// Configure 配置应用程序
func (a *DefaultApplication) Configure() error {
	a.logger.Info("Configuring application...")

	// 这里可以添加额外的配置逻辑
	// 例如：验证配置、设置默认值等

	a.logger.Info("Application configured successfully")
	return nil
}

// Start 启动应用程序
func (a *DefaultApplication) Start(ctx context.Context) error {
	if a.running {
		return fmt.Errorf("application is already running")
	}

	a.logger.Info("Starting application...")

	// 启动上下文间通信管理器
	var commManager *ContextCommunicationManager
	if err := a.container.Resolve("context_communication_manager", &commManager); err == nil {
		if err := commManager.Start(ctx); err != nil {
			return fmt.Errorf("failed to start context communication manager: %w", err)
		}
	}

	// 启动事件总线
	var eventBus events.EventBus
	if err := a.container.Resolve("event_bus", &eventBus); err == nil {
		if err := eventBus.Start(ctx); err != nil {
			return fmt.Errorf("failed to start event bus: %w", err)
		}
	}

	// 这里可以启动其他服务，如HTTP服务器、消息队列消费者等
	// 具体实现会在后续任务中完成

	a.running = true
	a.logger.Info("Application started successfully")
	return nil
}

// Stop 停止应用程序
func (a *DefaultApplication) Stop(ctx context.Context) error {
	if !a.running {
		return nil
	}

	a.logger.Info("Stopping application...")

	// 停止上下文间通信管理器
	var commManager *ContextCommunicationManager
	if err := a.container.Resolve("context_communication_manager", &commManager); err == nil {
		if err := commManager.Stop(ctx); err != nil {
			a.logger.Error("Failed to stop context communication manager", logging.NewField("error", err.Error()))
		}
	}

	// 停止事件总线
	var eventBus events.EventBus
	if err := a.container.Resolve("event_bus", &eventBus); err == nil {
		if err := eventBus.Stop(ctx); err != nil {
			a.logger.Error("Failed to stop event bus", logging.NewField("error", err.Error()))
		}
	}

	// 这里可以优雅关闭其他服务
	// 清理资源等

	a.running = false
	a.logger.Info("Application stopped successfully")
	return nil
}

// Run 运行应用程序（包含优雅关闭）
func (a *DefaultApplication) Run() error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// 配置应用程序
	if err := a.Configure(); err != nil {
		return fmt.Errorf("failed to configure application: %w", err)
	}

	// 启动应用程序
	if err := a.Start(ctx); err != nil {
		return fmt.Errorf("failed to start application: %w", err)
	}

	// 等待中断信号
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	a.logger.Info("Received shutdown signal")

	// 创建关闭超时上下文
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer shutdownCancel()

	// 停止应用程序
	if err := a.Stop(shutdownCtx); err != nil {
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
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := h.app.Stop(shutdownCtx); err != nil {
		return fmt.Errorf("failed to stop application: %w", err)
	}

	return nil
}

// HealthChecker 健康检查接口
type HealthChecker interface {
	Check(ctx context.Context) error
	Name() string
}

// HealthCheckManager 健康检查管理器
type HealthCheckManager struct {
	checkers []HealthChecker
	logger   logging.Logger
}

// NewHealthCheckManager 创建健康检查管理器
func NewHealthCheckManager(logger logging.Logger) *HealthCheckManager {
	return &HealthCheckManager{
		checkers: make([]HealthChecker, 0),
		logger:   logger,
	}
}

// AddChecker 添加健康检查器
func (manager *HealthCheckManager) AddChecker(checker HealthChecker) {
	manager.checkers = append(manager.checkers, checker)
	manager.logger.Info("Health checker added", logging.NewField("checker", checker.Name()))
}

// CheckAll 执行所有健康检查
func (manager *HealthCheckManager) CheckAll(ctx context.Context) map[string]error {
	results := make(map[string]error)

	for _, checker := range manager.checkers {
		err := checker.Check(ctx)
		results[checker.Name()] = err

		if err != nil {
			manager.logger.Error("Health check failed",
				logging.NewField("checker", checker.Name()),
				logging.NewField("error", err.Error()),
			)
		} else {
			manager.logger.Debug("Health check passed", logging.NewField("checker", checker.Name()))
		}
	}

	return results
}

// IsHealthy 检查整体健康状态
func (manager *HealthCheckManager) IsHealthy(ctx context.Context) bool {
	results := manager.CheckAll(ctx)

	for _, err := range results {
		if err != nil {
			return false
		}
	}

	return true
}
