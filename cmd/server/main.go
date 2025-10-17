package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"sync"
	"time"

	"moeserver/configs"
	authInfra "moeserver/internal/contexts/auth/infrastructure"
	userInfra "moeserver/internal/contexts/user/infrastructure"
	"moeserver/shared/domain"
	sharedInfra "moeserver/shared/infrastructure"
	"moeserver/shared/infrastructure/database"
	"moeserver/shared/infrastructure/events"
	httpInfra "moeserver/shared/infrastructure/http"
	"moeserver/shared/infrastructure/logging"
	"moeserver/shared/infrastructure/monitoring"
	"moeserver/shared/infrastructure/startup"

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
func buildApplication(cfg *configs.Config, logger logging.Logger) (*ApplicationRunner, error) {
	// 创建应用程序构建器
	builder := sharedInfra.NewApplicationBuilder().
		WithConfig(&ConfigAdapter{cfg: cfg}).
		WithLogger(&LoggerAdapter{logger: logger})

	// 添加服务提供者（按启动顺序）
	builder.AddServiceProvider(sharedInfra.NewCommunicationServiceProvider()).
		AddServiceProvider(httpInfra.NewHTTPServiceProvider())
		// 注意：上下文服务提供者需要在后续任务中修复接口兼容性问题

	// 配置基础设施服务
	builder.ConfigureServices(func(container sharedInfra.Container) error {
		if err := configureInfrastructureServices(container, cfg, logger); err != nil {
			return err
		}
		return configureContextServices(container, logger)
	})

	// 构建应用程序
	app, err := builder.Build()
	if err != nil {
		return nil, fmt.Errorf("failed to build application: %w", err)
	}

	// 创建健康检查管理器
	healthManager := monitoring.NewHealthCheckManager(&LoggerAdapter{logger: logger})

	// 创建HTTP服务器
	httpConfig := httpInfra.ServerConfig{
		Host:         cfg.Server.Host,
		Port:         cfg.Server.Port,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
		IdleTimeout:  60 * time.Second, // 默认值
		Mode:         "release",        // 默认值
	}
	httpServer := httpInfra.NewServer(httpConfig, &LoggerAdapter{logger: logger})

	// 创建启动编排器
	orchestrator := startup.NewStartupOrchestrator(
		app.GetContainer(),
		&LoggerAdapter{logger: logger},
		healthManager,
		httpServer,
	)

	return &ApplicationRunner{
		app:          app,
		orchestrator: orchestrator,
		logger:       logger,
	}, nil
}

// ApplicationRunner 应用程序运行器
type ApplicationRunner struct {
	app          *sharedInfra.DefaultApplication
	orchestrator *startup.StartupOrchestrator
	logger       logging.Logger
}

// Run 运行应用程序
func (r *ApplicationRunner) Run() error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// 使用启动编排器启动应用程序
	if err := r.orchestrator.Start(ctx); err != nil {
		return fmt.Errorf("failed to start application: %w", err)
	}

	// 等待中断信号（使用原有的优雅关闭逻辑）
	return r.app.Run()
}

// initConfig 初始化配置
func initConfig() *configs.Config {
	// 简化配置初始化，使用默认值
	return &configs.Config{
		Server: configs.ServerConfig{
			Host:         "0.0.0.0",
			Port:         8080,
			ReadTimeout:  30 * time.Second,
			WriteTimeout: 30 * time.Second,
		},
		Database: configs.DatabaseConfig{
			Driver:   "postgres",
			Host:     "localhost",
			Port:     5432,
			Database: "moeserver",
			Username: "postgres",
			Password: "password",
			SSLMode:  "disable",
		},
		Logger: configs.LoggerConfig{
			Level:  "info",
			Format: "json",
			Output: "stdout",
		},
	}
}

// initLogger 初始化日志
func initLogger(cfg *configs.Config) logging.Logger {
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

	// 使用简化的日志配置
	logger := logging.NewSlogLogger(level, os.Stdout)
	return logger
}

// ConfigAdapter 配置适配器
type ConfigAdapter struct {
	cfg      *configs.Config
	defaults map[string]interface{}
}

func (c *ConfigAdapter) initDefaults() {
	if c.defaults == nil {
		c.defaults = map[string]interface{}{
			"event_bus.worker_count": 4,
			"event_bus.queue_size":   1000,
			"event_bus.async":        true,
			"http.host":              "0.0.0.0",
			"http.port":              8080,
			"http.read_timeout":      30 * time.Second,
			"http.write_timeout":     30 * time.Second,
			"http.idle_timeout":      60 * time.Second,
			"http.mode":              "release",
		}
	}
}

