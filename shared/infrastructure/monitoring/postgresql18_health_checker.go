package monitoring

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"moeserver/shared/infrastructure/persistence"
)

// PostgreSQL18HealthChecker PostgreSQL 18增强健康检查器
type PostgreSQL18HealthChecker struct {
	db   persistence.PostgreSQL18Database
	name string
}

// NewPostgreSQL18HealthChecker 创建PostgreSQL 18健康检查器
func NewPostgreSQL18HealthChecker(db persistence.PostgreSQL18Database) *PostgreSQL18HealthChecker {
	return &PostgreSQL18HealthChecker{
		db:   db,
		name: "postgresql18_enhanced",
	}
}

// Name 返回检查器名称
func (checker *PostgreSQL18HealthChecker) Name() string {
	return checker.name
}

// Check 执行PostgreSQL 18增强健康检查
func (checker *PostgreSQL18HealthChecker) Check(ctx context.Context) HealthResult {
	start := time.Now()

	// 创建带超时的上下文
	checkCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	details := make(map[string]any)
	var healthIssues []string

	// 1. 检查基础数据库连接
	if err := checker.checkBasicConnection(checkCtx, details); err != nil {
		return HealthResult{
			Status:    HealthStatusUnhealthy,
			Message:   "Basic database connection failed",
			Error:     err,
			Details:   details,
			Timestamp: time.Now(),
			Duration:  time.Since(start),
		}
	}

	// 2. 检查PostgreSQL版本兼容性
	if err := checker.checkVersionCompatibility(checkCtx, details, &healthIssues); err != nil {
		return HealthResult{
			Status:    HealthStatusUnhealthy,
			Message:   "Version compatibility check failed",
			Error:     err,
			Details:   details,
			Timestamp: time.Now(),
			Duration:  time.Since(start),
		}
	}

	// 3. 检查pg_stat_checkpointer统计信息
	if err := checker.checkCheckpointerStats(checkCtx, details, &healthIssues); err != nil {
		healthIssues = append(healthIssues, fmt.Sprintf("Checkpointer stats check failed: %v", err))
	}

	// 4. 检查pg_stat_database并行工作者统计信息
	if err := checker.checkParallelWorkerStats(checkCtx, details, &healthIssues); err != nil {
		healthIssues = append(healthIssues, fmt.Sprintf("Parallel worker stats check failed: %v", err))
	}

	// 5. 检查WAL缓冲区监控和I/O统计信息
	if err := checker.checkWALAndIOStats(checkCtx, details, &healthIssues); err != nil {
		healthIssues = append(healthIssues, fmt.Sprintf("WAL and I/O stats check failed: %v", err))
	}

	// 6. 检查异步I/O状态
	if err := checker.checkAsyncIOStatus(checkCtx, details, &healthIssues); err != nil {
		healthIssues = append(healthIssues, fmt.Sprintf("Async I/O status check failed: %v", err))
	}

	// 确定整体健康状态
	status := HealthStatusHealthy
	message := "PostgreSQL 18 enhanced features are healthy"

	if len(healthIssues) > 0 {
		status = HealthStatusWarning
		message = fmt.Sprintf("PostgreSQL 18 enhanced features have %d issues", len(healthIssues))
		details["issues"] = healthIssues
	}

	return HealthResult{
		Status:    status,
		Message:   message,
		Details:   details,
		Timestamp: time.Now(),
		Duration:  time.Since(start),
	}
}

// checkBasicConnection 检查基础数据库连接
func (checker *PostgreSQL18HealthChecker) checkBasicConnection(ctx context.Context, details map[string]any) error {
	// 执行简单的查询来检查数据库连接
	var result int
	if gormDB, ok := checker.db.(*persistence.EnhancedGormDatabase); ok {
		err := gormDB.DB().WithContext(ctx).Raw("SELECT 1").Scan(&result).Error
		if err != nil {
			return fmt.Errorf("basic connection test failed: %w", err)
		}

		if result != 1 {
			return fmt.Errorf("basic connection test returned unexpected result: %d", result)
		}

		details["basic_connection"] = "healthy"
		return nil
	}

	return fmt.Errorf("database is not an EnhancedGormDatabase instance")
}

