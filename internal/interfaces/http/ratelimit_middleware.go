package http

import (
	"fmt"
	"net/http"
	"sync"
	"time"

	"moeserver/internal/infrastructure/logging"

	"github.com/gin-gonic/gin"
)

// RateLimitConfig 限流配置
type RateLimitConfig struct {
	RequestsPerMinute int                       // 每分钟允许的请求数
	BurstSize         int                       // 突发请求大小
	WindowSize        time.Duration             // 时间窗口大小
	KeyGenerator      func(*gin.Context) string // 键生成器
}

// DefaultRateLimitConfig 默认限流配置
func DefaultRateLimitConfig() *RateLimitConfig {
	return &RateLimitConfig{
		RequestsPerMinute: 60,
		BurstSize:         10,
		WindowSize:        time.Minute,
		KeyGenerator: func(c *gin.Context) string {
			// 默认使用客户端IP作为限流键
			return c.ClientIP()
		},
	}
}

// ClientInfo 客户端信息
type ClientInfo struct {
	RequestCount int       // 请求计数
	LastRequest  time.Time // 最后请求时间
	WindowStart  time.Time // 窗口开始时间
}

// RateLimitMiddleware 限流中间件
type RateLimitMiddleware struct {
	config    *RateLimitConfig
	clients   map[string]*ClientInfo
	mutex     sync.RWMutex
	logger    logging.Logger
	formatter *ResponseFormatter

	// 清理过期客户端的定时器
	cleanupTicker *time.Ticker
	stopCleanup   chan bool
}

// NewRateLimitMiddleware 创建限流中间件
func NewRateLimitMiddleware(config *RateLimitConfig, logger logging.Logger) *RateLimitMiddleware {
	if config == nil {
		config = DefaultRateLimitConfig()
	}

	middleware := &RateLimitMiddleware{
		config:      config,
		clients:     make(map[string]*ClientInfo),
		logger:      logger,
		formatter:   NewResponseFormatter(),
		stopCleanup: make(chan bool),
	}

	// 启动清理过期客户端的协程
	middleware.startCleanup()

	return middleware
}

// Handler 限流处理器
func (m *RateLimitMiddleware) Handler() gin.HandlerFunc {
	return func(c *gin.Context) {
		key := m.config.KeyGenerator(c)

		if !m.isAllowed(key) {
			m.logger.Warn("Rate limit exceeded",
				logging.NewField("key", key),
				logging.NewField("path", c.Request.URL.Path),
				logging.NewField("method", c.Request.Method))

			// 设置限流相关的响应头
			c.Header("X-RateLimit-Limit", fmt.Sprintf("%d", m.config.RequestsPerMinute))
			c.Header("X-RateLimit-Remaining", "0")
			c.Header("X-RateLimit-Reset", fmt.Sprintf("%d", time.Now().Add(m.config.WindowSize).Unix()))

			m.formatter.Error(c, http.StatusTooManyRequests,
				fmt.Errorf("rate limit exceeded"), "请求过于频繁，请稍后再试")
			c.Abort()
			return
		}

		// 设置限流相关的响应头
		remaining := m.getRemainingRequests(key)
		c.Header("X-RateLimit-Limit", fmt.Sprintf("%d", m.config.RequestsPerMinute))
		c.Header("X-RateLimit-Remaining", fmt.Sprintf("%d", remaining))
		c.Header("X-RateLimit-Reset", fmt.Sprintf("%d", time.Now().Add(m.config.WindowSize).Unix()))

		c.Next()
	}
}

// isAllowed 检查是否允许请求
func (m *RateLimitMiddleware) isAllowed(key string) bool {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	now := time.Now()
	client, exists := m.clients[key]

	if !exists {
		// 新客户端
		m.clients[key] = &ClientInfo{
			RequestCount: 1,
			LastRequest:  now,
			WindowStart:  now,
		}
		return true
	}

	// 检查是否需要重置窗口
	if now.Sub(client.WindowStart) >= m.config.WindowSize {
		client.RequestCount = 1
		client.WindowStart = now
		client.LastRequest = now
		return true
	}

	// 检查是否超过限制
	if client.RequestCount >= m.config.RequestsPerMinute {
		return false
	}

	// 更新计数
	client.RequestCount++
	client.LastRequest = now

	return true
}

// getRemainingRequests 获取剩余请求数
func (m *RateLimitMiddleware) getRemainingRequests(key string) int {
	m.mutex.RLock()
	defer m.mutex.RUnlock()

	client, exists := m.clients[key]
	if !exists {
		return m.config.RequestsPerMinute
	}

	now := time.Now()

	// 如果窗口已过期，返回完整限制
	if now.Sub(client.WindowStart) >= m.config.WindowSize {
		return m.config.RequestsPerMinute
	}

	remaining := m.config.RequestsPerMinute - client.RequestCount
	if remaining < 0 {
		remaining = 0
	}

	return remaining
}

// startCleanup 启动清理过期客户端的协程
func (m *RateLimitMiddleware) startCleanup() {
	m.cleanupTicker = time.NewTicker(5 * time.Minute) // 每5分钟清理一次

	go func() {
		for {
			select {
			case <-m.cleanupTicker.C:
				m.cleanupExpiredClients()
			case <-m.stopCleanup:
				return
			}
		}
	}()
}

// cleanupExpiredClients 清理过期客户端
func (m *RateLimitMiddleware) cleanupExpiredClients() {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	now := time.Now()
	expiredKeys := make([]string, 0)

	// 找出过期的客户端（超过窗口大小且没有新请求）
	for key, client := range m.clients {
		if now.Sub(client.LastRequest) > m.config.WindowSize*2 {
			expiredKeys = append(expiredKeys, key)
		}
	}

	// 删除过期的客户端
	for _, key := range expiredKeys {
		delete(m.clients, key)
	}
}

// Close 关闭限流中间件
func (m *RateLimitMiddleware) Close() {
	if m.cleanupTicker != nil {
		m.cleanupTicker.Stop()
	}

	select {
	case m.stopCleanup <- true:
	default:
	}

	m.mutex.Lock()
	m.clients = make(map[string]*ClientInfo)
	m.mutex.Unlock()
}
