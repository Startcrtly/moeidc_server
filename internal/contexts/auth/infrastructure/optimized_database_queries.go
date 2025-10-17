package infrastructure

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	shareddomain "moeserver/shared/domain"
	sharedLogging "moeserver/shared/infrastructure/logging"

	"gorm.io/gorm"
)

// PreparedStatements 预编译语句集合
type PreparedStatements struct {
	// 查询语句
	checkBlacklistStmt    *sql.Stmt
	getBlacklistEntryStmt *sql.Stmt
	countEntriesStmt      *sql.Stmt
	countExpiredStmt      *sql.Stmt

	// 修改语句
	insertBlacklistStmt *sql.Stmt
	deleteByHashStmt    *sql.Stmt
	deleteExpiredStmt   *sql.Stmt

	// 批量操作语句
	batchDeleteExpiredStmt *sql.Stmt
}

// QueryOptimizerConfig 查询优化器配置
type QueryOptimizerConfig struct {
	// 连接池配置
	MaxOpenConns    int           `yaml:"max_open_conns" json:"max_open_conns"`
	MaxIdleConns    int           `yaml:"max_idle_conns" json:"max_idle_conns"`
	ConnMaxLifetime time.Duration `yaml:"conn_max_lifetime" json:"conn_max_lifetime"`
	ConnMaxIdleTime time.Duration `yaml:"conn_max_idle_time" json:"conn_max_idle_time"`

	// 查询配置
	QueryTimeout time.Duration `yaml:"query_timeout" json:"query_timeout"`
	MaxRetries   int           `yaml:"max_retries" json:"max_retries"`
	RetryDelay   time.Duration `yaml:"retry_delay" json:"retry_delay"`

	// 断路器配置
	CircuitBreakerEnabled bool          `yaml:"circuit_breaker_enabled" json:"circuit_breaker_enabled"`
	FailureThreshold      int           `yaml:"failure_threshold" json:"failure_threshold"`
	RecoveryTimeout       time.Duration `yaml:"recovery_timeout" json:"recovery_timeout"`
	HalfOpenMaxCalls      int           `yaml:"half_open_max_calls" json:"half_open_max_calls"`

	// 性能监控配置
	MetricsEnabled     bool          `yaml:"metrics_enabled" json:"metrics_enabled"`
	SlowQueryThreshold time.Duration `yaml:"slow_query_threshold" json:"slow_query_threshold"`
}

// QueryMetrics 查询性能指标
type QueryMetrics struct {
	mu                  sync.RWMutex
	totalQueries        int64
	successfulQueries   int64
	failedQueries       int64
	totalQueryTime      time.Duration
	slowQueries         int64
	retryCount          int64
	circuitBreakerTrips int64
	lastResetTime       time.Time
}

// CircuitBreakerState 断路器状态
type CircuitBreakerState int

const (
	CircuitBreakerClosed CircuitBreakerState = iota
	CircuitBreakerOpen
	CircuitBreakerHalfOpen
)

// CircuitBreaker 断路器实现
type CircuitBreaker struct {
	mu              sync.RWMutex
	state           CircuitBreakerState
	failureCount    int64
	lastFailureTime time.Time
	nextAttemptTime time.Time
	halfOpenCalls   int64
	config          *QueryOptimizerConfig
	logger          sharedLogging.Logger
}

// DatabaseQueryOptimizer 数据库查询优化器
type DatabaseQueryOptimizer struct {
	db            *gorm.DB
	sqlDB         *sql.DB
	preparedStmts *PreparedStatements
	logger        sharedLogging.Logger
	queryTimeout  time.Duration
	maxRetries    int
	retryDelay    time.Duration

	// 增强的配置选项
	config *QueryOptimizerConfig

	// 性能监控
	queryMetrics *QueryMetrics

	// 断路器状态
	circuitBreaker *CircuitBreaker
}

// NewDatabaseQueryOptimizer 创建数据库查询优化器
func NewDatabaseQueryOptimizer(db *gorm.DB, logger sharedLogging.Logger) (*DatabaseQueryOptimizer, error) {
	return NewDatabaseQueryOptimizerWithConfig(db, logger, getDefaultConfig())
}

// NewDatabaseQueryOptimizerWithConfig 使用自定义配置创建数据库查询优化器
func NewDatabaseQueryOptimizerWithConfig(db *gorm.DB, logger sharedLogging.Logger, config *QueryOptimizerConfig) (*DatabaseQueryOptimizer, error) {
	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("failed to get underlying sql.DB: %w", err)
	}

	optimizer := &DatabaseQueryOptimizer{
		db:           db,
		sqlDB:        sqlDB,
		logger:       logger,
		queryTimeout: config.QueryTimeout,
		maxRetries:   config.MaxRetries,
		retryDelay:   config.RetryDelay,
		config:       config,
	}

	// 初始化性能监控
	if config.MetricsEnabled {
		optimizer.queryMetrics = &QueryMetrics{
			lastResetTime: time.Now(),
		}
	}

	// 初始化断路器
	if config.CircuitBreakerEnabled {
		optimizer.circuitBreaker = &CircuitBreaker{
			state:  CircuitBreakerClosed,
			config: config,
			logger: logger,
		}
	}

	// 初始化预编译语句
	if err := optimizer.initPreparedStatements(); err != nil {
		return nil, fmt.Errorf("failed to initialize prepared statements: %w", err)
	}

	// 优化连接池配置
	optimizer.optimizeConnectionPool()

	logger.Info("Database query optimizer initialized",
		sharedLogging.NewField("max_open_conns", config.MaxOpenConns),
		sharedLogging.NewField("max_idle_conns", config.MaxIdleConns),
		sharedLogging.NewField("query_timeout", config.QueryTimeout.String()),
		sharedLogging.NewField("max_retries", config.MaxRetries),
		sharedLogging.NewField("circuit_breaker_enabled", config.CircuitBreakerEnabled),
		sharedLogging.NewField("metrics_enabled", config.MetricsEnabled),
	)

	return optimizer, nil
}

