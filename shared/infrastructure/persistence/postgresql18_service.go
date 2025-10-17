package persistence

import (
	"context"
	"fmt"
	"time"

	sharedLogging "moeserver/shared/infrastructure/logging"
)

// PostgreSQL18Service PostgreSQL 18数据库服务
type PostgreSQL18Service struct {
	database PostgreSQL18Database
	factory  *DatabaseFactory
	logger   sharedLogging.Logger
	config   DatabaseConfig
}

// NewPostgreSQL18Service 创建PostgreSQL 18数据库服务
func NewPostgreSQL18Service(config DatabaseConfig, logger sharedLogging.Logger) (*PostgreSQL18Service, error) {
	factory := NewDatabaseFactory(logger)

	// 验证配置
	if err := factory.ValidateDatabaseConfig(config); err != nil {
		return nil, fmt.Errorf("invalid database configuration: %w", err)
	}

	service := &PostgreSQL18Service{
		factory: factory,
		logger:  logger,
		config:  config,
	}

	return service, nil
}

// Initialize 初始化数据库连接和PostgreSQL 18特性
func (s *PostgreSQL18Service) Initialize(ctx context.Context) error {
	s.logger.Info("Initializing PostgreSQL 18 database service")

	// 创建增强数据库连接
	db, err := s.factory.CreateEnhancedDatabase(s.config)
	if err != nil {
		return fmt.Errorf("failed to create enhanced database: %w", err)
	}

	s.database = db

	// 测试连接
	if err := s.database.Ping(ctx); err != nil {
		return fmt.Errorf("failed to ping database: %w", err)
	}

	// 初始化异步I/O配置
	if err := s.initializeAsyncIO(ctx); err != nil {
		return fmt.Errorf("failed to initialize async I/O: %w", err)
	}

	s.logger.Info("PostgreSQL 18 database service initialized successfully")
	return nil
}

// initializeAsyncIO 初始化异步I/O配置
func (s *PostgreSQL18Service) initializeAsyncIO(ctx context.Context) error {
	config := s.database.GetPostgreSQL18Config()

	if !config.IsAsyncIOEnabled() {
		s.logger.Info("Async I/O is disabled, skipping initialization")
		return nil
	}

	s.logger.Info("Initializing async I/O configuration",
		sharedLogging.NewField("io_method", config.AsyncIO.IOMethod),
		sharedLogging.NewField("concurrent_requests", config.AsyncIO.ConcurrentRequests),
	)

	// 配置异步I/O方法
	if err := s.database.ConfigureAsyncIO(ctx, config.AsyncIO.IOMethod); err != nil {
		return fmt.Errorf("failed to configure async I/O: %w", err)
	}

	// 验证配置状态
	status, err := s.database.GetIOMethodStatus(ctx)
	if err != nil {
		return fmt.Errorf("failed to get I/O method status: %w", err)
	}

	s.logger.Info("Async I/O initialized successfully",
		sharedLogging.NewField("method", status.Method),
		sharedLogging.NewField("is_supported", status.IsSupported),
		sharedLogging.NewField("is_active", status.IsActive),
	)

	return nil
}

// GetDatabase 获取数据库实例
func (s *PostgreSQL18Service) GetDatabase() PostgreSQL18Database {
	return s.database
}

// GetIOMethodStatus 获取I/O方法状态
func (s *PostgreSQL18Service) GetIOMethodStatus(ctx context.Context) (*IOMethodStatus, error) {
	if s.database == nil {
		return nil, fmt.Errorf("database not initialized")
	}

	return s.database.GetIOMethodStatus(ctx)
}

// OptimizeTableForAsyncIO 为表优化异步I/O
func (s *PostgreSQL18Service) OptimizeTableForAsyncIO(ctx context.Context, tableName string) error {
	if s.database == nil {
		return fmt.Errorf("database not initialized")
	}

	s.logger.Info("Optimizing table for async I/O",
		sharedLogging.NewField("table", tableName),
	)

	// 优化顺序扫描
	if err := s.database.OptimizeSequentialScan(ctx, tableName); err != nil {
		return fmt.Errorf("failed to optimize sequential scan for table %s: %w", tableName, err)
	}

	// 优化VACUUM操作
	if err := s.database.OptimizeVacuumOperations(ctx, tableName); err != nil {
		return fmt.Errorf("failed to optimize vacuum operations for table %s: %w", tableName, err)
	}

	s.logger.Info("Table optimized for async I/O successfully",
		sharedLogging.NewField("table", tableName),
	)

	return nil
}

