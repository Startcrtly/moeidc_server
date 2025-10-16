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
	
	// ErrCacheL1Unavailable L1缓存不可用
	ErrCacheL1Unavailable = errors.New("L1 cache unavailable")
	
	// ErrCacheL2Unavailable L2缓存不可用
	ErrCacheL2Unavailable = errors.New("L2 cache unavailable")
	
	// ErrCacheSerializationFailed 缓存序列化失败
	ErrCacheSerializationFailed = errors.New("cache serialization failed")
	
	// ErrCacheDeserializationFailed 缓存反序列化失败
	ErrCacheDeserializationFailed = errors.New("cache deserialization failed")
)