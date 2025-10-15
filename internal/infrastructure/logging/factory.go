package logging

import (
	"fmt"
	"strings"
	"time"
)

// LoggerType 日志器类型
type LoggerType string

const (
	ConsoleLoggerType       LoggerType = "console"
	ZapLoggerType           LoggerType = "zap"
	ElasticsearchLoggerType LoggerType = "elasticsearch"
	MultiLoggerType         LoggerType = "multi"
)

// LoggerFactory 日志器工厂
type LoggerFactory struct{}

// NewLoggerFactory 创建日志器工厂
func NewLoggerFactory() *LoggerFactory {
	return &LoggerFactory{}
}

// CreateLogger 创建日志器
func (f *LoggerFactory) CreateLogger(loggerType LoggerType, config interface{}) (Logger, error) {
	switch loggerType {
	case ConsoleLoggerType:
		return f.createConsoleLogger(config)
	case ZapLoggerType:
		return f.createZapLogger(config)
	case ElasticsearchLoggerType:
		return f.createElasticsearchLogger(config)
	case MultiLoggerType:
		return f.createMultiLogger(config)
	default:
		return nil, fmt.Errorf("unsupported logger type: %s", loggerType)
	}
}

// createConsoleLogger 创建控制台日志器
func (f *LoggerFactory) createConsoleLogger(config interface{}) (Logger, error) {
	level := InfoLevel

	if cfg, ok := config.(*ConsoleLoggerConfig); ok {
		level = cfg.Level
	} else if cfg, ok := config.(*ZapLoggerConfig); ok {
		level = cfg.Level
	}

	return NewConsoleLogger(level), nil
}

// createZapLogger 创建zap日志器
func (f *LoggerFactory) createZapLogger(config interface{}) (Logger, error) {
	var zapConfig *ZapLoggerConfig

	if cfg, ok := config.(*ZapLoggerConfig); ok {
		zapConfig = cfg
	} else if cfg, ok := config.(*ConsoleLoggerConfig); ok {
		// 从控制台配置转换为zap配置
		zapConfig = &ZapLoggerConfig{
			Level:            cfg.Level,
			Format:           "console",
			Output:           "stdout",
			Development:      true,
			EnableCaller:     true,
			EnableStacktrace: true,
		}
	} else {
		// 使用默认配置
		zapConfig = &ZapLoggerConfig{
			Level:            InfoLevel,
			Format:           "json",
			Output:           "stdout",
			Development:      false,
			EnableCaller:     true,
			EnableStacktrace: true,
		}
	}

	return NewZapLogger(zapConfig)
}

// ConsoleLoggerConfig 控制台日志器配置
type ConsoleLoggerConfig struct {
	Level LogLevel `yaml:"level" json:"level" default:"info"`
}

// CreateLoggerFromConfig 从通用配置创建日志器
func CreateLoggerFromConfig(config *LoggerConfig) (Logger, error) {
	factory := NewLoggerFactory()

	// 根据配置决定使用哪种日志器
	loggerType := determineLoggerType(config)

	// 转换配置
	loggerConfig, err := convertToLoggerConfig(config, loggerType)
	if err != nil {
		return nil, fmt.Errorf("failed to convert config: %w", err)
	}

	return factory.CreateLogger(loggerType, loggerConfig)
}

// determineLoggerType 根据配置确定日志器类型
func determineLoggerType(config *LoggerConfig) LoggerType {
	// 如果是开发环境且输出到控制台，使用控制台日志器
	if config.Output == "stdout" && config.Format == "text" {
		return ConsoleLoggerType
	}

	// 其他情况使用zap日志器
	return ZapLoggerType
}

// convertToLoggerConfig 转换配置格式
func convertToLoggerConfig(config *LoggerConfig, loggerType LoggerType) (interface{}, error) {
	level := ParseLogLevel(config.Level)

	switch loggerType {
	case ConsoleLoggerType:
		return &ConsoleLoggerConfig{
			Level: level,
		}, nil

	case ZapLoggerType:
		return &ZapLoggerConfig{
			Level:            level,
			Format:           convertFormat(config.Format),
			Output:           config.Output,
			Filename:         config.Filename,
			MaxSize:          config.MaxSize,
			MaxBackups:       config.MaxBackups,
			MaxAge:           config.MaxAge,
			Compress:         config.Compress,
			Development:      isDevelopmentMode(config),
			EnableCaller:     true,
			EnableStacktrace: true,
			TimeFormat:       config.TimeFormat,
		}, nil

	default:
		return nil, fmt.Errorf("unsupported logger type: %s", loggerType)
	}
}

