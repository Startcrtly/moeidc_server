package infrastructure

import (
	"fmt"

	"moeserver/shared/infrastructure/container"
	"moeserver/shared/infrastructure/events"
	"moeserver/shared/infrastructure/logging"
)

// CommunicationServiceProvider 上下文间通信服务提供者
type CommunicationServiceProvider struct {
	name        string
	description string
}

// NewCommunicationServiceProvider 创建通信服务提供者
func NewCommunicationServiceProvider() *CommunicationServiceProvider {
	return &CommunicationServiceProvider{
		name:        "communication",
		description: "Context communication service provider",
	}
}

// Register 注册通信相关服务
func (p *CommunicationServiceProvider) Register(c container.Container) error {
	// 注册上下文间通信管理器
	err := c.RegisterSingleton("context_communication_manager", func() interface{} {
		eventBus := c.Get("shared.event_bus").(events.EventBus)
		logger := c.Get("shared.logger").(logging.Logger)

		// 使用正确的构造函数参数类型
		return NewContextCommunicationManager(c, eventBus, logger)
	})
	if err != nil {
		return fmt.Errorf("failed to register context communication manager: %w", err)
	}

	return nil
}

// Boot 启动通信服务
func (p *CommunicationServiceProvider) Boot(c container.Container) error {
	// 启动上下文间通信管理器
	manager := c.Get("context_communication_manager").(*ContextCommunicationManager)
	if manager == nil {
		return fmt.Errorf("failed to resolve context communication manager")
	}

	// 注册各上下文的服务到通信管理器
	if err := p.registerContextServices(c, manager); err != nil {
		return fmt.Errorf("failed to register context services: %w", err)
	}

	return nil
}

// registerContextServices 注册各上下文的服务
func (p *CommunicationServiceProvider) registerContextServices(c container.Container, manager *ContextCommunicationManager) error {
	// 注册Auth上下文服务
	if authService := c.Get("auth.auth_service"); authService != nil {
		manager.RegisterContextService("auth", authService)
	}

	// 注册User上下文服务
	if userService := c.Get("user.user_service"); userService != nil {
		manager.RegisterContextService("user", userService)
	}

	// 注册RBAC上下文服务
	if rbacAuthService := c.Get("rbac.authorization_service"); rbacAuthService != nil {
		manager.RegisterContextService("rbac", rbacAuthService)
	}

	return nil
}