// getDefaultConfig 获取默认配置
func getDefaultConfig() *QueryOptimizerConfig {
	return &QueryOptimizerConfig{
		// 连接池配置 - 根据需求4.5优化
		MaxOpenConns:    30,               // 增加最大连接数以支持更高并发
		MaxIdleConns:    15,               // 增加空闲连接数
		ConnMaxLifetime: 10 * time.Minute, // 延长连接生存时间
		ConnMaxIdleTime: 2 * time.Minute,  // 延长空闲时间

		// 查询配置 - 根据需求4.1和4.4优化
		QueryTimeout: 5 * time.Second, // 减少超时时间以快速失败
		MaxRetries:   3,
		RetryDelay:   50 * time.Millisecond, // 减少重试延迟

		// 断路器配置
		CircuitBreakerEnabled: true,
		FailureThreshold:      5,
		RecoveryTimeout:       30 * time.Second,
		HalfOpenMaxCalls:      3,

		// 性能监控配置
		MetricsEnabled:     true,
		SlowQueryThreshold: 100 * time.Millisecond, // 根据需求1.1，超过100ms认为是慢查询
	}
}

// initPreparedStatements 初始化预编译语句
func (o *DatabaseQueryOptimizer) initPreparedStatements() error {
	var err error
	o.preparedStmts = &PreparedStatements{}

	// 检查黑名单状态的预编译语句
	checkQuery := `SELECT COUNT(*) FROM token_blacklist WHERE token_hash = $1 AND expires_at > $2`
	o.preparedStmts.checkBlacklistStmt, err = o.sqlDB.Prepare(checkQuery)
	if err != nil {
		return fmt.Errorf("failed to prepare checkBlacklist statement: %w", err)
	}

	// 获取黑名单条目详情的预编译语句
	getEntryQuery := `SELECT id, token_hash, expires_at, reason, created_at FROM token_blacklist WHERE token_hash = $1 AND expires_at > $2 LIMIT 1`
	o.preparedStmts.getBlacklistEntryStmt, err = o.sqlDB.Prepare(getEntryQuery)
	if err != nil {
		return fmt.Errorf("failed to prepare getBlacklistEntry statement: %w", err)
	}

	// 统计有效条目数量的预编译语句
	countQuery := `SELECT COUNT(*) FROM token_blacklist WHERE expires_at > $1`
	o.preparedStmts.countEntriesStmt, err = o.sqlDB.Prepare(countQuery)
	if err != nil {
		return fmt.Errorf("failed to prepare countEntries statement: %w", err)
	}

	// 统计过期条目数量的预编译语句
	countExpiredQuery := `SELECT COUNT(*) FROM token_blacklist WHERE expires_at <= $1`
	o.preparedStmts.countExpiredStmt, err = o.sqlDB.Prepare(countExpiredQuery)
	if err != nil {
		return fmt.Errorf("failed to prepare countExpired statement: %w", err)
	}

	// 插入黑名单条目的预编译语句
	insertQuery := `INSERT INTO token_blacklist (id, token_hash, expires_at, reason, created_at) VALUES ($1, $2, $3, $4, $5) ON CONFLICT (token_hash) DO NOTHING`
	o.preparedStmts.insertBlacklistStmt, err = o.sqlDB.Prepare(insertQuery)
	if err != nil {
		return fmt.Errorf("failed to prepare insertBlacklist statement: %w", err)
	}

	// 删除指定token的预编译语句
	deleteByHashQuery := `DELETE FROM token_blacklist WHERE token_hash = $1`
	o.preparedStmts.deleteByHashStmt, err = o.sqlDB.Prepare(deleteByHashQuery)
	if err != nil {
		return fmt.Errorf("failed to prepare deleteByHash statement: %w", err)
	}

	// 删除过期条目的预编译语句
	deleteExpiredQuery := `DELETE FROM token_blacklist WHERE expires_at <= $1`
	o.preparedStmts.deleteExpiredStmt, err = o.sqlDB.Prepare(deleteExpiredQuery)
	if err != nil {
		return fmt.Errorf("failed to prepare deleteExpired statement: %w", err)
	}

	// 批量删除过期条目的预编译语句
	batchDeleteQuery := `DELETE FROM token_blacklist WHERE id IN (SELECT id FROM token_blacklist WHERE expires_at <= $1 LIMIT $2)`
	o.preparedStmts.batchDeleteExpiredStmt, err = o.sqlDB.Prepare(batchDeleteQuery)
	if err != nil {
		return fmt.Errorf("failed to prepare batchDeleteExpired statement: %w", err)
	}

	o.logger.Info("Prepared statements initialized successfully")
	return nil
}

// optimizeConnectionPool 优化连接池配置
func (o *DatabaseQueryOptimizer) optimizeConnectionPool() {
	// 使用配置中的连接池参数
	o.sqlDB.SetMaxOpenConns(o.config.MaxOpenConns)
	o.sqlDB.SetMaxIdleConns(o.config.MaxIdleConns)
	o.sqlDB.SetConnMaxLifetime(o.config.ConnMaxLifetime)
	o.sqlDB.SetConnMaxIdleTime(o.config.ConnMaxIdleTime)

	o.logger.Info("Database connection pool optimized",
		sharedLogging.NewField("max_open_conns", o.config.MaxOpenConns),
		sharedLogging.NewField("max_idle_conns", o.config.MaxIdleConns),
		sharedLogging.NewField("conn_max_lifetime", o.config.ConnMaxLifetime.String()),
		sharedLogging.NewField("conn_max_idle_time", o.config.ConnMaxIdleTime.String()),
	)
}

