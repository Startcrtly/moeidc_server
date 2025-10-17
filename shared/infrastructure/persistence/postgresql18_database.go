package persistence

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// PostgreSQL18Database 扩展的PostgreSQL 18数据库接口
type PostgreSQL18Database interface {
	Database

	// 异步I/O特性
	ConfigureAsyncIO(ctx context.Context, method string) error
	GetIOMethodStatus(ctx context.Context) (*IOMethodStatus, error)
	OptimizeSequentialScan(ctx context.Context, tableName string) error
	OptimizeBitmapHeapScan(ctx context.Context, query string) error
	OptimizeVacuumOperations(ctx context.Context, tableName string) error

	// PostgreSQL 18配置管理
	GetPostgreSQL18Config() *PostgreSQL18Config
	UpdatePostgreSQL18Config(config *PostgreSQL18Config) error

	// 版本兼容性检查
	CheckVersionCompatibility(ctx context.Context) (*FeatureCompatibility, error)
	ValidateUpgradePath(ctx context.Context) (*UpgradeValidation, error)
}

// EnhancedGormDatabase 增强的GORM数据库实现
type EnhancedGormDatabase struct {
	*GormDatabase
	pg18Config           *PostgreSQL18Config
	compatibilityChecker *VersionCompatibilityChecker
}

// NewEnhancedGormDatabase 创建增强的GORM数据库实例
func NewEnhancedGormDatabase(cfg DatabaseConfig, pg18Config *PostgreSQL18Config) (*EnhancedGormDatabase, error) {
	// 创建基础GORM数据库
	baseDB, err := NewGormDatabase(cfg)
	if err != nil {
		return nil, fmt.Errorf("failed to create base GORM database: %w", err)
	}

	// 如果没有提供PostgreSQL 18配置，使用默认配置
	if pg18Config == nil {
		pg18Config = GetDefaultPostgreSQL18Config()
	}

	// Create version compatibility checker
	compatibilityChecker := NewVersionCompatibilityChecker(&pg18Config.VersionCompatibility)

	enhanced := &EnhancedGormDatabase{
		GormDatabase:         baseDB,
		pg18Config:           pg18Config,
		compatibilityChecker: compatibilityChecker,
	}

	// Check version compatibility on startup if enabled
	if pg18Config.VersionCompatibility.CheckVersionOnStartup {
		ctx, cancel := context.WithTimeout(context.Background(), pg18Config.VersionCompatibility.FeatureDetectionTimeout)
		defer cancel()

		_, err := baseDB.DB().DB()
		if err == nil {
			compatibility, err := enhanced.CheckVersionCompatibility(ctx)
			if err != nil {
				// Log warning but don't fail startup
				fmt.Printf("Warning: Version compatibility check failed: %v\n", err)
			} else if compatibility.CompatibilityLevel == CompatibilityNone {
				return nil, fmt.Errorf("PostgreSQL version %s is not compatible. Required version: %s",
					compatibility.PostgreSQLVersion.Full, pg18Config.VersionCompatibility.RequiredVersion)
			}
		}
	}

	return enhanced, nil
}

// CreateEnhancedGormDatabaseFromConfig 从配置创建增强的GORM数据库实例
func CreateEnhancedGormDatabaseFromConfig(cfg DatabaseConfig) (*EnhancedGormDatabase, error) {
	// 提取PostgreSQL 18配置
	var pg18Config *PostgreSQL18Config
	if cfg.PostgreSQL18 != nil {
		pg18Config = cfg.PostgreSQL18
	}

	// 创建增强数据库
	return NewEnhancedGormDatabase(cfg, pg18Config)
}

// ConfigureAsyncIO 配置异步I/O
func (d *EnhancedGormDatabase) ConfigureAsyncIO(ctx context.Context, method string) error {
	if !d.pg18Config.IsAsyncIOEnabled() {
		return NewPostgreSQL18Error(
			ErrorCodeFeatureNotAvailable,
			"Async I/O is disabled in configuration",
			ErrorCategoryAsyncIO,
			"Enable async I/O in PostgreSQL18Config.FeatureFlags.EnableAsyncIO",
		)
	}

	// 验证I/O方法
	validMethods := []string{"worker", "io_uring", "sync"}
	isValid := false
	for _, validMethod := range validMethods {
		if method == validMethod {
			isValid = true
			break
		}
	}

	if !isValid {
		return NewPostgreSQL18Error(
			ErrorCodeInvalidIOMethod,
			fmt.Sprintf("Invalid I/O method: %s", method),
			ErrorCategoryAsyncIO,
			fmt.Sprintf("Use one of: %s", strings.Join(validMethods, ", ")),
		)
	}

	// 配置异步I/O方法
	sqlDB, err := d.DB().DB()
	if err != nil {
		return fmt.Errorf("failed to get underlying sql.DB: %w", err)
	}

	// 设置io_method参数
	query := fmt.Sprintf("SET io_method = '%s'", method)
	_, err = sqlDB.ExecContext(ctx, query)
	if err != nil {
		return NewPostgreSQL18Error(
			ErrorCodeIOMethodConfigFailed,
			fmt.Sprintf("Failed to set io_method to %s: %v", method, err),
			ErrorCategoryAsyncIO,
			"Check PostgreSQL configuration",
		)
	}

	// 更新配置
	d.pg18Config.AsyncIO.IOMethod = method

	return nil
}

