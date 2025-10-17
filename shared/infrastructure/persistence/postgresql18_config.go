package persistence

import (
	"time"
)

// PostgreSQL18Config PostgreSQL 18 特性配置
type PostgreSQL18Config struct {
	// 异步I/O配置
	AsyncIO AsyncIOConfig `yaml:"async_io" json:"async_io"`

	// 特性开关
	FeatureFlags PostgreSQL18FeatureFlags `yaml:"feature_flags" json:"feature_flags"`

	// 版本兼容性配置
	VersionCompatibility VersionCompatibilityConfig `yaml:"version_compatibility" json:"version_compatibility"`

	// 页面校验和配置
	PageChecksums PageChecksumsConfig `yaml:"page_checksums" json:"page_checksums"`

	// 升级兼容性配置
	UpgradeCompatibility UpgradeCompatibilityConfig `yaml:"upgrade_compatibility" json:"upgrade_compatibility"`
}

// AsyncIOConfig 异步I/O配置
type AsyncIOConfig struct {
	// 启用异步I/O
	Enabled bool `yaml:"enabled" json:"enabled" default:"true"`

	// I/O方法: "worker", "io_uring", "sync"
	IOMethod string `yaml:"io_method" json:"io_method" default:"worker"`

	// 并发I/O请求数
	ConcurrentRequests int `yaml:"concurrent_requests" json:"concurrent_requests" default:"8"`

	// 异步I/O缓冲区大小
	BufferSize int `yaml:"buffer_size" json:"buffer_size" default:"8192"`

	// 超时配置
	IOTimeout time.Duration `yaml:"io_timeout" json:"io_timeout" default:"30s"`

	// 优化配置
	OptimizeSequentialScans  bool `yaml:"optimize_sequential_scans" json:"optimize_sequential_scans" default:"true"`
	OptimizeBitmapHeapScans  bool `yaml:"optimize_bitmap_heap_scans" json:"optimize_bitmap_heap_scans" default:"true"`
	OptimizeVacuumOperations bool `yaml:"optimize_vacuum_operations" json:"optimize_vacuum_operations" default:"true"`
}

// PostgreSQL18FeatureFlags PostgreSQL 18 特性开关
type PostgreSQL18FeatureFlags struct {
	EnableAsyncIO            bool `yaml:"enable_async_io" json:"enable_async_io" default:"true"`
	EnableSkipScan           bool `yaml:"enable_skip_scan" json:"enable_skip_scan" default:"true"`
	EnableVirtualColumns     bool `yaml:"enable_virtual_columns" json:"enable_virtual_columns" default:"true"`
	EnableUUIDv7             bool `yaml:"enable_uuidv7" json:"enable_uuidv7" default:"true"`
	EnableReturningOldNew    bool `yaml:"enable_returning_old_new" json:"enable_returning_old_new" default:"true"`
	EnableEnhancedMonitoring bool `yaml:"enable_enhanced_monitoring" json:"enable_enhanced_monitoring" default:"true"`
	EnableSecurityFeatures   bool `yaml:"enable_security_features" json:"enable_security_features" default:"true"`
	EnablePageChecksums      bool `yaml:"enable_page_checksums" json:"enable_page_checksums" default:"true"`
	EnableParallelIndexBuild bool `yaml:"enable_parallel_index_build" json:"enable_parallel_index_build" default:"true"`
	EnableOAuthAuth          bool `yaml:"enable_oauth_auth" json:"enable_oauth_auth" default:"false"`
	EnableTLS13              bool `yaml:"enable_tls13" json:"enable_tls13" default:"true"`
}

// PageChecksumsConfig 页面校验和配置
type PageChecksumsConfig struct {
	Enabled                bool `yaml:"enabled" json:"enabled" default:"true"`
	VerifyOnRead           bool `yaml:"verify_on_read" json:"verify_on_read" default:"true"`
	LogCorruption          bool `yaml:"log_corruption" json:"log_corruption" default:"true"`
	IgnoreChecksumsFailure bool `yaml:"ignore_checksums_failure" json:"ignore_checksums_failure" default:"false"`
}