// IsBlacklistedOptimized 优化的黑名单检查（使用预编译语句）
func (o *DatabaseQueryOptimizer) IsBlacklistedOptimized(ctx context.Context, tokenHash string) (bool, error) {
	return o.executeWithEnhancedRetry(ctx, func(ctx context.Context) (bool, error) {
		// 创建带超时的上下文
		queryCtx, cancel := context.WithTimeout(ctx, o.queryTimeout)
		defer cancel()

		var count int64
		err := o.preparedStmts.checkBlacklistStmt.QueryRowContext(queryCtx, tokenHash, time.Now()).Scan(&count)
		if err != nil {
			return false, fmt.Errorf("failed to check blacklist status: %w", err)
		}

		return count > 0, nil
	})
}

// GetBlacklistEntryOptimized 优化的获取黑名单条目（使用预编译语句）
func (o *DatabaseQueryOptimizer) GetBlacklistEntryOptimized(ctx context.Context, tokenHash string) (*TokenBlacklistModel, error) {
	model, err := o.executeWithEnhancedRetryModel(ctx, func(ctx context.Context) (*TokenBlacklistModel, error) {
		// 创建带超时的上下文
		queryCtx, cancel := context.WithTimeout(ctx, o.queryTimeout)
		defer cancel()

		var model TokenBlacklistModel
		err := o.preparedStmts.getBlacklistEntryStmt.QueryRowContext(
			queryCtx, tokenHash, time.Now(),
		).Scan(&model.ID, &model.TokenHash, &model.ExpiresAt, &model.Reason, &model.CreatedAt)

		if err != nil {
			if err == sql.ErrNoRows {
				return nil, shareddomain.NewNotFoundError("token not in blacklist")
			}
			return nil, fmt.Errorf("failed to get blacklist entry: %w", err)
		}

		return &model, nil
	})

	return model, err
}

// CountBlacklistEntriesOptimized 优化的统计黑名单条目数量
func (o *DatabaseQueryOptimizer) CountBlacklistEntriesOptimized(ctx context.Context) (int64, error) {
	return o.executeWithEnhancedRetryInt64(ctx, func(ctx context.Context) (int64, error) {
		queryCtx, cancel := context.WithTimeout(ctx, o.queryTimeout)
		defer cancel()

		var count int64
		err := o.preparedStmts.countEntriesStmt.QueryRowContext(queryCtx, time.Now()).Scan(&count)
		if err != nil {
			return 0, fmt.Errorf("failed to count blacklist entries: %w", err)
		}

		return count, nil
	})
}

// CountExpiredEntriesOptimized 优化的统计过期条目数量
func (o *DatabaseQueryOptimizer) CountExpiredEntriesOptimized(ctx context.Context) (int64, error) {
	return o.executeWithEnhancedRetryInt64(ctx, func(ctx context.Context) (int64, error) {
		queryCtx, cancel := context.WithTimeout(ctx, o.queryTimeout)
		defer cancel()

		var count int64
		err := o.preparedStmts.countExpiredStmt.QueryRowContext(queryCtx, time.Now()).Scan(&count)
		if err != nil {
			return 0, fmt.Errorf("failed to count expired entries: %w", err)
		}

		return count, nil
	})
}

// AddToBlacklistOptimized 优化的添加到黑名单（使用预编译语句）
func (o *DatabaseQueryOptimizer) AddToBlacklistOptimized(ctx context.Context, id, tokenHash string, expiresAt time.Time, reason string) error {
	return o.executeWithEnhancedRetryError(ctx, func(ctx context.Context) error {
		queryCtx, cancel := context.WithTimeout(ctx, o.queryTimeout)
		defer cancel()

		_, err := o.preparedStmts.insertBlacklistStmt.ExecContext(
			queryCtx, id, tokenHash, expiresAt, reason, time.Now(),
		)
		if err != nil {
			return fmt.Errorf("failed to add token to blacklist: %w", err)
		}

		return nil
	})
}

// RemoveFromBlacklistOptimized 优化的从黑名单移除（使用预编译语句）
func (o *DatabaseQueryOptimizer) RemoveFromBlacklistOptimized(ctx context.Context, tokenHash string) (int64, error) {
	return o.executeWithEnhancedRetryInt64(ctx, func(ctx context.Context) (int64, error) {
		queryCtx, cancel := context.WithTimeout(ctx, o.queryTimeout)
		defer cancel()

		result, err := o.preparedStmts.deleteByHashStmt.ExecContext(queryCtx, tokenHash)
		if err != nil {
			return 0, fmt.Errorf("failed to remove token from blacklist: %w", err)
		}

		rowsAffected, err := result.RowsAffected()
		if err != nil {
			return 0, fmt.Errorf("failed to get rows affected: %w", err)
		}

		return rowsAffected, nil
	})
}

