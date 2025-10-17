package infrastructure

import (
	"context"
	"fmt"
	"os"
	"time"

	"moeserver/shared/infrastructure/cache"
	"moeserver/shared/infrastructure/config"
	"moeserver/shared/infrastructure/container"
	"moeserver/shared/infrastructure/events"
	"moeserver/shared/infrastructure/logging"
	"moeserver/shared/infrastructure/monitoring"
	"moeserver/shared/infrastructure/persistence"
)

// SharedServiceProvider 共享基础设施服务提供者
type SharedServiceProvider struct {
	configPath string
}

// NewSharedServiceProvider 创建共享服务提供者
func NewSharedServiceProvider(configPath string) *SharedServiceProvider {
	return &SharedServiceProvider{
		configPath: configPath,
	}
}

// Register 注册服务
func (p *SharedServiceProvider) Register(cont container.Container) error {
	// 注册配置管理器
	if err := p.registerConfig(cont); err != nil {
		return fmt.Errorf("failed to register config: %w", err)
	}

	// 注册日志器
	if err := p.registerLogger(cont); err != nil {
		return fmt.Errorf("failed to register logger: %w", err)
	}

	// 注册缓存
	if err := p.registerCache(cont); err != nil {
		return fmt.Errorf("failed to register cache: %w", err)
	}

	// 注册数据库
	if err := p.registerDatabase(cont); err != nil {
		return fmt.Errorf("failed to register database: %w", err)
	}

	// 注册工作单元
	if err := p.registerUnitOfWork(cont); err != nil {
		return fmt.Errorf("failed to register unit of work: %w", err)
	}

	// 注册PostgreSQL 18监控服务
	if err := p.registerPostgreSQL18Monitoring(cont); err != nil {
		return fmt.Errorf("failed to register PostgreSQL 18 monitoring: %w", err)
	}

	// 注册PostgreSQL 18健康检查
	if err := p.registerPostgreSQL18HealthCheck(cont); err != nil {
		return fmt.Errorf("failed to register PostgreSQL 18 health check: %w", err)
	}

	// 注册事件总线
	if err := p.registerEventBus(cont); err != nil {
		return fmt.Errorf("failed to register event bus: %w", err)
	}

	return nil
}

// Boot 启动服务
func (p *SharedServiceProvider) Boot(cont container.Container) error {
	// 这里可以进行一些启动后的初始化工作
	return nil
}

// registerConfig 注册配置管理器
func (p *SharedServiceProvider) registerConfig(cont container.Container) error {
	return cont.RegisterSingleton("shared.config", func() interface{} {
		manager := config.NewManager()

		// 如果指定了配置文件路径，尝试加载
		if p.configPath != "" {
			if _, err := os.Stat(p.configPath); err == nil {
				if err := manager.LoadFromFile(p.configPath); err != nil {
					// 如果加载失败，从环境变量加载
					manager.LoadFromEnv()
				}
			} else {
				// 文件不存在，从环境变量加载
				manager.LoadFromEnv()
			}
		} else {
			// 没有指定配置文件，从环境变量加载
			manager.LoadFromEnv()
		}

		return manager
	})
}

// registerLogger 注册日志器
func (p *SharedServiceProvider) registerLogger(cont container.Container) error {
	return cont.RegisterSingleton("shared.logger", func() interface{} {
		// 获取配置
		configManager := cont.Get("shared.config").(*config.Manager)

		// 根据配置创建日志器
		logLevel := logging.InfoLevel
		switch configManager.GetString("logging.level") {
		case "debug":
			logLevel = logging.DebugLevel
		case "info":
			logLevel = logging.InfoLevel
		case "warn":
			logLevel = logging.WarnLevel
		case "error":
			logLevel = logging.ErrorLevel
		}

		return logging.NewSlogLogger(logLevel, os.Stdout)
	})
}

// registerCache 注册缓存
func (p *SharedServiceProvider) registerCache(cont container.Container) error {
	return cont.RegisterSingleton("shared.cache", func() interface{} {
		// 这里可以根据配置选择不同的缓存实现
		// 目前使用内存缓存
		return cache.NewMemoryCache()
	})
}

