package infrastructure

import (
	"context"
	"database/sql"
	"fmt"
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

// DatabaseQueryOptimizer 数据库查询优化器
type DatabaseQueryOptimizer struct {
	db            *gorm.DB
	sqlDB         *sql.DB
	preparedStmts *PreparedStatements
	logger        sharedLogging.Logger
	queryTimeout  time.Duration
	maxRetries    int
	retryDelay    time.Duration
}

// NewDatabaseQueryOptimizer 创建数据库查询优化器
func NewDatabaseQueryOptimizer(db *gorm.DB, logger sharedLogging.Logger) (*DatabaseQueryOptimizer, error) {
	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("failed to get underlying sql.DB: %w", err)
	}

	optimizer := &DatabaseQueryOptimizer{
		db:           db,
		sqlDB:        sqlDB,
		logger:       logger,
		queryTimeout: 10 * time.Second, // 默认10秒超时
		maxRetries:   3,                // 默认重试3次
		retryDelay:   100 * time.Millisecond,
	}

	// 初始化预编译语句
	if err := optimizer.initPreparedStatements(); err != nil {
		return nil, fmt.Errorf("failed to initialize prepared statements: %w", err)
	}

	// 优化连接池配置
	optimizer.optimizeConnectionPool()

	return optimizer, nil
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
	// 设置最大打开连接数
	o.sqlDB.SetMaxOpenConns(25)

	// 设置最大空闲连接数
	o.sqlDB.SetMaxIdleConns(10)

	// 设置连接最大生存时间
	o.sqlDB.SetConnMaxLifetime(5 * time.Minute)

	// 设置连接最大空闲时间
	o.sqlDB.SetConnMaxIdleTime(1 * time.Minute)

	o.logger.Info("Database connection pool optimized",
		sharedLogging.NewField("max_open_conns", 25),
		sharedLogging.NewField("max_idle_conns", 10),
		sharedLogging.NewField("conn_max_lifetime", "5m"),
		sharedLogging.NewField("conn_max_idle_time", "1m"),
	)
}

// IsBlacklistedOptimized 优化的黑名单检查（使用预编译语句）
func (o *DatabaseQueryOptimizer) IsBlacklistedOptimized(ctx context.Context, tokenHash string) (bool, error) {
	return o.executeWithRetry(ctx, func(ctx context.Context) (bool, error) {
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
	model, err := o.executeWithRetryModel(ctx, func(ctx context.Context) (*TokenBlacklistModel, error) {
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
	return o.executeWithRetryInt64(ctx, func(ctx context.Context) (int64, error) {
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
	return o.executeWithRetryInt64(ctx, func(ctx context.Context) (int64, error) {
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
	return o.executeWithRetryError(ctx, func(ctx context.Context) error {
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
	return o.executeWithRetryInt64(ctx, func(ctx context.Context) (int64, error) {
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
	return o.executeWithRetryInt64(ctx, func(ctx context.Context) (int64, error) {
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
		cleaned, err := o.executeWithRetryInt64(ctx, func(ctx context.Context) (int64, error) {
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
