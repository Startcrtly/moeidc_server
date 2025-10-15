package logging

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/elastic/go-elasticsearch/v8"
	"github.com/elastic/go-elasticsearch/v8/esapi"
)

// ElasticsearchLogger ElasticSearch日志器
type ElasticsearchLogger struct {
	client    *elasticsearch.Client
	config    *ElasticsearchLoggerConfig
	buffer    []LogEntry
	bufferMux sync.Mutex
	stopCh    chan struct{}
	wg        sync.WaitGroup
	fallback  Logger // 备用日志器
}

// ElasticsearchLoggerConfig ElasticSearch日志器配置
type ElasticsearchLoggerConfig struct {
	// ES连接配置
	Addresses []string `yaml:"addresses" json:"addresses"`
	Username  string   `yaml:"username" json:"username"`
	Password  string   `yaml:"password" json:"password"`

	// 索引配置
	IndexPrefix  string `yaml:"index_prefix" json:"index_prefix" default:"app-logs"`
	IndexPattern string `yaml:"index_pattern" json:"index_pattern" default:"2006.01.02"` // 按日期分索引
	DocumentType string `yaml:"document_type" json:"document_type" default:"_doc"`

	// 批量写入配置
	BatchSize     int           `yaml:"batch_size" json:"batch_size" default:"100"`
	FlushInterval time.Duration `yaml:"flush_interval" json:"flush_interval" default:"5s"`
	MaxRetries    int           `yaml:"max_retries" json:"max_retries" default:"3"`

	// 日志级别和格式
	Level       LogLevel `yaml:"level" json:"level" default:"info"`
	EnableAsync bool     `yaml:"enable_async" json:"enable_async" default:"true"`

	// 字段映射配置
	TimestampField string `yaml:"timestamp_field" json:"timestamp_field" default:"@timestamp"`
	LevelField     string `yaml:"level_field" json:"level_field" default:"level"`
	MessageField   string `yaml:"message_field" json:"message_field" default:"message"`

	// 额外的元数据
	ServiceName    string            `yaml:"service_name" json:"service_name"`
	ServiceVersion string            `yaml:"service_version" json:"service_version"`
	Environment    string            `yaml:"environment" json:"environment"`
	ExtraFields    map[string]string `yaml:"extra_fields" json:"extra_fields"`
}

// LogEntry 日志条目
type LogEntry struct {
	Timestamp      time.Time              `json:"@timestamp"`
	Level          string                 `json:"level"`
	Message        string                 `json:"message"`
	Fields         map[string]interface{} `json:"fields,omitempty"`
	ServiceName    string                 `json:"service_name,omitempty"`
	ServiceVersion string                 `json:"service_version,omitempty"`
	Environment    string                 `json:"environment,omitempty"`
	Host           string                 `json:"host,omitempty"`

	// 上下文信息
	RequestID string `json:"request_id,omitempty"`
	UserID    string `json:"user_id,omitempty"`
	TraceID   string `json:"trace_id,omitempty"`
	SpanID    string `json:"span_id,omitempty"`

	// 调用者信息
	Caller     string `json:"caller,omitempty"`
	Stacktrace string `json:"stacktrace,omitempty"`
}

// NewElasticsearchLogger 创建ElasticSearch日志器
func NewElasticsearchLogger(config *ElasticsearchLoggerConfig, fallback Logger) (*ElasticsearchLogger, error) {
	if config == nil {
		return nil, fmt.Errorf("elasticsearch logger config is required")
	}

	// 设置默认值
	if config.IndexPrefix == "" {
		config.IndexPrefix = "app-logs"
	}
	if config.IndexPattern == "" {
		config.IndexPattern = "2006.01.02"
	}
	if config.BatchSize <= 0 {
		config.BatchSize = 100
	}
	if config.FlushInterval <= 0 {
		config.FlushInterval = 5 * time.Second
	}
	if config.MaxRetries <= 0 {
		config.MaxRetries = 3
	}
	if config.TimestampField == "" {
		config.TimestampField = "@timestamp"
	}
	if config.LevelField == "" {
		config.LevelField = "level"
	}
	if config.MessageField == "" {
		config.MessageField = "message"
	}

	// 创建ES客户端
	esConfig := elasticsearch.Config{
		Addresses: config.Addresses,
		Username:  config.Username,
		Password:  config.Password,
	}

	client, err := elasticsearch.NewClient(esConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create elasticsearch client: %w", err)
	}

	// 测试连接
	res, err := client.Info()
	if err != nil {
		return nil, fmt.Errorf("failed to connect to elasticsearch: %w", err)
	}
	res.Body.Close()

	logger := &ElasticsearchLogger{
		client:   client,
		config:   config,
		buffer:   make([]LogEntry, 0, config.BatchSize),
		stopCh:   make(chan struct{}),
		fallback: fallback,
	}

	// 启动异步刷新协程
	if config.EnableAsync {
		logger.wg.Add(1)
		go logger.flushLoop()
	}

	return logger, nil
}

