package persistence

import (
	"context"
	"fmt"
	"time"

	"moeserver/configs"
	sharedLogging "moeserver/shared/infrastructure/logging"
)

// DatabaseInitializer 数据库初始化器
type DatabaseInitializer struct {
	logger sharedLogging.Logger
}

// NewDatabaseInitializer 创建数据库初始化器
func NewDatabaseInitializer(logger sharedLogging.Logger) *DatabaseInitializer {
	return &DatabaseInitializer{
		logger: logger,
	}
}

// InitializeFromConfig 从配置初始化数据库
func (di *DatabaseInitializer) InitializeFromConfig(ctx context.Context, config *configs.Config) (PostgreSQL18Database, error) {
	di.logger.Info("Initializing database from configuration")

	// 转换配置格式
	dbConfig := di.convertConfig(config.Database)

	// 创建PostgreSQL 18服务
	service, err := NewPostgreSQL18Service(dbConfig, di.logger)
	if err != nil {
		return nil, fmt.Errorf("failed to create PostgreSQL 18 service: %w", err)
	}

	// 初始化服务
	if err := service.Initialize(ctx); err != nil {
		return nil, fmt.Errorf("failed to initialize PostgreSQL 18 service: %w", err)
	}

	// 获取数据库实例
	database := service.GetDatabase()

	// 执行初始化后的优化
	if err := di.performPostInitializationOptimizations(ctx, service); err != nil {
		di.logger.Warn("Some post-initialization optimizations failed",
			sharedLogging.NewField("error", err.Error()),
		)
		// 不返回错误，允许继续
	}

	di.logger.Info("Database initialized successfully from configuration")
	return database, nil
}