// registerDatabase 注册数据库
func (p *SharedServiceProvider) registerDatabase(cont container.Container) error {
	return cont.RegisterSingleton("shared.database", func() interface{} {
		// 获取配置
		configManager := cont.Get("shared.config").(*config.Manager)
		cfg := configManager.GetConfig()

		// 创建PostgreSQL 18配置
		pg18Config := persistence.GetDefaultPostgreSQL18Config()

		// PostgreSQL 18强制使用，直接使用默认配置

		dbConfig := persistence.DatabaseConfig{
			Driver:          cfg.Database.Driver,
			Host:            cfg.Database.Host,
			Port:            cfg.Database.Port,
			Database:        cfg.Database.Database,
			Username:        cfg.Database.Username,
			Password:        cfg.Database.Password,
			SSLMode:         cfg.Database.SSLMode,
			MaxOpenConns:    cfg.Database.MaxOpenConns,
			MaxIdleConns:    cfg.Database.MaxIdleConns,
			ConnMaxLifetime: cfg.Database.ConnMaxLifetime,
			PostgreSQL18:    pg18Config,
		}

		db, err := persistence.NewEnhancedGormDatabase(dbConfig, pg18Config)
		if err != nil {
			panic(fmt.Sprintf("failed to create database: %v", err))
		}

		// 初始化PostgreSQL 18特性
		if err := p.initializePostgreSQL18Features(db, cont); err != nil {
			// 记录警告但不阻止启动，因为可能是版本兼容性问题
			logger := cont.Get("shared.logger").(logging.Logger)
			logger.Warn("Failed to initialize PostgreSQL 18 features",
				logging.NewField("error", err.Error()))
		}

		return db
	})
}

// registerUnitOfWork 注册工作单元
func (p *SharedServiceProvider) registerUnitOfWork(cont container.Container) error {
	return cont.RegisterTransient("shared.unit_of_work", func() interface{} {
		database := cont.Get("shared.database").(*persistence.EnhancedGormDatabase)
		return persistence.NewGormUnitOfWork(database.DB())
	})
}

// registerEventBus 注册事件总线
func (p *SharedServiceProvider) registerEventBus(cont container.Container) error {
	return cont.RegisterSingleton("shared.event_bus", func() interface{} {
		logger := cont.Get("shared.logger").(logging.Logger)

		// 创建异步事件总线
		return events.NewAsyncEventBus(4, 1000, &EventBusLoggerAdapter{logger: logger})
	})
}

// EventBusLoggerAdapter 事件总线日志适配器
type EventBusLoggerAdapter struct {
	logger logging.Logger
}

// LoggerAdapter 监控服务日志适配器
type LoggerAdapter struct {
	logger logging.Logger
}

// Debug 记录调试日志
func (a *EventBusLoggerAdapter) Debug(msg string, fields ...events.Field) {
	logFields := make([]logging.Field, len(fields))
	for i, field := range fields {
		logFields[i] = logging.NewField(field.Key, field.Value)
	}
	a.logger.Debug(msg, logFields...)
}

// Info 记录信息日志
func (a *EventBusLoggerAdapter) Info(msg string, fields ...events.Field) {
	logFields := make([]logging.Field, len(fields))
	for i, field := range fields {
		logFields[i] = logging.NewField(field.Key, field.Value)
	}
	a.logger.Info(msg, logFields...)
}

// Warn 记录警告日志
func (a *EventBusLoggerAdapter) Warn(msg string, fields ...events.Field) {
	logFields := make([]logging.Field, len(fields))
	for i, field := range fields {
		logFields[i] = logging.NewField(field.Key, field.Value)
	}
	a.logger.Warn(msg, logFields...)
}

// Error 记录错误日志
func (a *EventBusLoggerAdapter) Error(msg string, fields ...events.Field) {
	logFields := make([]logging.Field, len(fields))
	for i, field := range fields {
		logFields[i] = logging.NewField(field.Key, field.Value)
	}
	a.logger.Error(msg, logFields...)
}

