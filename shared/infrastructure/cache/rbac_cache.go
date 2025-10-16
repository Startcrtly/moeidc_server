package cache

import (
	"context"
	"time"
)

// RBACCache RBAC缓存接口
type RBACCache interface {
	// 用户权限缓存
	GetUserPermissions(ctx context.Context, userID string) ([]string, error)
	SetUserPermissions(ctx context.Context, userID string, permissions []string, ttl time.Duration) error
	InvalidateUserPermissions(ctx context.Context, userID string) error

	// 角色权限缓存
	GetRolePermissions(ctx context.Context, roleID string) ([]string, error)
	SetRolePermissions(ctx context.Context, roleID string, permissions []string, ttl time.Duration) error
	InvalidateRolePermissions(ctx context.Context, roleID string) error

	// 用户角色缓存
	GetUserRoles(ctx context.Context, userID string) ([]string, error)
	SetUserRoles(ctx context.Context, userID string, roles []string, ttl time.Duration) error
	InvalidateUserRoles(ctx context.Context, userID string) error

	// 权限检查缓存
	HasPermission(ctx context.Context, userID, permissionCode string) (bool, bool, error) // value, exists, error
	SetPermissionCheck(ctx context.Context, userID, permissionCode string, hasPermission bool, ttl time.Duration) error
	InvalidatePermissionCheck(ctx context.Context, userID, permissionCode string) error

	// 批量操作
	BatchHasPermissions(ctx context.Context, userID string, permissionCodes []string) (map[string]bool, error)
	BatchSetPermissionChecks(ctx context.Context, userID string, permissions map[string]bool, ttl time.Duration) error
	BatchGetUserPermissions(ctx context.Context, userIDs []string) (map[string][]string, error)
	BatchSetUserPermissions(ctx context.Context, userPermissions map[string][]string, ttl time.Duration) error

	// 缓存预热
	WarmupUserPermissions(ctx context.Context, userIDs []string) error
	WarmupRolePermissions(ctx context.Context, roleIDs []string) error
	WarmupCommonPermissions(ctx context.Context) error

	// 智能缓存失效
	InvalidateRolePermissionCache(ctx context.Context, roleID string, permissionCode string) error
	InvalidateUserRoleCache(ctx context.Context, userID string, roleID string) error

	// JWT Token黑名单管理
	AddTokenToBlacklist(ctx context.Context, tokenString string, expiration time.Duration) error
	IsTokenBlacklisted(ctx context.Context, tokenString string) (bool, error)

	// 缓存一致性检查
	ValidateCacheConsistency(ctx context.Context, repository RBACRepository) (*CacheConsistencyReport, error)

	// 缓存优化
	OptimizeCacheKeys(ctx context.Context) error
	CleanupExpiredKeys(ctx context.Context) error

	// 基础缓存失效
	InvalidateUserCache(ctx context.Context, userID string) error
	InvalidateRoleCache(ctx context.Context, roleID string) error
	InvalidatePermissionCache(ctx context.Context, permissionCode string) error
	InvalidateAllCache(ctx context.Context) error

	// 缓存同步和一致性
	SyncCacheWithDatabase(ctx context.Context, repository RBACRepository) error

	// 缓存统计
	GetCacheStats(ctx context.Context) (*CacheStats, error)

	// 健康检查
	HealthCheck(ctx context.Context) error

	// 缓存管理
	GetCacheSize(ctx context.Context) (int64, error)
	GetCacheKeys(ctx context.Context, pattern string) ([]string, error)
	SetCacheTTL(ctx context.Context, key string, ttl time.Duration) error

	// 缓存监控
	StartMonitoring(ctx context.Context) error
	StopMonitoring(ctx context.Context) error
	GetMonitoringReport(ctx context.Context) (*MonitoringReport, error)
}

// CacheStats 缓存统计信息
type CacheStats struct {
	UserPermissionsCacheSize int64   `json:"user_permissions_cache_size"`
	RolePermissionsCacheSize int64   `json:"role_permissions_cache_size"`
	UserRolesCacheSize       int64   `json:"user_roles_cache_size"`
	PermissionCheckCacheSize int64   `json:"permission_check_cache_size"`
	TotalCacheSize           int64   `json:"total_cache_size"`
	TotalKeys                int64   `json:"total_keys"`
	MemoryUsage              int64   `json:"memory_usage"`
	HitRate                  float64 `json:"hit_rate"`
	MissRate                 float64 `json:"miss_rate"`

	// 性能指标
	CacheHits             int64   `json:"cache_hits"`
	CacheMisses           int64   `json:"cache_misses"`
	InvalidationCount     int64   `json:"invalidation_count"`
	ConsistencyCheckCount int64   `json:"consistency_check_count"`
	ConsistencyErrors     int64   `json:"consistency_errors"`
	AverageResponseTime   float64 `json:"average_response_time_ms"`
	MaxResponseTime       float64 `json:"max_response_time_ms"`
	MinResponseTime       float64 `json:"min_response_time_ms"`
	LastSyncTime          int64   `json:"last_sync_time"`
	CacheEfficiency       float64 `json:"cache_efficiency"`
}

