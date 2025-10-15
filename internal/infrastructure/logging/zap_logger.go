package logging

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"gopkg.in/natefinch/lumberjack.v2"
)

// ZapLogger 基于zap的结构化日志实现
type ZapLogger struct {
	logger *zap.Logger
	sugar  *zap.SugaredLogger
	config *ZapLoggerConfig
}

// ZapLoggerConfig zap日志器配置
type ZapLoggerConfig struct {
	Level       LogLevel `yaml:"level" json:"level" default:"info"`
	Format      string   `yaml:"format" json:"format" default:"json"`            // json, console
	Output      string   `yaml:"output" json:"output" default:"stdout"`          // stdout, stderr, file
	Filename    string   `yaml:"filename" json:"filename" default:""`            // 日志文件路径
	MaxSize     int      `yaml:"max_size" json:"max_size" default:"100"`         // 日志文件最大大小(MB)
	MaxBackups  int      `yaml:"max_backups" json:"max_backups" default:"3"`     // 保留的日志文件数量
	MaxAge      int      `yaml:"max_age" json:"max_age" default:"28"`            // 日志文件保留天数
	Compress    bool     `yaml:"compress" json:"compress" default:"true"`        // 是否压缩旧日志文件
	Development bool     `yaml:"development" json:"development" default:"false"` // 开发模式

	// 高级配置
	EnableCaller     bool   `yaml:"enable_caller" json:"enable_caller" default:"true"`                      // 启用调用者信息
	EnableStacktrace bool   `yaml:"enable_stacktrace" json:"enable_stacktrace" default:"true"`              // 启用堆栈跟踪
	TimeFormat       string `yaml:"time_format" json:"time_format" default:"2006-01-02T15:04:05.000Z07:00"` // 时间格式

	// 采样配置（用于高频日志场景）
	EnableSampling   bool `yaml:"enable_sampling" json:"enable_sampling" default:"false"`
	SamplingInitial  int  `yaml:"sampling_initial" json:"sampling_initial" default:"100"`
	SamplingInterval int  `yaml:"sampling_interval" json:"sampling_interval" default:"100"`
}

// NewZapLogger 创建zap日志器
func NewZapLogger(config *ZapLoggerConfig) (*ZapLogger, error) {
	if config == nil {
		config = &ZapLoggerConfig{
			Level:            InfoLevel,
			Format:           "json",
			Output:           "stdout",
			MaxSize:          100,
			MaxBackups:       3,
			MaxAge:           28,
			Compress:         true,
			Development:      false,
			EnableCaller:     true,
			EnableStacktrace: true,
			TimeFormat:       "2006-01-02T15:04:05.000Z07:00",
		}
	}

	// 构建zap配置（用于参考，实际使用buildZapCore）
	_ = buildZapConfig(config)

	// 创建核心组件
	core, err := buildZapCore(config)
	if err != nil {
		return nil, fmt.Errorf("failed to build zap core: %w", err)
	}

	// 创建logger选项
	options := buildZapOptions(config)

	// 创建logger
	logger := zap.New(core, options...)
	sugar := logger.Sugar()

	return &ZapLogger{
		logger: logger,
		sugar:  sugar,
		config: config,
	}, nil
}

// buildZapConfig 构建zap配置
func buildZapConfig(config *ZapLoggerConfig) zap.Config {
	var zapConfig zap.Config

	if config.Development {
		zapConfig = zap.NewDevelopmentConfig()
	} else {
		zapConfig = zap.NewProductionConfig()
	}

	// 设置日志级别
	zapConfig.Level = zap.NewAtomicLevelAt(zapLevelFromLogLevel(config.Level))

	// 设置编码器配置
	if config.Format == "console" {
		zapConfig.Encoding = "console"
		zapConfig.EncoderConfig = zap.NewDevelopmentEncoderConfig()
	} else {
		zapConfig.Encoding = "json"
		zapConfig.EncoderConfig = zap.NewProductionEncoderConfig()
	}

	// 设置时间格式
	zapConfig.EncoderConfig.TimeKey = "timestamp"
	zapConfig.EncoderConfig.EncodeTime = zapcore.TimeEncoderOfLayout(config.TimeFormat)

	// 设置级别格式
	zapConfig.EncoderConfig.LevelKey = "level"
	zapConfig.EncoderConfig.EncodeLevel = zapcore.LowercaseLevelEncoder

	// 设置调用者信息
	if config.EnableCaller {
		zapConfig.EncoderConfig.CallerKey = "caller"
		zapConfig.EncoderConfig.EncodeCaller = zapcore.ShortCallerEncoder
	} else {
		zapConfig.EncoderConfig.CallerKey = ""
	}

	// 设置堆栈跟踪
	if config.EnableStacktrace {
		zapConfig.EncoderConfig.StacktraceKey = "stacktrace"
	} else {
		zapConfig.EncoderConfig.StacktraceKey = ""
	}

	// 设置采样
	if config.EnableSampling {
		zapConfig.Sampling = &zap.SamplingConfig{
			Initial:    config.SamplingInitial,
			Thereafter: config.SamplingInterval,
		}
	} else {
		zapConfig.Sampling = nil
	}

	return zapConfig
}

