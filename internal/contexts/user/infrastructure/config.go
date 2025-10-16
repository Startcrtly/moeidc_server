package infrastructure

import (
	"time"
)

// UserInfrastructureConfig 用户基础设施配置
type UserInfrastructureConfig struct {
	// 数据库配置
	Database DatabaseConfig `json:"database" yaml:"database"`
	
	// 缓存配置
	Cache CacheConfig `json:"cache" yaml:"cache"`
	
	// 仓储配置
	Repository RepositoryConfig `json:"repository" yaml:"repository"`
}

// DatabaseConfig 数据库配置
type DatabaseConfig struct {
	// 表名前缀
	TablePrefix string `json:"table_prefix" yaml:"table_prefix"`
	
	// 是否启用软删除
	SoftDelete bool `json:"soft_delete" yaml:"soft_delete"`
	
	// 批量操作大小
	BatchSize int `json:"batch_size" yaml:"batch_size"`
	
	// 查询超时时间
	QueryTimeout time.Duration `json:"query_timeout" yaml:"query_timeout"`
}

// CacheConfig 缓存配置
type CacheConfig struct {
	// 是否启用缓存
	Enabled bool `json:"enabled" yaml:"enabled"`
	
	// 缓存TTL
	TTL time.Duration `json:"ttl" yaml:"ttl"`
	
	// 缓存键前缀
	KeyPrefix string `json:"key_prefix" yaml:"key_prefix"`
	
	// 预热缓存配置
	Warmup WarmupConfig `json:"warmup" yaml:"warmup"`
}

// WarmupConfig 预热缓存配置
type WarmupConfig struct {
	// 是否启用预热
	Enabled bool `json:"enabled" yaml:"enabled"`
	
	// 预热用户数量
	UserCount int `json:"user_count" yaml:"user_count"`
	
	// 预热策略（recent: 最近活跃用户, popular: 热门用户）
	Strategy string `json:"strategy" yaml:"strategy"`
}

// RepositoryConfig 仓储配置
type RepositoryConfig struct {
	// 分页默认大小
	DefaultPageSize int `json:"default_page_size" yaml:"default_page_size"`
	
	// 最大分页大小
	MaxPageSize int `json:"max_page_size" yaml:"max_page_size"`
	
	// 是否启用查询优化
	QueryOptimization bool `json:"query_optimization" yaml:"query_optimization"`
}

// DefaultUserInfrastructureConfig 默认用户基础设施配置
func DefaultUserInfrastructureConfig() *UserInfrastructureConfig {
	return &UserInfrastructureConfig{
		Database: DatabaseConfig{
			TablePrefix:  "",
			SoftDelete:   false,
			BatchSize:    100,
			QueryTimeout: 30 * time.Second,
		},
		Cache: CacheConfig{
			Enabled:   true,
			TTL:       30 * time.Minute,
			KeyPrefix: "user:",
			Warmup: WarmupConfig{
				Enabled:   false,
				UserCount: 100,
				Strategy:  "recent",
			},
		},
		Repository: RepositoryConfig{
			DefaultPageSize:   20,
			MaxPageSize:       100,
			QueryOptimization: true,
		},
	}
}

// Validate 验证配置
func (c *UserInfrastructureConfig) Validate() error {
	if c.Database.BatchSize <= 0 {
		c.Database.BatchSize = 100
	}
	
	if c.Database.QueryTimeout <= 0 {
		c.Database.QueryTimeout = 30 * time.Second
	}
	
	if c.Cache.TTL <= 0 {
		c.Cache.TTL = 30 * time.Minute
	}
	
	if c.Repository.DefaultPageSize <= 0 {
		c.Repository.DefaultPageSize = 20
	}
	
	if c.Repository.MaxPageSize <= 0 {
		c.Repository.MaxPageSize = 100
	}
	
	if c.Repository.DefaultPageSize > c.Repository.MaxPageSize {
		c.Repository.DefaultPageSize = c.Repository.MaxPageSize
	}
	
	return nil
}