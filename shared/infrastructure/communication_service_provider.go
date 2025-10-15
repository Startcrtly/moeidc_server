package infrastructure

import (
	"fmt"
)

// CommunicationServiceProvider 上下文间通信服务提供者
type CommunicationServiceProvider struct {
	*BaseServiceProvider
}

// NewCommunicationServiceProvider 创建通信服务提供者
func NewCommunicationServiceProvider() *CommunicationServiceProvider {
	return &CommunicationServiceProvider{
		BaseServiceProvider: NewBaseServiceProvider("communication", "Context communication service provider"),
	}
}

// Register 注册通信相关服务
func (p *CommunicationServiceProvider) Register(c Container) error {
	// 注册事件总线
	err := c.RegisterSingleton("event_bus", func(logger Logger, config Config) EventBus {
		workerCount := config.GetInt("event_bus.worker_count")
		if workerCount <= 0 {
			workerCount = 4 // 默认值
		}
		
		queueSize := config.GetInt("event_bus.queue_size")
		if queueSize <= 0 {
			queueSize = 1000 // 默认值
		}

		if config.GetBool("event_bus.async") {
			return NewAsyncEventBus(workerCount, queueSize, logger)
		}
		return NewSyncEventBus(logger)
	})
	if err != nil {
		return fmt.Errorf("failed to register event bus: %w", err)
	}

	// 注册上下文桥接器
	err = c.RegisterSingleton("context_bridge", func(logger Logger) *ContextBridge {
		return NewContextBridge(logger)
	})
	if err != nil {
		return fmt.Errorf("failed to register context bridge: %w", err)
	}

	// 注册上下文服务注册表
	err = c.RegisterSingleton("context_service_registry", func(logger Logger) *ContextServiceRegistry {
		return NewContextServiceRegistry(logger)
	})
	if err != nil {
		return fmt.Errorf("failed to register context service registry: %w", err)
	}

	// 注册上下文间通信管理器
	err = c.RegisterSingleton("context_communication_manager", func(
		container Container,
		eventBus EventBus,
		logger Logger,
	) *ContextCommunicationManager {
		return NewContextCommunicationManager(container, eventBus, logger)
	})
	if err != nil {
		return fmt.Errorf("failed to register context communication manager: %w", err)
	}

	return nil
}

// Boot 启动通信服务
func (p *CommunicationServiceProvider) Boot(c Container) error {
	// 启动上下文间通信管理器
	var manager *ContextCommunicationManager
	if err := c.Resolve("context_communication_manager", &manager); err != nil {
		return fmt.Errorf("failed to resolve context communication manager: %w", err)
	}

	// 注册各上下文的服务到通信管理器
	if err := p.registerContextServices(c, manager); err != nil {
		return fmt.Errorf("failed to register context services: %w", err)
	}

	return nil
}

// registerContextServices 注册各上下文的服务
func (p *CommunicationServiceProvider) registerContextServices(c Container, manager *ContextCommunicationManager) error {
	// 注册Auth上下文服务
	var authService interface{}
	if err := c.Resolve("auth.auth_service", &authService); err == nil {
		manager.RegisterContextService("auth", authService)
	}

	// 注册User上下文服务
	var userService interface{}
	if err := c.Resolve("user.user_service", &userService); err == nil {
		manager.RegisterContextService("user", userService)
	}

	// 注册RBAC上下文服务
	var rbacAuthService interface{}
	if err := c.Resolve("rbac.authorization_service", &rbacAuthService); err == nil {
		manager.RegisterContextService("rbac", rbacAuthService)
	}

	return nil
}