// Debug 记录调试日志
func (l *ElasticsearchLogger) Debug(msg string, fields ...Field) {
	if l.config.Level > DebugLevel {
		return
	}
	l.log(DebugLevel, msg, fields...)
}

// Info 记录信息日志
func (l *ElasticsearchLogger) Info(msg string, fields ...Field) {
	if l.config.Level > InfoLevel {
		return
	}
	l.log(InfoLevel, msg, fields...)
}

// Warn 记录警告日志
func (l *ElasticsearchLogger) Warn(msg string, fields ...Field) {
	if l.config.Level > WarnLevel {
		return
	}
	l.log(WarnLevel, msg, fields...)
}

// Error 记录错误日志
func (l *ElasticsearchLogger) Error(msg string, fields ...Field) {
	if l.config.Level > ErrorLevel {
		return
	}
	l.log(ErrorLevel, msg, fields...)
}

// With 添加字段
func (l *ElasticsearchLogger) With(fields ...Field) Logger {
	// 创建一个包装器，保存额外字段
	return &ElasticsearchLoggerWrapper{
		logger: l,
		fields: fields,
	}
}

// WithContext 添加上下文
func (l *ElasticsearchLogger) WithContext(ctx context.Context) Logger {
	fields := l.extractContextFields(ctx)
	if len(fields) > 0 {
		return l.With(fields...)
	}
	return l
}

// log 内部日志记录方法
func (l *ElasticsearchLogger) log(level LogLevel, msg string, fields ...Field) {
	entry := l.createLogEntry(level, msg, fields...)

	if l.config.EnableAsync {
		l.addToBuffer(entry)
	} else {
		l.writeEntry(entry)
	}
}

// createLogEntry 创建日志条目
func (l *ElasticsearchLogger) createLogEntry(level LogLevel, msg string, fields ...Field) LogEntry {
	entry := LogEntry{
		Timestamp:      time.Now(),
		Level:          level.String(),
		Message:        msg,
		Fields:         make(map[string]interface{}),
		ServiceName:    l.config.ServiceName,
		ServiceVersion: l.config.ServiceVersion,
		Environment:    l.config.Environment,
	}

	// 添加字段
	for _, field := range fields {
		entry.Fields[field.Key] = field.Value
	}

	// 添加额外字段
	for key, value := range l.config.ExtraFields {
		entry.Fields[key] = value
	}

	return entry
}

// addToBuffer 添加到缓冲区
func (l *ElasticsearchLogger) addToBuffer(entry LogEntry) {
	l.bufferMux.Lock()
	defer l.bufferMux.Unlock()

	l.buffer = append(l.buffer, entry)

	// 如果缓冲区满了，立即刷新
	if len(l.buffer) >= l.config.BatchSize {
		l.flushBuffer()
	}
}

// flushLoop 异步刷新循环
func (l *ElasticsearchLogger) flushLoop() {
	defer l.wg.Done()

	ticker := time.NewTicker(l.config.FlushInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			l.bufferMux.Lock()
			if len(l.buffer) > 0 {
				l.flushBuffer()
			}
			l.bufferMux.Unlock()
		case <-l.stopCh:
			// 最后一次刷新
			l.bufferMux.Lock()
			if len(l.buffer) > 0 {
				l.flushBuffer()
			}
			l.bufferMux.Unlock()
			return
		}
	}
}

// flushBuffer 刷新缓冲区（需要持有锁）
func (l *ElasticsearchLogger) flushBuffer() {
	if len(l.buffer) == 0 {
		return
	}

	entries := make([]LogEntry, len(l.buffer))
	copy(entries, l.buffer)
	l.buffer = l.buffer[:0] // 清空缓冲区

	// 异步写入ES
	go l.writeBatch(entries)
}

// writeEntry 写入单个条目
func (l *ElasticsearchLogger) writeEntry(entry LogEntry) {
	l.writeBatch([]LogEntry{entry})
}

// writeBatch 批量写入ES
func (l *ElasticsearchLogger) writeBatch(entries []LogEntry) {
	if len(entries) == 0 {
		return
	}

	var buf bytes.Buffer

	for _, entry := range entries {
		// 构建索引名称
		indexName := l.getIndexName(entry.Timestamp)

		// 构建bulk请求
		meta := map[string]interface{}{
			"index": map[string]interface{}{
				"_index": indexName,
				"_type":  l.config.DocumentType,
			},
		}

		metaBytes, _ := json.Marshal(meta)
		buf.Write(metaBytes)
		buf.WriteByte('\n')

		entryBytes, _ := json.Marshal(entry)
		buf.Write(entryBytes)
		buf.WriteByte('\n')
	}

	// 执行bulk请求
	err := l.executeBulkRequest(buf.Bytes())
	if err != nil {
		// 写入失败，使用备用日志器记录
		if l.fallback != nil {
			l.fallback.Error("Failed to write logs to elasticsearch",
				NewField("error", err.Error()),
				NewField("entries_count", len(entries)))
		}
	}
}

