package infrastructure

import (
	"fmt"
	"os"

	"moeserver/shared/infrastructure/cache"
	"moeserver/shared/infrastructure/config"
	"moeserver/shared/infrastructure/container"
	"moeserver/shared/infrastructure/events"
	"moeserver/shared/infrastructure/logging"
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
		}

		db, err := persistence.NewGormDatabase(dbConfig)
		if err != nil {
			panic(fmt.Sprintf("failed to create database: %v", err))
		}

		return db
	})
}

// registerUnitOfWork 注册工作单元
func (p *SharedServiceProvider) registerUnitOfWork(cont container.Container) error {
	return cont.RegisterTransient("shared.unit_of_work", func() interface{} {
		database := cont.Get("shared.database").(*persistence.GormDatabase)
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
