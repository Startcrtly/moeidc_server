package monitoring

import (
	"context"
	"fmt"
	"time"

	"moeserver/shared/infrastructure/persistence"
)

// EnhancedDatabaseHealthChecker 增强的数据库健康检查器
// 扩展现有的DatabaseHealthChecker，添加PostgreSQL 18特性监控
type EnhancedDatabaseHealthChecker struct {
	*DatabaseHealthChecker
	pg18Service *PostgreSQL18MonitoringService
	name        string
}

// NewEnhancedDatabaseHealthChecker 创建增强的数据库健康检查器
func NewEnhancedDatabaseHealthChecker(baseChecker *DatabaseHealthChecker, pg18DB persistence.PostgreSQL18Database, logger Logger) *EnhancedDatabaseHealthChecker {
	pg18Service := NewPostgreSQL18MonitoringService(pg18DB, logger, nil)

	return &EnhancedDatabaseHealthChecker{
		DatabaseHealthChecker: baseChecker,
		pg18Service:           pg18Service,
		name:                  "enhanced_database",
	}
}

// Name 返回检查器名称
func (checker *EnhancedDatabaseHealthChecker) Name() string {
	return checker.name
}

// Check 执行增强的数据库健康检查
func (checker *EnhancedDatabaseHealthChecker) Check(ctx context.Context) HealthResult {
	start := time.Now()

	// 创建带超时的上下文
	checkCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	details := make(map[string]any)
	var healthIssues []string

	// 1. 执行基础数据库健康检查
	baseResult := checker.DatabaseHealthChecker.Check(checkCtx)
	details["base_check"] = map[string]any{
		"status":   string(baseResult.Status),
		"message":  baseResult.Message,
		"duration": baseResult.Duration.String(),
	}

	if baseResult.Status == HealthStatusUnhealthy {
		return HealthResult{
			Status:    HealthStatusUnhealthy,
			Message:   "Base database health check failed: " + baseResult.Message,
			Error:     baseResult.Error,
			Details:   details,
			Timestamp: time.Now(),
			Duration:  time.Since(start),
		}
	}

	// 2. 收集PostgreSQL 18增强监控指标
	metrics, err := checker.pg18Service.CollectMetrics(checkCtx)
	if err != nil {
		healthIssues = append(healthIssues, fmt.Sprintf("Failed to collect PostgreSQL 18 metrics: %v", err))
		details["pg18_metrics"] = "collection_failed"
	} else {
		details["pg18_metrics"] = checker.buildMetricsSummary(metrics)

		// 分析指标并识别潜在问题
		checker.analyzeMetricsForIssues(metrics, &healthIssues)
	}

	// 3. 检查vacuum时间和内存上下文信息
	if err := checker.checkVacuumTiming(checkCtx, details, &healthIssues); err != nil {
		healthIssues = append(healthIssues, fmt.Sprintf("Vacuum timing check failed: %v", err))
	}

	if err := checker.checkMemoryContexts(checkCtx, details, &healthIssues); err != nil {
		healthIssues = append(healthIssues, fmt.Sprintf("Memory context check failed: %v", err))
	}

	// 4. 检查查询分析和EXPLAIN输出
	if err := checker.checkQueryAnalysis(checkCtx, details, &healthIssues); err != nil {
		healthIssues = append(healthIssues, fmt.Sprintf("Query analysis check failed: %v", err))
	}

	// 确定整体健康状态
	status := HealthStatusHealthy
	message := "Enhanced database monitoring is healthy"

	if len(healthIssues) > 0 {
		if len(healthIssues) > 3 {
			status = HealthStatusUnhealthy
			message = fmt.Sprintf("Enhanced database monitoring has %d critical issues", len(healthIssues))
		} else {
			status = HealthStatusWarning
			message = fmt.Sprintf("Enhanced database monitoring has %d warnings", len(healthIssues))
		}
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

// buildMetricsSummary 构建指标摘要
func (checker *EnhancedDatabaseHealthChecker) buildMetricsSummary(metrics *PostgreSQL18Metrics) map[string]any {
	summary := map[string]any{
		"last_collected": metrics.LastCollected,
	}

	if metrics.CheckpointerStats != nil {
		summary["checkpointer"] = map[string]any{
			"num_timed":       metrics.CheckpointerStats.NumTimed,
			"num_requested":   metrics.CheckpointerStats.NumRequested,
			"buffers_written": metrics.CheckpointerStats.BuffersWritten,
			"write_time":      metrics.CheckpointerStats.WriteTime,
		}
	}

	if metrics.ParallelWorkerStats != nil {
		summary["parallel_workers"] = map[string]any{
			"num_backends":    metrics.ParallelWorkerStats.NumBackends,
			"cache_hit_ratio": metrics.ParallelWorkerStats.CacheHitRatio,
			"xact_commit":     metrics.ParallelWorkerStats.XactCommit,
			"xact_rollback":   metrics.ParallelWorkerStats.XactRollback,
		}
	}

	if metrics.WALStats != nil {
		summary["wal"] = map[string]any{
			"current_lsn":      metrics.WALStats.CurrentLSN,
			"wal_files":        metrics.WALStats.WALFiles,
			"wal_buffers_full": metrics.WALStats.WALBuffersFull,
		}
	}

	if metrics.VacuumStats != nil {
		summary["vacuum"] = map[string]any{
			"table_name":        metrics.VacuumStats.TableName,
			"last_vacuum":       metrics.VacuumStats.LastVacuum,
			"dead_tuples":       metrics.VacuumStats.DeadTuples,
			"live_tuples":       metrics.VacuumStats.LiveTuples,
			"mod_since_analyze": metrics.VacuumStats.ModSinceAnalyze,
		}
	}

	if len(metrics.MemoryContextInfo) > 0 {
		totalMemory := int64(0)
		usedMemory := int64(0)
		for _, ctx := range metrics.MemoryContextInfo {
			totalMemory += ctx.TotalSize
			usedMemory += ctx.UsedSize
		}
		summary["memory"] = map[string]any{
			"contexts_count": len(metrics.MemoryContextInfo),
			"total_memory":   totalMemory,
			"used_memory":    usedMemory,
			"memory_usage":   float64(usedMemory) / float64(totalMemory) * 100,
		}
	}

	if metrics.QueryAnalysisStats != nil {
		summary["query_analysis"] = map[string]any{
			"query_id":   metrics.QueryAnalysisStats.QueryID,
			"calls":      metrics.QueryAnalysisStats.Calls,
			"mean_time":  metrics.QueryAnalysisStats.MeanTime,
			"total_time": metrics.QueryAnalysisStats.TotalTime,
		}
	}

	return summary
}

// analyzeMetricsForIssues 分析指标并识别潜在问题
func (checker *EnhancedDatabaseHealthChecker) analyzeMetricsForIssues(metrics *PostgreSQL18Metrics, issues *[]string) {
	// 检查缓存命中率
	if metrics.ParallelWorkerStats != nil && metrics.ParallelWorkerStats.CacheHitRatio < 90.0 {
		*issues = append(*issues, fmt.Sprintf("Low cache hit ratio: %.2f%%", metrics.ParallelWorkerStats.CacheHitRatio))
	}

	// 检查WAL缓冲区满的情况
	if metrics.WALStats != nil && metrics.WALStats.WALBuffersFull > 1000 {
		*issues = append(*issues, fmt.Sprintf("High WAL buffer full events: %d", metrics.WALStats.WALBuffersFull))
	}

	// 检查死元组数量
	if metrics.VacuumStats != nil && metrics.VacuumStats.DeadTuples > 10000 {
		*issues = append(*issues, fmt.Sprintf("High dead tuples count: %d", metrics.VacuumStats.DeadTuples))
	}

	// 检查内存使用情况
	if len(metrics.MemoryContextInfo) > 0 {
		totalMemory := int64(0)
		usedMemory := int64(0)
		for _, ctx := range metrics.MemoryContextInfo {
			totalMemory += ctx.TotalSize
			usedMemory += ctx.UsedSize
		}
		if totalMemory > 0 {
			memoryUsage := float64(usedMemory) / float64(totalMemory) * 100
			if memoryUsage > 90.0 {
				*issues = append(*issues, fmt.Sprintf("High memory usage: %.2f%%", memoryUsage))
			}
		}
	}

	// 检查查询性能
	if metrics.QueryAnalysisStats != nil && metrics.QueryAnalysisStats.MeanTime > 1000.0 {
		*issues = append(*issues, fmt.Sprintf("Slow query detected: %.2fms mean time", metrics.QueryAnalysisStats.MeanTime))
	}
}

// checkVacuumTiming 检查vacuum时间
func (checker *EnhancedDatabaseHealthChecker) checkVacuumTiming(ctx context.Context, details map[string]any, issues *[]string) error {
	metrics := checker.pg18Service.GetMetrics()
	if metrics == nil || metrics.VacuumStats == nil {
		details["vacuum_timing"] = "no_data"
		return nil
	}

	vacuumStats := metrics.VacuumStats
	now := time.Now()

	// 检查最后一次vacuum的时间
	if !vacuumStats.LastVacuum.IsZero() {
		timeSinceVacuum := now.Sub(vacuumStats.LastVacuum)
		if timeSinceVacuum > 24*time.Hour {
			*issues = append(*issues, fmt.Sprintf("Table %s not vacuumed for %v", vacuumStats.TableName, timeSinceVacuum))
		}
	}

	// 检查最后一次analyze的时间
	if !vacuumStats.LastAnalyze.IsZero() {
		timeSinceAnalyze := now.Sub(vacuumStats.LastAnalyze)
		if timeSinceAnalyze > 12*time.Hour {
			*issues = append(*issues, fmt.Sprintf("Table %s not analyzed for %v", vacuumStats.TableName, timeSinceAnalyze))
		}
	}

	details["vacuum_timing"] = map[string]any{
		"table_name":         vacuumStats.TableName,
		"last_vacuum":        vacuumStats.LastVacuum,
		"last_auto_vacuum":   vacuumStats.LastAutoVacuum,
		"last_analyze":       vacuumStats.LastAnalyze,
		"last_auto_analyze":  vacuumStats.LastAutoAnalyze,
		"vacuum_count":       vacuumStats.VacuumCount,
		"auto_vacuum_count":  vacuumStats.AutoVacuumCount,
		"analyze_count":      vacuumStats.AnalyzeCount,
		"auto_analyze_count": vacuumStats.AutoAnalyzeCount,
	}

	return nil
}

// checkMemoryContexts 检查内存上下文信息
func (checker *EnhancedDatabaseHealthChecker) checkMemoryContexts(ctx context.Context, details map[string]any, issues *[]string) error {
	metrics := checker.pg18Service.GetMetrics()
	if metrics == nil || len(metrics.MemoryContextInfo) == 0 {
		details["memory_contexts"] = "no_data"
		return nil
	}

	contexts := metrics.MemoryContextInfo
	totalMemory := int64(0)
	usedMemory := int64(0)
	largestContext := ""
	largestSize := int64(0)

	for _, ctx := range contexts {
		totalMemory += ctx.TotalSize
		usedMemory += ctx.UsedSize

		if ctx.TotalSize > largestSize {
			largestSize = ctx.TotalSize
			largestContext = ctx.Name
		}
	}

	memoryUsage := float64(0)
	if totalMemory > 0 {
		memoryUsage = float64(usedMemory) / float64(totalMemory) * 100
	}

	// 检查内存使用情况
	if memoryUsage > 85.0 {
		*issues = append(*issues, fmt.Sprintf("High memory context usage: %.2f%%", memoryUsage))
	}

	// 检查是否有异常大的内存上下文
	if largestSize > 100*1024*1024 { // 100MB
		*issues = append(*issues, fmt.Sprintf("Large memory context detected: %s (%d bytes)", largestContext, largestSize))
	}

	details["memory_contexts"] = map[string]any{
		"total_contexts":  len(contexts),
		"total_memory":    totalMemory,
		"used_memory":     usedMemory,
		"memory_usage":    memoryUsage,
		"largest_context": largestContext,
		"largest_size":    largestSize,
	}

	return nil
}

// checkQueryAnalysis 检查查询分析和EXPLAIN输出
func (checker *EnhancedDatabaseHealthChecker) checkQueryAnalysis(ctx context.Context, details map[string]any, issues *[]string) error {
	metrics := checker.pg18Service.GetMetrics()
	if metrics == nil || metrics.QueryAnalysisStats == nil {
		details["query_analysis"] = "no_data"
		return nil
	}

	queryStats := metrics.QueryAnalysisStats

	// 检查查询性能
	if queryStats.MeanTime > 1000.0 { // 1秒
		*issues = append(*issues, fmt.Sprintf("Slow query detected: %.2fms mean execution time", queryStats.MeanTime))
	}

	// 检查I/O密集型查询
	if queryStats.BlkReadTime > 500.0 { // 500ms
		*issues = append(*issues, fmt.Sprintf("I/O intensive query detected: %.2fms block read time", queryStats.BlkReadTime))
	}

	// 检查临时文件使用
	if queryStats.TempBlksWritten > 1000 {
		*issues = append(*issues, fmt.Sprintf("Query using temporary files: %d temp blocks written", queryStats.TempBlksWritten))
	}

	details["query_analysis"] = map[string]any{
		"query_id":          queryStats.QueryID,
		"calls":             queryStats.Calls,
		"mean_time":         queryStats.MeanTime,
		"total_time":        queryStats.TotalTime,
		"shared_blks_hit":   queryStats.SharedBlksHit,
		"shared_blks_read":  queryStats.SharedBlksRead,
		"temp_blks_written": queryStats.TempBlksWritten,
		"blk_read_time":     queryStats.BlkReadTime,
		"blk_write_time":    queryStats.BlkWriteTime,
	}

	return nil
}