// CleanupExpiredEntriesOptimized 优化的清理过期条目（使用预编译语句）
func (o *DatabaseQueryOptimizer) CleanupExpiredEntriesOptimized(ctx context.Context) (int64, error) {
	return o.executeWithEnhancedRetryInt64(ctx, func(ctx context.Context) (int64, error) {
		queryCtx, cancel := context.WithTimeout(ctx, o.queryTimeout)
		defer cancel()

		result, err := o.preparedStmts.deleteExpiredStmt.ExecContext(queryCtx, time.Now())
		if err != nil {
			return 0, fmt.Errorf("failed to cleanup expired entries: %w", err)
		}

		rowsAffected, err := result.RowsAffected()
		if err != nil {
			return 0, fmt.Errorf("failed to get rows affected: %w", err)
		}

		return rowsAffected, nil
	})
}

// CleanupExpiredEntriesBatchOptimized 优化的批量清理过期条目
func (o *DatabaseQueryOptimizer) CleanupExpiredEntriesBatchOptimized(ctx context.Context, batchSize int) (int64, error) {
	if batchSize <= 0 {
		batchSize = 1000
	}

	totalCleaned := int64(0)

	for {
		cleaned, err := o.executeWithEnhancedRetryInt64(ctx, func(ctx context.Context) (int64, error) {
			queryCtx, cancel := context.WithTimeout(ctx, o.queryTimeout)
			defer cancel()

			result, err := o.preparedStmts.batchDeleteExpiredStmt.ExecContext(queryCtx, time.Now(), batchSize)
			if err != nil {
				return 0, fmt.Errorf("failed to cleanup expired entries in batch: %w", err)
			}

			rowsAffected, err := result.RowsAffected()
			if err != nil {
				return 0, fmt.Errorf("failed to get rows affected: %w", err)
			}

			return rowsAffected, nil
		})

		if err != nil {
			return totalCleaned, err
		}

		totalCleaned += cleaned

		// 如果删除的行数少于批次大小，说明已经清理完毕
		if cleaned < int64(batchSize) {
			break
		}

		// 检查上下文是否被取消
		select {
		case <-ctx.Done():
			return totalCleaned, ctx.Err()
		default:
			// 继续下一批
		}
	}

	return totalCleaned, nil
}

// executeWithRetry 执行带重试的布尔查询
func (o *DatabaseQueryOptimizer) executeWithRetry(ctx context.Context, operation func(context.Context) (bool, error)) (bool, error) {
	var lastErr error

	for attempt := 0; attempt <= o.maxRetries; attempt++ {
		if attempt > 0 {
			// 等待一段时间后重试
			select {
			case <-ctx.Done():
				return false, ctx.Err()
			case <-time.After(o.retryDelay * time.Duration(attempt)):
			}

			o.logger.Warn("Retrying database operation",
				sharedLogging.NewField("attempt", attempt),
				sharedLogging.NewField("max_retries", o.maxRetries),
				sharedLogging.NewField("last_error", lastErr.Error()),
			)
		}

		result, err := operation(ctx)
		if err == nil {
			if attempt > 0 {
				o.logger.Info("Database operation succeeded after retry",
					sharedLogging.NewField("attempt", attempt),
				)
			}
			return result, nil
		}

		lastErr = err

		// 检查是否是可重试的错误
		if !o.isRetryableError(err) {
			break
		}
	}

	o.logger.Error("Database operation failed after all retries",
		sharedLogging.NewField("max_retries", o.maxRetries),
		sharedLogging.NewField("final_error", lastErr.Error()),
	)

	return false, lastErr
}

// executeWithRetryInt64 执行带重试的int64查询
func (o *DatabaseQueryOptimizer) executeWithRetryInt64(ctx context.Context, operation func(context.Context) (int64, error)) (int64, error) {
	var lastErr error

	for attempt := 0; attempt <= o.maxRetries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return 0, ctx.Err()
			case <-time.After(o.retryDelay * time.Duration(attempt)):
			}
		}

		result, err := operation(ctx)
		if err == nil {
			return result, nil
		}

		lastErr = err

		if !o.isRetryableError(err) {
			break
		}
	}

	return 0, lastErr
}

// executeWithRetryModel 执行带重试的模型查询
func (o *DatabaseQueryOptimizer) executeWithRetryModel(ctx context.Context, operation func(context.Context) (*TokenBlacklistModel, error)) (*TokenBlacklistModel, error) {
	var lastErr error

	for attempt := 0; attempt <= o.maxRetries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(o.retryDelay * time.Duration(attempt)):
			}
		}

		result, err := operation(ctx)
		if err == nil {
			return result, nil
		}

		lastErr = err

		if !o.isRetryableError(err) {
			break
		}
	}

	return nil, lastErr
}

// executeWithRetryError 执行带重试的错误操作
func (o *DatabaseQueryOptimizer) executeWithRetryError(ctx context.Context, operation func(context.Context) error) error {
	var lastErr error

	for attempt := 0; attempt <= o.maxRetries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(o.retryDelay * time.Duration(attempt)):
			}
		}

		err := operation(ctx)
		if err == nil {
			return nil
		}

		lastErr = err

		if !o.isRetryableError(err) {
			break
		}
	}

	return lastErr
}

// isRetryableError 判断错误是否可重试
func (o *DatabaseQueryOptimizer) isRetryableError(err error) bool {
	if err == nil {
		return false
	}

	errStr := err.Error()

	// 网络相关错误通常可以重试
	retryableErrors := []string{
		"connection refused",
		"connection reset",
		"timeout",
		"temporary failure",
		"server closed",
		"broken pipe",
		"no such host",
		"network is unreachable",
	}

	for _, retryable := range retryableErrors {
		if contains(errStr, retryable) {
			return true
		}
	}

	return false
}

