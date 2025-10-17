package monitoring

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"moeserver/shared/infrastructure/persistence"
)

// PostgreSQL18MonitoringService PostgreSQL 18增强监控服务
type PostgreSQL18MonitoringService struct {
	db      persistence.PostgreSQL18Database
	logger  Logger
	config  *PostgreSQL18MonitoringConfig
	metrics *PostgreSQL18Metrics
}

// PostgreSQL18MonitoringConfig PostgreSQL 18监控配置
type PostgreSQL18MonitoringConfig struct {
	EnableCheckpointerStats bool          `yaml:"enable_checkpointer_stats" json:"enable_checkpointer_stats"`
	EnableParallelStats     bool          `yaml:"enable_parallel_stats" json:"enable_parallel_stats"`
	EnableIOStats           bool          `yaml:"enable_io_stats" json:"enable_io_stats"`
	EnableWALStats          bool          `yaml:"enable_wal_stats" json:"enable_wal_stats"`
	EnableMemoryStats       bool          `yaml:"enable_memory_stats" json:"enable_memory_stats"`
	EnableVacuumStats       bool          `yaml:"enable_vacuum_stats" json:"enable_vacuum_stats"`
	CollectionInterval      time.Duration `yaml:"collection_interval" json:"collection_interval"`
	RetentionPeriod         time.Duration `yaml:"retention_period" json:"retention_period"`
}

// PostgreSQL18Metrics PostgreSQL 18监控指标
type PostgreSQL18Metrics struct {
	CheckpointerStats   *CheckpointerStats   `json:"checkpointer_stats,omitempty"`
	ParallelWorkerStats *ParallelWorkerStats `json:"parallel_worker_stats,omitempty"`
	BackendIOStats      []BackendIOStats     `json:"backend_io_stats,omitempty"`
	WALStats            *WALStats            `json:"wal_stats,omitempty"`
	MemoryContextInfo   []MemoryContextInfo  `json:"memory_context_info,omitempty"`
	VacuumStats         *VacuumStats         `json:"vacuum_stats,omitempty"`
	QueryAnalysisStats  *QueryAnalysisStats  `json:"query_analysis_stats,omitempty"`
	LastCollected       time.Time            `json:"last_collected"`
}

// CheckpointerStats pg_stat_checkpointer统计信息
type CheckpointerStats struct {
	NumTimed           int64     `json:"num_timed"`
	NumRequested       int64     `json:"num_requested"`
	RestartpointsTimed int64     `json:"restartpoints_timed"`
	RestartpointsReq   int64     `json:"restartpoints_req"`
	RestartpointsDone  int64     `json:"restartpoints_done"`
	WriteTime          float64   `json:"write_time"`
	SyncTime           float64   `json:"sync_time"`
	BuffersWritten     int64     `json:"buffers_written"`
	Timestamp          time.Time `json:"timestamp"`
}

// ParallelWorkerStats 并行工作者统计信息
type ParallelWorkerStats struct {
	DatabaseName            string    `json:"database_name"`
	ParallelWorkersLaunched int64     `json:"parallel_workers_launched"`
	ParallelWorkersToLaunch int64     `json:"parallel_workers_to_launch"`
	NumBackends             int64     `json:"num_backends"`
	XactCommit              int64     `json:"xact_commit"`
	XactRollback            int64     `json:"xact_rollback"`
	BlksRead                int64     `json:"blks_read"`
	BlksHit                 int64     `json:"blks_hit"`
	CacheHitRatio           float64   `json:"cache_hit_ratio"`
	Timestamp               time.Time `json:"timestamp"`
}

// BackendIOStats 后端I/O统计信息
type BackendIOStats struct {
	BackendID   int       `json:"backend_id"`
	BackendType string    `json:"backend_type"`
	ReadBytes   int64     `json:"read_bytes"`
	WriteBytes  int64     `json:"write_bytes"`
	ExtendBytes int64     `json:"extend_bytes"`
	ReadTime    float64   `json:"read_time"`
	WriteTime   float64   `json:"write_time"`
	ExtendTime  float64   `json:"extend_time"`
	Timestamp   time.Time `json:"timestamp"`
}

// WALStats WAL统计信息
type WALStats struct {
	CurrentLSN     string    `json:"current_lsn"`
	WALBytes       int64     `json:"wal_bytes"`
	WALFiles       int64     `json:"wal_files"`
	WALBuffersFull int64     `json:"wal_buffers_full"`
	WALRecords     int64     `json:"wal_records"`
	WALFPIRecords  int64     `json:"wal_fpi_records"`
	WALSize        int64     `json:"wal_size"`
	Timestamp      time.Time `json:"timestamp"`
}