// buildZapCore 构建zap核心组件
func buildZapCore(config *ZapLoggerConfig) (zapcore.Core, error) {
	// 创建编码器
	var encoder zapcore.Encoder
	encoderConfig := zapcore.EncoderConfig{
		TimeKey:        "timestamp",
		LevelKey:       "level",
		NameKey:        "logger",
		CallerKey:      "caller",
		MessageKey:     "message",
		StacktraceKey:  "stacktrace",
		LineEnding:     zapcore.DefaultLineEnding,
		EncodeLevel:    zapcore.LowercaseLevelEncoder,
		EncodeTime:     zapcore.TimeEncoderOfLayout(config.TimeFormat),
		EncodeDuration: zapcore.SecondsDurationEncoder,
		EncodeCaller:   zapcore.ShortCallerEncoder,
	}

	if config.Format == "console" {
		encoder = zapcore.NewConsoleEncoder(encoderConfig)
	} else {
		encoder = zapcore.NewJSONEncoder(encoderConfig)
	}

	// 创建写入器
	writeSyncer, err := buildWriteSyncer(config)
	if err != nil {
		return nil, fmt.Errorf("failed to build write syncer: %w", err)
	}

	// 设置日志级别
	level := zapLevelFromLogLevel(config.Level)

	// 创建核心
	core := zapcore.NewCore(encoder, writeSyncer, level)

	return core, nil
}

// buildWriteSyncer 构建写入器
func buildWriteSyncer(config *ZapLoggerConfig) (zapcore.WriteSyncer, error) {
	switch config.Output {
	case "stdout":
		return zapcore.AddSync(os.Stdout), nil
	case "stderr":
		return zapcore.AddSync(os.Stderr), nil
	case "file":
		if config.Filename == "" {
			return nil, fmt.Errorf("filename is required when output is file")
		}

		// 确保日志目录存在
		dir := filepath.Dir(config.Filename)
		if err := os.MkdirAll(dir, 0755); err != nil {
			return nil, fmt.Errorf("failed to create log directory: %w", err)
		}

		// 创建日志轮转器
		lumberjackLogger := &lumberjack.Logger{
			Filename:   config.Filename,
			MaxSize:    config.MaxSize,
			MaxBackups: config.MaxBackups,
			MaxAge:     config.MaxAge,
			Compress:   config.Compress,
		}

		return zapcore.AddSync(lumberjackLogger), nil
	default:
		return nil, fmt.Errorf("unsupported output type: %s", config.Output)
	}
}

// buildZapOptions 构建zap选项
func buildZapOptions(config *ZapLoggerConfig) []zap.Option {
	var options []zap.Option

	if config.EnableCaller {
		options = append(options, zap.AddCaller())
	}

	if config.EnableStacktrace {
		options = append(options, zap.AddStacktrace(zapcore.ErrorLevel))
	}

	if config.Development {
		options = append(options, zap.Development())
	}

	return options
}

// zapLevelFromLogLevel 转换日志级别
func zapLevelFromLogLevel(level LogLevel) zapcore.Level {
	switch level {
	case DebugLevel:
		return zapcore.DebugLevel
	case InfoLevel:
		return zapcore.InfoLevel
	case WarnLevel:
		return zapcore.WarnLevel
	case ErrorLevel:
		return zapcore.ErrorLevel
	default:
		return zapcore.InfoLevel
	}
}