// GetIOMethodStatus 获取I/O方法状态
func (d *EnhancedGormDatabase) GetIOMethodStatus(ctx context.Context) (*IOMethodStatus, error) {
	sqlDB, err := d.DB().DB()
	if err != nil {
		return nil, fmt.Errorf("failed to get underlying sql.DB: %w", err)
	}

	status := &IOMethodStatus{
		Method:             d.pg18Config.AsyncIO.IOMethod,
		ConcurrentRequests: d.pg18Config.AsyncIO.ConcurrentRequests,
		BufferSize:         d.pg18Config.AsyncIO.BufferSize,
		LastChecked:        time.Now(),
	}

	// 检查当前设置的io_method
	var currentMethod sql.NullString
	err = sqlDB.QueryRowContext(ctx, "SHOW io_method").Scan(&currentMethod)
	if err != nil {
		// 如果查询失败，可能是版本不支持
		status.IsSupported = false
		status.IsActive = false
		return status, nil
	}

	status.IsSupported = true
	status.IsActive = currentMethod.Valid && currentMethod.String == d.pg18Config.AsyncIO.IOMethod

	return status, nil
}

// OptimizeSequentialScan 优化顺序扫描
func (d *EnhancedGormDatabase) OptimizeSequentialScan(ctx context.Context, tableName string) error {
	if !d.pg18Config.AsyncIO.OptimizeSequentialScans {
		return nil
	}

	sqlDB, err := d.DB().DB()
	if err != nil {
		return fmt.Errorf("failed to get underlying sql.DB: %w", err)
	}

	// 为表启用异步I/O优化
	query := fmt.Sprintf("ALTER TABLE %s SET (io_method = '%s')", tableName, d.pg18Config.AsyncIO.IOMethod)
	_, err = sqlDB.ExecContext(ctx, query)
	if err != nil {
		return WrapPostgreSQL18Error(err, ErrorCategoryAsyncIO)
	}

	return nil
}

// OptimizeBitmapHeapScan 优化位图堆扫描
func (d *EnhancedGormDatabase) OptimizeBitmapHeapScan(ctx context.Context, query string) error {
	if !d.pg18Config.AsyncIO.OptimizeBitmapHeapScans {
		return nil
	}

	// 这里可以添加特定的位图堆扫描优化逻辑
	// 目前返回nil表示功能已启用但无需特殊处理
	return nil
}

// OptimizeVacuumOperations 优化VACUUM操作
func (d *EnhancedGormDatabase) OptimizeVacuumOperations(ctx context.Context, tableName string) error {
	if !d.pg18Config.AsyncIO.OptimizeVacuumOperations {
		return nil
	}

	sqlDB, err := d.DB().DB()
	if err != nil {
		return fmt.Errorf("failed to get underlying sql.DB: %w", err)
	}

	// 使用异步I/O进行VACUUM操作
	query := fmt.Sprintf("VACUUM (PARALLEL, BUFFER_USAGE_LIMIT '256MB') %s", tableName)
	_, err = sqlDB.ExecContext(ctx, query)
	if err != nil {
		return WrapPostgreSQL18Error(err, ErrorCategoryAsyncIO)
	}

	return nil
}

// GetPostgreSQL18Config 获取PostgreSQL 18配置
func (d *EnhancedGormDatabase) GetPostgreSQL18Config() *PostgreSQL18Config {
	return d.pg18Config
}

// UpdatePostgreSQL18Config 更新PostgreSQL 18配置
func (d *EnhancedGormDatabase) UpdatePostgreSQL18Config(config *PostgreSQL18Config) error {
	if config == nil {
		return NewPostgreSQL18Error(
			ErrorCodeConfigurationInvalid,
			"PostgreSQL 18 configuration cannot be nil",
			"configuration",
			"Provide a valid PostgreSQL18Config",
		)
	}

	// 验证配置
	if err := config.AsyncIO.ValidateIOMethod(); err != nil {
		return err
	}

	d.pg18Config = config

	// Update compatibility checker configuration
	d.compatibilityChecker = NewVersionCompatibilityChecker(&config.VersionCompatibility)

	return nil
}

// CheckVersionCompatibility 检查版本兼容性
func (d *EnhancedGormDatabase) CheckVersionCompatibility(ctx context.Context) (*FeatureCompatibility, error) {
	sqlDB, err := d.DB().DB()
	if err != nil {
		return nil, fmt.Errorf("failed to get underlying sql.DB: %w", err)
	}

	return d.compatibilityChecker.CheckCompatibility(ctx, sqlDB)
}

// ValidateUpgradePath 验证升级路径
func (d *EnhancedGormDatabase) ValidateUpgradePath(ctx context.Context) (*UpgradeValidation, error) {
	sqlDB, err := d.DB().DB()
	if err != nil {
		return nil, fmt.Errorf("failed to get underlying sql.DB: %w", err)
	}

	return d.compatibilityChecker.ValidateUpgradePath(ctx, sqlDB)
}
