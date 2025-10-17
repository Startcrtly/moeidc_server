package startup

import (
	"context"
	"fmt"
	"time"

	"moeserver/shared/infrastructure/container"
	"moeserver/shared/infrastructure/http"
	"moeserver/shared/infrastructure/logging"
	"moeserver/shared/infrastructure/monitoring"
	"moeserver/shared/infrastructure/persistence"

	"gorm.io/gorm"
)

// LoggerAdapter 适配器，将logging.Logger转换为monitoring.Logger
type LoggerAdapter struct {
	logger logging.Logger
}

func (l *LoggerAdapter) Info(msg string, fields ...interface{}) {
	l.logger.Info(msg, l.convertFields(fields...)...)
}

func (l *LoggerAdapter) Error(msg string, fields ...interface{}) {
	l.logger.Error(msg, l.convertFields(fields...)...)
}

func (l *LoggerAdapter) Debug(msg string, fields ...interface{}) {
	l.logger.Debug(msg, l.convertFields(fields...)...)
}

func (l *LoggerAdapter) Warn(msg string, fields ...interface{}) {
	l.logger.Warn(msg, l.convertFields(fields...)...)
}

func (l *LoggerAdapter) convertFields(fields ...interface{}) []logging.Field {
	var logFields []logging.Field
	for i := 0; i < len(fields); i += 2 {
		if i+1 < len(fields) {
			key := fmt.Sprintf("%v", fields[i])
			value := fields[i+1]
			logFields = append(logFields, logging.NewField(key, value))
		}
	}
	return logFields
}

// StartupOrchestrator 启动编排器
type StartupOrchestrator struct {
	container     container.Container
	logger        logging.Logger
	healthManager *monitoring.HealthCheckManager
	httpServer    http.Server
	startupOrder  []StartupPhase
}

// StartupPhase 启动阶段
type StartupPhase struct {
	Name        string
	Description string
	Execute     func(ctx context.Context) error
	Timeout     time.Duration
	Critical    bool // 是否为关键阶段，失败时是否应该停止启动
}

// NewStartupOrchestrator 创建启动编排器
func NewStartupOrchestrator(
	cont container.Container,
	logger logging.Logger,
	healthManager *monitoring.HealthCheckManager,
	httpServer http.Server,
) *StartupOrchestrator {
	orchestrator := &StartupOrchestrator{
		container:     cont,
		logger:        logger,
		healthManager: healthManager,
		httpServer:    httpServer,
		startupOrder:  make([]StartupPhase, 0),
	}

	// 配置启动顺序
	orchestrator.configureStartupPhases()

	return orchestrator
}

// configureStartupPhases 配置启动阶段
func (o *StartupOrchestrator) configureStartupPhases() {
	o.startupOrder = []StartupPhase{
		{
			Name:        "database_connection",
			Description: "Initialize database connection",
			Execute:     o.initializeDatabase,
			Timeout:     30 * time.Second,
			Critical:    true,
		},
		{
			Name:        "shared_services",
			Description: "Initialize shared infrastructure services",
			Execute:     o.initializeSharedServices,
			Timeout:     15 * time.Second,
			Critical:    true,
		},
		{
			Name:        "context_services",
			Description: "Initialize bounded context services",
			Execute:     o.initializeContextServices,
			Timeout:     20 * time.Second,
			Critical:    true,
		},
		{
			Name:        "health_checks",
			Description: "Register health checks",
			Execute:     o.registerHealthChecks,
			Timeout:     10 * time.Second,
			Critical:    false,
		},
		{
			Name:        "http_routes",
			Description: "Register HTTP routes",
			Execute:     o.registerHTTPRoutes,
			Timeout:     10 * time.Second,
			Critical:    true,
		},
		{
			Name:        "http_server",
			Description: "Start HTTP server",
			Execute:     o.startHTTPServer,
			Timeout:     15 * time.Second,
			Critical:    true,
		},
		{
			Name:        "post_startup",
			Description: "Execute post-startup tasks",
			Execute:     o.executePostStartupTasks,
			Timeout:     10 * time.Second,
			Critical:    false,
		},
	}
}