// Debug 记录调试日志
func (l *ZapLogger) Debug(msg string, fields ...Field) {
	l.logger.Debug(msg, l.convertFields(fields)...)
}

// Info 记录信息日志
func (l *ZapLogger) Info(msg string, fields ...Field) {
	l.logger.Info(msg, l.convertFields(fields)...)
}

// Warn 记录警告日志
func (l *ZapLogger) Warn(msg string, fields ...Field) {
	l.logger.Warn(msg, l.convertFields(fields)...)
}

// Error 记录错误日志
func (l *ZapLogger) Error(msg string, fields ...Field) {
	l.logger.Error(msg, l.convertFields(fields)...)
}

// With 添加字段
func (l *ZapLogger) With(fields ...Field) Logger {
	newLogger := l.logger.With(l.convertFields(fields)...)
	return &ZapLogger{
		logger: newLogger,
		sugar:  newLogger.Sugar(),
		config: l.config,
	}
}

// WithContext 添加上下文
func (l *ZapLogger) WithContext(ctx context.Context) Logger {
	// 从上下文中提取常用字段
	fields := l.extractContextFields(ctx)
	if len(fields) > 0 {
		return l.With(fields...)
	}
	return l
}

// convertFields 转换字段格式
func (l *ZapLogger) convertFields(fields []Field) []zap.Field {
	zapFields := make([]zap.Field, len(fields))
	for i, field := range fields {
		zapFields[i] = l.convertField(field)
	}
	return zapFields
}

// convertField 转换单个字段
func (l *ZapLogger) convertField(field Field) zap.Field {
	switch v := field.Value.(type) {
	case string:
		return zap.String(field.Key, v)
	case int:
		return zap.Int(field.Key, v)
	case int64:
		return zap.Int64(field.Key, v)
	case float64:
		return zap.Float64(field.Key, v)
	case bool:
		return zap.Bool(field.Key, v)
	case time.Duration:
		return zap.Duration(field.Key, v)
	case time.Time:
		return zap.Time(field.Key, v)
	case error:
		return zap.Error(v)
	default:
		return zap.Any(field.Key, v)
	}
}

// extractContextFields 从上下文中提取字段
func (l *ZapLogger) extractContextFields(ctx context.Context) []Field {
	var fields []Field

	// 提取请求ID
	if requestID := ctx.Value("request_id"); requestID != nil {
		if id, ok := requestID.(string); ok {
			fields = append(fields, NewField("request_id", id))
		}
	}

	// 提取用户ID
	if userID := ctx.Value("user_id"); userID != nil {
		if id, ok := userID.(string); ok {
			fields = append(fields, NewField("user_id", id))
		}
	}

	// 提取追踪ID
	if traceID := ctx.Value("trace_id"); traceID != nil {
		if id, ok := traceID.(string); ok {
			fields = append(fields, NewField("trace_id", id))
		}
	}

	return fields
}

// Sync 同步日志缓冲区
func (l *ZapLogger) Sync() error {
	return l.logger.Sync()
}

// Close 关闭日志器
func (l *ZapLogger) Close() error {
	return l.Sync()
}

// GetLevel 获取当前日志级别
func (l *ZapLogger) GetLevel() LogLevel {
	return l.config.Level
}

// SetLevel 设置日志级别
func (l *ZapLogger) SetLevel(level LogLevel) {
	l.config.Level = level
	// 注意：这里只是更新配置，实际的级别变更需要重新创建logger
}

// IsDebugEnabled 检查是否启用调试日志
func (l *ZapLogger) IsDebugEnabled() bool {
	return l.config.Level <= DebugLevel
}

// IsInfoEnabled 检查是否启用信息日志
func (l *ZapLogger) IsInfoEnabled() bool {
	return l.config.Level <= InfoLevel
}

// Sugar 获取SugaredLogger（用于更灵活的日志记录）
func (l *ZapLogger) Sugar() *zap.SugaredLogger {
	return l.sugar
}

// Native 获取原生zap.Logger
func (l *ZapLogger) Native() *zap.Logger {
	return l.logger
}

// GetConfig 获取配置
func (l *ZapLogger) GetConfig() *ZapLoggerConfig {
	return l.config
}
