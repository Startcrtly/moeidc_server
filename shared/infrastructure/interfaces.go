package infrastructure

import (
	"context"
	"moeserver/shared/infrastructure/logging"
	"time"
)

// Config 配置接口
type Config interface {
	GetString(key string) string
	GetInt(key string) int
	GetBool(key string) bool
	GetDuration(key string) time.Duration
	GetFloat64(key string) float64
	GetStringSlice(key string) []string
	Set(key string, value interface{})
	IsSet(key string) bool
}

// DomainService 领域服务接口
type DomainService interface {
	// 领域服务的基础方法
}

// ApplicationService 应用服务接口
type ApplicationService interface {
	// 应用服务的基础方法
}

// Cache 缓存接口
type Cache interface {
	Get(ctx context.Context, key string) (interface{}, error)
	Set(ctx context.Context, key string, value interface{}, ttl time.Duration) error
	Delete(ctx context.Context, key string) error
	Exists(ctx context.Context, key string) (bool, error)
	Keys(ctx context.Context, pattern string) ([]string, error)
	Clear(ctx context.Context) error
}

// Field 日志字段类型
type Field = logging.Field