// convertConfig 转换配置格式
func (di *DatabaseInitializer) convertConfig(dbConfig configs.DatabaseConfig) DatabaseConfig {
	config := DatabaseConfig{
		Driver:          dbConfig.Driver,
		Host:            dbConfig.Host,
		Port:            dbConfig.Port,
		Database:        dbConfig.Database,
		Username:        dbConfig.Username,
		Password:        dbConfig.Password,
		SSLMode:         dbConfig.SSLMode,
		MaxOpenConns:    25,              // 默认值
		MaxIdleConns:    5,               // 默认值
		ConnMaxLifetime: 5 * time.Minute, // 默认值
	}

	// 转换PostgreSQL 18配置
	if dbConfig.PostgreSQL18 != nil {
		config.PostgreSQL18 = &PostgreSQL18Config{
			AsyncIO: AsyncIOConfig{
				Enabled:                  dbConfig.PostgreSQL18.AsyncIO.Enabled,
				IOMethod:                 dbConfig.PostgreSQL18.AsyncIO.IOMethod,
				ConcurrentRequests:       dbConfig.PostgreSQL18.AsyncIO.ConcurrentRequests,
				BufferSize:               dbConfig.PostgreSQL18.AsyncIO.BufferSize,
				IOTimeout:                dbConfig.PostgreSQL18.AsyncIO.IOTimeout,
				OptimizeSequentialScans:  dbConfig.PostgreSQL18.AsyncIO.OptimizeSequentialScans,
				OptimizeBitmapHeapScans:  dbConfig.PostgreSQL18.AsyncIO.OptimizeBitmapHeapScans,
				OptimizeVacuumOperations: dbConfig.PostgreSQL18.AsyncIO.OptimizeVacuumOperations,
			},
			FeatureFlags: PostgreSQL18FeatureFlags{
				EnableAsyncIO:            dbConfig.PostgreSQL18.FeatureFlags.EnableAsyncIO,
				EnableSkipScan:           dbConfig.PostgreSQL18.FeatureFlags.EnableSkipScan,
				EnableVirtualColumns:     dbConfig.PostgreSQL18.FeatureFlags.EnableVirtualColumns,
				EnableUUIDv7:             dbConfig.PostgreSQL18.FeatureFlags.EnableUUIDv7,
				EnableReturningOldNew:    dbConfig.PostgreSQL18.FeatureFlags.EnableReturningOldNew,
				EnableEnhancedMonitoring: dbConfig.PostgreSQL18.FeatureFlags.EnableEnhancedMonitoring,
				EnableSecurityFeatures:   dbConfig.PostgreSQL18.FeatureFlags.EnableSecurityFeatures,
				EnablePageChecksums:      dbConfig.PostgreSQL18.FeatureFlags.EnablePageChecksums,
				EnableParallelIndexBuild: dbConfig.PostgreSQL18.FeatureFlags.EnableParallelIndexBuild,
				EnableOAuthAuth:          dbConfig.PostgreSQL18.FeatureFlags.EnableOAuthAuth,
				EnableTLS13:              dbConfig.PostgreSQL18.FeatureFlags.EnableTLS13,
			},
			VersionCompatibility: VersionCompatibilityConfig{
				RequiredVersion:         dbConfig.PostgreSQL18.VersionCompatibility.RequiredVersion,
				CheckVersionOnStartup:   dbConfig.PostgreSQL18.VersionCompatibility.CheckVersionOnStartup,
				FeatureDetectionTimeout: dbConfig.PostgreSQL18.VersionCompatibility.FeatureDetectionTimeout,
				StrictVersionCheck:      dbConfig.PostgreSQL18.VersionCompatibility.StrictVersionCheck,
			},
			PageChecksums: PageChecksumsConfig{
				Enabled:                dbConfig.PostgreSQL18.PageChecksums.Enabled,
				VerifyOnRead:           dbConfig.PostgreSQL18.PageChecksums.VerifyOnRead,
				LogCorruption:          dbConfig.PostgreSQL18.PageChecksums.LogCorruption,
				IgnoreChecksumsFailure: dbConfig.PostgreSQL18.PageChecksums.IgnoreChecksumsFailure,
			},
			UpgradeCompatibility: UpgradeCompatibilityConfig{
				PreserveStatistics:    dbConfig.PostgreSQL18.UpgradeCompatibility.PreserveStatistics,
				EnableParallelUpgrade: dbConfig.PostgreSQL18.UpgradeCompatibility.EnableParallelUpgrade,
				ParallelJobs:          dbConfig.PostgreSQL18.UpgradeCompatibility.ParallelJobs,
				EnableDirectorySwap:   dbConfig.PostgreSQL18.UpgradeCompatibility.EnableDirectorySwap,
				UpgradeTimeout:        dbConfig.PostgreSQL18.UpgradeCompatibility.UpgradeTimeout,
				ValidateUpgradePath:   dbConfig.PostgreSQL18.UpgradeCompatibility.ValidateUpgradePath,
				BackupBeforeUpgrade:   dbConfig.PostgreSQL18.UpgradeCompatibility.BackupBeforeUpgrade,
				ProactivePageFreezing: dbConfig.PostgreSQL18.UpgradeCompatibility.ProactivePageFreezing,
			},
		}
	}

	return config
}

// performPostInitializationOptimizations 执行初始化后的优化
func (di *DatabaseInitializer) performPostInitializationOptimizations(ctx context.Context, service *PostgreSQL18Service) error {
	di.logger.Info("Performing post-initialization optimizations")

	// 验证PostgreSQL 18版本
	database := service.GetDatabase()
	if err := ValidatePostgreSQL18Version(ctx, database); err != nil {
		return fmt.Errorf("PostgreSQL 18 validation failed: %w", err)
	}

	di.logger.Info("PostgreSQL 18 version validated successfully")

	// PostgreSQL 18必须支持异步I/O，优化常见表
	commonTables := []string{
		"users",
		"auth_sessions",
		"token_blacklist",
		"totp_secrets",
		"user_roles",
		"permissions",
	}

	if err := service.OptimizeAllTablesForAsyncIO(ctx, commonTables); err != nil {
		di.logger.Warn("Failed to optimize some tables for async I/O",
			sharedLogging.NewField("error", err.Error()),
		)
	}

	// 执行健康检查
	if err := service.HealthCheck(ctx); err != nil {
		return fmt.Errorf("post-initialization health check failed: %w", err)
	}

	di.logger.Info("Post-initialization optimizations completed")
	return nil
}

