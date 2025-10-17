package database

import (
	"fmt"
	"log"
	"moeserver/configs"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// ConnectionManager 数据库连接管理器
type ConnectionManager struct {
	config configs.DatabaseConfig
	db     *gorm.DB
}

// NewConnectionManager 创建数据库连接管理器
func NewConnectionManager(config configs.DatabaseConfig) *ConnectionManager {
	return &ConnectionManager{
		config: config,
	}
}

// Connect 建立数据库连接
func (cm *ConnectionManager) Connect() (*gorm.DB, error) {
	if cm.db != nil {
		return cm.db, nil
	}

	dsn := cm.config.GetDSN()
	if dsn == "" {
		return nil, fmt.Errorf("unsupported database driver: %s", cm.config.Driver)
	}

	// 配置GORM日志级别
	logLevel := logger.Info
	if cm.config.Driver == "postgres" {
		logLevel = logger.Warn // 生产环境减少日志输出
	}

	gormConfig := &gorm.Config{
		Logger: logger.Default.LogMode(logLevel),
		NowFunc: func() time.Time {
			return time.Now().UTC()
		},
		DisableForeignKeyConstraintWhenMigrating: true,
	}

	var db *gorm.DB
	var err error

	switch cm.config.Driver {
	case "postgres":
		db, err = gorm.Open(postgres.Open(dsn), gormConfig)
	default:
		return nil, fmt.Errorf("unsupported database driver: %s", cm.config.Driver)
	}

	if err != nil {
		return nil, fmt.Errorf("failed to connect to database: %w", err)
	}

	// 配置连接池
	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("failed to get underlying sql.DB: %w", err)
	}

	// 设置连接池参数
	sqlDB.SetMaxOpenConns(25)
	sqlDB.SetMaxIdleConns(10)
	sqlDB.SetConnMaxLifetime(5 * time.Minute)
	sqlDB.SetConnMaxIdleTime(2 * time.Minute)

	// 测试连接
	if err := sqlDB.Ping(); err != nil {
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	cm.db = db
	return db, nil
}

// GetDB 获取数据库连接
func (cm *ConnectionManager) GetDB() *gorm.DB {
	return cm.db
}

// Close 关闭数据库连接
func (cm *ConnectionManager) Close() error {
	if cm.db == nil {
		return nil
	}

	sqlDB, err := cm.db.DB()
	if err != nil {
		return fmt.Errorf("failed to get underlying sql.DB: %w", err)
	}

	return sqlDB.Close()
}

// CreateDatabaseConnection 创建数据库连接（全局函数）
func CreateDatabaseConnection(config configs.DatabaseConfig) (*gorm.DB, error) {
	manager := NewConnectionManager(config)
	return manager.Connect()
}

// PostgreSQL18ConnectionManager PostgreSQL 18 特性连接管理器
type PostgreSQL18ConnectionManager struct {
	*ConnectionManager
	pg18Config *configs.PostgreSQL18Config
}

// NewPostgreSQL18ConnectionManager 创建PostgreSQL 18连接管理器
func NewPostgreSQL18ConnectionManager(config configs.DatabaseConfig) *PostgreSQL18ConnectionManager {
	return &PostgreSQL18ConnectionManager{
		ConnectionManager: NewConnectionManager(config),
		pg18Config:        config.PostgreSQL18,
	}
}

// Connect 建立PostgreSQL 18连接并配置特性
func (pg18 *PostgreSQL18ConnectionManager) Connect() (*gorm.DB, error) {
	db, err := pg18.ConnectionManager.Connect()
	if err != nil {
		return nil, err
	}

	// 如果没有PostgreSQL 18配置，使用默认连接
	if pg18.pg18Config == nil {
		return db, nil
	}

	// 配置PostgreSQL 18特性
	if err := pg18.configurePostgreSQL18Features(db); err != nil {
		log.Printf("Warning: Failed to configure PostgreSQL 18 features: %v", err)
		// 不返回错误，允许应用继续运行
	}

	return db, nil
}

// configurePostgreSQL18Features 配置PostgreSQL 18特性
func (pg18 *PostgreSQL18ConnectionManager) configurePostgreSQL18Features(db *gorm.DB) error {
	if pg18.pg18Config == nil {
		return nil
	}

	// 检查PostgreSQL版本
	if pg18.pg18Config.VersionCompatibility.CheckVersionOnStartup {
		if err := pg18.checkPostgreSQLVersion(db); err != nil {
			if pg18.pg18Config.VersionCompatibility.StrictVersionCheck {
				return fmt.Errorf("PostgreSQL version check failed: %w", err)
			}
			log.Printf("Warning: PostgreSQL version check failed: %v", err)
		}
	}

	// 配置异步I/O
	if pg18.pg18Config.AsyncIO.Enabled {
		if err := pg18.configureAsyncIO(db); err != nil {
			log.Printf("Warning: Failed to configure async I/O: %v", err)
		}
	}

	// 配置页面校验和
	if pg18.pg18Config.PageChecksums.Enabled {
		if err := pg18.configurePageChecksums(db); err != nil {
			log.Printf("Warning: Failed to configure page checksums: %v", err)
		}
	}

	return nil
}

// checkPostgreSQLVersion 检查PostgreSQL版本
func (pg18 *PostgreSQL18ConnectionManager) checkPostgreSQLVersion(db *gorm.DB) error {
	var version string
	err := db.Raw("SELECT version()").Scan(&version).Error
	if err != nil {
		return fmt.Errorf("failed to get PostgreSQL version: %w", err)
	}

	log.Printf("PostgreSQL version: %s", version)
	// 这里可以添加更详细的版本检查逻辑
	return nil
}

// configureAsyncIO 配置异步I/O
func (pg18 *PostgreSQL18ConnectionManager) configureAsyncIO(db *gorm.DB) error {
	asyncConfig := pg18.pg18Config.AsyncIO

	// 设置异步I/O相关参数
	settings := map[string]interface{}{
		"effective_io_concurrency": asyncConfig.ConcurrentRequests,
	}

	for setting, value := range settings {
		sql := fmt.Sprintf("SET %s = %v", setting, value)
		if err := db.Exec(sql).Error; err != nil {
			log.Printf("Warning: Failed to set %s: %v", setting, err)
		}
	}

	return nil
}

// configurePageChecksums 配置页面校验和
func (pg18 *PostgreSQL18ConnectionManager) configurePageChecksums(db *gorm.DB) error {
	checksumConfig := pg18.pg18Config.PageChecksums

	if checksumConfig.IgnoreChecksumsFailure {
		if err := db.Exec("SET ignore_checksum_failure = on").Error; err != nil {
			log.Printf("Warning: Failed to set ignore_checksum_failure: %v", err)
		}
	}

	return nil
}