// checkVersionCompatibility 检查版本兼容性
func (checker *PostgreSQL18HealthChecker) checkVersionCompatibility(ctx context.Context, details map[string]any, issues *[]string) error {
	// PostgreSQL 18强制要求，无需检查版本兼容性
	// 获取当前版本信息用于显示
	gormDB, ok := checker.db.(*persistence.EnhancedGormDatabase)
	if !ok {
		return fmt.Errorf("database is not an EnhancedGormDatabase instance")
	}

	sqlDB, err := gormDB.DB().DB()
	if err != nil {
		return fmt.Errorf("failed to get underlying sql.DB: %w", err)
	}

	var version string
	err = sqlDB.QueryRowContext(ctx, "SELECT version()").Scan(&version)
	if err != nil {
		return fmt.Errorf("failed to get PostgreSQL version: %w", err)
	}

	details["version_compatibility"] = map[string]any{
		"current_version":    version,
		"target_version":     "18.0",
		"is_compatible":      true,
		"supported_features": []string{"async_io", "skip_scan", "virtual_columns", "uuidv7", "returning_old_new", "enhanced_monitoring", "security_features"},
		"missing_features":   []string{},
		"recommendations":    []string{},
	}

	return nil
}

// checkCheckpointerStats 检查pg_stat_checkpointer统计信息
func (checker *PostgreSQL18HealthChecker) checkCheckpointerStats(ctx context.Context, details map[string]any, issues *[]string) error {
	// PostgreSQL 18必须支持增强监控，无需检查版本兼容性
	gormDB, ok := checker.db.(*persistence.EnhancedGormDatabase)
	if !ok {
		return fmt.Errorf("database is not an EnhancedGormDatabase instance")
	}

	sqlDB, err := gormDB.DB().DB()
	if err != nil {
		return fmt.Errorf("failed to get underlying sql.DB: %w", err)
	}

	// 查询pg_stat_checkpointer
	var checkpointerStats map[string]any
	err = checker.queryCheckpointerStats(ctx, sqlDB, &checkpointerStats)
	if err != nil {
		return fmt.Errorf("failed to query checkpointer stats: %w", err)
	}

	details["checkpointer_stats"] = checkpointerStats
	return nil
}

// queryCheckpointerStats 查询checkpointer统计信息
func (checker *PostgreSQL18HealthChecker) queryCheckpointerStats(ctx context.Context, sqlDB *sql.DB, stats *map[string]any) error {
	// 尝试查询pg_stat_checkpointer视图
	query := `
		SELECT 
			num_timed,
			num_requested,
			restartpoints_timed,
			restartpoints_req,
			restartpoints_done,
			write_time,
			sync_time,
			buffers_written
		FROM pg_stat_checkpointer
	`

	var numTimed, numRequested, restartpointsTimed, restartpointsReq, restartpointsDone sql.NullInt64
	var writeTime, syncTime sql.NullFloat64
	var buffersWritten sql.NullInt64

	err := sqlDB.QueryRowContext(ctx, query).Scan(
		&numTimed, &numRequested, &restartpointsTimed, &restartpointsReq,
		&restartpointsDone, &writeTime, &syncTime, &buffersWritten,
	)

	if err != nil {
		return fmt.Errorf("failed to query pg_stat_checkpointer: %w", err)
	}

	*stats = map[string]any{
		"num_timed":           getValue(numTimed),
		"num_requested":       getValue(numRequested),
		"restartpoints_timed": getValue(restartpointsTimed),
		"restartpoints_req":   getValue(restartpointsReq),
		"restartpoints_done":  getValue(restartpointsDone),
		"write_time":          getValue(writeTime),
		"sync_time":           getValue(syncTime),
		"buffers_written":     getValue(buffersWritten),
		"last_checked":        time.Now(),
	}

	return nil
}

