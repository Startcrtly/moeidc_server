package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"moeserver/internal/application"
	"moeserver/internal/infrastructure/auth"
	"moeserver/internal/infrastructure/config"
	"moeserver/internal/infrastructure/logging"
	"moeserver/internal/infrastructure/persistence"
	httpInterface "moeserver/internal/interfaces/http"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
)

func main() {
	// 加载.env文件
	if err := godotenv.Load(); err != nil {
		log.Printf("Warning: Could not load .env file: %v", err)
	}

	// 创建上下文
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// 初始化配置
	cfg := initConfig()

	// 初始化日志
	logger := initLogger(cfg)
	logger.Info("Starting moeserver API Server")

	// 初始化数据库
	db := initDatabase(cfg, logger)

	// 初始化服务
	services := initServices(cfg, logger, db)

	// 初始化HTTP服务器
	server := initHTTPServer(cfg, logger, services)

	// 启动服务器
	go func() {
		logger.Info("Starting server", logging.NewField("address", server.Addr))
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("Server failed to start", logging.NewField("error", err.Error()))
			os.Exit(1)
		}
	}()

	// 等待中断信号
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	select {
	case <-quit:
		logger.Info("Shutdown signal received")
	case <-ctx.Done():
		logger.Info("Context cancelled")
	}

	// 优雅关闭
	logger.Info("Shutting down server...")
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer shutdownCancel()

	// 关闭审计日志系统
	if services.AuditLogger != nil {
		if shutdownable, ok := services.AuditLogger.(interface {
			Shutdown(context.Context) error
		}); ok {
			if err := shutdownable.Shutdown(shutdownCtx); err != nil {
				logger.Error("Failed to shutdown audit logger", logging.NewField("error", err.Error()))
			} else {
				logger.Info("Audit logger shutdown completed")
			}
		}
	}

	if err := server.Shutdown(shutdownCtx); err != nil {
		logger.Error("Server forced to shutdown", logging.NewField("error", err.Error()))
	}

	logger.Info("Server exited")
}

// initConfig 初始化配置
func initConfig() *config.Config {
	cfg := &config.Config{}

	// 应用默认值
	cfg.ApplyDefaults()

	// 应用环境变量
	cfg.ApplyEnvironmentVariables()

	return cfg
}

// initLogger 初始化日志
func initLogger(cfg *config.Config) logging.Logger {
	// 转换日志级别
	var level logging.LogLevel
	switch cfg.Logger.Level {
	case "debug":
		level = logging.DebugLevel
	case "info":
		level = logging.InfoLevel
	case "warn":
		level = logging.WarnLevel
	case "error":
		level = logging.ErrorLevel
	default:
		level = logging.InfoLevel
	}

	// 转换配置
	zapConfig := &logging.ZapLoggerConfig{
		Level:      level,
		Format:     cfg.Logger.Format,
		Output:     cfg.Logger.Output,
		Filename:   cfg.Logger.Filename,
		MaxSize:    cfg.Logger.MaxSize,
		MaxBackups: cfg.Logger.MaxBackups,
		MaxAge:     cfg.Logger.MaxAge,
		Compress:   cfg.Logger.Compress,
	}

	logger, err := logging.NewZapLogger(zapConfig)
	if err != nil {
		log.Fatalf("Failed to initialize logger: %v", err)
	}
	return logger
}

// initDatabase 初始化数据库
func initDatabase(cfg *config.Config, logger logging.Logger) *persistence.Database {
	db, err := persistence.NewDatabase(cfg.Database)
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}

	// 运行数据库迁移
	if err := runDatabaseMigrations(db, logger); err != nil {
		log.Fatalf("Failed to run database migrations: %v", err)
	}

	logger.Info("Database initialized successfully")
	return db
}

// runDatabaseMigrations 运行数据库迁移
func runDatabaseMigrations(db *persistence.Database, logger logging.Logger) error {
	logger.Info("Running database migrations")

	// 创建迁移管理器
	migrationManager := persistence.NewMigrationManager(db.DB())

	// 添加RBAC迁移
	rbacMigration := persistence.NewRBACMigration()
	migrationManager.AddMigration(rbacMigration)

	// 执行迁移
	ctx := context.Background()
	if err := migrationManager.Migrate(ctx); err != nil {
		return fmt.Errorf("failed to execute migrations: %w", err)
	}

	logger.Info("Database migrations completed successfully")
	return nil
}

