package tracing

import (
	"context"
	"fmt"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.21.0"
	"go.opentelemetry.io/otel/trace"
)

// TracerConfig 追踪器配置
type TracerConfig struct {
	ServiceName    string  `yaml:"service_name" json:"service_name"`
	ServiceVersion string  `yaml:"service_version" json:"service_version"`
	Environment    string  `yaml:"environment" json:"environment"`
	Endpoint       string  `yaml:"endpoint" json:"endpoint" default:"http://localhost:4318/v1/traces"`
	SampleRate     float64 `yaml:"sample_rate" json:"sample_rate" default:"1.0"`
	Enabled        bool    `yaml:"enabled" json:"enabled" default:"true"`
	
	// 资源属性
	ResourceAttributes map[string]string `yaml:"resource_attributes" json:"resource_attributes"`
	
	// 批处理配置
	BatchTimeout       time.Duration `yaml:"batch_timeout" json:"batch_timeout" default:"5s"`
	ExportTimeout      time.Duration `yaml:"export_timeout" json:"export_timeout" default:"30s"`
	MaxExportBatchSize int           `yaml:"max_export_batch_size" json:"max_export_batch_size" default:"512"`
	MaxQueueSize       int           `yaml:"max_queue_size" json:"max_queue_size" default:"2048"`
}

// TracerProvider 追踪提供者
type TracerProvider struct {
	provider *sdktrace.TracerProvider
	config   *TracerConfig
}

// NewTracerProvider 创建追踪提供者
func NewTracerProvider(config *TracerConfig) (*TracerProvider, error) {
	if config == nil {
		return nil, fmt.Errorf("tracer config is required")
	}
	
	if !config.Enabled {
		// 返回一个无操作的提供者
		return &TracerProvider{
			provider: sdktrace.NewTracerProvider(),
			config:   config,
		}, nil
	}
	
	// 设置默认值
	if config.Endpoint == "" {
		config.Endpoint = "http://localhost:4318/v1/traces"
	}
	if config.SampleRate == 0 {
		config.SampleRate = 1.0
	}
	if config.BatchTimeout == 0 {
		config.BatchTimeout = 5 * time.Second
	}
	if config.ExportTimeout == 0 {
		config.ExportTimeout = 30 * time.Second
	}
	if config.MaxExportBatchSize == 0 {
		config.MaxExportBatchSize = 512
	}
	if config.MaxQueueSize == 0 {
		config.MaxQueueSize = 2048
	}
	
	// 创建资源
	res, err := createResource(config)
	if err != nil {
		return nil, fmt.Errorf("failed to create resource: %w", err)
	}
	
	// 创建导出器
	exporter, err := createExporter(config)
	if err != nil {
		return nil, fmt.Errorf("failed to create exporter: %w", err)
	}
	
	// 创建采样器
	sampler := createSampler(config.SampleRate)
	
	// 创建批处理器
	batcher := sdktrace.NewBatchSpanProcessor(
		exporter,
		sdktrace.WithBatchTimeout(config.BatchTimeout),
		sdktrace.WithExportTimeout(config.ExportTimeout),
		sdktrace.WithMaxExportBatchSize(config.MaxExportBatchSize),
		sdktrace.WithMaxQueueSize(config.MaxQueueSize),
	)
	
	// 创建追踪提供者
	provider := sdktrace.NewTracerProvider(
		sdktrace.WithResource(res),
		sdktrace.WithSampler(sampler),
		sdktrace.WithSpanProcessor(batcher),
	)
	
	return &TracerProvider{
		provider: provider,
		config:   config,
	}, nil
}

// createResource 创建资源
func createResource(config *TracerConfig) (*resource.Resource, error) {
	attributes := []attribute.KeyValue{
		semconv.ServiceName(config.ServiceName),
		semconv.ServiceVersion(config.ServiceVersion),
		semconv.DeploymentEnvironment(config.Environment),
	}
	
	// 添加自定义资源属性
	for key, value := range config.ResourceAttributes {
		attributes = append(attributes, attribute.String(key, value))
	}
	
	return resource.New(
		context.Background(),
		resource.WithAttributes(attributes...),
	)
}

