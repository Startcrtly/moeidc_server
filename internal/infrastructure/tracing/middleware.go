package tracing

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

// TracingMiddleware 追踪中间件配置
type TracingMiddleware struct {
	serviceName    string
	contextManager *ContextManager
	spanHelper     *SpanHelper
	propagator     propagation.TextMapPropagator
}

// NewTracingMiddleware 创建追踪中间件
func NewTracingMiddleware(serviceName string) *TracingMiddleware {
	return &TracingMiddleware{
		serviceName:    serviceName,
		contextManager: NewContextManager(),
		spanHelper:     NewSpanHelper(),
		propagator:     otel.GetTextMapPropagator(),
	}
}

// GinMiddleware 返回Gin中间件函数
func (tm *TracingMiddleware) GinMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		// 从HTTP头部提取追踪上下文
		ctx := tm.propagator.Extract(c.Request.Context(), propagation.HeaderCarrier(c.Request.Header))
		
		// 从HTTP头部提取自定义上下文信息
		ctx = tm.contextManager.ExtractFromHTTPHeaders(ctx, c.Request.Header)
		
		// 开始新的span
		spanName := c.Request.Method + " " + c.FullPath()
		if spanName == " " {
			spanName = c.Request.Method + " " + c.Request.URL.Path
		}
		
		ctx, span := tm.spanHelper.StartSpanWithContext(
			ctx,
			tm.serviceName,
			spanName,
			trace.WithSpanKind(trace.SpanKindServer),
			trace.WithAttributes(
				attribute.String("http.method", c.Request.Method),
				attribute.String("http.url", c.Request.URL.String()),
				attribute.String("http.scheme", c.Request.URL.Scheme),
				attribute.String("http.host", c.Request.Host),
				attribute.String("http.target", c.Request.URL.Path),
				attribute.String("http.user_agent", c.Request.UserAgent()),
				attribute.String("http.remote_addr", c.ClientIP()),
			),
		)
		defer span.End()
		
		// 将上下文设置到Gin上下文中
		c.Request = c.Request.WithContext(ctx)
		
		// 记录请求开始时间
		start := time.Now()
		
		// 处理请求
		c.Next()
		
		// 记录响应信息
		duration := time.Since(start)
		statusCode := c.Writer.Status()
		
		// 设置span属性
		span.SetAttributes(
			attribute.Int("http.status_code", statusCode),
			attribute.Int64("http.request_content_length", c.Request.ContentLength),
			attribute.Int("http.response_content_length", c.Writer.Size()),
			attribute.Float64("http.duration_ms", float64(duration.Nanoseconds())/1e6),
		)
		
		// 设置span状态
		if statusCode >= 400 {
			span.SetStatus(codes.Error, http.StatusText(statusCode))
		} else {
			span.SetStatus(codes.Ok, "")
		}
		
		// 如果有错误，记录错误信息
		if len(c.Errors) > 0 {
			for _, err := range c.Errors {
				tm.spanHelper.RecordError(span, err.Err)
			}
		}
		
		// 将追踪信息注入到响应头部
		tm.contextManager.InjectToHTTPHeaders(ctx, c.Writer.Header())
	}
}