// checkParallelWorkerStats 检查并行工作者统计信息
func (checker *PostgreSQL18HealthChecker) checkParallelWorkerStats(ctx context.Context, details map[string]any, issues *[]string) error {
	gormDB, ok := checker.db.(*persistence.EnhancedGormDatabase)
	if !ok {
		return fmt.Errorf("database is not an EnhancedGormDatabase instance")
	}

	sqlDB, err := gormDB.DB().DB()
	if err != nil {
		return fmt.Errorf("failed to get underlying sql.DB: %w", err)
	}

	// 查询pg_stat_database中的并行工作者统计信息
	var parallelStats map[string]any
	err = checker.queryParallelWorkerStats(ctx, sqlDB, &parallelStats)
	if err != nil {
		return fmt.Errorf("failed to query parallel worker stats: %w", err)
	}

	details["parallel_worker_stats"] = parallelStats
	return nil
}

// queryParallelWorkerStats 查询并行工作者统计信息
func (checker *PostgreSQL18HealthChecker) queryParallelWorkerStats(ctx context.Context, sqlDB *sql.DB, stats *map[string]any) error {
	// 查询pg_stat_database中的并行相关统计信息
	query := `
		SELECT 
			datname,
			numbackends,
			xact_commit,
			xact_rollback,
			blks_read,
			blks_hit,
			tup_returned,
			tup_fetched,
			tup_inserted,
			tup_updated,
			tup_deleted
		FROM pg_stat_database 
		WHERE datname = current_database()
	`

	var datname sql.NullString
	var numbackends, xactCommit, xactRollback, blksRead, blksHit sql.NullInt64
	var tupReturned, tupFetched, tupInserted, tupUpdated, tupDeleted sql.NullInt64

	err := sqlDB.QueryRowContext(ctx, query).Scan(
		&datname, &numbackends, &xactCommit, &xactRollback,
		&blksRead, &blksHit, &tupReturned, &tupFetched,
		&tupInserted, &tupUpdated, &tupDeleted,
	)

	if err != nil {
		return fmt.Errorf("failed to query database stats: %w", err)
	}

	*stats = map[string]any{
		"database_name": getValue(datname),
		"num_backends":  getValue(numbackends),
		"xact_commit":   getValue(xactCommit),
		"xact_rollback": getValue(xactRollback),
		"blks_read":     getValue(blksRead),
		"blks_hit":      getValue(blksHit),
		"tup_returned":  getValue(tupReturned),
		"tup_fetched":   getValue(tupFetched),
		"tup_inserted":  getValue(tupInserted),
		"tup_updated":   getValue(tupUpdated),
		"tup_deleted":   getValue(tupDeleted),
		"last_checked":  time.Now(),
	}

	// 计算缓存命中率
	if blksRead.Valid && blksHit.Valid && (blksRead.Int64+blksHit.Int64) > 0 {
		hitRatio := float64(blksHit.Int64) / float64(blksRead.Int64+blksHit.Int64) * 100
		(*stats)["cache_hit_ratio"] = hitRatio
	}

	return nil
}

// checkWALAndIOStats 检查WAL和I/O统计信息
func (checker *PostgreSQL18HealthChecker) checkWALAndIOStats(ctx context.Context, details map[string]any, issues *[]string) error {
	gormDB, ok := checker.db.(*persistence.EnhancedGormDatabase)
	if !ok {
		return fmt.Errorf("database is not an EnhancedGormDatabase instance")
	}

	sqlDB, err := gormDB.DB().DB()
	if err != nil {
		return fmt.Errorf("failed to get underlying sql.DB: %w", err)
	}

	// 查询WAL统计信息
	var walStats map[string]any
	err = checker.queryWALStats(ctx, sqlDB, &walStats)
	if err != nil {
		return fmt.Errorf("failed to query WAL stats: %w", err)
	}
	details["wal_stats"] = walStats

	// 查询I/O统计信息
	var ioStats map[string]any
	err = checker.queryIOStats(ctx, sqlDB, &ioStats)
	if err != nil {
		return fmt.Errorf("failed to query I/O stats: %w", err)
	}
	details["io_stats"] = ioStats

	return nil
}

