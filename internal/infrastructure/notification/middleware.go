package notification

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"
)

// LoggingMiddleware 日志中间件
type LoggingMiddleware struct {
	logger *log.Logger
}

// NewLoggingMiddleware 创建日志中间件
func NewLoggingMiddleware(logger *log.Logger) *LoggingMiddleware {
	if logger == nil {
		logger = log.Default()
	}
	return &LoggingMiddleware{logger: logger}
}

// Process 处理通知并记录日志
func (m *LoggingMiddleware) Process(ctx context.Context, notification *Notification, next func(context.Context, *Notification) error) error {
	start := time.Now()
	
	m.logger.Printf("Sending notification: Level=%s, Title=%s, Source=%s", 
		notification.Level.String(), notification.Title, notification.Source)
	
	err := next(ctx, notification)
	
	duration := time.Since(start)
	if err != nil {
		m.logger.Printf("Notification failed: %v (took %v)", err, duration)
	} else {
		m.logger.Printf("Notification sent successfully (took %v)", duration)
	}
	
	return err
}

// RetryMiddleware 重试中间件
type RetryMiddleware struct {
	maxRetries int
	delay      time.Duration
}

// NewRetryMiddleware 创建重试中间件
func NewRetryMiddleware(maxRetries int, delay time.Duration) *RetryMiddleware {
	return &RetryMiddleware{
		maxRetries: maxRetries,
		delay:      delay,
	}
}

// Process 处理通知并在失败时重试
func (m *RetryMiddleware) Process(ctx context.Context, notification *Notification, next func(context.Context, *Notification) error) error {
	var lastErr error
	
	for i := 0; i <= m.maxRetries; i++ {
		if i > 0 {
			// 等待重试延迟
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(m.delay):
			}
		}
		
		err := next(ctx, notification)
		if err == nil {
			return nil
		}
		
		lastErr = err
		
		// 如果是上下文取消，不重试
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	
	return fmt.Errorf("notification failed after %d retries: %w", m.maxRetries, lastErr)
}

// RateLimitMiddleware 限流中间件
type RateLimitMiddleware struct {
	tokens   chan struct{}
	interval time.Duration
}

// NewRateLimitMiddleware 创建限流中间件
func NewRateLimitMiddleware(maxConcurrent int, interval time.Duration) *RateLimitMiddleware {
	middleware := &RateLimitMiddleware{
		tokens:   make(chan struct{}, maxConcurrent),
		interval: interval,
	}
	
	// 初始化令牌
	for i := 0; i < maxConcurrent; i++ {
		middleware.tokens <- struct{}{}
	}
	
	// 定期补充令牌
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		
		for range ticker.C {
			select {
			case middleware.tokens <- struct{}{}:
			default:
				// 令牌桶已满
			}
		}
	}()
	
	return middleware
}

// Process 处理通知并应用限流
func (m *RateLimitMiddleware) Process(ctx context.Context, notification *Notification, next func(context.Context, *Notification) error) error {
	// 获取令牌
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-m.tokens:
		// 获得令牌，继续处理
	}
	
	return next(ctx, notification)
}

// LevelFilter 级别过滤器
type LevelFilter struct {
	minLevel NotificationLevel
}

// NewLevelFilter 创建级别过滤器
func NewLevelFilter(minLevel NotificationLevel) *LevelFilter {
	return &LevelFilter{minLevel: minLevel}
}

// ShouldSend 检查是否应该发送通知
func (f *LevelFilter) ShouldSend(notification *Notification) bool {
	return notification.Level >= f.minLevel
}

// SourceFilter 来源过滤器
type SourceFilter struct {
	allowedSources []string
	blockedSources []string
}

// NewSourceFilter 创建来源过滤器
func NewSourceFilter(allowedSources, blockedSources []string) *SourceFilter {
	return &SourceFilter{
		allowedSources: allowedSources,
		blockedSources: blockedSources,
	}
}

// ShouldSend 检查是否应该发送通知
func (f *SourceFilter) ShouldSend(notification *Notification) bool {
	// 检查是否在阻止列表中
	for _, blocked := range f.blockedSources {
		if notification.Source == blocked {
			return false
		}
	}
	
	// 如果有允许列表，检查是否在其中
	if len(f.allowedSources) > 0 {
		for _, allowed := range f.allowedSources {
			if notification.Source == allowed {
				return true
			}
		}
		return false
	}
	
	return true
}

// KeywordFilter 关键词过滤器
type KeywordFilter struct {
	blockedKeywords []string
	caseSensitive   bool
}

// NewKeywordFilter 创建关键词过滤器
func NewKeywordFilter(blockedKeywords []string, caseSensitive bool) *KeywordFilter {
	return &KeywordFilter{
		blockedKeywords: blockedKeywords,
		caseSensitive:   caseSensitive,
	}
}

// ShouldSend 检查是否应该发送通知
func (f *KeywordFilter) ShouldSend(notification *Notification) bool {
	content := notification.Title + " " + notification.Message
	
	if !f.caseSensitive {
		content = strings.ToLower(content)
	}
	
	for _, keyword := range f.blockedKeywords {
		checkKeyword := keyword
		if !f.caseSensitive {
			checkKeyword = strings.ToLower(keyword)
		}
		
		if strings.Contains(content, checkKeyword) {
			return false
		}
	}
	
	return true
}

// TimeWindowFilter 时间窗口过滤器（防止重复通知）
type TimeWindowFilter struct {
	window        time.Duration
	lastSent      map[string]time.Time
	keyGenerator  func(*Notification) string
}

// NewTimeWindowFilter 创建时间窗口过滤器
func NewTimeWindowFilter(window time.Duration, keyGenerator func(*Notification) string) *TimeWindowFilter {
	if keyGenerator == nil {
		keyGenerator = func(n *Notification) string {
			return fmt.Sprintf("%s:%s", n.Source, n.Title)
		}
	}
	
	return &TimeWindowFilter{
		window:       window,
		lastSent:     make(map[string]time.Time),
		keyGenerator: keyGenerator,
	}
}

// ShouldSend 检查是否应该发送通知
func (f *TimeWindowFilter) ShouldSend(notification *Notification) bool {
	key := f.keyGenerator(notification)
	now := time.Now()
	
	if lastTime, exists := f.lastSent[key]; exists {
		if now.Sub(lastTime) < f.window {
			return false
		}
	}
	
	f.lastSent[key] = now
	return true
}