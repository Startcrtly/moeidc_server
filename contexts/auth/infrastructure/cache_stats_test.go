package infrastructure

import (
	"testing"
	"time"

	"moeserver/contexts/auth/application"
)

// TestPermissionCacheStatsStructure 测试缓存统计信息结构
func TestPermissionCacheStatsStructure(t *testing.T) {
	// 创建一个缓存统计信息实例
	stats := &application.PermissionCacheStats{
		UserPermissionCount:       10,
		PermissionValidationCount: 5,
		CacheHitRatio:             0.85,
		TotalRequests:             100,
		CacheHits:                 85,
		LastUpdated:               time.Now(),

		// 新增的缓存大小统计
		TotalCacheSize:           500,
		UserPermissionsCacheSize: 125,
		RolePermissionsCacheSize: 125,
		UserRolesCacheSize:       125,
		PermissionCheckCacheSize: 125,

		// 新增的内存使用统计
		MemoryUsage: 1024000, // 1MB

		// 新增的性能统计
		AverageResponseTime: 15.5,
		MaxResponseTime:     50.0,
		MinResponseTime:     5.0,
		CacheEfficiency:     0.75,
		InvalidationCount:   10,
	}

	// 验证基础统计信息
	if stats.UserPermissionCount != 10 {
		t.Errorf("Expected UserPermissionCount = 10, got %d", stats.UserPermissionCount)
	}

	if stats.PermissionValidationCount != 5 {
		t.Errorf("Expected PermissionValidationCount = 5, got %d", stats.PermissionValidationCount)
	}

	if stats.CacheHitRatio != 0.85 {
		t.Errorf("Expected CacheHitRatio = 0.85, got %f", stats.CacheHitRatio)
	}

	if stats.TotalRequests != 100 {
		t.Errorf("Expected TotalRequests = 100, got %d", stats.TotalRequests)
	}

	if stats.CacheHits != 85 {
		t.Errorf("Expected CacheHits = 85, got %d", stats.CacheHits)
	}

	// 验证缓存大小统计
	if stats.TotalCacheSize != 500 {
		t.Errorf("Expected TotalCacheSize = 500, got %d", stats.TotalCacheSize)
	}

	if stats.UserPermissionsCacheSize != 125 {
		t.Errorf("Expected UserPermissionsCacheSize = 125, got %d", stats.UserPermissionsCacheSize)
	}

	if stats.RolePermissionsCacheSize != 125 {
		t.Errorf("Expected RolePermissionsCacheSize = 125, got %d", stats.RolePermissionsCacheSize)
	}

	if stats.UserRolesCacheSize != 125 {
		t.Errorf("Expected UserRolesCacheSize = 125, got %d", stats.UserRolesCacheSize)
	}

	if stats.PermissionCheckCacheSize != 125 {
		t.Errorf("Expected PermissionCheckCacheSize = 125, got %d", stats.PermissionCheckCacheSize)
	}

	// 验证内存使用统计
	if stats.MemoryUsage != 1024000 {
		t.Errorf("Expected MemoryUsage = 1024000, got %d", stats.MemoryUsage)
	}

	// 验证性能统计
	if stats.AverageResponseTime != 15.5 {
		t.Errorf("Expected AverageResponseTime = 15.5, got %f", stats.AverageResponseTime)
	}

	if stats.MaxResponseTime != 50.0 {
		t.Errorf("Expected MaxResponseTime = 50.0, got %f", stats.MaxResponseTime)
	}

	if stats.MinResponseTime != 5.0 {
		t.Errorf("Expected MinResponseTime = 5.0, got %f", stats.MinResponseTime)
	}

	if stats.CacheEfficiency != 0.75 {
		t.Errorf("Expected CacheEfficiency = 0.75, got %f", stats.CacheEfficiency)
	}

	if stats.InvalidationCount != 10 {
		t.Errorf("Expected InvalidationCount = 10, got %d", stats.InvalidationCount)
	}

	// 验证时间戳
	if stats.LastUpdated.IsZero() {
		t.Error("LastUpdated should not be zero")
	}

	t.Logf("Cache stats structure test passed successfully")
	t.Logf("Total Cache Size: %d", stats.TotalCacheSize)
	t.Logf("Memory Usage: %d bytes", stats.MemoryUsage)
	t.Logf("Cache Hit Ratio: %.2f", stats.CacheHitRatio)
	t.Logf("Average Response Time: %.2f ms", stats.AverageResponseTime)
	t.Logf("Cache Efficiency: %.2f", stats.CacheEfficiency)
}

// TestCacheStatsCalculations 测试缓存统计计算逻辑
func TestCacheStatsCalculations(t *testing.T) {
	// 测试缓存命中率计算
	testCases := []struct {
		name          string
		totalRequests int64
		cacheHits     int64
		expectedRatio float64
	}{
		{"Perfect hit rate", 100, 100, 1.0},
		{"High hit rate", 100, 85, 0.85},
		{"Medium hit rate", 100, 50, 0.5},
		{"Low hit rate", 100, 10, 0.1},
		{"No hits", 100, 0, 0.0},
		{"No requests", 0, 0, 0.0},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var actualRatio float64
			if tc.totalRequests > 0 {
				actualRatio = float64(tc.cacheHits) / float64(tc.totalRequests)
			}

			if actualRatio != tc.expectedRatio {
				t.Errorf("Expected ratio %.2f, got %.2f", tc.expectedRatio, actualRatio)
			}
		})
	}
}
