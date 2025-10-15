package logging

import (
	"fmt"
	"time"
)

// ExtendedLoggerConfig 扩展的日志配置
type ExtendedLoggerConfig struct {
	// 基础配置
	Type   string    `yaml:"type" json:"type" default:"zap"`     // console, zap, elasticsearch, multi
	Level  string    `yaml:"level" json:"level" default:"info"`
	Format string    `yaml:"format" json:"format" default:"json"`
	Output string    `yaml:"output" json:"output" default:"stdout"`
	
	// 文件输出配置
	Filename   string `yaml:"filename" json:"filename"`
	MaxSize    int    `yaml:"max_size" json:"max_size" default:"100"`
	MaxBackups int    `yaml:"max_backups" json:"max_backups" default:"3"`
	MaxAge     int    `yaml:"max_age" json:"max_age" default:"28"`
	Compress   bool   `yaml:"compress" json:"compress" default:"true"`
	
	// 开发模式配置
	Development      bool   `yaml:"development" json:"development" default:"false"`
	EnableCaller     bool   `yaml:"enable_caller" json:"enable_caller" default:"true"`
	EnableStacktrace bool   `yaml:"enable_stacktrace" json:"enable_stacktrace" default:"true"`
	TimeFormat       string `yaml:"time_format" json:"time_format" default:"2006-01-02T15:04:05.000Z07:00"`
	
	// ElasticSearch配置
	Elasticsearch *ElasticsearchConfig `yaml:"elasticsearch" json:"elasticsearch,omitempty"`
	
	// 多日志器配置
	Multi *MultiConfig `yaml:"multi" json:"multi,omitempty"`
	
	// 服务信息
	ServiceName    string            `yaml:"service_name" json:"service_name"`
	ServiceVersion string            `yaml:"service_version" json:"service_version"`
	Environment    string            `yaml:"environment" json:"environment"`
	ExtraFields    map[string]string `yaml:"extra_fields" json:"extra_fields"`
}

// ElasticsearchConfig ElasticSearch日志配置
type ElasticsearchConfig struct {
	Addresses []string `yaml:"addresses" json:"addresses"`
	Username  string   `yaml:"username" json:"username"`
	Password  string   `yaml:"password" json:"password"`
	
	IndexPrefix    string `yaml:"index_prefix" json:"index_prefix" default:"app-logs"`
	IndexPattern   string `yaml:"index_pattern" json:"index_pattern" default:"2006.01.02"`
	
	BatchSize     int    `yaml:"batch_size" json:"batch_size" default:"100"`
	FlushInterval string `yaml:"flush_interval" json:"flush_interval" default:"5s"`
	MaxRetries    int    `yaml:"max_retries" json:"max_retries" default:"3"`
	EnableAsync   bool   `yaml:"enable_async" json:"enable_async" default:"true"`
}

// MultiConfig 多日志器配置
type MultiConfig struct {
	Outputs []OutputConfig `yaml:"outputs" json:"outputs"`
}

// OutputConfig 输出配置
type OutputConfig struct {
	Type          string                 `yaml:"type" json:"type"`
	Level         string                 `yaml:"level" json:"level"`
	Config        map[string]interface{} `yaml:"config" json:"config"`
}

// CreateLoggerFromExtendedConfig 从扩展配置创建日志器
func CreateLoggerFromExtendedConfig(config *ExtendedLoggerConfig) (Logger, error) {
	if config == nil {
		return nil, fmt.Errorf("config is required")
	}
	
	factory := NewLoggerFactory()
	level := ParseLogLevel(config.Level)
	
	switch config.Type {
	case "console":
		return factory.CreateLogger(ConsoleLoggerType, &ConsoleLoggerConfig{
			Level: level,
		})
		
	case "zap":
		zapConfig := &ZapLoggerConfig{
			Level:            level,
			Format:           config.Format,
			Output:           config.Output,
			Filename:         config.Filename,
			MaxSize:          config.MaxSize,
			MaxBackups:       config.MaxBackups,
			MaxAge:           config.MaxAge,
			Compress:         config.Compress,
			Development:      config.Development,
			EnableCaller:     config.EnableCaller,
			EnableStacktrace: config.EnableStacktrace,
			TimeFormat:       config.TimeFormat,
		}
		return factory.CreateLogger(ZapLoggerType, zapConfig)
		
	case "elasticsearch":
		if config.Elasticsearch == nil {
			return nil, fmt.Errorf("elasticsearch config is required")
		}
		
		flushInterval, err := time.ParseDuration(config.Elasticsearch.FlushInterval)
		if err != nil {
			flushInterval = 5 * time.Second
		}
		
		esConfig := &ElasticsearchLoggerConfig{
			Addresses:      config.Elasticsearch.Addresses,
			Username:       config.Elasticsearch.Username,
			Password:       config.Elasticsearch.Password,
			IndexPrefix:    config.Elasticsearch.IndexPrefix,
			IndexPattern:   config.Elasticsearch.IndexPattern,
			BatchSize:      config.Elasticsearch.BatchSize,
			FlushInterval:  flushInterval,
			MaxRetries:     config.Elasticsearch.MaxRetries,
			Level:          level,
			EnableAsync:    config.Elasticsearch.EnableAsync,
			ServiceName:    config.ServiceName,
			ServiceVersion: config.ServiceVersion,
			Environment:    config.Environment,
			ExtraFields:    config.ExtraFields,
		}
		return factory.CreateLogger(ElasticsearchLoggerType, esConfig)
		
	case "multi":
		if config.Multi == nil {
			return nil, fmt.Errorf("multi config is required")
		}
		
		var loggers []Logger
		for _, outputConfig := range config.Multi.Outputs {
			outputLogger, err := createLoggerFromOutputConfig(outputConfig, config)
			if err != nil {
				return nil, fmt.Errorf("failed to create output logger: %w", err)
			}
			loggers = append(loggers, outputLogger)
		}
		
		return NewMultiLogger(loggers...), nil
		
	default:
		return nil, fmt.Errorf("unsupported logger type: %s", config.Type)
	}
}