// Start 启动应用程序
func (o *StartupOrchestrator) Start(ctx context.Context) error {
	o.logger.Info("Starting application startup sequence...")

	startTime := time.Now()

	for i, phase := range o.startupOrder {
		phaseStart := time.Now()

		o.logger.Info("Executing startup phase",
			logging.NewField("phase", phase.Name),
			logging.NewField("description", phase.Description),
			logging.NewField("step", fmt.Sprintf("%d/%d", i+1, len(o.startupOrder))),
		)

		// 创建带超时的上下文
		phaseCtx, cancel := context.WithTimeout(ctx, phase.Timeout)

		// 执行阶段
		err := phase.Execute(phaseCtx)
		cancel()

		phaseDuration := time.Since(phaseStart)

		if err != nil {
			o.logger.Error("Startup phase failed",
				logging.NewField("phase", phase.Name),
				logging.NewField("error", err.Error()),
				logging.NewField("duration", phaseDuration.String()),
			)

			if phase.Critical {
				return fmt.Errorf("critical startup phase '%s' failed: %w", phase.Name, err)
			}

			o.logger.Warn("Non-critical startup phase failed, continuing...",
				logging.NewField("phase", phase.Name),
			)
		} else {
			o.logger.Info("Startup phase completed successfully",
				logging.NewField("phase", phase.Name),
				logging.NewField("duration", phaseDuration.String()),
			)
		}
	}

	totalDuration := time.Since(startTime)
	o.logger.Info("Application startup completed successfully",
		logging.NewField("total_duration", totalDuration.String()),
		logging.NewField("phases_count", len(o.startupOrder)),
	)

	return nil
}

// initializeDatabase 初始化数据库连接
func (o *StartupOrchestrator) initializeDatabase(ctx context.Context) error {
	o.logger.Info("Initializing database connection...")

	// 获取数据库连接
	var db *gorm.DB
	if err := o.container.Resolve("database", &db); err != nil {
		return fmt.Errorf("failed to resolve database: %w", err)
	}

	// 测试数据库连接
	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("failed to get underlying sql.DB: %w", err)
	}

	if err := sqlDB.PingContext(ctx); err != nil {
		return fmt.Errorf("failed to ping database: %w", err)
	}

	// 验证PostgreSQL 18版本（如果有增强数据库）
	var enhancedDB interface{}
	if err := o.container.Resolve("enhanced_database", &enhancedDB); err == nil {
		if pg18DB, ok := enhancedDB.(persistence.PostgreSQL18Database); ok {
			if err := persistence.ValidatePostgreSQL18Version(ctx, pg18DB); err != nil {
				return fmt.Errorf("PostgreSQL 18 validation failed: %w", err)
			}
			o.logger.Info("PostgreSQL 18 version validated successfully")
		}
	}

	o.logger.Info("Database connection established successfully")
	return nil
}

// initializeSharedServices 初始化共享服务
func (o *StartupOrchestrator) initializeSharedServices(ctx context.Context) error {
	o.logger.Info("Initializing shared infrastructure services...")

	// 初始化事件总线
	var eventBus interface{}
	if err := o.container.Resolve("event_bus", &eventBus); err != nil {
		return fmt.Errorf("failed to resolve event bus: %w", err)
	}

	// 初始化缓存
	var cache interface{}
	if err := o.container.Resolve("cache", &cache); err != nil {
		return fmt.Errorf("failed to resolve cache: %w", err)
	}

	o.logger.Info("Shared infrastructure services initialized successfully")
	return nil
}

// initializeContextServices 初始化上下文服务
func (o *StartupOrchestrator) initializeContextServices(ctx context.Context) error {
	o.logger.Info("Initializing bounded context services...")

	// 这里可以添加特定上下文的初始化逻辑
	// 例如：预热缓存、初始化连接池等

	o.logger.Info("Bounded context services initialized successfully")
	return nil
}

