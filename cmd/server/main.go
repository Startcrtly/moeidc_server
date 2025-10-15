package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"sync"
	"time"

	authInfra "moeserver/contexts/auth/infrastructure"
	rbacInfra "moeserver/contexts/rbac/infrastructure"
	userInfra "moeserver/contexts/user/infrastructure"
	"moeserver/internal/infrastructure/config"
	"moeserver/internal/infrastructure/logging"
	"moeserver/internal/infrastructure/persistence"
	sharedInfra "moeserver/shared/infrastructure"

	"github.com/joho/godotenv"
	"gorm.io/gorm"
)

func main() {
	// 加载.env文件
	if err := godotenv.Load(); err != nil {
		log.Printf("Warning: Could not load .env file: %v", err)
	}

	// 初始化配置和日志
	cfg := initConfig()
	logger := initLogger(cfg)
	logger.Info("Starting moeserver API Server")

	// 构建并运行应用程序
	app, err := buildApplication(cfg, logger)
	if err != nil {
		logger.Error("Failed to build application", logging.NewField("error", err.Error()))
		os.Exit(1)
	}

	// 运行应用程序
	if err := app.Run(); err != nil {
		logger.Error("Application failed", logging.NewField("error", err.Error()))
		os.Exit(1)
	}
}

// buildApplication 构建应用程序
func buildApplication(cfg *config.Config, logger logging.Logger) (*sharedInfra.DefaultApplication, error) {
	return sharedInfra.NewApplicationBuilder().
		WithConfig(&ConfigAdapter{cfg: cfg}).
		WithLogger(&LoggerAdapter{logger: logger}).
		AddServiceProvider(sharedInfra.NewCommunicationServiceProvider()).
		AddServiceProvider(authInfra.NewAuthServiceProvider()).
		AddServiceProvider(userInfra.NewUserServiceProvider()).
		AddServiceProvider(rbacInfra.NewRBACServiceProvider()).
		ConfigureServices(func(container sharedInfra.Container) error {
			return configureInfrastructureServices(container, cfg, logger)
		}).
		Build()
}

// initConfig 初始化配置
func initConfig() *config.Config {
	cfg := &config.Config{}
	cfg.ApplyDefaults()
	cfg.ApplyEnvironmentVariables()
	return cfg
}

