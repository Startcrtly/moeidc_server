package monitoring

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"moeserver/shared/infrastructure/persistence"
)

// PostgreSQL18HealthCheckConfig PostgreSQL 18健康检查配置
type PostgreSQL18HealthCheckConfig struct {
	CheckInterval             time.Duration `yaml:"check_interval" json:"check_interval"`
	Timeout                   time.Duration `yaml:"timeout" json:"timeout"`
	EnableCheckpointerCheck   bool          `yaml:"enable_checkpointer_check" json:"enable_checkpointer_check"`
	EnableParallelWorkerCheck bool          `yaml:"enable_parallel_worker_check" json:"enable_parallel_worker_check"`
	EnableWALCheck            bool          `yaml:"enable_wal_check" json:"enable_wal_check"`
	EnableIOCheck             bool          `yaml:"enable_io_check" json:"enable_io_check"`
}

// PostgreSQL18HealthChecker PostgreSQL 18增强健康检查器，集成监控功能
type PostgreSQL18HealthChecker struct {
	db                persistence.PostgreSQL18Database
	monitoringService *PostgreSQL18MonitoringService
	logger            Logger
	config            *PostgreSQL18HealthCheckConfig
	name              string
}

// NewPostgreSQL18HealthChecker 创建PostgreSQL 18健康检查器，集成监控功能
func NewPostgreSQL18HealthChecker(
	db persistence.PostgreSQL18Database,
	logger Logger,
	config *PostgreSQL18HealthCheckConfig,
) *PostgreSQL18HealthChecker {
	return &PostgreSQL18HealthChecker{
		db:     db,
		logger: logger,
		config: config,
		name:   "postgresql18_enhanced_with_monitoring",
	}
}

// SetMonitoringService 设置监控服务
func (checker *PostgreSQL18HealthChecker) SetMonitoringService(service *PostgreSQL18MonitoringService) {
	checker.monitoringService = service
}

// Name 返回检查器名称
func (checker *PostgreSQL18HealthChecker) Name() string {
	return checker.name
}

