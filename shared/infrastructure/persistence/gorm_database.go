package persistence

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// DatabaseConfig 数据库配置
type DatabaseConfig struct {
	Driver          string        `yaml:"driver" json:"driver"`
	Host            string        `yaml:"host" json:"host"`
	Port            int           `yaml:"port" json:"port"`
	Database        string        `yaml:"database" json:"database"`
	Username        string        `yaml:"username" json:"username"`
	Password        string        `yaml:"password" json:"password"`
	SSLMode         string        `yaml:"ssl_mode" json:"ssl_mode"`
	MaxOpenConns    int           `yaml:"max_open_conns" json:"max_open_conns"`
	MaxIdleConns    int           `yaml:"max_idle_conns" json:"max_idle_conns"`
	ConnMaxLifetime time.Duration `yaml:"conn_max_lifetime" json:"conn_max_lifetime"`

	// PostgreSQL 18 特性配置
	PostgreSQL18 *PostgreSQL18Config `yaml:"postgresql18" json:"postgresql18"`
}

// GormDatabase GORM数据库包装器 - 基础GORM实现
type GormDatabase struct {
	db *gorm.DB
}

// GormTransaction GORM事务包装器
type GormTransaction struct {
	tx *gorm.DB
}

// NewGormDatabase 创建新的数据库连接 - 基础GORM实现
func NewGormDatabase(cfg DatabaseConfig) (*GormDatabase, error) {
	var dialector gorm.Dialector

	switch cfg.Driver {
	case "postgres", "postgresql":
		dsn := fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=%s",
			cfg.Host, cfg.Port, cfg.Username, cfg.Password, cfg.Database, cfg.SSLMode)
		dialector = postgres.Open(dsn)
	default:
		return nil, fmt.Errorf("unsupported database driver: %s", cfg.Driver)
	}

	// GORM配置
	gormConfig := &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent), // 生产环境使用Silent
	}

	db, err := gorm.Open(dialector, gormConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to database: %w", err)
	}

	// 获取底层sql.DB来设置连接池参数
	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("failed to get underlying sql.DB: %w", err)
	}

	// 设置连接池参数
	if cfg.MaxOpenConns > 0 {
		sqlDB.SetMaxOpenConns(cfg.MaxOpenConns)
	}
	if cfg.MaxIdleConns > 0 {
		sqlDB.SetMaxIdleConns(cfg.MaxIdleConns)
	}
	if cfg.ConnMaxLifetime > 0 {
		sqlDB.SetConnMaxLifetime(cfg.ConnMaxLifetime)
	}

	return &GormDatabase{db: db}, nil
}

// NewEnhancedGormDatabaseFromConfig 从配置创建增强的GORM数据库连接
func NewEnhancedGormDatabaseFromConfig(cfg DatabaseConfig) (*EnhancedGormDatabase, error) {
	// 如果没有PostgreSQL 18配置，使用默认配置
	pg18Config := cfg.PostgreSQL18
	if pg18Config == nil {
		pg18Config = GetDefaultPostgreSQL18Config()
	}

	return NewEnhancedGormDatabase(cfg, pg18Config)
}

// DB 获取GORM数据库实例
func (d *GormDatabase) DB() *gorm.DB {
	return d.db
}

// Close 关闭数据库连接
func (d *GormDatabase) Close() error {
	sqlDB, err := d.db.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}

// Connect 连接数据库
func (d *GormDatabase) Connect(ctx context.Context) error {
	sqlDB, err := d.db.DB()
	if err != nil {
		return err
	}
	return sqlDB.PingContext(ctx)
}

// Ping 测试数据库连接
func (d *GormDatabase) Ping(ctx context.Context) error {
	sqlDB, err := d.db.DB()
	if err != nil {
		return err
	}
	return sqlDB.PingContext(ctx)
}

// IsConnected 检查是否已连接
func (d *GormDatabase) IsConnected() bool {
	sqlDB, err := d.db.DB()
	if err != nil {
		return false
	}
	return sqlDB.Ping() == nil
}

// BeginTx 开始事务
func (d *GormDatabase) BeginTx(ctx context.Context) (Transaction, error) {
	tx := d.db.WithContext(ctx).Begin()
	if tx.Error != nil {
		return nil, tx.Error
	}
	return &GormTransaction{tx: tx}, nil
}

// WithTransaction 在事务中执行函数
func (d *GormDatabase) WithTransaction(ctx context.Context, fn func(tx Transaction) error) error {
	tx, err := d.BeginTx(ctx)
	if err != nil {
		return err
	}

	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
			panic(r)
		}
	}()

	if err := fn(tx); err != nil {
		tx.Rollback()
		return err
	}

	return tx.Commit()
}

// Exec 执行SQL语句
func (d *GormDatabase) Exec(ctx context.Context, query string, args ...any) (sql.Result, error) {
	sqlDB, err := d.db.DB()
	if err != nil {
		return nil, err
	}
	return sqlDB.ExecContext(ctx, query, args...)
}

// Query 执行查询
func (d *GormDatabase) Query(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	sqlDB, err := d.db.DB()
	if err != nil {
		return nil, err
	}
	return sqlDB.QueryContext(ctx, query, args...)
}

// QueryRow 执行单行查询
func (d *GormDatabase) QueryRow(ctx context.Context, query string, args ...any) *sql.Row {
	sqlDB, _ := d.db.DB()
	return sqlDB.QueryRowContext(ctx, query, args...)
}

// Stats 获取连接池统计信息
func (d *GormDatabase) Stats() sql.DBStats {
	sqlDB, err := d.db.DB()
	if err != nil {
		return sql.DBStats{}
	}
	return sqlDB.Stats()
}

// Commit 提交事务
func (t *GormTransaction) Commit() error {
	return t.tx.Commit().Error
}

// Rollback 回滚事务
func (t *GormTransaction) Rollback() error {
	return t.tx.Rollback().Error
}

// Exec 在事务中执行SQL语句
func (t *GormTransaction) Exec(ctx context.Context, query string, args ...any) (sql.Result, error) {
	sqlDB, err := t.tx.DB()
	if err != nil {
		return nil, err
	}
	return sqlDB.ExecContext(ctx, query, args...)
}

// Query 在事务中执行查询
func (t *GormTransaction) Query(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	sqlDB, err := t.tx.DB()
	if err != nil {
		return nil, err
	}
	return sqlDB.QueryContext(ctx, query, args...)
}

// QueryRow 在事务中执行单行查询
func (t *GormTransaction) QueryRow(ctx context.Context, query string, args ...any) *sql.Row {
	sqlDB, _ := t.tx.DB()
	return sqlDB.QueryRowContext(ctx, query, args...)
}