// convertFormat 转换格式
func convertFormat(format string) string {
	switch strings.ToLower(format) {
	case "text", "console":
		return "console"
	case "json":
		return "json"
	default:
		return "json"
	}
}

// isDevelopmentMode 判断是否为开发模式
func isDevelopmentMode(config *LoggerConfig) bool {
	return config.Level == "debug" || config.Format == "text"
}

// LoggerBuilder 日志器构建器
type LoggerBuilder struct {
	loggerType LoggerType
	config     interface{}
}

// NewLoggerBuilder 创建日志器构建器
func NewLoggerBuilder() *LoggerBuilder {
	return &LoggerBuilder{}
}

// WithType 设置日志器类型
func (b *LoggerBuilder) WithType(loggerType LoggerType) *LoggerBuilder {
	b.loggerType = loggerType
	return b
}

// WithZapConfig 设置zap配置
func (b *LoggerBuilder) WithZapConfig(config *ZapLoggerConfig) *LoggerBuilder {
	b.loggerType = ZapLoggerType
	b.config = config
	return b
}

// WithConsoleConfig 设置控制台配置
func (b *LoggerBuilder) WithConsoleConfig(config *ConsoleLoggerConfig) *LoggerBuilder {
	b.loggerType = ConsoleLoggerType
	b.config = config
	return b
}

// WithLevel 设置日志级别
func (b *LoggerBuilder) WithLevel(level LogLevel) *LoggerBuilder {
	if b.config == nil {
		if b.loggerType == ConsoleLoggerType {
			b.config = &ConsoleLoggerConfig{Level: level}
		} else {
			b.config = &ZapLoggerConfig{Level: level}
		}
	} else {
		switch cfg := b.config.(type) {
		case *ConsoleLoggerConfig:
			cfg.Level = level
		case *ZapLoggerConfig:
			cfg.Level = level
		}
	}
	return b
}

// WithFormat 设置日志格式
func (b *LoggerBuilder) WithFormat(format string) *LoggerBuilder {
	if b.loggerType == "" {
		b.loggerType = ZapLoggerType
	}

	if b.config == nil {
		b.config = &ZapLoggerConfig{Format: format}
	} else if cfg, ok := b.config.(*ZapLoggerConfig); ok {
		cfg.Format = format
	}
	return b
}

// WithOutput 设置输出目标
func (b *LoggerBuilder) WithOutput(output string) *LoggerBuilder {
	if b.loggerType == "" {
		b.loggerType = ZapLoggerType
	}

	if b.config == nil {
		b.config = &ZapLoggerConfig{Output: output}
	} else if cfg, ok := b.config.(*ZapLoggerConfig); ok {
		cfg.Output = output
	}
	return b
}

// WithFile 设置文件输出
func (b *LoggerBuilder) WithFile(filename string, maxSize, maxBackups, maxAge int, compress bool) *LoggerBuilder {
	if b.loggerType == "" {
		b.loggerType = ZapLoggerType
	}

	if b.config == nil {
		b.config = &ZapLoggerConfig{
			Output:     "file",
			Filename:   filename,
			MaxSize:    maxSize,
			MaxBackups: maxBackups,
			MaxAge:     maxAge,
			Compress:   compress,
		}
	} else if cfg, ok := b.config.(*ZapLoggerConfig); ok {
		cfg.Output = "file"
		cfg.Filename = filename
		cfg.MaxSize = maxSize
		cfg.MaxBackups = maxBackups
		cfg.MaxAge = maxAge
		cfg.Compress = compress
	}
	return b
}

// WithDevelopment 设置开发模式
func (b *LoggerBuilder) WithDevelopment(development bool) *LoggerBuilder {
	if b.loggerType == "" {
		b.loggerType = ZapLoggerType
	}

	if b.config == nil {
		b.config = &ZapLoggerConfig{Development: development}
	} else if cfg, ok := b.config.(*ZapLoggerConfig); ok {
		cfg.Development = development
	}
	return b
}

