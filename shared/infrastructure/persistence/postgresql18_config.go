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