// MemoryContextInfo 内存上下文信息
type MemoryContextInfo struct {
	Name      string    `json:"name"`
	Type      string    `json:"type"`
	Path      string    `json:"path"`
	TotalSize int64     `json:"total_size"`
	UsedSize  int64     `json:"used_size"`
	FreeSize  int64     `json:"free_size"`
	Level     int       `json:"level"`
	Parent    string    `json:"parent,omitempty"`
	Timestamp time.Time `json:"timestamp"`
}

// VacuumStats VACUUM统计信息
type VacuumStats struct {
	TableName        string    `json:"table_name"`
	LastVacuum       time.Time `json:"last_vacuum,omitempty"`
	LastAutoVacuum   time.Time `json:"last_auto_vacuum,omitempty"`
	VacuumCount      int64     `json:"vacuum_count"`
	AutoVacuumCount  int64     `json:"auto_vacuum_count"`
	LastAnalyze      time.Time `json:"last_analyze,omitempty"`
	LastAutoAnalyze  time.Time `json:"last_auto_analyze,omitempty"`
	AnalyzeCount     int64     `json:"analyze_count"`
	AutoAnalyzeCount int64     `json:"auto_analyze_count"`
	DeadTuples       int64     `json:"dead_tuples"`
	LiveTuples       int64     `json:"live_tuples"`
	ModSinceAnalyze  int64     `json:"mod_since_analyze"`
	Timestamp        time.Time `json:"timestamp"`
}

// QueryAnalysisStats 查询分析统计信息（增强的EXPLAIN输出）
type QueryAnalysisStats struct {
	QueryID             string                 `json:"query_id"`
	Query               string                 `json:"query"`
	Calls               int64                  `json:"calls"`
	TotalTime           float64                `json:"total_time"`
	MeanTime            float64                `json:"mean_time"`
	MinTime             float64                `json:"min_time"`
	MaxTime             float64                `json:"max_time"`
	StddevTime          float64                `json:"stddev_time"`
	Rows                int64                  `json:"rows"`
	SharedBlksHit       int64                  `json:"shared_blks_hit"`
	SharedBlksRead      int64                  `json:"shared_blks_read"`
	SharedBlksDirtied   int64                  `json:"shared_blks_dirtied"`
	SharedBlksWritten   int64                  `json:"shared_blks_written"`
	LocalBlksHit        int64                  `json:"local_blks_hit"`
	LocalBlksRead       int64                  `json:"local_blks_read"`
	LocalBlksDirtied    int64                  `json:"local_blks_dirtied"`
	LocalBlksWritten    int64                  `json:"local_blks_written"`
	TempBlksRead        int64                  `json:"temp_blks_read"`
	TempBlksWritten     int64                  `json:"temp_blks_written"`
	BlkReadTime         float64                `json:"blk_read_time"`
	BlkWriteTime        float64                `json:"blk_write_time"`
	EnhancedExplainData map[string]interface{} `json:"enhanced_explain_data,omitempty"`
	Timestamp           time.Time              `json:"timestamp"`
}

// Logger 简化的日志接口
type Logger interface {
	Info(msg string, fields ...interface{})
	Error(msg string, fields ...interface{})
	Debug(msg string, fields ...interface{})
	Warn(msg string, fields ...interface{})
}

// NewPostgreSQL18MonitoringService 创建PostgreSQL 18监控服务
func NewPostgreSQL18MonitoringService(db persistence.PostgreSQL18Database, logger Logger, config *PostgreSQL18MonitoringConfig) *PostgreSQL18MonitoringService {
	if config == nil {
		config = GetDefaultPostgreSQL18MonitoringConfig()
	}

	return &PostgreSQL18MonitoringService{
		db:      db,
		logger:  logger,
		config:  config,
		metrics: &PostgreSQL18Metrics{},
	}
}

// GetDefaultPostgreSQL18MonitoringConfig 获取默认监控配置
func GetDefaultPostgreSQL18MonitoringConfig() *PostgreSQL18MonitoringConfig {
	return &PostgreSQL18MonitoringConfig{
		EnableCheckpointerStats: true,
		EnableParallelStats:     true,
		EnableIOStats:           true,
		EnableWALStats:          true,
		EnableMemoryStats:       true,
		EnableVacuumStats:       true,
		CollectionInterval:      30 * time.Second,
		RetentionPeriod:         24 * time.Hour,
	}
}

