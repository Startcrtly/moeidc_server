package tracing

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

// ContextKey 上下文键类型
type ContextKey string

const (
	// RequestIDKey 请求ID键
	RequestIDKey ContextKey = "request_id"
	// UserIDKey 用户ID键
	UserIDKey ContextKey = "user_id"
	// SessionIDKey 会话ID键
	SessionIDKey ContextKey = "session_id"
	// CorrelationIDKey 关联ID键
	CorrelationIDKey ContextKey = "correlation_id"
	// TenantIDKey 租户ID键
	TenantIDKey ContextKey = "tenant_id"
)

// HTTP头部常量
const (
	RequestIDHeader     = "X-Request-ID"
	CorrelationIDHeader = "X-Correlation-ID"
	TraceIDHeader       = "X-Trace-ID"
	SpanIDHeader        = "X-Span-ID"
	UserIDHeader        = "X-User-ID"
	SessionIDHeader     = "X-Session-ID"
	TenantIDHeader      = "X-Tenant-ID"
)

// RequestContext 请求上下文
type RequestContext struct {
	RequestID     string `json:"request_id"`
	CorrelationID string `json:"correlation_id"`
	TraceID       string `json:"trace_id"`
	SpanID        string `json:"span_id"`
	UserID        string `json:"user_id,omitempty"`
	SessionID     string `json:"session_id,omitempty"`
	TenantID      string `json:"tenant_id,omitempty"`
}

// ContextManager 上下文管理器
type ContextManager struct {
	generateRequestID     func() string
	generateCorrelationID func() string
}

// NewContextManager 创建上下文管理器
func NewContextManager() *ContextManager {
	return &ContextManager{
		generateRequestID:     generateID,
		generateCorrelationID: generateID,
	}
}

// WithRequestID 添加请求ID到上下文
func (cm *ContextManager) WithRequestID(ctx context.Context, requestID string) context.Context {
	if requestID == "" {
		requestID = cm.generateRequestID()
	}
	return context.WithValue(ctx, RequestIDKey, requestID)
}

// WithUserID 添加用户ID到上下文
func (cm *ContextManager) WithUserID(ctx context.Context, userID string) context.Context {
	return context.WithValue(ctx, UserIDKey, userID)
}

// WithSessionID 添加会话ID到上下文
func (cm *ContextManager) WithSessionID(ctx context.Context, sessionID string) context.Context {
	return context.WithValue(ctx, SessionIDKey, sessionID)
}

// WithCorrelationID 添加关联ID到上下文
func (cm *ContextManager) WithCorrelationID(ctx context.Context, correlationID string) context.Context {
	if correlationID == "" {
		correlationID = cm.generateCorrelationID()
	}
	return context.WithValue(ctx, CorrelationIDKey, correlationID)
}

// WithTenantID 添加租户ID到上下文
func (cm *ContextManager) WithTenantID(ctx context.Context, tenantID string) context.Context {
	return context.WithValue(ctx, TenantIDKey, tenantID)
}

// ExtractRequestContext 从上下文中提取请求上下文
func (cm *ContextManager) ExtractRequestContext(ctx context.Context) *RequestContext {
	reqCtx := &RequestContext{}
	
	if requestID, ok := ctx.Value(RequestIDKey).(string); ok {
		reqCtx.RequestID = requestID
	}
	
	if correlationID, ok := ctx.Value(CorrelationIDKey).(string); ok {
		reqCtx.CorrelationID = correlationID
	}
	
	if userID, ok := ctx.Value(UserIDKey).(string); ok {
		reqCtx.UserID = userID
	}
	
	if sessionID, ok := ctx.Value(SessionIDKey).(string); ok {
		reqCtx.SessionID = sessionID
	}
	
	if tenantID, ok := ctx.Value(TenantIDKey).(string); ok {
		reqCtx.TenantID = tenantID
	}
	
	// 提取追踪信息
	if span := trace.SpanFromContext(ctx); span.SpanContext().IsValid() {
		reqCtx.TraceID = span.SpanContext().TraceID().String()
		reqCtx.SpanID = span.SpanContext().SpanID().String()
	}
	
	return reqCtx
}

// InjectToHTTPHeaders 将上下文信息注入到HTTP头部
func (cm *ContextManager) InjectToHTTPHeaders(ctx context.Context, headers http.Header) {
	reqCtx := cm.ExtractRequestContext(ctx)
	
	if reqCtx.RequestID != "" {
		headers.Set(RequestIDHeader, reqCtx.RequestID)
	}
	
	if reqCtx.CorrelationID != "" {
		headers.Set(CorrelationIDHeader, reqCtx.CorrelationID)
	}
	
	if reqCtx.TraceID != "" {
		headers.Set(TraceIDHeader, reqCtx.TraceID)
	}
	
	if reqCtx.SpanID != "" {
		headers.Set(SpanIDHeader, reqCtx.SpanID)
	}
	
	if reqCtx.UserID != "" {
		headers.Set(UserIDHeader, reqCtx.UserID)
	}
	
	if reqCtx.SessionID != "" {
		headers.Set(SessionIDHeader, reqCtx.SessionID)
	}
	
	if reqCtx.TenantID != "" {
		headers.Set(TenantIDHeader, reqCtx.TenantID)
	}
}