// createExporter 创建导出器
func createExporter(config *TracerConfig) (sdktrace.SpanExporter, error) {
	return otlptracehttp.New(
		context.Background(),
		otlptracehttp.WithEndpoint(config.Endpoint),
		otlptracehttp.WithInsecure(), // 在生产环境中应该使用TLS
	)
}

// createSampler 创建采样器
func createSampler(sampleRate float64) sdktrace.Sampler {
	if sampleRate >= 1.0 {
		return sdktrace.AlwaysSample()
	}
	if sampleRate <= 0.0 {
		return sdktrace.NeverSample()
	}
	return sdktrace.TraceIDRatioBased(sampleRate)
}

// GetTracer 获取追踪器
func (tp *TracerProvider) GetTracer(name string, options ...trace.TracerOption) trace.Tracer {
	return tp.provider.Tracer(name, options...)
}

// Shutdown 关闭追踪提供者
func (tp *TracerProvider) Shutdown(ctx context.Context) error {
	return tp.provider.Shutdown(ctx)
}

// ForceFlush 强制刷新
func (tp *TracerProvider) ForceFlush(ctx context.Context) error {
	return tp.provider.ForceFlush(ctx)
}

// SetGlobal 设置为全局追踪提供者
func (tp *TracerProvider) SetGlobal() {
	otel.SetTracerProvider(tp.provider)
	
	// 设置传播器
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))
}

// TracingManager 追踪管理器
type TracingManager struct {
	provider *TracerProvider
	tracers  map[string]trace.Tracer
}

// NewTracingManager 创建追踪管理器
func NewTracingManager(config *TracerConfig) (*TracingManager, error) {
	provider, err := NewTracerProvider(config)
	if err != nil {
		return nil, fmt.Errorf("failed to create tracer provider: %w", err)
	}
	
	// 设置为全局提供者
	provider.SetGlobal()
	
	return &TracingManager{
		provider: provider,
		tracers:  make(map[string]trace.Tracer),
	}, nil
}

// GetTracer 获取命名追踪器
func (tm *TracingManager) GetTracer(name string) trace.Tracer {
	if tracer, exists := tm.tracers[name]; exists {
		return tracer
	}
	
	tracer := tm.provider.GetTracer(name)
	tm.tracers[name] = tracer
	return tracer
}

// StartSpan 开始一个新的span
func (tm *TracingManager) StartSpan(ctx context.Context, tracerName, spanName string, opts ...trace.SpanStartOption) (context.Context, trace.Span) {
	tracer := tm.GetTracer(tracerName)
	return tracer.Start(ctx, spanName, opts...)
}

// Shutdown 关闭追踪管理器
func (tm *TracingManager) Shutdown(ctx context.Context) error {
	return tm.provider.Shutdown(ctx)
}

// ForceFlush 强制刷新
func (tm *TracingManager) ForceFlush(ctx context.Context) error {
	return tm.provider.ForceFlush(ctx)
}

// 全局追踪管理器
var globalTracingManager *TracingManager

// InitGlobalTracing 初始化全局追踪
func InitGlobalTracing(config *TracerConfig) error {
	var err error
	globalTracingManager, err = NewTracingManager(config)
	return err
}

// GetGlobalTracer 获取全局追踪器
func GetGlobalTracer(name string) trace.Tracer {
	if globalTracingManager == nil {
		return otel.Tracer(name)
	}
	return globalTracingManager.GetTracer(name)
}

// StartSpan 全局开始span
func StartSpan(ctx context.Context, tracerName, spanName string, opts ...trace.SpanStartOption) (context.Context, trace.Span) {
	if globalTracingManager == nil {
		tracer := otel.Tracer(tracerName)
		return tracer.Start(ctx, spanName, opts...)
	}
	return globalTracingManager.StartSpan(ctx, tracerName, spanName, opts...)
}

// ShutdownGlobalTracing 关闭全局追踪
func ShutdownGlobalTracing(ctx context.Context) error {
	if globalTracingManager == nil {
		return nil
	}
	return globalTracingManager.Shutdown(ctx)
}