// createLoggerFromOutputConfig 从输出配置创建日志器
func createLoggerFromOutputConfig(outputConfig OutputConfig, baseConfig *ExtendedLoggerConfig) (Logger, error) {
	factory := NewLoggerFactory()
	level := ParseLogLevel(outputConfig.Level)
	if level == 0 {
		level = ParseLogLevel(baseConfig.Level)
	}
	
	switch outputConfig.Type {
	case "console":
		return factory.CreateLogger(ConsoleLoggerType, &ConsoleLoggerConfig{
			Level: level,
		})
		
	case "zap":
		zapConfig := &ZapLoggerConfig{
			Level:            level,
			Format:           getStringFromConfig(outputConfig.Config, "format", baseConfig.Format),
			Output:           getStringFromConfig(outputConfig.Config, "output", baseConfig.Output),
			Filename:         getStringFromConfig(outputConfig.Config, "filename", baseConfig.Filename),
			MaxSize:          getIntFromConfig(outputConfig.Config, "max_size", baseConfig.MaxSize),
			MaxBackups:       getIntFromConfig(outputConfig.Config, "max_backups", baseConfig.MaxBackups),
			MaxAge:           getIntFromConfig(outputConfig.Config, "max_age", baseConfig.MaxAge),
			Compress:         getBoolFromConfig(outputConfig.Config, "compress", baseConfig.Compress),
			Development:      getBoolFromConfig(outputConfig.Config, "development", baseConfig.Development),
			EnableCaller:     getBoolFromConfig(outputConfig.Config, "enable_caller", baseConfig.EnableCaller),
			EnableStacktrace: getBoolFromConfig(outputConfig.Config, "enable_stacktrace", baseConfig.EnableStacktrace),
			TimeFormat:       getStringFromConfig(outputConfig.Config, "time_format", baseConfig.TimeFormat),
		}
		return factory.CreateLogger(ZapLoggerType, zapConfig)
		
	case "elasticsearch":
		addresses := getStringSliceFromConfig(outputConfig.Config, "addresses", nil)
		if len(addresses) == 0 && baseConfig.Elasticsearch != nil {
			addresses = baseConfig.Elasticsearch.Addresses
		}
		
		flushIntervalStr := getStringFromConfig(outputConfig.Config, "flush_interval", "5s")
		if baseConfig.Elasticsearch != nil {
			flushIntervalStr = baseConfig.Elasticsearch.FlushInterval
		}
		
		flushInterval, err := time.ParseDuration(flushIntervalStr)
		if err != nil {
			flushInterval = 5 * time.Second
		}
		
		esConfig := &ElasticsearchLoggerConfig{
			Addresses:      addresses,
			Username:       getStringFromConfig(outputConfig.Config, "username", ""),
			Password:       getStringFromConfig(outputConfig.Config, "password", ""),
			IndexPrefix:    getStringFromConfig(outputConfig.Config, "index_prefix", "app-logs"),
			IndexPattern:   getStringFromConfig(outputConfig.Config, "index_pattern", "2006.01.02"),
			BatchSize:      getIntFromConfig(outputConfig.Config, "batch_size", 100),
			FlushInterval:  flushInterval,
			MaxRetries:     getIntFromConfig(outputConfig.Config, "max_retries", 3),
			Level:          level,
			EnableAsync:    getBoolFromConfig(outputConfig.Config, "enable_async", true),
			ServiceName:    baseConfig.ServiceName,
			ServiceVersion: baseConfig.ServiceVersion,
			Environment:    baseConfig.Environment,
			ExtraFields:    baseConfig.ExtraFields,
		}
		return factory.CreateLogger(ElasticsearchLoggerType, esConfig)
		
	default:
		return nil, fmt.Errorf("unsupported output logger type: %s", outputConfig.Type)
	}
}

// 辅助函数用于从配置中获取值
func getStringFromConfig(config map[string]interface{}, key, defaultValue string) string {
	if value, ok := config[key]; ok {
		if str, ok := value.(string); ok {
			return str
		}
	}
	return defaultValue
}

func getIntFromConfig(config map[string]interface{}, key string, defaultValue int) int {
	if value, ok := config[key]; ok {
		if i, ok := value.(int); ok {
			return i
		}
		if f, ok := value.(float64); ok {
			return int(f)
		}
	}
	return defaultValue
}

func getBoolFromConfig(config map[string]interface{}, key string, defaultValue bool) bool {
	if value, ok := config[key]; ok {
		if b, ok := value.(bool); ok {
			return b
		}
	}
	return defaultValue
}

func getStringSliceFromConfig(config map[string]interface{}, key string, defaultValue []string) []string {
	if value, ok := config[key]; ok {
		if slice, ok := value.([]interface{}); ok {
			result := make([]string, len(slice))
			for i, v := range slice {
				if str, ok := v.(string); ok {
					result[i] = str
				}
			}
			return result
		}
		if slice, ok := value.([]string); ok {
			return slice
		}
	}
	return defaultValue
}