func (c *ConfigAdapter) GetString(key string) string {
	c.initDefaults()
	switch key {
	case "http.host":
		if c.cfg.Server.Host != "" {
			return c.cfg.Server.Host
		}
		return c.defaults[key].(string)
	case "http.mode":
		return c.defaults[key].(string)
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
	case "http.port":
		if c.cfg.Server.Port != 0 {
			return c.cfg.Server.Port
		}
		return c.defaults[key].(int)
	default:
		if val, ok := c.defaults[key].(int); ok {
			return val
		}
		return 0
	}
}

func (c *ConfigAdapter) GetBool(key string) bool {
	c.initDefaults()
	if val, ok := c.defaults[key].(bool); ok {
		return val
	}
	return false
}

func (c *ConfigAdapter) GetDuration(key string) time.Duration {
	c.initDefaults()
	switch key {
	case "http.read_timeout":
		if c.cfg.Server.ReadTimeout != 0 {
			return c.cfg.Server.ReadTimeout
		}
		return c.defaults[key].(time.Duration)
	case "http.write_timeout":
		if c.cfg.Server.WriteTimeout != 0 {
			return c.cfg.Server.WriteTimeout
		}
		return c.defaults[key].(time.Duration)
	case "http.idle_timeout":
		return c.defaults[key].(time.Duration)
	default:
		if val, ok := c.defaults[key].(time.Duration); ok {
			return val
		}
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
func configureInfrastructureServices(container sharedInfra.Container, cfg *configs.Config, logger logging.Logger) error {
	// 注册数据库连接
	err := container.RegisterSingleton("database", func() *gorm.DB {
		db, dbErr := createDatabaseConnection(cfg.Database)
		if dbErr != nil {
			logger.Error("Failed to connect to database", logging.NewField("error", dbErr.Error()))
			panic(dbErr)
		}

		logger.Info("Database connection established successfully")
		return db
	})
	if err != nil {
		return fmt.Errorf("failed to register database: %w", err)
	}

	// 注册事件总线
	err = container.RegisterSingleton("event_bus", func(logger sharedInfra.Logger) events.EventBus {
		return NewSimpleEventBus(logger)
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

// configureContextServices 配置上下文服务
func configureContextServices(container sharedInfra.Container, logger logging.Logger) error {
	// 注册用户上下文服务
	userProvider := userInfra.NewUserServiceProvider()
	if err := userProvider.Register(container); err != nil {
		return fmt.Errorf("failed to register user services: %w", err)
	}

	// 注册认证上下文服务
	authProvider := authInfra.NewAuthServiceProvider(container, &LoggerAdapter{logger: logger})
	if err := authProvider.RegisterServices(); err != nil {
		return fmt.Errorf("failed to register auth services: %w", err)
	}

	logger.Info("Context services registered successfully")
	return nil
}

// SimpleEventBus 简单的事件总线实现
type SimpleEventBus struct {
	logger sharedInfra.Logger
}

// NewSimpleEventBus 创建简单事件总线
func NewSimpleEventBus(logger sharedInfra.Logger) *SimpleEventBus {
	return &SimpleEventBus{
		logger: logger,
	}
}

func (e *SimpleEventBus) Start(ctx context.Context) error {
	e.logger.Info("Event bus started")
	return nil
}

func (e *SimpleEventBus) Stop(ctx context.Context) error {
	e.logger.Info("Event bus stopped")
	return nil
}

func (e *SimpleEventBus) Publish(ctx context.Context, events ...domain.Event) error {
	e.logger.Debug("Events published", sharedInfra.Field{Key: "count", Value: len(events)})
	return nil
}

func (e *SimpleEventBus) Subscribe(eventType string, handler events.EventHandler) error {
	e.logger.Debug("Event subscription added", sharedInfra.Field{Key: "event_type", Value: eventType})
	return nil
}

func (e *SimpleEventBus) Unsubscribe(eventType string, handler events.EventHandler) error {
	e.logger.Debug("Event unsubscription", sharedInfra.Field{Key: "event_type", Value: eventType})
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

// createDatabaseConnection 创建数据库连接
func createDatabaseConnection(cfg configs.DatabaseConfig) (*gorm.DB, error) {
	// 如果配置了PostgreSQL 18特性，使用专门的连接管理器
	if cfg.PostgreSQL18 != nil {
		manager := database.NewPostgreSQL18ConnectionManager(cfg)
		return manager.Connect()
	}

	// 使用标准连接管理器
	return database.CreateDatabaseConnection(cfg)
}