// registerHealthChecks 注册健康检查
func (o *StartupOrchestrator) registerHealthChecks(ctx context.Context) error {
	o.logger.Info("Registering health checks...")

	// 注册数据库健康检查
	var db *gorm.DB
	if err := o.container.Resolve("database", &db); err == nil {
		dbChecker := monitoring.NewDatabaseHealthChecker(db)
		o.healthManager.AddChecker(dbChecker)
	}

	// 注册PostgreSQL 18增强健康检查
	var enhancedDB interface{}
	if err := o.container.Resolve("enhanced_database", &enhancedDB); err == nil {
		if pg18DB, ok := enhancedDB.(persistence.PostgreSQL18Database); ok {
			// 注册基础PostgreSQL 18健康检查器
			pg18Checker := monitoring.NewPostgreSQL18HealthChecker(pg18DB)
			o.healthManager.AddChecker(pg18Checker)

			// 如果已有基础数据库健康检查器，创建增强版本
			if db != nil {
				baseChecker := monitoring.NewDatabaseHealthChecker(db)
				enhancedChecker := monitoring.NewEnhancedDatabaseHealthChecker(
					baseChecker,
					pg18DB,
					&LoggerAdapter{logger: o.logger},
				)
				o.healthManager.AddChecker(enhancedChecker)
				o.logger.Info("Enhanced database health checker registered")
			}

			o.logger.Info("PostgreSQL 18 enhanced health checker registered")
		}
	}

	// 注册事件总线健康检查
	var eventBus interface{}
	if err := o.container.Resolve("event_bus", &eventBus); err == nil {
		// 这里可以添加事件总线健康检查
		// eventBusChecker := monitoring.NewEventBusHealthChecker(eventBus)
		// o.healthManager.AddChecker(eventBusChecker)
	}

	// 注册缓存健康检查
	var cache interface{}
	if err := o.container.Resolve("cache", &cache); err == nil {
		// 这里可以添加缓存健康检查
		// cacheChecker := monitoring.NewCacheHealthChecker(cache)
		// o.healthManager.AddChecker(cacheChecker)
	}

	o.logger.Info("Health checks registered successfully",
		logging.NewField("checkers_count", len(o.healthManager.GetCheckerNames())),
	)
	return nil
}

// registerHTTPRoutes 注册HTTP路由
func (o *StartupOrchestrator) registerHTTPRoutes(ctx context.Context) error {
	o.logger.Info("Registering HTTP routes...")

	// 注册健康检查路由
	healthRoutes := http.NewHealthRoutes(o.healthManager, o.logger)
	o.httpServer.RegisterRoutes(healthRoutes)

	// 注册监控路由
	monitoringRoutes := http.NewMonitoringRoutes(o.logger)
	o.httpServer.RegisterRoutes(monitoringRoutes)

	// 注册各上下文的路由
	// 这里可以从容器中解析各上下文的路由并注册

	o.logger.Info("HTTP routes registered successfully")
	return nil
}

// startHTTPServer 启动HTTP服务器
func (o *StartupOrchestrator) startHTTPServer(ctx context.Context) error {
	o.logger.Info("Starting HTTP server...")

	if err := o.httpServer.Start(ctx); err != nil {
		return fmt.Errorf("failed to start HTTP server: %w", err)
	}

	o.logger.Info("HTTP server started successfully")
	return nil
}

// executePostStartupTasks 执行启动后任务
func (o *StartupOrchestrator) executePostStartupTasks(ctx context.Context) error {
	o.logger.Info("Executing post-startup tasks...")

	// 执行健康检查验证
	if !o.healthManager.IsHealthy(ctx) {
		o.logger.Warn("Some health checks are failing after startup")
	}

	// 这里可以添加其他启动后任务
	// 例如：预热缓存、发送启动通知等

	o.logger.Info("Post-startup tasks completed successfully")
	return nil
}

// Stop 停止应用程序
func (o *StartupOrchestrator) Stop(ctx context.Context) error {
	o.logger.Info("Starting application shutdown sequence...")

	startTime := time.Now()

	// 停止HTTP服务器
	if err := o.httpServer.Stop(ctx); err != nil {
		o.logger.Error("Failed to stop HTTP server", logging.NewField("error", err.Error()))
	}

	// 这里可以添加其他关闭逻辑
	// 例如：关闭数据库连接、停止后台任务等

	totalDuration := time.Since(startTime)
	o.logger.Info("Application shutdown completed",
		logging.NewField("duration", totalDuration.String()),
	)

	return nil
}