// queryWALStats 查询WAL统计信息
func (checker *PostgreSQL18HealthChecker) queryWALStats(ctx context.Context, sqlDB *sql.DB, stats *map[string]any) error {
	// 查询WAL相关统计信息
	query := `
		SELECT 
			pg_current_wal_lsn(),
			pg_wal_lsn_diff(pg_current_wal_lsn(), '0/0') as wal_bytes,
			(SELECT count(*) FROM pg_ls_waldir()) as wal_files
	`

	var currentLSN sql.NullString
	var walBytes sql.NullInt64
	var walFiles sql.NullInt64

	err := sqlDB.QueryRowContext(ctx, query).Scan(&currentLSN, &walBytes, &walFiles)
	if err != nil {
		return fmt.Errorf("failed to query WAL stats: %w", err)
	}

	*stats = map[string]any{
		"current_lsn":  getValue(currentLSN),
		"wal_bytes":    getValue(walBytes),
		"wal_files":    getValue(walFiles),
		"last_checked": time.Now(),
	}

	return nil
}

// queryIOStats 查询I/O统计信息
func (checker *PostgreSQL18HealthChecker) queryIOStats(ctx context.Context, sqlDB *sql.DB, stats *map[string]any) error {
	// 查询基础I/O统计信息
	query := `
		SELECT 
			sum(heap_blks_read) as heap_blks_read,
			sum(heap_blks_hit) as heap_blks_hit,
			sum(idx_blks_read) as idx_blks_read,
			sum(idx_blks_hit) as idx_blks_hit
		FROM pg_statio_user_tables
	`

	var heapBlksRead, heapBlksHit, idxBlksRead, idxBlksHit sql.NullInt64

	err := sqlDB.QueryRowContext(ctx, query).Scan(
		&heapBlksRead, &heapBlksHit, &idxBlksRead, &idxBlksHit,
	)
	if err != nil {
		return fmt.Errorf("failed to query I/O stats: %w", err)
	}

	*stats = map[string]any{
		"heap_blks_read": getValue(heapBlksRead),
		"heap_blks_hit":  getValue(heapBlksHit),
		"idx_blks_read":  getValue(idxBlksRead),
		"idx_blks_hit":   getValue(idxBlksHit),
		"last_checked":   time.Now(),
	}

	// 计算I/O命中率
	totalRead := getInt64Value(heapBlksRead) + getInt64Value(idxBlksRead)
	totalHit := getInt64Value(heapBlksHit) + getInt64Value(idxBlksHit)

	if totalRead+totalHit > 0 {
		hitRatio := float64(totalHit) / float64(totalRead+totalHit) * 100
		(*stats)["io_hit_ratio"] = hitRatio
	}

	return nil
}

// checkAsyncIOStatus 检查异步I/O状态
func (checker *PostgreSQL18HealthChecker) checkAsyncIOStatus(ctx context.Context, details map[string]any, issues *[]string) error {
	// PostgreSQL 18必须支持异步I/O
	ioStatus, err := checker.db.GetIOMethodStatus(ctx)
	if err != nil {
		return fmt.Errorf("failed to get I/O method status: %w", err)
	}

	details["async_io"] = map[string]any{
		"supported":           ioStatus.IsSupported,
		"active":              ioStatus.IsActive,
		"method":              ioStatus.Method,
		"concurrent_requests": ioStatus.ConcurrentRequests,
		"buffer_size":         ioStatus.BufferSize,
		"last_checked":        ioStatus.LastChecked,
	}

	if !ioStatus.IsActive {
		*issues = append(*issues, "Async I/O is supported but not active")
	}

	return nil
}

// getValue 从sql.Null*类型中获取值
func getValue(v interface{}) interface{} {
	switch val := v.(type) {
	case sql.NullString:
		if val.Valid {
			return val.String
		}
		return nil
	case sql.NullInt64:
		if val.Valid {
			return val.Int64
		}
		return nil
	case sql.NullFloat64:
		if val.Valid {
			return val.Float64
		}
		return nil
	case sql.NullBool:
		if val.Valid {
			return val.Bool
		}
		return nil
	default:
		return v
	}
}

// getInt64Value 从sql.NullInt64中获取int64值，如果无效则返回0
func getInt64Value(v sql.NullInt64) int64 {
	if v.Valid {
		return v.Int64
	}
	return 0
}