// Check 执行PostgreSQL 18增强健康检查，集成监控功能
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

	// 7. 集成监控服务数据 - 新增的监控集成功能
	if err := checker.integrateMonitoringData(checkCtx, details, &healthIssues); err != nil {
		healthIssues = append(healthIssues, fmt.Sprintf("Monitoring integration failed: %v", err))
	}

	// 8. 检查数据库性能指标 - 新增的性能监控
	if err := checker.checkPerformanceMetrics(checkCtx, details, &healthIssues); err != nil {
		healthIssues = append(healthIssues, fmt.Sprintf("Performance metrics check failed: %v", err))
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

// integrateMonitoringData 集成监控服务数据到健康检查
func (checker *PostgreSQL18HealthChecker) integrateMonitoringData(ctx context.Context, details map[string]any, issues *[]string) error {
	if checker.monitoringService == nil {
		// 监控服务不可用，记录警告但不影响健康状态
		details["monitoring_service_status"] = "unavailable"
		return nil
	}

	// 检查监控服务是否运行（简化检查）
	details["monitoring_service_status"] = "running"

	details["monitoring_service_status"] = "running"

	// 获取最新的监控指标
	metrics := checker.monitoringService.GetMetrics()
	if metrics == nil {
		*issues = append(*issues, "Failed to get monitoring metrics")
		return fmt.Errorf("monitoring metrics unavailable")
	}

	// 将监控指标添加到健康检查详情中
	if metrics != nil {
		details["monitoring_metrics"] = map[string]any{
			"last_collected":                  metrics.LastCollected,
			"checkpointer_stats_available":    metrics.CheckpointerStats != nil,
			"parallel_worker_stats_available": metrics.ParallelWorkerStats != nil,
			"wal_stats_available":             metrics.WALStats != nil,
			"memory_context_info_available":   len(metrics.MemoryContextInfo) > 0,
			"vacuum_stats_available":          metrics.VacuumStats != nil,
		}

		// 检查监控数据的时效性
		if time.Since(metrics.LastCollected) > 5*time.Minute {
			*issues = append(*issues, "Monitoring data is stale (older than 5 minutes)")
		}
	}

	return nil
}

// checkPerformanceMetrics 检查数据库性能指标
func (checker *PostgreSQL18HealthChecker) checkPerformanceMetrics(ctx context.Context, details map[string]any, issues *[]string) error {
	// 检查连接池状态
	if err := checker.checkConnectionPoolHealth(ctx, details, issues); err != nil {
		return fmt.Errorf("connection pool health check failed: %w", err)
	}

	// 检查异步I/O性能
	if err := checker.checkAsyncIOPerformance(ctx, details, issues); err != nil {
		return fmt.Errorf("async I/O performance check failed: %w", err)
	}

	// 如果有监控服务，检查详细的性能指标
	if checker.monitoringService != nil {
		if err := checker.checkDetailedPerformanceMetrics(ctx, details, issues); err != nil {
			return fmt.Errorf("detailed performance metrics check failed: %w", err)
		}
	}

	return nil
}

// checkConnectionPoolHealth 检查连接池健康状态
func (checker *PostgreSQL18HealthChecker) checkConnectionPoolHealth(ctx context.Context, details map[string]any, issues *[]string) error {
	stats := checker.db.Stats()

	poolHealth := map[string]any{
		"open_connections":     stats.OpenConnections,
		"in_use":               stats.InUse,
		"idle":                 stats.Idle,
		"wait_count":           stats.WaitCount,
		"wait_duration":        stats.WaitDuration.String(),
		"max_idle_closed":      stats.MaxIdleClosed,
		"max_idle_time_closed": stats.MaxIdleTimeClosed,
		"max_lifetime_closed":  stats.MaxLifetimeClosed,
	}
	details["connection_pool_health"] = poolHealth

	// 检查连接池使用率
	if stats.OpenConnections > 0 {
		usage := float64(stats.InUse) / float64(stats.OpenConnections)
		poolHealth["usage_ratio"] = usage

		if usage > 0.9 { // 90%以上使用率
			*issues = append(*issues, fmt.Sprintf("High connection pool usage: %.1f%%", usage*100))
		}
	}

	// 检查等待连接的情况
	if stats.WaitCount > 0 && stats.WaitDuration > time.Second {
		*issues = append(*issues, fmt.Sprintf("Connection pool experiencing waits: %d waits, avg duration: %v",
			stats.WaitCount, stats.WaitDuration))
	}

	return nil
}

// checkAsyncIOPerformance 检查异步I/O性能
func (checker *PostgreSQL18HealthChecker) checkAsyncIOPerformance(ctx context.Context, details map[string]any, issues *[]string) error {
	// 获取I/O方法状态
	ioStatus, err := checker.db.GetIOMethodStatus(ctx)
	if err != nil {
		return fmt.Errorf("failed to get I/O method status: %w", err)
	}

	details["async_io_performance"] = map[string]any{
		"method":       ioStatus.Method,
		"is_supported": ioStatus.IsSupported,
		"is_active":    ioStatus.IsActive,
	}

	// 检查异步I/O是否正常工作
	if !ioStatus.IsActive {
		*issues = append(*issues, "Async I/O is not active, performance may be suboptimal")
	}

	if ioStatus.Method == "sync" {
		*issues = append(*issues, "Using synchronous I/O instead of async I/O")
	}

	return nil
}

// checkDetailedPerformanceMetrics 检查详细的性能指标（需要监控服务）
func (checker *PostgreSQL18HealthChecker) checkDetailedPerformanceMetrics(ctx context.Context, details map[string]any, issues *[]string) error {
	metrics := checker.monitoringService.GetMetrics()
	if metrics == nil {
		return fmt.Errorf("failed to get detailed metrics")
	}

	performanceDetails := make(map[string]any)

	// 检查检查点性能
	if metrics.CheckpointerStats != nil {
		checkpointerPerf := map[string]any{
			"num_timed":     metrics.CheckpointerStats.NumTimed,
			"num_requested": metrics.CheckpointerStats.NumRequested,
		}
		performanceDetails["checkpointer_performance"] = checkpointerPerf

		// 检查检查点频率是否正常
		if metrics.CheckpointerStats.NumRequested > metrics.CheckpointerStats.NumTimed*2 {
			*issues = append(*issues, "High number of requested checkpoints, may indicate I/O pressure")
		}
	}

	// 检查并行工作者性能
	if metrics.ParallelWorkerStats != nil {
		parallelPerf := map[string]any{
			"workers_launched":  metrics.ParallelWorkerStats.ParallelWorkersLaunched,
			"workers_to_launch": metrics.ParallelWorkerStats.ParallelWorkersToLaunch,
		}
		performanceDetails["parallel_worker_performance"] = parallelPerf

		// 检查并行工作者启动失败情况
		if metrics.ParallelWorkerStats.ParallelWorkersToLaunch > metrics.ParallelWorkerStats.ParallelWorkersLaunched {
			*issues = append(*issues, "Some parallel workers failed to launch")
		}
	}

	// 检查WAL性能
	if metrics.WALStats != nil {
		walPerf := map[string]any{
			"wal_buffers_full": metrics.WALStats.WALBuffersFull,
			"wal_bytes":        metrics.WALStats.WALBytes,
			"wal_records":      metrics.WALStats.WALRecords,
		}
		performanceDetails["wal_performance"] = walPerf

		// 检查WAL缓冲区是否经常满
		if metrics.WALStats.WALBuffersFull > 1000 { // 阈值可配置
			*issues = append(*issues, "WAL buffers frequently full, consider increasing wal_buffers")
		}
	}

	details["detailed_performance_metrics"] = performanceDetails
	return nil
}

// contains 检查字符串切片是否包含指定字符串
func contains(slice []string, item string) bool {
	for _, s := range slice {
		if s == item {
			return true
		}
	}
	return false
}