// CollectMetrics 收集所有监控指标
func (s *PostgreSQL18MonitoringService) CollectMetrics(ctx context.Context) (*PostgreSQL18Metrics, error) {
	metrics := &PostgreSQL18Metrics{
		LastCollected: time.Now(),
	}

	// PostgreSQL 18必须支持增强监控，无需版本检查
	gormDB, ok := s.db.(*persistence.EnhancedGormDatabase)
	if !ok {
		return nil, fmt.Errorf("database is not an EnhancedGormDatabase instance")
	}

	sqlDB, err := gormDB.DB().DB()
	if err != nil {
		return nil, fmt.Errorf("failed to get underlying sql.DB: %w", err)
	}

	// 收集各种统计信息
	if s.config.EnableCheckpointerStats {
		if stats, err := s.collectCheckpointerStats(ctx, sqlDB); err != nil {
			s.logger.Error("Failed to collect checkpointer stats", "error", err)
		} else {
			metrics.CheckpointerStats = stats
		}
	}

	if s.config.EnableParallelStats {
		if stats, err := s.collectParallelWorkerStats(ctx, sqlDB); err != nil {
			s.logger.Error("Failed to collect parallel worker stats", "error", err)
		} else {
			metrics.ParallelWorkerStats = stats
		}
	}

	if s.config.EnableIOStats {
		if stats, err := s.collectBackendIOStats(ctx, sqlDB); err != nil {
			s.logger.Error("Failed to collect backend I/O stats", "error", err)
		} else {
			metrics.BackendIOStats = stats
		}
	}

	if s.config.EnableWALStats {
		if stats, err := s.collectWALStats(ctx, sqlDB); err != nil {
			s.logger.Error("Failed to collect WAL stats", "error", err)
		} else {
			metrics.WALStats = stats
		}
	}

	if s.config.EnableMemoryStats {
		if stats, err := s.collectMemoryContextInfo(ctx, sqlDB); err != nil {
			s.logger.Error("Failed to collect memory context info", "error", err)
		} else {
			metrics.MemoryContextInfo = stats
		}
	}

	if s.config.EnableVacuumStats {
		if stats, err := s.collectVacuumStats(ctx, sqlDB); err != nil {
			s.logger.Error("Failed to collect vacuum stats", "error", err)
		} else {
			metrics.VacuumStats = stats
		}
	}

	// 收集查询分析统计信息
	if stats, err := s.collectQueryAnalysisStats(ctx, sqlDB); err != nil {
		s.logger.Error("Failed to collect query analysis stats", "error", err)
	} else {
		metrics.QueryAnalysisStats = stats
	}

	s.metrics = metrics
	return metrics, nil
}

// collectCheckpointerStats 收集checkpointer统计信息
func (s *PostgreSQL18MonitoringService) collectCheckpointerStats(ctx context.Context, sqlDB *sql.DB) (*CheckpointerStats, error) {
	query := `
		SELECT 
			COALESCE(num_timed, 0) as num_timed,
			COALESCE(num_requested, 0) as num_requested,
			COALESCE(restartpoints_timed, 0) as restartpoints_timed,
			COALESCE(restartpoints_req, 0) as restartpoints_req,
			COALESCE(restartpoints_done, 0) as restartpoints_done,
			COALESCE(write_time, 0) as write_time,
			COALESCE(sync_time, 0) as sync_time,
			COALESCE(buffers_written, 0) as buffers_written
		FROM pg_stat_checkpointer
	`

	var stats CheckpointerStats
	err := sqlDB.QueryRowContext(ctx, query).Scan(
		&stats.NumTimed,
		&stats.NumRequested,
		&stats.RestartpointsTimed,
		&stats.RestartpointsReq,
		&stats.RestartpointsDone,
		&stats.WriteTime,
		&stats.SyncTime,
		&stats.BuffersWritten,
	)

	if err != nil {
		// 如果pg_stat_checkpointer不存在，返回空统计信息
		if err == sql.ErrNoRows {
			return &CheckpointerStats{Timestamp: time.Now()}, nil
		}
		return nil, fmt.Errorf("failed to query checkpointer stats: %w", err)
	}

	stats.Timestamp = time.Now()
	return &stats, nil
}