// Build 构建日志器
func (b *LoggerBuilder) Build() (Logger, error) {
	if b.loggerType == "" {
		b.loggerType = ZapLoggerType
	}

	factory := NewLoggerFactory()
	return factory.CreateLogger(b.loggerType, b.config)
}

// 全局日志器管理
var (
	globalLogger Logger
	factory      *LoggerFactory
)

// InitGlobalLogger 初始化全局日志器
func InitGlobalLogger(config *LoggerConfig) error {
	var err error
	globalLogger, err = CreateLoggerFromConfig(config)
	if err != nil {
		return fmt.Errorf("failed to create global logger: %w", err)
	}

	factory = NewLoggerFactory()
	return nil
}

// GetGlobalLogger 获取全局日志器
func GetGlobalLogger() Logger {
	if globalLogger == nil {
		// 如果没有初始化，使用默认的控制台日志器
		globalLogger = NewConsoleLogger(InfoLevel)
	}
	return globalLogger
}

// SetGlobalLogger 设置全局日志器
func SetGlobalLogger(logger Logger) {
	globalLogger = logger
}

// Debug 全局调试日志
func Debug(msg string, fields ...Field) {
	GetGlobalLogger().Debug(msg, fields...)
}

// Info 全局信息日志
func Info(msg string, fields ...Field) {
	GetGlobalLogger().Info(msg, fields...)
}

// Warn 全局警告日志
func Warn(msg string, fields ...Field) {
	GetGlobalLogger().Warn(msg, fields...)
}

// Error 全局错误日志
func Error(msg string, fields ...Field) {
	GetGlobalLogger().Error(msg, fields...)
}

// createElasticsearchLogger 创建ElasticSearch日志器
func (f *LoggerFactory) createElasticsearchLogger(config interface{}) (Logger, error) {
	var esConfig *ElasticsearchLoggerConfig

	if cfg, ok := config.(*ElasticsearchLoggerConfig); ok {
		esConfig = cfg
	} else {
		return nil, fmt.Errorf("elasticsearch logger requires ElasticsearchLoggerConfig")
	}

	// 创建备用日志器
	fallback := NewConsoleLogger(esConfig.Level)

	return NewElasticsearchLogger(esConfig, fallback)
}

// createMultiLogger 创建多输出日志器
func (f *LoggerFactory) createMultiLogger(config interface{}) (Logger, error) {
	if configs, ok := config.([]LoggerConfig); ok {
		var loggers []Logger

		for _, cfg := range configs {
			logger, err := CreateLoggerFromConfig(&cfg)
			if err != nil {
				return nil, fmt.Errorf("failed to create logger: %w", err)
			}
			loggers = append(loggers, logger)
		}

		return NewMultiLogger(loggers...), nil
	}

	if loggers, ok := config.([]Logger); ok {
		return NewMultiLogger(loggers...), nil
	}

	return nil, fmt.Errorf("multi logger requires []LoggerConfig or []Logger")
}

// MultiLoggerConfig 多日志器配置
type MultiLoggerConfig struct {
	Loggers []LoggerConfig `yaml:"loggers" json:"loggers"`
}

// CreateElasticsearchLogger 创建ElasticSearch日志器的便捷方法
func CreateElasticsearchLogger(addresses []string, indexPrefix string, level LogLevel) (Logger, error) {
	config := &ElasticsearchLoggerConfig{
		Addresses:     addresses,
		IndexPrefix:   indexPrefix,
		Level:         level,
		BatchSize:     100,
		FlushInterval: 5 * time.Second,
		EnableAsync:   true,
	}

	factory := NewLoggerFactory()
	return factory.CreateLogger(ElasticsearchLoggerType, config)
}

// CreateHybridLogger 创建混合日志器（同时输出到控制台和ES）
func CreateHybridLogger(esAddresses []string, indexPrefix string, level LogLevel) (Logger, error) {
	// 创建控制台日志器
	consoleLogger := NewConsoleLogger(level)

	// 创建ES日志器
	esLogger, err := CreateElasticsearchLogger(esAddresses, indexPrefix, level)
	if err != nil {
		// 如果ES日志器创建失败，只使用控制台日志器
		return consoleLogger, nil
	}

	// 创建多输出日志器
	return NewMultiLogger(consoleLogger, esLogger), nil
}
