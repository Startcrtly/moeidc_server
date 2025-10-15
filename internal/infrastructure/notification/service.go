package notification

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// Service 通知服务实现
type Service struct {
	senders     map[string]NotificationSender
	middlewares []NotificationMiddleware
	filters     []NotificationFilter
	templates   map[string]NotificationTemplate
	mu          sync.RWMutex
}

// NewService 创建通知服务
func NewService() *Service {
	return &Service{
		senders:   make(map[string]NotificationSender),
		templates: make(map[string]NotificationTemplate),
	}
}

// RegisterSender 注册通知发送器
func (s *Service) RegisterSender(senderType string, sender NotificationSender) error {
	if senderType == "" {
		return fmt.Errorf("sender type cannot be empty")
	}
	if sender == nil {
		return fmt.Errorf("sender cannot be nil")
	}
	
	s.mu.Lock()
	defer s.mu.Unlock()
	
	s.senders[senderType] = sender
	return nil
}

// UnregisterSender 移除通知发送器
func (s *Service) UnregisterSender(senderType string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	
	if _, exists := s.senders[senderType]; !exists {
		return fmt.Errorf("sender type %s not found", senderType)
	}
	
	delete(s.senders, senderType)
	return nil
}

// SendTo 发送通知到指定类型的发送器
func (s *Service) SendTo(ctx context.Context, senderType string, notification *Notification) error {
	s.mu.RLock()
	sender, exists := s.senders[senderType]
	s.mu.RUnlock()
	
	if !exists {
		return fmt.Errorf("sender type %s not found", senderType)
	}
	
	// 应用过滤器
	if !s.shouldSend(notification) {
		return nil
	}
	
	// 应用中间件
	return s.applyMiddlewares(ctx, notification, func(ctx context.Context, n *Notification) error {
		return sender.Send(ctx, n)
	})
}

// SendToAll 发送通知到所有注册的发送器
func (s *Service) SendToAll(ctx context.Context, notification *Notification) error {
	s.mu.RLock()
	senders := make(map[string]NotificationSender)
	for k, v := range s.senders {
		senders[k] = v
	}
	s.mu.RUnlock()
	
	if len(senders) == 0 {
		return fmt.Errorf("no senders registered")
	}
	
	// 应用过滤器
	if !s.shouldSend(notification) {
		return nil
	}
	
	// 并发发送到所有发送器
	errChan := make(chan error, len(senders))
	var wg sync.WaitGroup
	
	for senderType, sender := range senders {
		wg.Add(1)
		go func(st string, sd NotificationSender) {
			defer wg.Done()
			
			err := s.applyMiddlewares(ctx, notification, func(ctx context.Context, n *Notification) error {
				return sd.Send(ctx, n)
			})
			
			if err != nil {
				errChan <- fmt.Errorf("sender %s failed: %w", st, err)
			}
		}(senderType, sender)
	}
	
	wg.Wait()
	close(errChan)
	
	// 收集错误
	var errors []error
	for err := range errChan {
		errors = append(errors, err)
	}
	
	if len(errors) > 0 {
		return fmt.Errorf("some senders failed: %v", errors)
	}
	
	return nil
}