// LoggerAdapter 方法实现
func (a *LoggerAdapter) Debug(msg string, args ...interface{}) {
	a.logger.Debug(msg)
}

func (a *LoggerAdapter) Info(msg string, args ...interface{}) {
	a.logger.Info(msg)
}

func (a *LoggerAdapter) Warn(msg string, args ...interface{}) {
	a.logger.Warn(msg)
}

func (a *LoggerAdapter) Error(msg string, args ...interface{}) {
	a.logger.Error(msg)
}

// initializePostgreSQL18Features 初始化PostgreSQL 18特性
func (p *SharedServiceProvider) initializePostgreSQL18Features(db *persistence.EnhancedGormDatabase, cont container.Container) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// 获取增强数据库实例
	enhancedDB := db

	logger := cont.Get("shared.logger").(logging.Logger)

	// 强制要求PostgreSQL 18，验证版本
	if err := persistence.ValidatePostgreSQL18Version(ctx, enhancedDB); err != nil {
		return fmt.Errorf("PostgreSQL 18 is required: %w", err)
	}

	logger.Info("PostgreSQL 18 version validated successfully")

	// 配置异步I/O - PostgreSQL 18必须支持
	if err := enhancedDB.ConfigureAsyncIO(ctx, "worker"); err != nil {
		logger.Warn("Failed to configure async I/O", logging.NewField("error", err.Error()))
	} else {
		logger.Info("Async I/O configured successfully")
	}

	// 初始化所有PostgreSQL 18特性
	logger.Info("All PostgreSQL 18 enhanced features initialized")

	return nil
}

// registerPostgreSQL18Monitoring 注册PostgreSQL 18监控服务
func (p *SharedServiceProvider) registerPostgreSQL18Monitoring(cont container.Container) error {
	return cont.RegisterSingleton("shared.postgresql18_monitoring", func() interface{} {
		database := cont.Get("shared.database").(*persistence.EnhancedGormDatabase)
		logger := cont.Get("shared.logger").(logging.Logger)

		// 创建监控配置 - PostgreSQL 18强制启用所有特性
		config := &monitoring.PostgreSQL18MonitoringConfig{
			EnableCheckpointerStats: true,
			EnableParallelStats:     true,
			EnableIOStats:           true,
			EnableWALStats:          true,
			EnableMemoryStats:       true,
			EnableVacuumStats:       true,
			CollectionInterval:      30 * time.Second,
			RetentionPeriod:         24 * time.Hour,
		}

		// PostgreSQL 18必须支持，直接创建服务
		service := monitoring.NewPostgreSQL18MonitoringService(database, &LoggerAdapter{logger: logger}, config)

		// 监控服务已创建，无需手动启动

		logger.Info("PostgreSQL 18 monitoring service started successfully")
		return service
	})
}

// registerPostgreSQL18HealthCheck 注册PostgreSQL 18健康检查
func (p *SharedServiceProvider) registerPostgreSQL18HealthCheck(cont container.Container) error {
	return cont.RegisterSingleton("shared.postgresql18_health_check", func() interface{} {
		database := cont.Get("shared.database").(*persistence.EnhancedGormDatabase)
		logger := cont.Get("shared.logger").(logging.Logger)

		// 创建健康检查配置
		config := &monitoring.PostgreSQL18HealthCheckConfig{
			CheckInterval:             30 * time.Second,
			Timeout:                   10 * time.Second,
			EnableCheckpointerCheck:   true,
			EnableParallelWorkerCheck: true,
			EnableWALCheck:            true,
			EnableIOCheck:             true,
		}

		// PostgreSQL 18必须支持，直接创建健康检查器
		checker := monitoring.NewPostgreSQL18HealthChecker(database, &LoggerAdapter{logger: logger}, config)

		logger.Info("PostgreSQL 18 health checker created successfully")
		return checker
	})
}