// Services 服务容器
type Services struct {
	AuthService          *application.AuthService
	RoleService          application.RoleService
	PermissionService    application.PermissionService
	UserRoleService      application.UserRoleService
	AuthorizationService application.AuthorizationService
	PermissionMiddleware *httpInterface.PermissionMiddleware
	MiddlewareManager    *httpInterface.MiddlewareManager
	AuditLogger          application.AuditLogger
}

// initServices 初始化服务
func initServices(cfg *config.Config, logger logging.Logger, db *persistence.Database) *Services {
	// 创建工作单元
	uow := persistence.NewGormUnitOfWork(db.DB())

	// 创建仓储（使用普通数据库连接，事务会在工作单元中管理）
	userRepo := persistence.NewUserRepository(db.DB())
	sessionRepo := persistence.NewSessionRepository(db.DB())
	rbacRepo := persistence.NewRBACRepository(db.DB())

	// 创建JWT服务
	jwtService := auth.NewJWTService(cfg.Auth.JWT.SecretKey, cfg.Auth.JWT.Issuer, cfg.Auth.JWT.Duration)

	// 声明RBAC相关服务变量
	var authorizationService application.AuthorizationService
	var permissionMiddleware *httpInterface.PermissionMiddleware
	var auditLogger application.AuditLogger
	var cache application.PermissionCacheRepository

	if cfg.RBAC.Enabled {
		// 创建DragonflyDB客户端
		dragonflydbClient := persistence.NewRedisDragonflyClient(cfg.DragonflyDB.GetDragonflyDBAddr(), cfg.DragonflyDB.Password, cfg.DragonflyDB.Database)

		// 创建权限缓存
		if cfg.RBAC.Cache.Enabled {
			cacheConfig := &persistence.RBACCacheConfig{
				KeyPrefix:          cfg.RBAC.Cache.KeyPrefix,
				UserPermissionsTTL: cfg.RBAC.Cache.UserPermissionTTL,
				RolePermissionsTTL: cfg.RBAC.Cache.RolePermissionTTL,
			}
			cache = persistence.NewDragonflyDBRBACCache(dragonflydbClient, cacheConfig)
		}

		// 创建审计日志
		auditLoggerConfig := persistence.DefaultAuditLoggerConfig()
		// 可以根据配置调整参数
		auditLoggerConfig.EnableAsync = cfg.RBAC.Audit.EnableAsync
		auditLoggerConfig.BatchSize = cfg.RBAC.Audit.BatchSize
		auditLoggerConfig.FlushInterval = cfg.RBAC.Audit.FlushInterval
		auditLoggerConfig.RetentionDays = cfg.RBAC.Audit.RetentionDays
		auditLoggerConfig.QueueSize = cfg.RBAC.Audit.QueueSize
		auditLoggerConfig.MaxRetries = cfg.RBAC.Audit.MaxRetries
		auditLoggerConfig.RetryDelay = cfg.RBAC.Audit.RetryDelay

		rbacAuditLogger := persistence.NewGormRBACAuditLogger(db.DB(), auditLoggerConfig, logger)
		auditLogger = application.NewRBACAuditLoggerAdapter(rbacAuditLogger, logger)

		// 创建授权服务
		authorizationService = application.NewAuthorizationService(rbacRepo, cache, auditLogger)

		// 创建权限中间件
		permissionMiddleware = httpInterface.NewPermissionMiddleware(authorizationService, logger)

		// 初始化RBAC数据
		if cfg.RBAC.SeedDefaultData {
			if err := initRBACData(cfg, logger, rbacRepo, cache); err != nil {
				logger.Warn("Failed to initialize RBAC data", logging.NewField("error", err.Error()))
			}
		}
	} else {
		// RBAC未启用时使用简单的审计日志器
		auditLogger = application.NewSimpleAuditLogger(logger)
	}

	// 创建RBAC管理服务
	roleService := application.NewRoleService(rbacRepo)
	permissionService := application.NewPermissionService(rbacRepo)
	userRoleService := application.NewUserRoleService(rbacRepo)

	// 创建认证服务（在authorizationService初始化之后）
	var rbacCache persistence.RBACCache
	if cfg.RBAC.Enabled && cache != nil {
		rbacCache = cache.(persistence.RBACCache)
	}
	
	authService := application.NewAuthService(logger, userRepo, sessionRepo, jwtService, uow, authorizationService, userRoleService, rbacRepo, rbacCache)

	// 创建中间件管理器
	middlewareConfig := &httpInterface.MiddlewareConfig{
		Auth: &httpInterface.AuthConfig{
			CookieName:     cfg.Auth.CookieName,
			CookieDomain:   cfg.Auth.CookieDomain,
			CookiePath:     cfg.Auth.CookiePath,
			CookieSecure:   cfg.Auth.CookieSecure,
			CookieHttpOnly: cfg.Auth.CookieHttpOnly,
			CookieSameSite: cfg.Auth.CookieSameSite,
			SessionTimeout: cfg.Auth.SessionTimeout,
			SkipPaths:      []string{"/health", "/api/v1/auth/login", "/api/v1/auth/register"},
		},
		EnableAuth: true, // 启用认证中间件
	}
	middlewareManager := httpInterface.NewMiddlewareManager(middlewareConfig, logger, authorizationService, sessionRepo, userRepo)

	logger.Info("Services initialized successfully")
	return &Services{
		AuthService:          authService,
		RoleService:          roleService,
		PermissionService:    permissionService,
		UserRoleService:      userRoleService,
		AuthorizationService: authorizationService,
		PermissionMiddleware: permissionMiddleware,
		MiddlewareManager:    middlewareManager,
		AuditLogger:          auditLogger,
	}
}

