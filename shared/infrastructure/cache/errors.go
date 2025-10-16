package cache

import "errors"

var (
	// ErrCacheKeyNotFound 缓存键未找到
	ErrCacheKeyNotFound = errors.New("cache key not found")
	
	// ErrCacheKeyExpired 缓存键已过期
	ErrCacheKeyExpired = errors.New("cache key expired")
	
	// ErrCacheConnectionFailed 缓存连接失败
	ErrCacheConnectionFailed = errors.New("cache connection failed")
	
	// ErrCacheOperationTimeout 缓存操作超时
	ErrCacheOperationTimeout = errors.New("cache operation timeout")
	
	// ErrCacheInvalidValue 无效的缓存值
	ErrCacheInvalidValue = errors.New("invalid cache value")
)