// collectParallelWorkerStats 收集并行工作者统计信息
func (s *PostgreSQL18MonitoringService) collectParallelWorkerStats(ctx context.Context, sqlDB *sql.DB) (*ParallelWorkerStats, error) {
	query := `
		SELECT 
			datname,
			COALESCE(numbackends, 0) as numbackends,
			COALESCE(xact_commit, 0) as xact_commit,
			COALESCE(xact_rollback, 0) as xact_rollback,
			COALESCE(blks_read, 0) as blks_read,
			COALESCE(blks_hit, 0) as blks_hit
		FROM pg_stat_database 
		WHERE datname = current_database()
	`

	var stats ParallelWorkerStats
	err := sqlDB.QueryRowContext(ctx, query).Scan(
		&stats.DatabaseName,
		&stats.NumBackends,
		&stats.XactCommit,
		&stats.XactRollback,
		&stats.BlksRead,
		&stats.BlksHit,
	)

	if err != nil {
		return nil, fmt.Errorf("failed to query parallel worker stats: %w", err)
	}

	// 计算缓存命中率
	if stats.BlksRead+stats.BlksHit > 0 {
		stats.CacheHitRatio = float64(stats.BlksHit) / float64(stats.BlksRead+stats.BlksHit) * 100
	}

	stats.Timestamp = time.Now()
	return &stats, nil
}

// collectBackendIOStats 收集后端I/O统计信息
func (s *PostgreSQL18MonitoringService) collectBackendIOStats(ctx context.Context, sqlDB *sql.DB) ([]BackendIOStats, error) {
	// PostgreSQL 18必须支持pg_stat_io
	query := `
		SELECT 
			backend_type,
			COALESCE(reads, 0) as reads,
			COALESCE(writes, 0) as writes,
			COALESCE(extends, 0) as extends,
			COALESCE(read_time, 0) as read_time,
			COALESCE(write_time, 0) as write_time,
			COALESCE(extend_time, 0) as extend_time
		FROM pg_stat_io
		WHERE backend_type IS NOT NULL
		ORDER BY backend_type
	`

	rows, err := sqlDB.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to query pg_stat_io: %w", err)
	}
	defer rows.Close()

	var stats []BackendIOStats
	for rows.Next() {
		var stat BackendIOStats
		err := rows.Scan(
			&stat.BackendType,
			&stat.ReadBytes,
			&stat.WriteBytes,
			&stat.ExtendBytes,
			&stat.ReadTime,
			&stat.WriteTime,
			&stat.ExtendTime,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan backend I/O stats: %w", err)
		}
		stat.Timestamp = time.Now()
		stats = append(stats, stat)
	}

	return stats, nil
}

// collectWALStats 收集WAL统计信息
func (s *PostgreSQL18MonitoringService) collectWALStats(ctx context.Context, sqlDB *sql.DB) (*WALStats, error) {
	query := `
		SELECT 
			pg_current_wal_lsn() as current_lsn,
			pg_wal_lsn_diff(pg_current_wal_lsn(), '0/0') as wal_bytes,
			(SELECT count(*) FROM pg_ls_waldir()) as wal_files,
			COALESCE((SELECT pg_stat_get_wal_buffers_full()), 0) as wal_buffers_full
	`

	var stats WALStats
	err := sqlDB.QueryRowContext(ctx, query).Scan(
		&stats.CurrentLSN,
		&stats.WALBytes,
		&stats.WALFiles,
		&stats.WALBuffersFull,
	)

	if err != nil {
		return nil, fmt.Errorf("failed to query WAL stats: %w", err)
	}

	stats.Timestamp = time.Now()
	return &stats, nil
}

// collectMemoryContextInfo 收集内存上下文信息
func (s *PostgreSQL18MonitoringService) collectMemoryContextInfo(ctx context.Context, sqlDB *sql.DB) ([]MemoryContextInfo, error) {
	// PostgreSQL 18必须支持pg_backend_memory_contexts
	query := `
		SELECT 
			name,
			ident,
			parent,
			level,
			total_bytes,
			total_nblocks,
			free_bytes,
			free_chunks
		FROM pg_backend_memory_contexts
		WHERE pid = pg_backend_pid()
		ORDER BY level, name
		LIMIT 100
	`

	rows, err := sqlDB.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to query pg_backend_memory_contexts: %w", err)
	}
	defer rows.Close()

	var contexts []MemoryContextInfo
	for rows.Next() {
		var context MemoryContextInfo
		var ident, parent sql.NullString
		var totalNblocks, freeChunks sql.NullInt64

		err := rows.Scan(
			&context.Name,
			&ident,
			&parent,
			&context.Level,
			&context.TotalSize,
			&totalNblocks,
			&context.FreeSize,
			&freeChunks,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan memory context info: %w", err)
		}

		if ident.Valid {
			context.Type = ident.String
		}
		if parent.Valid {
			context.Parent = parent.String
		}

		context.UsedSize = context.TotalSize - context.FreeSize
		context.Timestamp = time.Now()
		contexts = append(contexts, context)
	}

	return contexts, nil
}