// UpgradeCompatibilityConfig 升级兼容性配置
type UpgradeCompatibilityConfig struct {
	PreserveStatistics    bool          `yaml:"preserve_statistics" json:"preserve_statistics" default:"true"`
	EnableParallelUpgrade bool          `yaml:"enable_parallel_upgrade" json:"enable_parallel_upgrade" default:"true"`
	ParallelJobs          int           `yaml:"parallel_jobs" json:"parallel_jobs" default:"4"`
	EnableDirectorySwap   bool          `yaml:"enable_directory_swap" json:"enable_directory_swap" default:"true"`
	UpgradeTimeout        time.Duration `yaml:"upgrade_timeout" json:"upgrade_timeout" default:"30m"`
	ValidateUpgradePath   bool          `yaml:"validate_upgrade_path" json:"validate_upgrade_path" default:"true"`
	BackupBeforeUpgrade   bool          `yaml:"backup_before_upgrade" json:"backup_before_upgrade" default:"true"`
	ProactivePageFreezing bool          `yaml:"proactive_page_freezing" json:"proactive_page_freezing" default:"true"`
}

// IOMethodStatus I/O方法状态
type IOMethodStatus struct {
	Method             string    `json:"method"`
	IsSupported        bool      `json:"is_supported"`
	IsActive           bool      `json:"is_active"`
	ConcurrentRequests int       `json:"concurrent_requests"`
	BufferSize         int       `json:"buffer_size"`
	LastChecked        time.Time `json:"last_checked"`
}

// GetDefaultPostgreSQL18Config 获取默认PostgreSQL 18配置
func GetDefaultPostgreSQL18Config() *PostgreSQL18Config {
	return &PostgreSQL18Config{
		AsyncIO: AsyncIOConfig{
			Enabled:                  true,
			IOMethod:                 "worker",
			ConcurrentRequests:       8,
			BufferSize:               8192,
			IOTimeout:                30 * time.Second,
			OptimizeSequentialScans:  true,
			OptimizeBitmapHeapScans:  true,
			OptimizeVacuumOperations: true,
		},
		FeatureFlags: PostgreSQL18FeatureFlags{
			EnableAsyncIO:            true,
			EnableSkipScan:           true,
			EnableVirtualColumns:     true,
			EnableUUIDv7:             true,
			EnableReturningOldNew:    true,
			EnableEnhancedMonitoring: true,
			EnableSecurityFeatures:   true,
			EnablePageChecksums:      true,
			EnableParallelIndexBuild: true,
			EnableOAuthAuth:          false,
			EnableTLS13:              true,
		},
		VersionCompatibility: VersionCompatibilityConfig{
			RequiredVersion:         "18.0",
			CheckVersionOnStartup:   true,
			FeatureDetectionTimeout: 10 * time.Second,
			StrictVersionCheck:      true,
		},
		PageChecksums: PageChecksumsConfig{
			Enabled:                true,
			VerifyOnRead:           true,
			LogCorruption:          true,
			IgnoreChecksumsFailure: false,
		},
		UpgradeCompatibility: UpgradeCompatibilityConfig{
			PreserveStatistics:    true,
			EnableParallelUpgrade: true,
			ParallelJobs:          4,
			EnableDirectorySwap:   true,
			UpgradeTimeout:        30 * time.Minute,
			ValidateUpgradePath:   true,
			BackupBeforeUpgrade:   true,
			ProactivePageFreezing: true,
		},
	}
}

// ValidateIOMethod 验证I/O方法
func (c *AsyncIOConfig) ValidateIOMethod() error {
	validMethods := []string{"worker", "io_uring", "sync"}
	for _, method := range validMethods {
		if c.IOMethod == method {
			return nil
		}
	}
	return NewPostgreSQL18Error("invalid_io_method",
		"Invalid I/O method: "+c.IOMethod,
		"async_io",
		"Use one of: worker, io_uring, sync")
}

// IsAsyncIOEnabled 检查异步I/O是否启用
func (c *PostgreSQL18Config) IsAsyncIOEnabled() bool {
	return c.AsyncIO.Enabled && c.FeatureFlags.EnableAsyncIO
}

// IsSkipScanEnabled 检查跳跃扫描是否启用
func (c *PostgreSQL18Config) IsSkipScanEnabled() bool {
	return c.FeatureFlags.EnableSkipScan
}

// IsReturningOldNewEnabled 检查RETURNING OLD/NEW是否启用
func (c *PostgreSQL18Config) IsReturningOldNewEnabled() bool {
	return c.FeatureFlags.EnableReturningOldNew
}

// GetIOMethodConfig 获取I/O方法配置
func (c *PostgreSQL18Config) GetIOMethodConfig() map[string]interface{} {
	return map[string]interface{}{
		"io_method":           c.AsyncIO.IOMethod,
		"concurrent_requests": c.AsyncIO.ConcurrentRequests,
		"buffer_size":         c.AsyncIO.BufferSize,
		"io_timeout":          c.AsyncIO.IOTimeout.String(),
	}
}