// ExtractFromHTTPHeaders 从HTTP头部提取上下文信息
func (cm *ContextManager) ExtractFromHTTPHeaders(ctx context.Context, headers http.Header) context.Context {
	// 提取请求ID
	if requestID := headers.Get(RequestIDHeader); requestID != "" {
		ctx = cm.WithRequestID(ctx, requestID)
	} else {
		ctx = cm.WithRequestID(ctx, "")
	}
	
	// 提取关联ID
	if correlationID := headers.Get(CorrelationIDHeader); correlationID != "" {
		ctx = cm.WithCorrelationID(ctx, correlationID)
	}
	
	// 提取用户ID
	if userID := headers.Get(UserIDHeader); userID != "" {
		ctx = cm.WithUserID(ctx, userID)
	}
	
	// 提取会话ID
	if sessionID := headers.Get(SessionIDHeader); sessionID != "" {
		ctx = cm.WithSessionID(ctx, sessionID)
	}
	
	// 提取租户ID
	if tenantID := headers.Get(TenantIDHeader); tenantID != "" {
		ctx = cm.WithTenantID(ctx, tenantID)
	}
	
	return ctx
}

// AddSpanAttributes 添加span属性
func (cm *ContextManager) AddSpanAttributes(ctx context.Context, span trace.Span) {
	reqCtx := cm.ExtractRequestContext(ctx)
	
	attributes := []attribute.KeyValue{}
	
	if reqCtx.RequestID != "" {
		attributes = append(attributes, attribute.String("request.id", reqCtx.RequestID))
	}
	
	if reqCtx.CorrelationID != "" {
		attributes = append(attributes, attribute.String("correlation.id", reqCtx.CorrelationID))
	}
	
	if reqCtx.UserID != "" {
		attributes = append(attributes, attribute.String("user.id", reqCtx.UserID))
	}
	
	if reqCtx.SessionID != "" {
		attributes = append(attributes, attribute.String("session.id", reqCtx.SessionID))
	}
	
	if reqCtx.TenantID != "" {
		attributes = append(attributes, attribute.String("tenant.id", reqCtx.TenantID))
	}
	
	if len(attributes) > 0 {
		span.SetAttributes(attributes...)
	}
}

// generateID 生成唯一ID
func generateID() string {
	bytes := make([]byte, 16)
	if _, err := rand.Read(bytes); err != nil {
		// 如果随机数生成失败，使用时间戳作为后备
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(bytes)
}

// GetRequestID 从上下文获取请求ID
func GetRequestID(ctx context.Context) string {
	if requestID, ok := ctx.Value(RequestIDKey).(string); ok {
		return requestID
	}
	return ""
}

// GetUserID 从上下文获取用户ID
func GetUserID(ctx context.Context) string {
	if userID, ok := ctx.Value(UserIDKey).(string); ok {
		return userID
	}
	return ""
}

// GetSessionID 从上下文获取会话ID
func GetSessionID(ctx context.Context) string {
	if sessionID, ok := ctx.Value(SessionIDKey).(string); ok {
		return sessionID
	}
	return ""
}

// GetCorrelationID 从上下文获取关联ID
func GetCorrelationID(ctx context.Context) string {
	if correlationID, ok := ctx.Value(CorrelationIDKey).(string); ok {
		return correlationID
	}
	return ""
}

// GetTenantID 从上下文获取租户ID
func GetTenantID(ctx context.Context) string {
	if tenantID, ok := ctx.Value(TenantIDKey).(string); ok {
		return tenantID
	}
	return ""
}

// GetTraceID 从上下文获取追踪ID
func GetTraceID(ctx context.Context) string {
	if span := trace.SpanFromContext(ctx); span.SpanContext().IsValid() {
		return span.SpanContext().TraceID().String()
	}
	return ""
}

// GetSpanID 从上下文获取SpanID
func GetSpanID(ctx context.Context) string {
	if span := trace.SpanFromContext(ctx); span.SpanContext().IsValid() {
		return span.SpanContext().SpanID().String()
	}
	return ""
}

// SpanHelper Span辅助工具
type SpanHelper struct {
	contextManager *ContextManager
}

// NewSpanHelper 创建Span辅助工具
func NewSpanHelper() *SpanHelper {
	return &SpanHelper{
		contextManager: NewContextManager(),
	}
}

// StartSpanWithContext 开始带上下文的span
func (sh *SpanHelper) StartSpanWithContext(ctx context.Context, tracerName, spanName string, opts ...trace.SpanStartOption) (context.Context, trace.Span) {
	tracer := GetGlobalTracer(tracerName)
	ctx, span := tracer.Start(ctx, spanName, opts...)
	
	// 添加上下文属性到span
	sh.contextManager.AddSpanAttributes(ctx, span)
	
	return ctx, span
}

// AddEvent 添加事件到span
func (sh *SpanHelper) AddEvent(span trace.Span, name string, attributes ...attribute.KeyValue) {
	span.AddEvent(name, trace.WithAttributes(attributes...))
}

// RecordError 记录错误到span
func (sh *SpanHelper) RecordError(span trace.Span, err error, attributes ...attribute.KeyValue) {
	span.RecordError(err, trace.WithAttributes(attributes...))
	span.SetStatus(codes.Error, err.Error())
}

// SetSpanStatus 设置span状态
func (sh *SpanHelper) SetSpanStatus(span trace.Span, code codes.Code, description string) {
	span.SetStatus(code, description)
}

// 全局上下文管理器和span辅助工具
var (
	globalContextManager *ContextManager
	globalSpanHelper     *SpanHelper
)

func init() {
	globalContextManager = NewContextManager()
	globalSpanHelper = NewSpanHelper()
}

// GetGlobalContextManager 获取全局上下文管理器
func GetGlobalContextManager() *ContextManager {
	return globalContextManager
}

// GetGlobalSpanHelper 获取全局span辅助工具
func GetGlobalSpanHelper() *SpanHelper {
	return globalSpanHelper
}