// executeBulkRequest 执行bulk请求
func (l *ElasticsearchLogger) executeBulkRequest(body []byte) error {
	var lastErr error

	for i := 0; i < l.config.MaxRetries; i++ {
		req := esapi.BulkRequest{
			Body: bytes.NewReader(body),
		}

		res, err := req.Do(context.Background(), l.client)
		if err != nil {
			lastErr = err
			time.Sleep(time.Duration(i+1) * time.Second) // 指数退避
			continue
		}

		defer res.Body.Close()

		if res.IsError() {
			lastErr = fmt.Errorf("elasticsearch bulk request failed: %s", res.Status())
			time.Sleep(time.Duration(i+1) * time.Second)
			continue
		}

		// 检查响应中的错误
		var bulkRes map[string]interface{}
		if err := json.NewDecoder(res.Body).Decode(&bulkRes); err != nil {
			lastErr = err
			continue
		}

		if errors, ok := bulkRes["errors"].(bool); ok && errors {
			lastErr = fmt.Errorf("elasticsearch bulk request contains errors")
			continue
		}

		return nil // 成功
	}

	return fmt.Errorf("failed to execute bulk request after %d retries: %w", l.config.MaxRetries, lastErr)
}

// getIndexName 获取索引名称
func (l *ElasticsearchLogger) getIndexName(timestamp time.Time) string {
	if l.config.IndexPattern == "" {
		return l.config.IndexPrefix
	}

	suffix := timestamp.Format(l.config.IndexPattern)
	return fmt.Sprintf("%s-%s", l.config.IndexPrefix, suffix)
}

// extractContextFields 从上下文中提取字段
func (l *ElasticsearchLogger) extractContextFields(ctx context.Context) []Field {
	var fields []Field

	// 提取常用的上下文字段
	if requestID := ctx.Value("request_id"); requestID != nil {
		if id, ok := requestID.(string); ok {
			fields = append(fields, NewField("request_id", id))
		}
	}

	if userID := ctx.Value("user_id"); userID != nil {
		if id, ok := userID.(string); ok {
			fields = append(fields, NewField("user_id", id))
		}
	}

	if traceID := ctx.Value("trace_id"); traceID != nil {
		if id, ok := traceID.(string); ok {
			fields = append(fields, NewField("trace_id", id))
		}
	}

	if spanID := ctx.Value("span_id"); spanID != nil {
		if id, ok := spanID.(string); ok {
			fields = append(fields, NewField("span_id", id))
		}
	}

	return fields
}

// Close 关闭日志器
func (l *ElasticsearchLogger) Close() error {
	if l.config.EnableAsync {
		close(l.stopCh)
		l.wg.Wait()
	}

	// 最后一次刷新缓冲区
	l.bufferMux.Lock()
	if len(l.buffer) > 0 {
		entries := make([]LogEntry, len(l.buffer))
		copy(entries, l.buffer)
		l.buffer = l.buffer[:0]
		l.bufferMux.Unlock()

		l.writeBatch(entries)
	} else {
		l.bufferMux.Unlock()
	}

	return nil
}

// Flush 强制刷新缓冲区
func (l *ElasticsearchLogger) Flush() error {
	l.bufferMux.Lock()
	defer l.bufferMux.Unlock()

	if len(l.buffer) > 0 {
		l.flushBuffer()
	}

	return nil
}

// ElasticsearchLoggerWrapper 包装器，用于支持With方法
type ElasticsearchLoggerWrapper struct {
	logger *ElasticsearchLogger
	fields []Field
}

// Debug 记录调试日志
func (w *ElasticsearchLoggerWrapper) Debug(msg string, fields ...Field) {
	allFields := append(w.fields, fields...)
	w.logger.Debug(msg, allFields...)
}

// Info 记录信息日志
func (w *ElasticsearchLoggerWrapper) Info(msg string, fields ...Field) {
	allFields := append(w.fields, fields...)
	w.logger.Info(msg, allFields...)
}

// Warn 记录警告日志
func (w *ElasticsearchLoggerWrapper) Warn(msg string, fields ...Field) {
	allFields := append(w.fields, fields...)
	w.logger.Warn(msg, allFields...)
}

// Error 记录错误日志
func (w *ElasticsearchLoggerWrapper) Error(msg string, fields ...Field) {
	allFields := append(w.fields, fields...)
	w.logger.Error(msg, allFields...)
}

// With 添加字段
func (w *ElasticsearchLoggerWrapper) With(fields ...Field) Logger {
	allFields := append(w.fields, fields...)
	return &ElasticsearchLoggerWrapper{
		logger: w.logger,
		fields: allFields,
	}
}

// WithContext 添加上下文
func (w *ElasticsearchLoggerWrapper) WithContext(ctx context.Context) Logger {
	contextFields := w.logger.extractContextFields(ctx)
	if len(contextFields) > 0 {
		return w.With(contextFields...)
	}
	return w
}