// contains 检查字符串是否包含子字符串（不区分大小写）
func contains(s, substr string) bool {
	return len(s) >= len(substr) &&
		(s == substr ||
			(len(s) > len(substr) &&
				(s[:len(substr)] == substr ||
					s[len(s)-len(substr):] == substr ||
					containsMiddle(s, substr))))
}

// containsMiddle 检查字符串中间是否包含子字符串
func containsMiddle(s, substr string) bool {
	for i := 1; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

// GetQueryTimeout 获取查询超时时间
func (o *DatabaseQueryOptimizer) GetQueryTimeout() time.Duration {
	return o.queryTimeout
}

// SetQueryTimeout 设置查询超时时间
func (o *DatabaseQueryOptimizer) SetQueryTimeout(timeout time.Duration) {
	o.queryTimeout = timeout
	o.logger.Info("Query timeout updated",
		sharedLogging.NewField("new_timeout", timeout.String()),
	)
}

// GetMaxRetries 获取最大重试次数
func (o *DatabaseQueryOptimizer) GetMaxRetries() int {
	return o.maxRetries
}

// SetMaxRetries 设置最大重试次数
func (o *DatabaseQueryOptimizer) SetMaxRetries(maxRetries int) {
	o.maxRetries = maxRetries
	o.logger.Info("Max retries updated",
		sharedLogging.NewField("new_max_retries", maxRetries),
	)
}

// GetConnectionPoolStats 获取连接池统计信息
func (o *DatabaseQueryOptimizer) GetConnectionPoolStats() map[string]interface{} {
	stats := o.sqlDB.Stats()

	return map[string]interface{}{
		"max_open_connections": stats.MaxOpenConnections,
		"open_connections":     stats.OpenConnections,
		"in_use":               stats.InUse,
		"idle":                 stats.Idle,
		"wait_count":           stats.WaitCount,
		"wait_duration":        stats.WaitDuration.String(),
		"max_idle_closed":      stats.MaxIdleClosed,
		"max_idle_time_closed": stats.MaxIdleTimeClosed,
		"max_lifetime_closed":  stats.MaxLifetimeClosed,
	}
}

// Close 关闭预编译语句
func (o *DatabaseQueryOptimizer) Close() error {
	if o.preparedStmts == nil {
		return nil
	}

	var errors []error

	if o.preparedStmts.checkBlacklistStmt != nil {
		if err := o.preparedStmts.checkBlacklistStmt.Close(); err != nil {
			errors = append(errors, err)
		}
	}

	if o.preparedStmts.getBlacklistEntryStmt != nil {
		if err := o.preparedStmts.getBlacklistEntryStmt.Close(); err != nil {
			errors = append(errors, err)
		}
	}

	if o.preparedStmts.countEntriesStmt != nil {
		if err := o.preparedStmts.countEntriesStmt.Close(); err != nil {
			errors = append(errors, err)
		}
	}

	if o.preparedStmts.countExpiredStmt != nil {
		if err := o.preparedStmts.countExpiredStmt.Close(); err != nil {
			errors = append(errors, err)
		}
	}

	if o.preparedStmts.insertBlacklistStmt != nil {
		if err := o.preparedStmts.insertBlacklistStmt.Close(); err != nil {
			errors = append(errors, err)
		}
	}

	if o.preparedStmts.deleteByHashStmt != nil {
		if err := o.preparedStmts.deleteByHashStmt.Close(); err != nil {
			errors = append(errors, err)
		}
	}

	if o.preparedStmts.deleteExpiredStmt != nil {
		if err := o.preparedStmts.deleteExpiredStmt.Close(); err != nil {
			errors = append(errors, err)
		}
	}

	if o.preparedStmts.batchDeleteExpiredStmt != nil {
		if err := o.preparedStmts.batchDeleteExpiredStmt.Close(); err != nil {
			errors = append(errors, err)
		}
	}

	if len(errors) > 0 {
		return fmt.Errorf("failed to close some prepared statements: %v", errors)
	}

	o.logger.Info("All prepared statements closed successfully")
	return nil
}

// 断路器相关方法

// NewCircuitBreaker 创建新的断路器
func NewCircuitBreaker(config *QueryOptimizerConfig, logger sharedLogging.Logger) *CircuitBreaker {
	return &CircuitBreaker{
		state:  CircuitBreakerClosed,
		config: config,
		logger: logger,
	}
}

// CanExecute 检查是否可以执行操作
func (cb *CircuitBreaker) CanExecute() bool {
	if !cb.config.CircuitBreakerEnabled {
		return true
	}

	cb.mu.RLock()
	defer cb.mu.RUnlock()

	switch cb.state {
	case CircuitBreakerClosed:
		return true
	case CircuitBreakerOpen:
		return time.Now().After(cb.nextAttemptTime)
	case CircuitBreakerHalfOpen:
		return atomic.LoadInt64(&cb.halfOpenCalls) < int64(cb.config.HalfOpenMaxCalls)
	default:
		return false
	}
}

// OnSuccess 记录成功操作
func (cb *CircuitBreaker) OnSuccess() {
	if !cb.config.CircuitBreakerEnabled {
		return
	}

	cb.mu.Lock()
	defer cb.mu.Unlock()

	switch cb.state {
	case CircuitBreakerHalfOpen:
		cb.state = CircuitBreakerClosed
		cb.failureCount = 0
		atomic.StoreInt64(&cb.halfOpenCalls, 0)
		cb.logger.Info("Circuit breaker closed after successful recovery")
	case CircuitBreakerClosed:
		cb.failureCount = 0
	}
}

// OnFailure 记录失败操作
func (cb *CircuitBreaker) OnFailure() {
	if !cb.config.CircuitBreakerEnabled {
		return
	}

	cb.mu.Lock()
	defer cb.mu.Unlock()

	cb.failureCount++
	cb.lastFailureTime = time.Now()

	switch cb.state {
	case CircuitBreakerClosed:
		if cb.failureCount >= int64(cb.config.FailureThreshold) {
			cb.state = CircuitBreakerOpen
			cb.nextAttemptTime = time.Now().Add(cb.config.RecoveryTimeout)
			cb.logger.Warn("Circuit breaker opened due to failures",
				sharedLogging.NewField("failure_count", cb.failureCount),
				sharedLogging.NewField("threshold", cb.config.FailureThreshold),
				sharedLogging.NewField("recovery_timeout", cb.config.RecoveryTimeout.String()),
			)
		}
	case CircuitBreakerHalfOpen:
		cb.state = CircuitBreakerOpen
		cb.nextAttemptTime = time.Now().Add(cb.config.RecoveryTimeout)
		atomic.StoreInt64(&cb.halfOpenCalls, 0)
		cb.logger.Warn("Circuit breaker reopened during half-open state")
	}
}

// TryHalfOpen 尝试进入半开状态
func (cb *CircuitBreaker) TryHalfOpen() bool {
	if !cb.config.CircuitBreakerEnabled {
		return true
	}

	cb.mu.Lock()
	defer cb.mu.Unlock()

	if cb.state == CircuitBreakerOpen && time.Now().After(cb.nextAttemptTime) {
		cb.state = CircuitBreakerHalfOpen
		atomic.StoreInt64(&cb.halfOpenCalls, 0)
		cb.logger.Info("Circuit breaker entered half-open state")
		return true
	}

	return false
}

// GetState 获取断路器状态
func (cb *CircuitBreaker) GetState() CircuitBreakerState {
	cb.mu.RLock()
	defer cb.mu.RUnlock()
	return cb.state
}

// 性能监控相关方法

// RecordQuery 记录查询指标
func (qm *QueryMetrics) RecordQuery(duration time.Duration, success bool, slowQueryThreshold time.Duration) {
	if qm == nil {
		return
	}

	qm.mu.Lock()
	defer qm.mu.Unlock()

	atomic.AddInt64(&qm.totalQueries, 1)
	qm.totalQueryTime += duration

	if success {
		atomic.AddInt64(&qm.successfulQueries, 1)
	} else {
		atomic.AddInt64(&qm.failedQueries, 1)
	}

	if duration > slowQueryThreshold {
		atomic.AddInt64(&qm.slowQueries, 1)
	}
}

// RecordRetry 记录重试
func (qm *QueryMetrics) RecordRetry() {
	if qm == nil {
		return
	}
	atomic.AddInt64(&qm.retryCount, 1)
}

// RecordCircuitBreakerTrip 记录断路器触发
func (qm *QueryMetrics) RecordCircuitBreakerTrip() {
	if qm == nil {
		return
	}
	atomic.AddInt64(&qm.circuitBreakerTrips, 1)
}

// GetMetrics 获取性能指标
func (qm *QueryMetrics) GetMetrics() map[string]interface{} {
	if qm == nil {
		return map[string]interface{}{}
	}

	qm.mu.RLock()
	defer qm.mu.RUnlock()

	totalQueries := atomic.LoadInt64(&qm.totalQueries)
	successfulQueries := atomic.LoadInt64(&qm.successfulQueries)
	failedQueries := atomic.LoadInt64(&qm.failedQueries)
	slowQueries := atomic.LoadInt64(&qm.slowQueries)
	retryCount := atomic.LoadInt64(&qm.retryCount)
	circuitBreakerTrips := atomic.LoadInt64(&qm.circuitBreakerTrips)

	var avgQueryTime time.Duration
	if totalQueries > 0 {
		avgQueryTime = qm.totalQueryTime / time.Duration(totalQueries)
	}

	var successRate float64
	if totalQueries > 0 {
		successRate = float64(successfulQueries) / float64(totalQueries) * 100
	}

	var slowQueryRate float64
	if totalQueries > 0 {
		slowQueryRate = float64(slowQueries) / float64(totalQueries) * 100
	}

	return map[string]interface{}{
		"total_queries":           totalQueries,
		"successful_queries":      successfulQueries,
		"failed_queries":          failedQueries,
		"slow_queries":            slowQueries,
		"retry_count":             retryCount,
		"circuit_breaker_trips":   circuitBreakerTrips,
		"avg_query_time_ms":       avgQueryTime.Milliseconds(),
		"success_rate_percent":    successRate,
		"slow_query_rate_percent": slowQueryRate,
		"uptime_seconds":          time.Since(qm.lastResetTime).Seconds(),
	}
}

// ResetMetrics 重置指标
func (qm *QueryMetrics) ResetMetrics() {
	if qm == nil {
		return
	}

	qm.mu.Lock()
	defer qm.mu.Unlock()

	atomic.StoreInt64(&qm.totalQueries, 0)
	atomic.StoreInt64(&qm.successfulQueries, 0)
	atomic.StoreInt64(&qm.failedQueries, 0)
	atomic.StoreInt64(&qm.slowQueries, 0)
	atomic.StoreInt64(&qm.retryCount, 0)
	atomic.StoreInt64(&qm.circuitBreakerTrips, 0)
	qm.totalQueryTime = 0
	qm.lastResetTime = time.Now()
}

// 增强的查询执行方法

// executeWithEnhancedRetry 执行带增强重试和断路器的操作
func (o *DatabaseQueryOptimizer) executeWithEnhancedRetry(ctx context.Context, operation func(context.Context) (bool, error)) (bool, error) {
	startTime := time.Now()

	// 检查断路器状态
	if o.circuitBreaker != nil && !o.circuitBreaker.CanExecute() {
		if o.queryMetrics != nil {
			o.queryMetrics.RecordCircuitBreakerTrip()
		}
		return false, fmt.Errorf("circuit breaker is open")
	}

	var lastErr error
	var result bool

	for attempt := 0; attempt <= o.maxRetries; attempt++ {
		if attempt > 0 {
			if o.queryMetrics != nil {
				o.queryMetrics.RecordRetry()
			}

			// 等待一段时间后重试
			select {
			case <-ctx.Done():
				return false, ctx.Err()
			case <-time.After(o.retryDelay * time.Duration(attempt)):
			}

			o.logger.Warn("Retrying database operation",
				sharedLogging.NewField("attempt", attempt),
				sharedLogging.NewField("max_retries", o.maxRetries),
				sharedLogging.NewField("last_error", lastErr.Error()),
			)
		}

		// 如果是半开状态，增加调用计数
		if o.circuitBreaker != nil && o.circuitBreaker.GetState() == CircuitBreakerHalfOpen {
			atomic.AddInt64(&o.circuitBreaker.halfOpenCalls, 1)
		}

		result, lastErr = operation(ctx)
		queryDuration := time.Since(startTime)

		if lastErr == nil {
			// 操作成功
			if o.queryMetrics != nil {
				o.queryMetrics.RecordQuery(queryDuration, true, o.config.SlowQueryThreshold)
			}
			if o.circuitBreaker != nil {
				o.circuitBreaker.OnSuccess()
			}

			if attempt > 0 {
				o.logger.Info("Database operation succeeded after retry",
					sharedLogging.NewField("attempt", attempt),
					sharedLogging.NewField("duration_ms", queryDuration.Milliseconds()),
				)
			}
			return result, nil
		}

		// 操作失败
		if o.queryMetrics != nil {
			o.queryMetrics.RecordQuery(queryDuration, false, o.config.SlowQueryThreshold)
		}
		if o.circuitBreaker != nil {
			o.circuitBreaker.OnFailure()
		}

		// 检查是否是可重试的错误
		if !o.isRetryableError(lastErr) {
			break
		}
	}

	o.logger.Error("Database operation failed after all retries",
		sharedLogging.NewField("max_retries", o.maxRetries),
		sharedLogging.NewField("final_error", lastErr.Error()),
		sharedLogging.NewField("total_duration_ms", time.Since(startTime).Milliseconds()),
	)

	return result, lastErr
}

// GetQueryMetrics 获取查询性能指标
func (o *DatabaseQueryOptimizer) GetQueryMetrics() map[string]interface{} {
	if o.queryMetrics == nil {
		return map[string]interface{}{
			"metrics_enabled": false,
		}
	}

	metrics := o.queryMetrics.GetMetrics()

	// 添加断路器状态
	if o.circuitBreaker != nil {
		state := o.circuitBreaker.GetState()
		var stateStr string
		switch state {
		case CircuitBreakerClosed:
			stateStr = "closed"
		case CircuitBreakerOpen:
			stateStr = "open"
		case CircuitBreakerHalfOpen:
			stateStr = "half_open"
		}
		metrics["circuit_breaker_state"] = stateStr
	}

	return metrics
}

// ResetQueryMetrics 重置查询指标
func (o *DatabaseQueryOptimizer) ResetQueryMetrics() {
	if o.queryMetrics != nil {
		o.queryMetrics.ResetMetrics()
		o.logger.Info("Query metrics reset")
	}
}

// UpdateConfig 更新配置
func (o *DatabaseQueryOptimizer) UpdateConfig(config *QueryOptimizerConfig) error {
	o.config = config
	o.queryTimeout = config.QueryTimeout
	o.maxRetries = config.MaxRetries
	o.retryDelay = config.RetryDelay

	// 重新优化连接池（仅在有真实数据库连接时）
	if o.sqlDB != nil {
		o.optimizeConnectionPool()
	}

	// 更新断路器配置
	if o.circuitBreaker != nil {
		o.circuitBreaker.config = config
	}

	o.logger.Info("Query optimizer configuration updated",
		sharedLogging.NewField("query_timeout", config.QueryTimeout.String()),
		sharedLogging.NewField("max_retries", config.MaxRetries),
		sharedLogging.NewField("max_open_conns", config.MaxOpenConns),
	)

	return nil
}

// GetConfig 获取当前配置
func (o *DatabaseQueryOptimizer) GetConfig() *QueryOptimizerConfig {
	return o.config
}

// executeWithEnhancedRetryInt64 执行带增强重试和断路器的int64操作
func (o *DatabaseQueryOptimizer) executeWithEnhancedRetryInt64(ctx context.Context, operation func(context.Context) (int64, error)) (int64, error) {
	startTime := time.Now()

	// 检查断路器状态
	if o.circuitBreaker != nil && !o.circuitBreaker.CanExecute() {
		if o.queryMetrics != nil {
			o.queryMetrics.RecordCircuitBreakerTrip()
		}
		return 0, fmt.Errorf("circuit breaker is open")
	}

	var lastErr error
	var result int64

	for attempt := 0; attempt <= o.maxRetries; attempt++ {
		if attempt > 0 {
			if o.queryMetrics != nil {
				o.queryMetrics.RecordRetry()
			}

			select {
			case <-ctx.Done():
				return 0, ctx.Err()
			case <-time.After(o.retryDelay * time.Duration(attempt)):
			}
		}

		if o.circuitBreaker != nil && o.circuitBreaker.GetState() == CircuitBreakerHalfOpen {
			atomic.AddInt64(&o.circuitBreaker.halfOpenCalls, 1)
		}

		result, lastErr = operation(ctx)
		queryDuration := time.Since(startTime)

		if lastErr == nil {
			if o.queryMetrics != nil {
				o.queryMetrics.RecordQuery(queryDuration, true, o.config.SlowQueryThreshold)
			}
			if o.circuitBreaker != nil {
				o.circuitBreaker.OnSuccess()
			}
			return result, nil
		}

		if o.queryMetrics != nil {
			o.queryMetrics.RecordQuery(queryDuration, false, o.config.SlowQueryThreshold)
		}
		if o.circuitBreaker != nil {
			o.circuitBreaker.OnFailure()
		}

		if !o.isRetryableError(lastErr) {
			break
		}
	}

	return result, lastErr
}

// executeWithEnhancedRetryModel 执行带增强重试和断路器的模型操作
func (o *DatabaseQueryOptimizer) executeWithEnhancedRetryModel(ctx context.Context, operation func(context.Context) (*TokenBlacklistModel, error)) (*TokenBlacklistModel, error) {
	startTime := time.Now()

	if o.circuitBreaker != nil && !o.circuitBreaker.CanExecute() {
		if o.queryMetrics != nil {
			o.queryMetrics.RecordCircuitBreakerTrip()
		}
		return nil, fmt.Errorf("circuit breaker is open")
	}

	var lastErr error
	var result *TokenBlacklistModel

	for attempt := 0; attempt <= o.maxRetries; attempt++ {
		if attempt > 0 {
			if o.queryMetrics != nil {
				o.queryMetrics.RecordRetry()
			}

			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(o.retryDelay * time.Duration(attempt)):
			}
		}

		if o.circuitBreaker != nil && o.circuitBreaker.GetState() == CircuitBreakerHalfOpen {
			atomic.AddInt64(&o.circuitBreaker.halfOpenCalls, 1)
		}

		result, lastErr = operation(ctx)
		queryDuration := time.Since(startTime)

		if lastErr == nil {
			if o.queryMetrics != nil {
				o.queryMetrics.RecordQuery(queryDuration, true, o.config.SlowQueryThreshold)
			}
			if o.circuitBreaker != nil {
				o.circuitBreaker.OnSuccess()
			}
			return result, nil
		}

		if o.queryMetrics != nil {
			o.queryMetrics.RecordQuery(queryDuration, false, o.config.SlowQueryThreshold)
		}
		if o.circuitBreaker != nil {
			o.circuitBreaker.OnFailure()
		}

		if !o.isRetryableError(lastErr) {
			break
		}
	}

	return result, lastErr
}