// OptimizeAllTablesForAsyncIO 为所有表优化异步I/O
func (s *PostgreSQL18Service) OptimizeAllTablesForAsyncIO(ctx context.Context, tableNames []string) error {
	if s.database == nil {
		return fmt.Errorf("database not initialized")
	}

	s.logger.Info("Optimizing all tables for async I/O",
		sharedLogging.NewField("table_count", len(tableNames)),
	)

	for _, tableName := range tableNames {
		if err := s.OptimizeTableForAsyncIO(ctx, tableName); err != nil {
			s.logger.Warn("Failed to optimize table for async I/O",
				sharedLogging.NewField("table", tableName),
				sharedLogging.NewField("error", err.Error()),
			)
			// 继续处理其他表
		}
	}

	s.logger.Info("All tables optimization completed")
	return nil
}

// ReconfigureAsyncIO 重新配置异步I/O
func (s *PostgreSQL18Service) ReconfigureAsyncIO(ctx context.Context, ioMethod string) error {
	if s.database == nil {
		return fmt.Errorf("database not initialized")
	}

	s.logger.Info("Reconfiguring async I/O",
		sharedLogging.NewField("new_io_method", ioMethod),
	)

	// 配置新的I/O方法
	if err := s.database.ConfigureAsyncIO(ctx, ioMethod); err != nil {
		return fmt.Errorf("failed to reconfigure async I/O: %w", err)
	}

	// 更新配置
	config := s.database.GetPostgreSQL18Config()
	config.AsyncIO.IOMethod = ioMethod

	if err := s.database.UpdatePostgreSQL18Config(config); err != nil {
		return fmt.Errorf("failed to update configuration: %w", err)
	}

	s.logger.Info("Async I/O reconfigured successfully",
		sharedLogging.NewField("io_method", ioMethod),
	)

	return nil
}

// ValidatePostgreSQL18 验证PostgreSQL 18版本
func (s *PostgreSQL18Service) ValidatePostgreSQL18(ctx context.Context) error {
	if s.database == nil {
		return fmt.Errorf("database not initialized")
	}

	return ValidatePostgreSQL18Version(ctx, s.database)
}

// HealthCheck 健康检查
func (s *PostgreSQL18Service) HealthCheck(ctx context.Context) error {
	if s.database == nil {
		return fmt.Errorf("database not initialized")
	}

	// 基础连接检查
	if err := s.database.Ping(ctx); err != nil {
		return fmt.Errorf("database ping failed: %w", err)
	}

	// 检查异步I/O状态
	if s.database.GetPostgreSQL18Config().IsAsyncIOEnabled() {
		status, err := s.database.GetIOMethodStatus(ctx)
		if err != nil {
			return fmt.Errorf("failed to get I/O method status: %w", err)
		}

		if !status.IsActive {
			return fmt.Errorf("async I/O is not active (method: %s)", status.Method)
		}
	}

	return nil
}

// Close 关闭数据库连接
func (s *PostgreSQL18Service) Close() error {
	if s.database == nil {
		return nil
	}

	s.logger.Info("Closing PostgreSQL 18 database service")

	if err := s.database.Close(); err != nil {
		return fmt.Errorf("failed to close database: %w", err)
	}

	s.database = nil
	s.logger.Info("PostgreSQL 18 database service closed successfully")

	return nil
}

// GetDatabaseStats 获取数据库统计信息
func (s *PostgreSQL18Service) GetDatabaseStats() interface{} {
	if s.database == nil {
		return nil
	}

	return s.database.Stats()
}

// UpdateAsyncIOTuningParameters 更新异步I/O调优参数
func (s *PostgreSQL18Service) UpdateAsyncIOTuningParameters(ctx context.Context, params map[string]interface{}) error {
	if s.database == nil {
		return fmt.Errorf("database not initialized")
	}

	config := s.database.GetPostgreSQL18Config()

	// 更新并发请求数
	if concurrentRequests, ok := params["concurrent_requests"].(int); ok {
		config.AsyncIO.ConcurrentRequests = concurrentRequests
	}

	// 更新缓冲区大小
	if bufferSize, ok := params["buffer_size"].(int); ok {
		config.AsyncIO.BufferSize = bufferSize
	}

	// 更新超时时间
	if ioTimeout, ok := params["io_timeout"].(time.Duration); ok {
		config.AsyncIO.IOTimeout = ioTimeout
	}

	// 应用配置更新
	if err := s.database.UpdatePostgreSQL18Config(config); err != nil {
		return fmt.Errorf("failed to update PostgreSQL 18 configuration: %w", err)
	}

	s.logger.Info("Async I/O tuning parameters updated",
		sharedLogging.NewField("concurrent_requests", config.AsyncIO.ConcurrentRequests),
		sharedLogging.NewField("buffer_size", config.AsyncIO.BufferSize),
		sharedLogging.NewField("io_timeout", config.AsyncIO.IOTimeout.String()),
	)

	return nil
}