// CacheConsistencyReport 缓存一致性报告
type CacheConsistencyReport struct {
	TotalChecked        int            `json:"total_checked"`
	InconsistentUsers   []string       `json:"inconsistent_users"`
	InconsistentRoles   []string       `json:"inconsistent_roles"`
	MissingCacheEntries []string       `json:"missing_cache_entries"`
	ExtraCacheEntries   []string       `json:"extra_cache_entries"`
	CheckedAt           time.Time      `json:"checked_at"`
	Details             map[string]any `json:"details"`
}

// RBACRepository RBAC仓储接口，用于缓存一致性检查和数据同步
type RBACRepository interface {
	// 用户权限相关
	FindUserPermissionCodes(ctx context.Context, userID any) ([]string, error)
	FindUserPermissions(ctx context.Context, userID any) ([]Permission, error)
	FindUserRoles(ctx context.Context, userID any) ([]Role, error)

	// 角色权限相关
	FindRolePermissions(ctx context.Context, roleID any) ([]Permission, error)
	FindRolePermissionCodes(ctx context.Context, roleID any) ([]string, error)

	// 权限验证
	HasUserPermission(ctx context.Context, userID any, permissionCode string) (bool, error)
	HasRolePermission(ctx context.Context, roleID any, permissionCode string) (bool, error)

	// 批量操作
	BatchFindUserPermissions(ctx context.Context, userIDs []any) (map[string][]string, error)
	BatchFindRolePermissions(ctx context.Context, roleIDs []any) (map[string][]string, error)

	// 数据存在性检查
	UserExists(ctx context.Context, userID any) (bool, error)
	RoleExists(ctx context.Context, roleID any) (bool, error)
	PermissionExists(ctx context.Context, permissionCode string) (bool, error)
}

// Permission 权限实体
type Permission struct {
	ID          string `json:"id"`
	Code        string `json:"code"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Resource    string `json:"resource"`
	Action      string `json:"action"`
	CreatedAt   int64  `json:"created_at"`
	UpdatedAt   int64  `json:"updated_at"`
}

// Role 角色实体
type Role struct {
	ID          string `json:"id"`
	Code        string `json:"code"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Level       int    `json:"level"`
	IsSystem    bool   `json:"is_system"`
	CreatedAt   int64  `json:"created_at"`
	UpdatedAt   int64  `json:"updated_at"`
}

// MonitoringReport 缓存监控报告
type MonitoringReport struct {
	// 基础信息
	ReportTime    time.Time `json:"report_time"`
	MonitorPeriod string    `json:"monitor_period"`

	// 性能指标
	TotalOperations int64   `json:"total_operations"`
	SuccessfulOps   int64   `json:"successful_operations"`
	FailedOps       int64   `json:"failed_operations"`
	SuccessRate     float64 `json:"success_rate"`

	// 响应时间统计
	AvgResponseTime float64 `json:"avg_response_time_ms"`
	MinResponseTime float64 `json:"min_response_time_ms"`
	MaxResponseTime float64 `json:"max_response_time_ms"`
	P95ResponseTime float64 `json:"p95_response_time_ms"`
	P99ResponseTime float64 `json:"p99_response_time_ms"`

	// 缓存效率
	CacheHitRate  float64 `json:"cache_hit_rate"`
	CacheMissRate float64 `json:"cache_miss_rate"`
	EvictionRate  float64 `json:"eviction_rate"`

	// 资源使用
	MemoryUsage        int64   `json:"memory_usage_bytes"`
	MemoryUsagePercent float64 `json:"memory_usage_percent"`
	ConnectionCount    int     `json:"connection_count"`

	// 错误统计
	TimeoutErrors       int64 `json:"timeout_errors"`
	ConnectionErrors    int64 `json:"connection_errors"`
	SerializationErrors int64 `json:"serialization_errors"`

	// 热点数据
	TopAccessedKeys []KeyAccessInfo `json:"top_accessed_keys"`
	TopMissedKeys   []KeyAccessInfo `json:"top_missed_keys"`

	// 告警信息
	Alerts []CacheAlert `json:"alerts"`
}

// KeyAccessInfo 键访问信息
type KeyAccessInfo struct {
	Key         string  `json:"key"`
	AccessCount int64   `json:"access_count"`
	HitRate     float64 `json:"hit_rate"`
	LastAccess  int64   `json:"last_access"`
}

// CacheAlert 缓存告警
type CacheAlert struct {
	Level       string    `json:"level"` // INFO, WARN, ERROR, CRITICAL
	Type        string    `json:"type"`  // PERFORMANCE, MEMORY, CONNECTION, etc.
	Message     string    `json:"message"`
	Timestamp   time.Time `json:"timestamp"`
	Threshold   float64   `json:"threshold"`
	ActualValue float64   `json:"actual_value"`
	Resolved    bool      `json:"resolved"`
}