// initLogger 初始化日志
func initLogger(cfg *config.Config) logging.Logger {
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

// ConfigAdapter 配置适配器
type ConfigAdapter struct {
	cfg      *config.Config
	defaults map[string]interface{}
}

func (c *ConfigAdapter) initDefaults() {
	if c.defaults == nil {
		c.defaults = map[string]interface{}{
			"event_bus.worker_count": 4,
			"event_bus.queue_size":   1000,
			"event_bus.async":        true,
		}
	}
}

func (c *ConfigAdapter) GetString(key string) string {
	c.initDefaults()
	switch key {
	case "auth.jwt.secret_key":
		return c.cfg.Auth.JWT.SecretKey
	case "auth.jwt.issuer":
		return c.cfg.Auth.JWT.Issuer
	case "rbac.cache.key_prefix":
		return c.cfg.RBAC.Cache.KeyPrefix
	default:
		if val, ok := c.defaults[key].(string); ok {
			return val
		}
		return ""
	}
}

func (c *ConfigAdapter) GetInt(key string) int {
	c.initDefaults()
	switch key {
	case "rbac.audit.batch_size":
		return c.cfg.RBAC.Audit.BatchSize
	case "rbac.audit.retention_days":
		return c.cfg.RBAC.Audit.RetentionDays
	case "rbac.audit.queue_size":
		return c.cfg.RBAC.Audit.QueueSize
	case "rbac.audit.max_retries":
		return c.cfg.RBAC.Audit.MaxRetries
	default:
		if val, ok := c.defaults[key].(int); ok {
			return val
		}
		return 0
	}
}

func (c *ConfigAdapter) GetBool(key string) bool {
	c.initDefaults()
	switch key {
	case "rbac.audit.enable_async":
		return c.cfg.RBAC.Audit.EnableAsync
	default:
		if val, ok := c.defaults[key].(bool); ok {
			return val
		}
		return false
	}
}

func (c *ConfigAdapter) GetDuration(key string) time.Duration {
	switch key {
	case "auth.jwt.duration":
		return c.cfg.Auth.JWT.Duration
	case "rbac.cache.user_permissions_ttl":
		return c.cfg.RBAC.Cache.UserPermissionTTL
	case "rbac.cache.role_permissions_ttl":
		return c.cfg.RBAC.Cache.RolePermissionTTL
	case "rbac.audit.flush_interval":
		return c.cfg.RBAC.Audit.FlushInterval
	case "rbac.audit.retry_delay":
		return c.cfg.RBAC.Audit.RetryDelay
	default:
		return 0
	}
}

func (c *ConfigAdapter) GetFloat64(key string) float64      { return 0 }
func (c *ConfigAdapter) GetStringSlice(key string) []string { return nil }
func (c *ConfigAdapter) Set(key string, value interface{})  {}
func (c *ConfigAdapter) IsSet(key string) bool              { return false }

// LoggerAdapter 日志适配器
type LoggerAdapter struct {
	logger logging.Logger
}

func (l *LoggerAdapter) convertFields(fields []sharedInfra.Field) []logging.Field {
	logFields := make([]logging.Field, len(fields))
	for i, field := range fields {
		logFields[i] = logging.NewField(field.Key, field.Value)
	}
	return logFields
}

func (l *LoggerAdapter) Debug(msg string, fields ...sharedInfra.Field) {
	l.logger.Debug(msg, l.convertFields(fields)...)
}

func (l *LoggerAdapter) Info(msg string, fields ...sharedInfra.Field) {
	l.logger.Info(msg, l.convertFields(fields)...)
}

func (l *LoggerAdapter) Warn(msg string, fields ...sharedInfra.Field) {
	l.logger.Warn(msg, l.convertFields(fields)...)
}

func (l *LoggerAdapter) Error(msg string, fields ...sharedInfra.Field) {
	l.logger.Error(msg, l.convertFields(fields)...)
}

func (l *LoggerAdapter) Fatal(msg string, fields ...sharedInfra.Field) {
	l.logger.Error(msg, l.convertFields(fields)...)
	os.Exit(1)
}

func (l *LoggerAdapter) With(fields ...sharedInfra.Field) sharedInfra.Logger {
	// Create a new logger with the additional fields
	// For now, just return the same logger since the underlying logger doesn't support With
	return l
}

func (l *LoggerAdapter) WithContext(ctx context.Context) sharedInfra.Logger {
	// For now, just return the same logger since the underlying logger doesn't support WithContext
	return l
}

// configureInfrastructureServices 配置基础设施服务
func configureInfrastructureServices(container sharedInfra.Container, cfg *config.Config, logger logging.Logger) error {
	// 注册数据库连接
	err := container.RegisterSingleton("database", func() *gorm.DB {
		db, dbErr := persistence.NewDatabase(cfg.Database)
		if dbErr != nil {
			logger.Error("Failed to connect to database", logging.NewField("error", dbErr.Error()))
			panic(dbErr)
		}

		// 运行数据库迁移
		if migrateErr := runDatabaseMigrations(db, logger); migrateErr != nil {
			logger.Error("Failed to run database migrations", logging.NewField("error", migrateErr.Error()))
			panic(migrateErr)
		}

		return db.DB()
	})
	if err != nil {
		return fmt.Errorf("failed to register database: %w", err)
	}

	// 注册工作单元 - 暂时注释掉，等待接口统一
	// err = container.RegisterScoped("unit_of_work", func(db *gorm.DB) sharedInfra.UnitOfWork {
	// 	return persistence.NewGormUnitOfWork(db)
	// })
	// if err != nil {
	// 	return fmt.Errorf("failed to register unit of work: %w", err)
	// }

	// 注册事件总线
	err = container.RegisterSingleton("event_bus", func(logger sharedInfra.Logger) sharedInfra.EventBus {
		return sharedInfra.NewAsyncEventBus(4, 1000, logger)
	})
	if err != nil {
		return fmt.Errorf("failed to register event bus: %w", err)
	}

	// 注册缓存 - 暂时使用简单的内存缓存实现
	err = container.RegisterSingleton("cache", func() sharedInfra.Cache {
		return NewSimpleMemoryCache()
	})
	if err != nil {
		return fmt.Errorf("failed to register cache: %w", err)
	}

	return nil
}

// SimpleMemoryCache 简单的内存缓存实现
type SimpleMemoryCache struct {
	data  map[string]interface{}
	mutex sync.RWMutex
}

// NewSimpleMemoryCache 创建简单内存缓存
func NewSimpleMemoryCache() *SimpleMemoryCache {
	return &SimpleMemoryCache{
		data:  make(map[string]interface{}),
		mutex: sync.RWMutex{},
	}
}

func (c *SimpleMemoryCache) Get(ctx context.Context, key string) (any, error) {
	c.mutex.RLock()
	defer c.mutex.RUnlock()

	if value, exists := c.data[key]; exists {
		return value, nil
	}
	return nil, fmt.Errorf("key not found")
}

func (c *SimpleMemoryCache) Set(ctx context.Context, key string, value any, ttl time.Duration) error {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	c.data[key] = value
	// TODO: Implement TTL support
	return nil
}

func (c *SimpleMemoryCache) Delete(ctx context.Context, key string) error {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	delete(c.data, key)
	return nil
}

func (c *SimpleMemoryCache) Exists(ctx context.Context, key string) (bool, error) {
	c.mutex.RLock()
	defer c.mutex.RUnlock()

	_, exists := c.data[key]
	return exists, nil
}

func (c *SimpleMemoryCache) Clear(ctx context.Context) error {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	c.data = make(map[string]interface{})
	return nil
}

func (c *SimpleMemoryCache) Keys(ctx context.Context, pattern string) ([]string, error) {
	c.mutex.RLock()
	defer c.mutex.RUnlock()

	var keys []string
	for key := range c.data {
		keys = append(keys, key)
	}
	return keys, nil
}

// runDatabaseMigrations 运行数据库迁移
func runDatabaseMigrations(db *persistence.Database, logger logging.Logger) error {
	logger.Info("Running database migrations")

	migrationManager := persistence.NewMigrationManager(db.DB())
	rbacMigration := persistence.NewRBACMigration()
	migrationManager.AddMigration(rbacMigration)

	ctx := context.Background()
	if err := migrationManager.Migrate(ctx); err != nil {
		return fmt.Errorf("failed to execute migrations: %w", err)
	}

	logger.Info("Database migrations completed successfully")
	return nil
}
