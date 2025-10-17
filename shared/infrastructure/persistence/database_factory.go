package persistence

import (
	"context"
	"fmt"
	"time"

	sharedLogging "moeserver/shared/infrastructure/logging"
)

// DatabaseFactory 数据库工厂
type DatabaseFactory struct {
	logger sharedLogging.Logger
}

// NewDatabaseFactory 创建数据库工厂
func NewDatabaseFactory(logger sharedLogging.Logger) *DatabaseFactory {
	return &DatabaseFactory{
		logger: logger,
	}
}

// CreateDatabase 创建数据库实例
func (f *DatabaseFactory) CreateDatabase(cfg DatabaseConfig) (Database, error) {
	// 检查是否需要PostgreSQL 18增强功能
	if cfg.PostgreSQL18 != nil && cfg.Driver == "postgres" {
		return f.createEnhancedDatabase(cfg)
	}

	// 创建标准数据库
	return NewGormDatabase(cfg)
}

// CreateEnhancedDatabase 创建增强的PostgreSQL 18数据库
func (f *DatabaseFactory) CreateEnhancedDatabase(cfg DatabaseConfig) (PostgreSQL18Database, error) {
	return f.createEnhancedDatabase(cfg)
}

// createEnhancedDatabase 内部创建增强数据库的方法
func (f *DatabaseFactory) createEnhancedDatabase(cfg DatabaseConfig) (*EnhancedGormDatabase, error) {
	f.logger.Info("Creating enhanced PostgreSQL 18 database connection",
		sharedLogging.NewField("host", cfg.Host),
		sharedLogging.NewField("port", cfg.Port),
		sharedLogging.NewField("database", cfg.Database),
	)

	// 创建增强数据库实例
	db, err := CreateEnhancedGormDatabaseFromConfig(cfg)
	if err != nil {
		return nil, fmt.Errorf("failed to create enhanced database: %w", err)
	}

	// 初始化PostgreSQL 18特性
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := f.initializePostgreSQL18Features(ctx, db); err != nil {
		return nil, fmt.Errorf("failed to initialize PostgreSQL 18 features: %w", err)
	}

	f.logger.Info("Enhanced PostgreSQL 18 database connection created successfully")
	return db, nil
}

// initializePostgreSQL18Features 初始化PostgreSQL 18特性
func (f *DatabaseFactory) initializePostgreSQL18Features(ctx context.Context, db *EnhancedGormDatabase) error {
	config := db.GetPostgreSQL18Config()

	// 创建版本服务进行兼容性检查
	versionService := NewPostgreSQL18VersionService(db, &config.VersionCompatibility)

	// 执行版本兼容性检查和初始化
	if err := versionService.InitializeWithVersionCheck(ctx); err != nil {
		return fmt.Errorf("version compatibility initialization failed: %w", err)
	}

	f.logger.Info("PostgreSQL version compatibility check completed successfully")

	// 配置异步I/O（PostgreSQL 18必须支持）
	if config.IsAsyncIOEnabled() {
		if err := f.configureAsyncIO(ctx, db, config); err != nil {
			return fmt.Errorf("failed to configure PostgreSQL 18 async I/O: %w", err)
		}
	}

	return nil
}

// CreateDatabaseWithVersionCheck 创建带版本兼容性检查的数据库
func (f *DatabaseFactory) CreateDatabaseWithVersionCheck(cfg DatabaseConfig) (PostgreSQL18Database, error) {
	// 确保有PostgreSQL 18配置
	if cfg.PostgreSQL18 == nil {
		cfg.PostgreSQL18 = GetDefaultPostgreSQL18Config()
	}

	// 启用严格版本检查
	cfg.PostgreSQL18.VersionCompatibility.CheckVersionOnStartup = true
	cfg.PostgreSQL18.VersionCompatibility.StrictVersionCheck = true

	return f.CreateEnhancedDatabase(cfg)
}

// GetCompatibilityReport 获取数据库兼容性报告
func (f *DatabaseFactory) GetCompatibilityReport(ctx context.Context, db PostgreSQL18Database) (*CompatibilityReport, error) {
	// 创建版本服务
	config := db.GetPostgreSQL18Config()
	versionService := NewPostgreSQL18VersionService(db, &config.VersionCompatibility)

	// 生成兼容性报告
	return versionService.GetCompatibilityReport(ctx)
}

// configureAsyncIO 配置异步I/O
func (f *DatabaseFactory) configureAsyncIO(ctx context.Context, db *EnhancedGormDatabase, config *PostgreSQL18Config) error {
	f.logger.Info("Configuring PostgreSQL 18 async I/O",
		sharedLogging.NewField("io_method", config.AsyncIO.IOMethod),
		sharedLogging.NewField("concurrent_requests", config.AsyncIO.ConcurrentRequests),
		sharedLogging.NewField("buffer_size", config.AsyncIO.BufferSize),
	)

	// 配置I/O方法
	if err := db.ConfigureAsyncIO(ctx, config.AsyncIO.IOMethod); err != nil {
		return fmt.Errorf("failed to configure I/O method: %w", err)
	}

	// 验证配置
	status, err := db.GetIOMethodStatus(ctx)
	if err != nil {
		return fmt.Errorf("failed to get I/O method status: %w", err)
	}

	f.logger.Info("Async I/O configuration completed",
		sharedLogging.NewField("method", status.Method),
		sharedLogging.NewField("is_supported", status.IsSupported),
		sharedLogging.NewField("is_active", status.IsActive),
	)

	if !status.IsActive {
		return fmt.Errorf("async I/O method %s is not active", config.AsyncIO.IOMethod)
	}

	return nil
}

// CreateDatabaseWithAsyncIO 创建带异步I/O配置的数据库
func (f *DatabaseFactory) CreateDatabaseWithAsyncIO(cfg DatabaseConfig, ioMethod string) (PostgreSQL18Database, error) {
	// 确保有PostgreSQL 18配置
	if cfg.PostgreSQL18 == nil {
		cfg.PostgreSQL18 = GetDefaultPostgreSQL18Config()
	}

	// 设置I/O方法
	cfg.PostgreSQL18.AsyncIO.IOMethod = ioMethod
	cfg.PostgreSQL18.AsyncIO.Enabled = true
	cfg.PostgreSQL18.FeatureFlags.EnableAsyncIO = true

	return f.CreateEnhancedDatabase(cfg)
}

// ValidateDatabaseConfig 验证数据库配置
func (f *DatabaseFactory) ValidateDatabaseConfig(cfg DatabaseConfig) error {
	if cfg.Driver == "" {
		return fmt.Errorf("database driver is required")
	}

	if cfg.Host == "" {
		return fmt.Errorf("database host is required")
	}

	if cfg.Port <= 0 {
		return fmt.Errorf("database port must be positive")
	}

	if cfg.Database == "" {
		return fmt.Errorf("database name is required")
	}

	if cfg.Username == "" {
		return fmt.Errorf("database username is required")
	}

	// 验证PostgreSQL 18配置
	if cfg.PostgreSQL18 != nil {
		if err := cfg.PostgreSQL18.AsyncIO.ValidateIOMethod(); err != nil {
			return fmt.Errorf("invalid PostgreSQL 18 async I/O configuration: %w", err)
		}
	}

	return nil
}