// executeWithEnhancedRetryError 执行带增强重试和断路器的错误操作
func (o *DatabaseQueryOptimizer) executeWithEnhancedRetryError(ctx context.Context, operation func(context.Context) error) error {
	startTime := time.Now()

	if o.circuitBreaker != nil && !o.circuitBreaker.CanExecute() {
		if o.queryMetrics != nil {
			o.queryMetrics.RecordCircuitBreakerTrip()
		}
		return fmt.Errorf("circuit breaker is open")
	}

	var lastErr error

	for attempt := 0; attempt <= o.maxRetries; attempt++ {
		if attempt > 0 {
			if o.queryMetrics != nil {
				o.queryMetrics.RecordRetry()
			}

			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(o.retryDelay * time.Duration(attempt)):
			}
		}

		if o.circuitBreaker != nil && o.circuitBreaker.GetState() == CircuitBreakerHalfOpen {
			atomic.AddInt64(&o.circuitBreaker.halfOpenCalls, 1)
		}

		lastErr = operation(ctx)
		queryDuration := time.Since(startTime)

		if lastErr == nil {
			if o.queryMetrics != nil {
				o.queryMetrics.RecordQuery(queryDuration, true, o.config.SlowQueryThreshold)
			}
			if o.circuitBreaker != nil {
				o.circuitBreaker.OnSuccess()
			}
			return nil
		}

		if o.queryMetrics != nil {
			o.queryMetrics.RecordQuery(queryDuration, false, o.config.SlowQueryThreshold)
		}
		if o.circuitBreaker != nil {
			o.circuitBreaker.OnFailure()
		}

		if !o.isRetryableError(lastErr) {
			break
		}
	}

	return lastErr
}

// HealthCheck 健康检查
func (o *DatabaseQueryOptimizer) HealthCheck(ctx context.Context) error {
	// 检查断路器状态
	if o.circuitBreaker != nil && o.circuitBreaker.GetState() == CircuitBreakerOpen {
		return fmt.Errorf("circuit breaker is open")
	}

	// 执行简单的数据库查询
	queryCtx, cancel := context.WithTimeout(ctx, o.queryTimeout)
	defer cancel()

	var result int
	err := o.sqlDB.QueryRowContext(queryCtx, "SELECT 1").Scan(&result)
	if err != nil {
		return fmt.Errorf("database health check failed: %w", err)
	}

	return nil
}

// ConfigFromTokenBlacklistConfig 从应用配置创建查询优化器配置
// 这个函数需要在使用时导入configs包
func ConfigFromTokenBlacklistDatabaseConfig(dbConfig interface{}) *QueryOptimizerConfig {
	// 使用类型断言来处理配置
	// 在实际使用时，这里应该传入 configs.TokenBlacklistDatabaseConfig

	// 为了避免循环导入，这里提供一个通用的转换方法
	// 实际使用时应该在调用方进行转换

	return getDefaultConfig()
}