// HTTPMiddleware 返回标准HTTP中间件函数
func (tm *TracingMiddleware) HTTPMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 从HTTP头部提取追踪上下文
		ctx := tm.propagator.Extract(r.Context(), propagation.HeaderCarrier(r.Header))
		
		// 从HTTP头部提取自定义上下文信息
		ctx = tm.contextManager.ExtractFromHTTPHeaders(ctx, r.Header)
		
		// 开始新的span
		spanName := r.Method + " " + r.URL.Path
		ctx, span := tm.spanHelper.StartSpanWithContext(
			ctx,
			tm.serviceName,
			spanName,
			trace.WithSpanKind(trace.SpanKindServer),
			trace.WithAttributes(
				attribute.String("http.method", r.Method),
				attribute.String("http.url", r.URL.String()),
				attribute.String("http.scheme", r.URL.Scheme),
				attribute.String("http.host", r.Host),
				attribute.String("http.target", r.URL.Path),
				attribute.String("http.user_agent", r.UserAgent()),
				attribute.String("http.remote_addr", r.RemoteAddr),
			),
		)
		defer span.End()
		
		// 创建响应写入器包装器
		wrapper := &responseWriterWrapper{
			ResponseWriter: w,
			statusCode:     200,
		}
		
		// 记录请求开始时间
		start := time.Now()
		
		// 处理请求
		next.ServeHTTP(wrapper, r.WithContext(ctx))
		
		// 记录响应信息
		duration := time.Since(start)
		
		// 设置span属性
		span.SetAttributes(
			attribute.Int("http.status_code", wrapper.statusCode),
			attribute.Int64("http.request_content_length", r.ContentLength),
			attribute.Int("http.response_content_length", wrapper.size),
			attribute.Float64("http.duration_ms", float64(duration.Nanoseconds())/1e6),
		)
		
		// 设置span状态
		if wrapper.statusCode >= 400 {
			span.SetStatus(codes.Error, http.StatusText(wrapper.statusCode))
		} else {
			span.SetStatus(codes.Ok, "")
		}
		
		// 将追踪信息注入到响应头部
		tm.contextManager.InjectToHTTPHeaders(ctx, w.Header())
	})
}

// responseWriterWrapper 响应写入器包装器
type responseWriterWrapper struct {
	http.ResponseWriter
	statusCode int
	size       int
}

// WriteHeader 写入状态码
func (w *responseWriterWrapper) WriteHeader(statusCode int) {
	w.statusCode = statusCode
	w.ResponseWriter.WriteHeader(statusCode)
}

// Write 写入响应体
func (w *responseWriterWrapper) Write(data []byte) (int, error) {
	size, err := w.ResponseWriter.Write(data)
	w.size += size
	return size, err
}

// DatabaseTracingWrapper 数据库追踪包装器
type DatabaseTracingWrapper struct {
	serviceName string
	spanHelper  *SpanHelper
}

// NewDatabaseTracingWrapper 创建数据库追踪包装器
func NewDatabaseTracingWrapper(serviceName string) *DatabaseTracingWrapper {
	return &DatabaseTracingWrapper{
		serviceName: serviceName,
		spanHelper:  NewSpanHelper(),
	}
}

// WrapQuery 包装数据库查询
func (dtw *DatabaseTracingWrapper) WrapQuery(ctx context.Context, operation, query string, args []interface{}) (context.Context, trace.Span) {
	spanName := "db." + operation
	
	ctx, span := dtw.spanHelper.StartSpanWithContext(
		ctx,
		dtw.serviceName+".db",
		spanName,
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "postgresql"), // 可以根据实际数据库类型调整
			attribute.String("db.operation", operation),
			attribute.String("db.statement", query),
		),
	)
	
	return ctx, span
}

// RecordQueryResult 记录查询结果
func (dtw *DatabaseTracingWrapper) RecordQueryResult(span trace.Span, err error, rowsAffected int64) {
	if err != nil {
		dtw.spanHelper.RecordError(span, err)
	} else {
		span.SetStatus(codes.Ok, "")
		if rowsAffected >= 0 {
			span.SetAttributes(attribute.Int64("db.rows_affected", rowsAffected))
		}
	}
}

// CacheTracingWrapper 缓存追踪包装器
type CacheTracingWrapper struct {
	serviceName string
	spanHelper  *SpanHelper
}

// NewCacheTracingWrapper 创建缓存追踪包装器
func NewCacheTracingWrapper(serviceName string) *CacheTracingWrapper {
	return &CacheTracingWrapper{
		serviceName: serviceName,
		spanHelper:  NewSpanHelper(),
	}
}