// InitializeWithAsyncIO 使用指定的异步I/O方法初始化数据库
func (di *DatabaseInitializer) InitializeWithAsyncIO(ctx context.Context, config *configs.Config, ioMethod string) (PostgreSQL18Database, error) {
	di.logger.Info("Initializing database with specific async I/O method",
		sharedLogging.NewField("io_method", ioMethod),
	)

	// 确保配置中启用了PostgreSQL 18特性
	if config.Database.PostgreSQL18 == nil {
		config.Database.PostgreSQL18 = &configs.PostgreSQL18Config{}
	}

	// 设置异步I/O配置
	config.Database.PostgreSQL18.AsyncIO.Enabled = true
	config.Database.PostgreSQL18.AsyncIO.IOMethod = ioMethod
	config.Database.PostgreSQL18.FeatureFlags.EnableAsyncIO = true

	return di.InitializeFromConfig(ctx, config)
}

// ValidateConfiguration 验证数据库配置
func (di *DatabaseInitializer) ValidateConfiguration(config *configs.Config) error {
	if config.Database.Driver == "" {
		return fmt.Errorf("database driver is required")
	}

	if config.Database.Host == "" {
		return fmt.Errorf("database host is required")
	}

	if config.Database.Port <= 0 {
		return fmt.Errorf("database port must be positive")
	}

	if config.Database.Database == "" {
		return fmt.Errorf("database name is required")
	}

	if config.Database.Username == "" {
		return fmt.Errorf("database username is required")
	}

	// 验证PostgreSQL 18配置
	if config.Database.PostgreSQL18 != nil {
		if err := di.validatePostgreSQL18Config(config.Database.PostgreSQL18); err != nil {
			return fmt.Errorf("invalid PostgreSQL 18 configuration: %w", err)
		}
	}

	return nil
}

// validatePostgreSQL18Config 验证PostgreSQL 18配置
func (di *DatabaseInitializer) validatePostgreSQL18Config(config *configs.PostgreSQL18Config) error {
	// 验证I/O方法
	validMethods := []string{"worker", "io_uring", "sync"}
	isValid := false
	for _, method := range validMethods {
		if config.AsyncIO.IOMethod == method {
			isValid = true
			break
		}
	}

	if !isValid {
		return fmt.Errorf("invalid I/O method: %s, must be one of: worker, io_uring, sync", config.AsyncIO.IOMethod)
	}

	// 验证并发请求数
	if config.AsyncIO.ConcurrentRequests <= 0 {
		return fmt.Errorf("concurrent requests must be positive, got: %d", config.AsyncIO.ConcurrentRequests)
	}

	// 验证缓冲区大小
	if config.AsyncIO.BufferSize <= 0 {
		return fmt.Errorf("buffer size must be positive, got: %d", config.AsyncIO.BufferSize)
	}

	// 验证超时时间
	if config.AsyncIO.IOTimeout <= 0 {
		return fmt.Errorf("I/O timeout must be positive, got: %v", config.AsyncIO.IOTimeout)
	}

	return nil
}

// CreateTestDatabase 创建测试数据库实例
func (di *DatabaseInitializer) CreateTestDatabase(ctx context.Context) (PostgreSQL18Database, error) {
	di.logger.Info("Creating test database instance")

	// 创建测试配置
	testConfig := DatabaseConfig{
		Driver:          "postgres",
		Host:            "localhost",
		Port:            5432,
		Database:        "test_moeserver",
		Username:        "postgres",
		Password:        "password",
		SSLMode:         "disable",
		MaxOpenConns:    10,
		MaxIdleConns:    2,
		ConnMaxLifetime: 5 * time.Minute,
		PostgreSQL18:    GetDefaultPostgreSQL18Config(),
	}

	// 创建服务
	service, err := NewPostgreSQL18Service(testConfig, di.logger)
	if err != nil {
		return nil, fmt.Errorf("failed to create test PostgreSQL 18 service: %w", err)
	}

	// 初始化服务
	if err := service.Initialize(ctx); err != nil {
		return nil, fmt.Errorf("failed to initialize test PostgreSQL 18 service: %w", err)
	}

	di.logger.Info("Test database instance created successfully")
	return service.GetDatabase(), nil
}
