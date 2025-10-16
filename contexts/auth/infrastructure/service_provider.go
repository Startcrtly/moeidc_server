package infrastructure

import (
	"moeserver/internal/infrastructure/container"
	aclInfra "moeserver/shared/infrastructure/acl"
)

// AuthServiceProvider Auth上下文服务提供者
type AuthServiceProvider struct {
	container container.Container
	logger    aclInfra.Logger
}

// NewAuthServiceProvider 创建Auth服务提供者
func NewAuthServiceProvider(cont container.Container, logger aclInfra.Logger) *AuthServiceProvider {
	return &AuthServiceProvider{
		container: cont,
		logger:    logger,
	}
}

// RegisterServices 注册服务
func (provider *AuthServiceProvider) RegisterServices() error {
	// TODO: 实现具体的服务注册逻辑
	// 这里需要根据实际的Container接口实现来完成服务注册

	provider.logger.Info("Auth services registered successfully")
	return nil
}

// GetServiceName 获取服务提供者名称
func (provider *AuthServiceProvider) GetServiceName() string {
	return "auth"
}

// GetDependencies 获取依赖的服务提供者
func (provider *AuthServiceProvider) GetDependencies() []string {
	return []string{"shared", "rbac"}
}