// SendBatch 批量发送通知
func (s *Service) SendBatch(ctx context.Context, senderTypes []string, notifications []*Notification) error {
	if len(senderTypes) == 0 {
		return fmt.Errorf("no sender types specified")
	}
	if len(notifications) == 0 {
		return fmt.Errorf("no notifications to send")
	}
	
	s.mu.RLock()
	selectedSenders := make(map[string]NotificationSender)
	for _, senderType := range senderTypes {
		if sender, exists := s.senders[senderType]; exists {
			selectedSenders[senderType] = sender
		}
	}
	s.mu.RUnlock()
	
	if len(selectedSenders) == 0 {
		return fmt.Errorf("no valid senders found")
	}
	
	// 并发发送
	errChan := make(chan error, len(selectedSenders)*len(notifications))
	var wg sync.WaitGroup
	
	for senderType, sender := range selectedSenders {
		for _, notification := range notifications {
			// 应用过滤器
			if !s.shouldSend(notification) {
				continue
			}
			
			wg.Add(1)
			go func(st string, sd NotificationSender, n *Notification) {
				defer wg.Done()
				
				err := s.applyMiddlewares(ctx, n, func(ctx context.Context, notification *Notification) error {
					return sd.Send(ctx, notification)
				})
				
				if err != nil {
					errChan <- fmt.Errorf("sender %s failed for notification: %w", st, err)
				}
			}(senderType, sender, notification)
		}
	}
	
	wg.Wait()
	close(errChan)
	
	// 收集错误
	var errors []error
	for err := range errChan {
		errors = append(errors, err)
	}
	
	if len(errors) > 0 {
		return fmt.Errorf("batch send failed: %v", errors)
	}
	
	return nil
}

// GetRegisteredSenders 获取已注册的发送器类型列表
func (s *Service) GetRegisteredSenders() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	
	senderTypes := make([]string, 0, len(s.senders))
	for senderType := range s.senders {
		senderTypes = append(senderTypes, senderType)
	}
	
	return senderTypes
}

// AddMiddleware 添加中间件
func (s *Service) AddMiddleware(middleware NotificationMiddleware) {
	s.mu.Lock()
	defer s.mu.Unlock()
	
	s.middlewares = append(s.middlewares, middleware)
}

// AddFilter 添加过滤器
func (s *Service) AddFilter(filter NotificationFilter) {
	s.mu.Lock()
	defer s.mu.Unlock()
	
	s.filters = append(s.filters, filter)
}

// RegisterTemplate 注册通知模板
func (s *Service) RegisterTemplate(name string, template NotificationTemplate) error {
	if name == "" {
		return fmt.Errorf("template name cannot be empty")
	}
	if template == nil {
		return fmt.Errorf("template cannot be nil")
	}
	
	s.mu.Lock()
	defer s.mu.Unlock()
	
	s.templates[name] = template
	return nil
}

// RenderTemplate 渲染模板
func (s *Service) RenderTemplate(templateName string, data interface{}) (*Notification, error) {
	s.mu.RLock()
	template, exists := s.templates[templateName]
	s.mu.RUnlock()
	
	if !exists {
		return nil, fmt.Errorf("template %s not found", templateName)
	}
	
	return template.Render(data)
}

// shouldSend 检查是否应该发送通知
func (s *Service) shouldSend(notification *Notification) bool {
	for _, filter := range s.filters {
		if !filter.ShouldSend(notification) {
			return false
		}
	}
	return true
}

// applyMiddlewares 应用中间件
func (s *Service) applyMiddlewares(ctx context.Context, notification *Notification, next func(context.Context, *Notification) error) error {
	if len(s.middlewares) == 0 {
		return next(ctx, notification)
	}
	
	// 构建中间件链
	handler := next
	for i := len(s.middlewares) - 1; i >= 0; i-- {
		middleware := s.middlewares[i]
		currentHandler := handler
		handler = func(ctx context.Context, n *Notification) error {
			return middleware.Process(ctx, n, currentHandler)
		}
	}
	
	return handler(ctx, notification)
}

// CreateNotification 创建通知的便捷方法
func CreateNotification(level NotificationLevel, title, message string) *Notification {
	return &Notification{
		Level:     level,
		Title:     title,
		Message:   message,
		Timestamp: time.Now(),
		Metadata:  make(map[string]interface{}),
	}
}

// CreateNotificationWithSource 创建带来源的通知
func CreateNotificationWithSource(level NotificationLevel, title, message, source string) *Notification {
	return &Notification{
		Level:     level,
		Title:     title,
		Message:   message,
		Source:    source,
		Timestamp: time.Now(),
		Metadata:  make(map[string]interface{}),
	}
}