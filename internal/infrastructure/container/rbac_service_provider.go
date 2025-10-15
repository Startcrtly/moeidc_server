package container

import (
	"context"
	"fmt"
	"time"

	"moeserver/internal/application"
	"moeserver/internal/domain"
	"moeserver/internal/infrastructure/config"
	"moeserver/internal/infrastructure/logging"
	"moeserver/internal/infrastructure/persistence"
	httpInterface "moeserver/internal/interfaces/http"

	"gorm.io/gorm"
)

// RBACServiceProvider RBAC服务提供者
type RBACServiceProvider struct {
	*BaseServiceProvider
}

// NewRBACServiceProvider 创建RBAC服务提供者
func NewRBACServiceProvider() *RBACServiceProvider {
	return &RBACServiceProvider{
		BaseServiceProvider: NewBaseServiceProvider("rbac", "RBAC service provider"),
	}
}

// Register 注册RBAC相关服务
func (p *RBACServiceProvider) Register(container Container) error {
	// 注册RBAC仓储
	err := container.RegisterSingleton("rbac.repository", func(db *gorm.DB) domain.RBACRepository {
		return persistence.NewRBACRepository(db)
	})
	if err != nil {
		return fmt.Errorf("failed to register RBAC repository: %w", err)
	}

	// 注册DragonflyDB客户端
	err = container.RegisterSingleton("dragonfly.client", func(cfg *config.Config) persistence.DragonflyClient {
		return persistence.NewRedisDragonflyClient(cfg.DragonflyDB.GetDragonflyDBAddr(), cfg.DragonflyDB.Password, cfg.DragonflyDB.Database)
	})
	if err != nil {
		return fmt.Errorf("failed to register DragonflyDB client: %w", err)
	}

	// 注册权限缓存仓储
	err = container.RegisterSingleton("rbac.cache", func(client persistence.DragonflyClient) persistence.RBACCache {
		config := persistence.DefaultRBACCacheConfig()
		return persistence.NewDragonflyRBACCache(client, config)
	})
	if err != nil {
		return fmt.Errorf("failed to register permission cache: %w", err)
	}

	// 注册缓存一致性RBAC仓储（包装原始仓储）
	err = container.RegisterSingleton("rbac.cached_repository", func(
		baseRepo domain.RBACRepository,
		cache persistence.RBACCache,
		logger logging.Logger,
	) domain.RBACRepository {
		return persistence.NewCachedRBACRepository(baseRepo, cache, logger)
	})
	if err != nil {
		return fmt.Errorf("failed to register cached RBAC repository: %w", err)
	}

	// 注册缓存一致性监控器
	err = container.RegisterSingleton("rbac.cache_consistency_monitor", func(
		cache persistence.RBACCache,
		repo domain.RBACRepository,
		cfg *config.Config,
	) *persistence.CacheConsistencyMonitor {
		config := &persistence.CacheConsistencyConfig{
			ValidationInterval:     30 * time.Second,  // 默认值
			BatchSize:              100,               // 默认值
			InconsistencyThreshold: 10,                // 默认值
			AutoRepair:             true,              // 默认值
			ValidationTimeout:      5 * time.Second,  // 默认值
			EnableMonitoring:       cfg.RBAC.Cache.Enabled,
		}
		return persistence.NewCacheConsistencyMonitor(cache, repo, config)
	})
	if err != nil {
		return fmt.Errorf("failed to register cache consistency monitor: %w", err)
	}

	// 注册异步缓存预加载器
	err = container.RegisterSingleton("rbac.async_cache_preloader", func(
		cache persistence.RBACCache,
		repo domain.RBACRepository,
		cfg *config.Config,
	) *persistence.AsyncCachePreloader {
		config := &persistence.PreloaderConfig{
			WorkerCount:    4,                    // 默认值
			QueueSize:      1000,                 // 默认值
			PreloadTimeout: 30 * time.Second,    // 默认值
			BatchSize:      50,                   // 默认值
			Strategy: persistence.PreloadStrategy{
				PreloadUserPermissions:        true,  // 默认值
				PreloadRolePermissions:        true,  // 默认值
				PreloadUserRoles:              true,  // 默认值
				PreloadCommonPermissionChecks: true,  // 默认值
				EnableSmartPrediction:         false, // 默认值
			},
			EnablePreload:  cfg.RBAC.PreloadCache,
			WarmupInterval: 1 * time.Hour,        // 默认值
		}
		return persistence.NewAsyncCachePreloader(cache, repo, config)
	})
	if err != nil {
		return fmt.Errorf("failed to register async cache preloader: %w", err)
	}

	// 注册审计日志服务
	err = container.RegisterSingleton("rbac.audit_logger", func(logger logging.Logger) application.AuditLogger {
		return application.NewSimpleAuditLogger(logger)
	})
	if err != nil {
		return fmt.Errorf("failed to register audit logger: %w", err)
	}

	// 注册角色服务
	err = container.RegisterSingleton("rbac.role_service", func(cachedRepo domain.RBACRepository) application.RoleService {
		return application.NewRoleService(cachedRepo)
	})
	if err != nil {
		return fmt.Errorf("failed to register role service: %w", err)
	}

	// 注册权限服务
	err = container.RegisterSingleton("rbac.permission_service", func(cachedRepo domain.RBACRepository) application.PermissionService {
		return application.NewPermissionService(cachedRepo)
	})
	if err != nil {
		return fmt.Errorf("failed to register permission service: %w", err)
	}

	// 注册用户角色服务
	err = container.RegisterSingleton("rbac.user_role_service", func(cachedRepo domain.RBACRepository) application.UserRoleService {
		return application.NewUserRoleService(cachedRepo)
	})
	if err != nil {
		return fmt.Errorf("failed to register user role service: %w", err)
	}

	// 注册授权服务
	err = container.RegisterSingleton("rbac.authorization_service", func(
		cachedRepo domain.RBACRepository,
		cache application.PermissionCacheRepository,
		auditLogger application.AuditLogger,
	) application.AuthorizationService {
		return application.NewAuthorizationService(cachedRepo, cache, auditLogger)
	})
	if err != nil {
		return fmt.Errorf("failed to register authorization service: %w", err)
	}

	// 注册权限中间件
	err = container.RegisterSingleton("rbac.permission_middleware", func(
		authService application.AuthorizationService,
		logger logging.Logger,
	) *httpInterface.PermissionMiddleware {
		return httpInterface.NewPermissionMiddleware(authService, logger)
	})
	if err != nil {
		return fmt.Errorf("failed to register permission middleware: %w", err)
	}

	return nil
}

// Boot 启动RBAC服务
func (p *RBACServiceProvider) Boot(container Container) error {
	// 启动缓存一致性监控器
	var monitor *persistence.CacheConsistencyMonitor
	err := container.Resolve("rbac.cache_consistency_monitor", &monitor)
	if err != nil {
		return fmt.Errorf("failed to resolve cache consistency monitor: %w", err)
	}
	if err = monitor.Start(context.Background()); err != nil {
		return fmt.Errorf("failed to start cache consistency monitor: %w", err)
	}

	// 启动异步缓存预加载器
	var preloader *persistence.AsyncCachePreloader
	err = container.Resolve("rbac.async_cache_preloader", &preloader)
	if err != nil {
		return fmt.Errorf("failed to resolve async cache preloader: %w", err)
	}
	if err = preloader.Start(context.Background()); err != nil {
		return fmt.Errorf("failed to start async cache preloader: %w", err)
	}

	return nil
}