// WrapCacheOperation 包装缓存操作
func (ctw *CacheTracingWrapper) WrapCacheOperation(ctx context.Context, operation, key string) (context.Context, trace.Span) {
	spanName := "cache." + operation
	
	ctx, span := ctw.spanHelper.StartSpanWithContext(
		ctx,
		ctw.serviceName+".cache",
		spanName,
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("cache.system", "redis"), // 可以根据实际缓存系统调整
			attribute.String("cache.operation", operation),
			attribute.String("cache.key", key),
		),
	)
	
	return ctx, span
}

// RecordCacheResult 记录缓存结果
func (ctw *CacheTracingWrapper) RecordCacheResult(span trace.Span, hit bool, err error) {
	if err != nil {
		ctw.spanHelper.RecordError(span, err)
	} else {
		span.SetStatus(codes.Ok, "")
		span.SetAttributes(attribute.Bool("cache.hit", hit))
	}
}

// BusinessTracingWrapper 业务逻辑追踪包装器
type BusinessTracingWrapper struct {
	serviceName string
	spanHelper  *SpanHelper
}

// NewBusinessTracingWrapper 创建业务逻辑追踪包装器
func NewBusinessTracingWrapper(serviceName string) *BusinessTracingWrapper {
	return &BusinessTracingWrapper{
		serviceName: serviceName,
		spanHelper:  NewSpanHelper(),
	}
}

// WrapBusinessOperation 包装业务操作
func (btw *BusinessTracingWrapper) WrapBusinessOperation(ctx context.Context, operation string, attributes ...attribute.KeyValue) (context.Context, trace.Span) {
	spanName := "business." + operation
	
	defaultAttrs := []attribute.KeyValue{
		attribute.String("business.operation", operation),
	}
	defaultAttrs = append(defaultAttrs, attributes...)
	
	ctx, span := btw.spanHelper.StartSpanWithContext(
		ctx,
		btw.serviceName+".business",
		spanName,
		trace.WithSpanKind(trace.SpanKindInternal),
		trace.WithAttributes(defaultAttrs...),
	)
	
	return ctx, span
}

// RecordBusinessResult 记录业务操作结果
func (btw *BusinessTracingWrapper) RecordBusinessResult(span trace.Span, success bool, err error, attributes ...attribute.KeyValue) {
	span.SetAttributes(attribute.Bool("business.success", success))
	
	if len(attributes) > 0 {
		span.SetAttributes(attributes...)
	}
	
	if err != nil {
		btw.spanHelper.RecordError(span, err)
	} else {
		span.SetStatus(codes.Ok, "")
	}
}

// 全局中间件实例
var (
	globalTracingMiddleware      *TracingMiddleware
	globalDatabaseWrapper        *DatabaseTracingWrapper
	globalCacheWrapper           *CacheTracingWrapper
	globalBusinessWrapper        *BusinessTracingWrapper
)

// InitGlobalMiddleware 初始化全局中间件
func InitGlobalMiddleware(serviceName string) {
	globalTracingMiddleware = NewTracingMiddleware(serviceName)
	globalDatabaseWrapper = NewDatabaseTracingWrapper(serviceName)
	globalCacheWrapper = NewCacheTracingWrapper(serviceName)
	globalBusinessWrapper = NewBusinessTracingWrapper(serviceName)
}

// GetGlobalTracingMiddleware 获取全局追踪中间件
func GetGlobalTracingMiddleware() *TracingMiddleware {
	return globalTracingMiddleware
}

// GetGlobalDatabaseWrapper 获取全局数据库包装器
func GetGlobalDatabaseWrapper() *DatabaseTracingWrapper {
	return globalDatabaseWrapper
}

// GetGlobalCacheWrapper 获取全局缓存包装器
func GetGlobalCacheWrapper() *CacheTracingWrapper {
	return globalCacheWrapper
}

// GetGlobalBusinessWrapper 获取全局业务包装器
func GetGlobalBusinessWrapper() *BusinessTracingWrapper {
	return globalBusinessWrapper
}