// initRBACData 初始化RBAC数据
func initRBACData(cfg *config.Config, logger logging.Logger, rbacRepo *persistence.RBACRepository, cache persistence.PermissionCachePreloader) error {
	logger.Info("Initializing RBAC data")

	ctx := context.Background()

	// 创建数据初始化器
	seeder := persistence.NewRBACSeeder(rbacRepo, logger)

	// 初始化默认数据
	if err := seeder.SeedDefaultData(ctx); err != nil {
		return fmt.Errorf("failed to seed default data: %w", err)
	}

	// 预热缓存
	if cfg.RBAC.PreloadCache && cache != nil {
		if err := seeder.PreloadPermissionCache(ctx, cache); err != nil {
			logger.Warn("Failed to preload permission cache", logging.NewField("error", err.Error()))
		}
	}

	logger.Info("RBAC data initialized successfully")
	return nil
}

// initHTTPServer 初始化HTTP服务器
func initHTTPServer(cfg *config.Config, logger logging.Logger, services *Services) *http.Server {
	// 设置Gin模式
	gin.SetMode(gin.ReleaseMode)

	// 创建路由器
	router := gin.New()

	// 添加中间件
	router.Use(gin.Recovery())
	router.Use(httpInterface.RequestIDMiddleware())
	router.Use(httpInterface.LoggingMiddleware(logger))
	router.Use(httpInterface.DefaultCORSMiddleware())

	// 健康检查端点
	router.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status":    "healthy",
			"timestamp": time.Now().UTC(),
			"version":   "1.0.0",
		})
	})

	// API路由组
	api := router.Group("/api/v1")

	// 在API路由组上应用认证中间件
	services.MiddlewareManager.SetupAuthMiddlewares(api)

	// 注册认证路由
	authRoutes := httpInterface.NewAuthRoutes(logger, services.AuthService, services.MiddlewareManager)
	authRoutes.RegisterRoutes(api)

	// 注册RBAC路由
	if cfg.RBAC.Enabled && services.PermissionMiddleware != nil {
		rbacRoutes := httpInterface.NewRBACRoutes(
			logger,
			services.RoleService,
			services.PermissionService,
			services.UserRoleService,
			services.PermissionMiddleware,
			services.AuthorizationService,
		)
		rbacRoutes.RegisterRoutes(api)
		logger.Info("RBAC routes registered")
	}

	// 创建HTTP服务器
	return &http.Server{
		Addr:         fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port),
		Handler:      router,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
	}
}