// collectVacuumStats 收集VACUUM统计信息
func (s *PostgreSQL18MonitoringService) collectVacuumStats(ctx context.Context, sqlDB *sql.DB) (*VacuumStats, error) {
	query := `
		SELECT 
			schemaname || '.' || relname as table_name,
			COALESCE(last_vacuum, '1970-01-01'::timestamp) as last_vacuum,
			COALESCE(last_autovacuum, '1970-01-01'::timestamp) as last_autovacuum,
			COALESCE(vacuum_count, 0) as vacuum_count,
			COALESCE(autovacuum_count, 0) as autovacuum_count,
			COALESCE(last_analyze, '1970-01-01'::timestamp) as last_analyze,
			COALESCE(last_autoanalyze, '1970-01-01'::timestamp) as last_autoanalyze,
			COALESCE(analyze_count, 0) as analyze_count,
			COALESCE(autoanalyze_count, 0) as autoanalyze_count,
			COALESCE(n_dead_tup, 0) as dead_tuples,
			COALESCE(n_live_tup, 0) as live_tuples,
			COALESCE(n_mod_since_analyze, 0) as mod_since_analyze
		FROM pg_stat_user_tables
		ORDER BY last_vacuum DESC NULLS LAST
		LIMIT 1
	`

	var stats VacuumStats
	err := sqlDB.QueryRowContext(ctx, query).Scan(
		&stats.TableName,
		&stats.LastVacuum,
		&stats.LastAutoVacuum,
		&stats.VacuumCount,
		&stats.AutoVacuumCount,
		&stats.LastAnalyze,
		&stats.LastAutoAnalyze,
		&stats.AnalyzeCount,
		&stats.AutoAnalyzeCount,
		&stats.DeadTuples,
		&stats.LiveTuples,
		&stats.ModSinceAnalyze,
	)

	if err != nil {
		if err == sql.ErrNoRows {
			return &VacuumStats{Timestamp: time.Now()}, nil
		}
		return nil, fmt.Errorf("failed to query vacuum stats: %w", err)
	}

	stats.Timestamp = time.Now()
	return &stats, nil
}

// collectQueryAnalysisStats 收集查询分析统计信息
func (s *PostgreSQL18MonitoringService) collectQueryAnalysisStats(ctx context.Context, sqlDB *sql.DB) (*QueryAnalysisStats, error) {
	// 查询pg_stat_statements中的热门查询
	query := `
		SELECT 
			queryid::text as query_id,
			LEFT(query, 200) as query,
			calls,
			total_exec_time as total_time,
			mean_exec_time as mean_time,
			min_exec_time as min_time,
			max_exec_time as max_time,
			stddev_exec_time as stddev_time,
			rows,
			shared_blks_hit,
			shared_blks_read,
			shared_blks_dirtied,
			shared_blks_written,
			local_blks_hit,
			local_blks_read,
			local_blks_dirtied,
			local_blks_written,
			temp_blks_read,
			temp_blks_written,
			blk_read_time,
			blk_write_time
		FROM pg_stat_statements
		WHERE calls > 0
		ORDER BY total_exec_time DESC
		LIMIT 1
	`

	var stats QueryAnalysisStats
	err := sqlDB.QueryRowContext(ctx, query).Scan(
		&stats.QueryID,
		&stats.Query,
		&stats.Calls,
		&stats.TotalTime,
		&stats.MeanTime,
		&stats.MinTime,
		&stats.MaxTime,
		&stats.StddevTime,
		&stats.Rows,
		&stats.SharedBlksHit,
		&stats.SharedBlksRead,
		&stats.SharedBlksDirtied,
		&stats.SharedBlksWritten,
		&stats.LocalBlksHit,
		&stats.LocalBlksRead,
		&stats.LocalBlksDirtied,
		&stats.LocalBlksWritten,
		&stats.TempBlksRead,
		&stats.TempBlksWritten,
		&stats.BlkReadTime,
		&stats.BlkWriteTime,
	)

	if err != nil {
		if err == sql.ErrNoRows {
			return &QueryAnalysisStats{Timestamp: time.Now()}, nil
		}
		return nil, fmt.Errorf("failed to query statement stats: %w", err)
	}

	stats.Timestamp = time.Now()
	return &stats, nil
}

// GetMetrics 获取当前监控指标
func (s *PostgreSQL18MonitoringService) GetMetrics() *PostgreSQL18Metrics {
	return s.metrics
}

// GetConfig 获取监控配置
func (s *PostgreSQL18MonitoringService) GetConfig() *PostgreSQL18MonitoringConfig {
	return s.config
}

// UpdateConfig 更新监控配置
func (s *PostgreSQL18MonitoringService) UpdateConfig(config *PostgreSQL18MonitoringConfig) {
	s.config = config
}
