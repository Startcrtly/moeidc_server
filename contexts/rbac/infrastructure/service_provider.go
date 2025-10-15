package infrastructure

import (
	"fmt"

	"moeserver/contexts/rbac/application"
	"moeserver/contexts/rbac/domain"
	sharedInfra "moeserver/shared/infrastructure"

	"gorm.io/gorm"
)

// RBACServiceProvider RBAC服务提供者
type RBACServiceProvider struct {
	db     *gorm.DB
	cache  sharedInfra.Cache
	logger sharedInfra.Logger
}

// NewRBACServiceProvider 创建RBAC服务提供者
func NewRBACServiceProvider(db *gorm.DB, cache sharedInfra.Cache, logger sharedInfra.Logger) *RBACServiceProvider {
	return &RBACServiceProvider{
		db:     db,
		cache:  cache,
		logger: logger,
	}
}

// ProvideRBACRepository 提供RBAC仓储
func (p *RBACServiceProvider) ProvideRBACRepository() domain.RBACRepository {
	return NewRBACRepository(p.db)
}

// ProvidePermissionCacheRepository 提供权限缓存仓储
func (p *RBACServiceProvider) ProvidePermissionCacheRepository() application.PermissionCacheRepository {
	return NewPermissionCacheRepository(p.cache)
}

// ProvideAuditRepository 提供审计仓储
func (p *RBACServiceProvider) ProvideAuditRepository() application.AuditRepository {
	return NewAuditRepository(p.db)
}

// ProvideAuditLogger 提供审计日志
func (p *RBACServiceProvider) ProvideAuditLogger() application.AuditLogger {
	auditRepo := p.ProvideAuditRepository()
	return NewAuditLogger(p.logger, auditRepo)
}

// ProvideAuthorizationService 提供权限验证服务
func (p *RBACServiceProvider) ProvideAuthorizationService() application.AuthorizationService {
	rbacRepo := p.ProvideRBACRepository()
	cacheRepo := p.ProvidePermissionCacheRepository()
	auditLogger := p.ProvideAuditLogger()

	return application.NewAuthorizationService(rbacRepo, cacheRepo, auditLogger)
}

// ProvideRoleService 提供角色服务
func (p *RBACServiceProvider) ProvideRoleService() application.RoleService {
	rbacRepo := p.ProvideRBACRepository()
	return application.NewRoleService(rbacRepo)
}

// ProvidePermissionService 提供权限服务
func (p *RBACServiceProvider) ProvidePermissionService() application.PermissionService {
	rbacRepo := p.ProvideRBACRepository()
	return application.NewPermissionService(rbacRepo)
}

// ProvideUserRoleService 提供用户角色服务
func (p *RBACServiceProvider) ProvideUserRoleService() application.UserRoleService {
	rbacRepo := p.ProvideRBACRepository()
	return application.NewUserRoleService(rbacRepo)
}

// ProvideRBACApplicationService 提供RBAC应用服务
func (p *RBACServiceProvider) ProvideRBACApplicationService() application.RBACApplicationService {
	authorizationService := p.ProvideAuthorizationService()
	roleService := p.ProvideRoleService()
	permissionService := p.ProvidePermissionService()
	userRoleService := p.ProvideUserRoleService()
	rbacRepo := p.ProvideRBACRepository()
	cacheRepo := p.ProvidePermissionCacheRepository()
	auditLogger := p.ProvideAuditLogger()

	return application.NewRBACApplicationService(
		authorizationService,
		roleService,
		permissionService,
		userRoleService,
		rbacRepo,
		cacheRepo,
		auditLogger,
	)
}

// RegisterServices 注册所有RBAC服务
func (p *RBACServiceProvider) RegisterServices() map[string]interface{} {
	services := make(map[string]interface{})

	// 基础设施层服务
	services["rbac.repository"] = p.ProvideRBACRepository()
	services["rbac.cache_repository"] = p.ProvidePermissionCacheRepository()
	services["rbac.audit_repository"] = p.ProvideAuditRepository()
	services["rbac.audit_logger"] = p.ProvideAuditLogger()

	// 应用层服务
	services["rbac.authorization_service"] = p.ProvideAuthorizationService()
	services["rbac.role_service"] = p.ProvideRoleService()
	services["rbac.permission_service"] = p.ProvidePermissionService()
	services["rbac.user_role_service"] = p.ProvideUserRoleService()
	services["rbac.application_service"] = p.ProvideRBACApplicationService()

	return services
}

// GetServiceNames 获取服务名称列表
func (p *RBACServiceProvider) GetServiceNames() []string {
	return []string{
		"rbac.repository",
		"rbac.cache_repository",
		"rbac.audit_repository",
		"rbac.audit_logger",
		"rbac.authorization_service",
		"rbac.role_service",
		"rbac.permission_service",
		"rbac.user_role_service",
		"rbac.application_service",
	}
}

// ValidateServices 验证服务配置
func (p *RBACServiceProvider) ValidateServices() error {
	if p.db == nil {
		return fmt.Errorf("database connection is required")
	}
	if p.cache == nil {
		return fmt.Errorf("cache connection is required")
	}
	if p.logger == nil {
		return fmt.Errorf("logger is required")
	}
	return nil
}

// Cleanup 清理资源
func (p *RBACServiceProvider) Cleanup() error {
	// 这里可以添加清理逻辑，比如关闭连接等
	return nil
}
