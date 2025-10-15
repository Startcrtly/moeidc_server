package cache

import (
	"context"
	"crypto/tls"
	"fmt"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

// DragonflyConfig DragonflyDB配置
type DragonflyConfig struct {
	Host            string        `json:"host" yaml:"host"`
	Port            int           `json:"port" yaml:"port"`
	Password        string        `json:"password" yaml:"password"`
	Database        int           `json:"database" yaml:"database"`
	PoolSize        int           `json:"pool_size" yaml:"pool_size"`
	MinIdleConns    int           `json:"min_idle_conns" yaml:"min_idle_conns"`
	MaxConnAge      time.Duration `json:"max_conn_age" yaml:"max_conn_age"`
	PoolTimeout     time.Duration `json:"pool_timeout" yaml:"pool_timeout"`
	IdleTimeout     time.Duration `json:"idle_timeout" yaml:"idle_timeout"`
	IdleCheckFreq   time.Duration `json:"idle_check_freq" yaml:"idle_check_freq"`
	ReadTimeout     time.Duration `json:"read_timeout" yaml:"read_timeout"`
	WriteTimeout    time.Duration `json:"write_timeout" yaml:"write_timeout"`
	DialTimeout     time.Duration `json:"dial_timeout" yaml:"dial_timeout"`
	MaxRetries      int           `json:"max_retries" yaml:"max_retries"`
	MinRetryBackoff time.Duration `json:"min_retry_backoff" yaml:"min_retry_backoff"`
	MaxRetryBackoff time.Duration `json:"max_retry_backoff" yaml:"max_retry_backoff"`
	EnableTLS       bool          `json:"enable_tls" yaml:"enable_tls"`
	TLSSkipVerify   bool          `json:"tls_skip_verify" yaml:"tls_skip_verify"`
}

// DefaultDragonflyConfig 默认DragonflyDB配置
func DefaultDragonflyConfig() DragonflyConfig {
	return DragonflyConfig{
		Host:            "localhost",
		Port:            6379,
		Password:        "",
		Database:        0,
		PoolSize:        10,
		MinIdleConns:    2,
		MaxConnAge:      30 * time.Minute,
		PoolTimeout:     4 * time.Second,
		IdleTimeout:     5 * time.Minute,
		IdleCheckFreq:   1 * time.Minute,
		ReadTimeout:     3 * time.Second,
		WriteTimeout:    3 * time.Second,
		DialTimeout:     5 * time.Second,
		MaxRetries:      3,
		MinRetryBackoff: 8 * time.Millisecond,
		MaxRetryBackoff: 512 * time.Millisecond,
		EnableTLS:       false,
		TLSSkipVerify:   false,
	}
}

// Address 获取连接地址
func (c DragonflyConfig) Address() string {
	return fmt.Sprintf("%s:%d", c.Host, c.Port)
}

// ToRedisOptions 转换为Redis客户端选项
func (c DragonflyConfig) ToRedisOptions() *redis.Options {
	opts := &redis.Options{
		Addr:               c.Address(),
		Password:           c.Password,
		DB:                 c.Database,
		PoolSize:           c.PoolSize,
		MinIdleConns:       c.MinIdleConns,
		MaxConnAge:         c.MaxConnAge,
		PoolTimeout:        c.PoolTimeout,
		IdleTimeout:        c.IdleTimeout,
		IdleCheckFrequency: c.IdleCheckFreq,
		ReadTimeout:        c.ReadTimeout,
		WriteTimeout:       c.WriteTimeout,
		DialTimeout:        c.DialTimeout,
		MaxRetries:         c.MaxRetries,
		MinRetryBackoff:    c.MinRetryBackoff,
		MaxRetryBackoff:    c.MaxRetryBackoff,
	}

	// TLS配置
	if c.EnableTLS {
		opts.TLSConfig = &tls.Config{
			InsecureSkipVerify: c.TLSSkipVerify,
		}
	}

	return opts
}

// DragonflyClient DragonflyDB客户端
type DragonflyClient struct {
	config DragonflyConfig
	client *redis.Client
}

// NewDragonflyClient 创建DragonflyDB客户端
func NewDragonflyClient(config DragonflyConfig) *DragonflyClient {
	return &DragonflyClient{
		config: config,
	}
}

// Connect 连接到DragonflyDB
func (c *DragonflyClient) Connect() error {
	opts := c.config.ToRedisOptions()
	c.client = redis.NewClient(opts)

	// 测试连接
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := c.client.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("failed to connect to DragonflyDB: %w", err)
	}

	return nil
}

// GetClient 获取Redis客户端
func (c *DragonflyClient) GetClient() *redis.Client {
	return c.client
}

// Close 关闭连接
func (c *DragonflyClient) Close() error {
	if c.client != nil {
		return c.client.Close()
	}
	return nil
}

// Ping 测试连接
func (c *DragonflyClient) Ping() error {
	if c.client == nil {
		return fmt.Errorf("client not connected")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	return c.client.Ping(ctx).Err()
}

// GetStats 获取连接池统计信息
func (c *DragonflyClient) GetStats() map[string]interface{} {
	if c.client == nil {
		return map[string]interface{}{
			"connected": false,
		}
	}

	stats := c.client.PoolStats()
	return map[string]interface{}{
		"connected":    true,
		"hits":         stats.Hits,
		"misses":       stats.Misses,
		"timeouts":     stats.Timeouts,
		"total_conns":  stats.TotalConns,
		"idle_conns":   stats.IdleConns,
		"stale_conns":  stats.StaleConns,
	}
}

// HealthCheck 健康检查
func (c *DragonflyClient) HealthCheck() error {
	if err := c.Ping(); err != nil {
		return fmt.Errorf("ping failed: %w", err)
	}

	// 执行简单的读写测试
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	testKey := "health_check_test"
	testValue := "ok"

	// 写测试
	if err := c.client.Set(ctx, testKey, testValue, 10*time.Second).Err(); err != nil {
		return fmt.Errorf("write test failed: %w", err)
	}

	// 读测试
	result, err := c.client.Get(ctx, testKey).Result()
	if err != nil {
		return fmt.Errorf("read test failed: %w", err)
	}

	if result != testValue {
		return fmt.Errorf("read test returned unexpected value: %s", result)
	}

	// 清理测试键
	c.client.Del(ctx, testKey)

	return nil
}

// GetInfo 获取服务器信息
func (c *DragonflyClient) GetInfo() (map[string]interface{}, error) {
	if c.client == nil {
		return nil, fmt.Errorf("client not connected")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	info, err := c.client.Info(ctx).Result()
	if err != nil {
		return nil, fmt.Errorf("failed to get server info: %w", err)
	}

	// 解析INFO输出
	infoMap := make(map[string]interface{})
	lines := strings.Split(info, "\r\n")

	currentSection := ""
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			if strings.HasPrefix(line, "# ") {
				currentSection = strings.TrimPrefix(line, "# ")
			}
			continue
		}

		parts := strings.SplitN(line, ":", 2)
		if len(parts) == 2 {
			key := parts[0]
			if currentSection != "" {
				key = fmt.Sprintf("%s.%s", currentSection, key)
			}
			infoMap[key] = parts[1]
		}
	}

	return infoMap, nil
}