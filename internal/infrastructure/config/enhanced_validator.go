package config

import (
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// EnhancedValidator 增强的配置验证器
type EnhancedValidator struct {
	*Validator
}

// NewEnhancedValidator 创建增强的配置验证器
func NewEnhancedValidator() *EnhancedValidator {
	validator := NewValidator()
	enhancedValidator := &EnhancedValidator{Validator: validator}

	// 添加预定义的验证规则
	enhancedValidator.addDefaultRules()

	return enhancedValidator
}

// addDefaultRules 添加默认验证规则
func (v *EnhancedValidator) addDefaultRules() {
	// 应用配置验证
	v.AddRule("App.Name", &RequiredRule{})
	v.AddRule("App.Version", &RequiredRule{})
	v.AddRule("App.Environment", &EnvironmentRule{})

	// 服务器配置验证
	v.AddRule("Server.Host", &HostnameRule{})
	v.AddRule("Server.Port", &PortRangeRule{})
	v.AddRule("Server.Mode", &ServerModeRule{})

	// 数据库配置验证
	v.AddRule("Database.Driver", &DatabaseDriverRule{})
	v.AddRule("Database.Host", &RequiredRule{})
	v.AddRule("Database.Port", &PortRangeRule{})
	v.AddRule("Database.Database", &RequiredRule{})
	v.AddRule("Database.Username", &RequiredRule{})

	// DragonflyDB配置验证
	v.AddRule("DragonflyDB.Host", &RequiredRule{})
	v.AddRule("DragonflyDB.Port", &PortRangeRule{})

	// 日志配置验证
	v.AddRule("Logger.Level", &LogLevelRule{})
	v.AddRule("Logger.Format", &LogFormatRule{})
	v.AddRule("Logger.Output", &LogOutputRule{})
}

// ValidateWithDetails 详细验证配置并返回详细错误信息
func (v *EnhancedValidator) ValidateWithDetails(config *Config) *ValidationResult {
	result := &ValidationResult{
		IsValid: true,
		Errors:  make([]ValidationError, 0),
	}

	// 执行基础验证
	if err := v.Validate(config); err != nil {
		result.IsValid = false
		// 解析错误信息
		errorMessages := strings.Split(err.Error(), "; ")
		for _, msg := range errorMessages {
			if strings.Contains(msg, "configuration validation failed: ") {
				msg = strings.TrimPrefix(msg, "configuration validation failed: ")
			}
			result.Errors = append(result.Errors, ValidationError{
				Field:   "unknown",
				Message: msg,
				Code:    "VALIDATION_FAILED",
			})
		}
	}

	// 执行自定义详细验证
	v.validateAppConfig(&config.App, result)
	v.validateServerConfig(&config.Server, result)
	v.validateDatabaseConfig(&config.Database, result)
	v.validateDragonflyDBConfig(&config.DragonflyDB, result)
	v.validateLoggerConfig(&config.Logger, result)
	v.validateAuthConfig(&config.Auth, result)

	return result
}

// validateAppConfig 验证应用配置
func (v *EnhancedValidator) validateAppConfig(config *AppConfig, result *ValidationResult) {
	if config.Name == "" {
		result.addError("App.Name", "应用名称不能为空", "REQUIRED_FIELD")
	}

	if config.Version == "" {
		result.addError("App.Version", "应用版本不能为空", "REQUIRED_FIELD")
	}

	validEnvs := []string{"development", "test", "staging", "production"}
	if !contains(validEnvs, config.Environment) {
		result.addError("App.Environment",
			fmt.Sprintf("环境必须是以下之一: %s", strings.Join(validEnvs, ", ")),
			"INVALID_VALUE")
	}

	if config.Timezone != "" {
		if _, err := time.LoadLocation(config.Timezone); err != nil {
			result.addError("App.Timezone", "无效的时区设置", "INVALID_TIMEZONE")
		}
	}
}

// validateServerConfig 验证服务器配置
func (v *EnhancedValidator) validateServerConfig(config *ServerConfig, result *ValidationResult) {
	if config.Host == "" {
		result.addError("Server.Host", "服务器主机不能为空", "REQUIRED_FIELD")
	} else {
		// 验证主机名或IP地址
		if net.ParseIP(config.Host) == nil {
			// 不是IP地址，验证主机名
			hostnameRegex := regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?(\.[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?)*$`)
			if !hostnameRegex.MatchString(config.Host) {
				result.addError("Server.Host", "无效的主机名或IP地址", "INVALID_HOST")
			}
		}
	}

	if config.Port <= 0 || config.Port > 65535 {
		result.addError("Server.Port", "端口必须在1-65535之间", "INVALID_PORT")
	}

	validModes := []string{"debug", "release", "test"}
	if !contains(validModes, config.Mode) {
		result.addError("Server.Mode",
			fmt.Sprintf("服务器模式必须是以下之一: %s", strings.Join(validModes, ", ")),
			"INVALID_MODE")
	}

	// 验证超时设置
	if config.ReadTimeout <= 0 {
		result.addError("Server.ReadTimeout", "读取超时必须大于0", "INVALID_TIMEOUT")
	}
	if config.WriteTimeout <= 0 {
		result.addError("Server.WriteTimeout", "写入超时必须大于0", "INVALID_TIMEOUT")
	}
	if config.IdleTimeout <= 0 {
		result.addError("Server.IdleTimeout", "空闲超时必须大于0", "INVALID_TIMEOUT")
	}
}

// validateDatabaseConfig 验证数据库配置
func (v *EnhancedValidator) validateDatabaseConfig(config *DatabaseConfig, result *ValidationResult) {
	validDrivers := []string{"postgres", "postgresql"}
	if !contains(validDrivers, config.Driver) {
		result.addError("Database.Driver",
			fmt.Sprintf("数据库驱动必须是以下之一: %s", strings.Join(validDrivers, ", ")),
			"INVALID_DRIVER")
	}

	if config.Host == "" {
		result.addError("Database.Host", "数据库主机不能为空", "REQUIRED_FIELD")
	}

	if config.Port <= 0 || config.Port > 65535 {
		result.addError("Database.Port", "数据库端口必须在1-65535之间", "INVALID_PORT")
	}

	if config.Database == "" {
		result.addError("Database.Database", "数据库名称不能为空", "REQUIRED_FIELD")
	}

	if config.Username == "" {
		result.addError("Database.Username", "数据库用户名不能为空", "REQUIRED_FIELD")
	}

	// 验证连接池设置
	if config.MaxOpenConns <= 0 {
		result.addError("Database.MaxOpenConns", "最大连接数必须大于0", "INVALID_POOL_SIZE")
	}
	if config.MaxIdleConns <= 0 {
		result.addError("Database.MaxIdleConns", "最大空闲连接数必须大于0", "INVALID_POOL_SIZE")
	}
	if config.MaxIdleConns > config.MaxOpenConns {
		result.addError("Database.MaxIdleConns", "最大空闲连接数不能大于最大连接数", "INVALID_POOL_CONFIG")
	}
}

// validateDragonflyDBConfig 验证DragonflyDB配置
func (v *EnhancedValidator) validateDragonflyDBConfig(config *DragonflyDBConfig, result *ValidationResult) {
	if config.Host == "" {
		result.addError("DragonflyDB.Host", "DragonflyDB主机不能为空", "REQUIRED_FIELD")
	}

	if config.Port <= 0 || config.Port > 65535 {
		result.addError("DragonflyDB.Port", "DragonflyDB端口必须在1-65535之间", "INVALID_PORT")
	}

	if config.Database < 0 || config.Database > 15 {
		result.addError("DragonflyDB.Database", "DragonflyDB数据库索引必须在0-15之间", "INVALID_DB_INDEX")
	}

	if config.PoolSize <= 0 {
		result.addError("DragonflyDB.PoolSize", "连接池大小必须大于0", "INVALID_POOL_SIZE")
	}

	if config.MinIdleConns < 0 {
		result.addError("DragonflyDB.MinIdleConns", "最小空闲连接数不能小于0", "INVALID_POOL_SIZE")
	}

	if config.MinIdleConns > config.PoolSize {
		result.addError("DragonflyDB.MinIdleConns", "最小空闲连接数不能大于连接池大小", "INVALID_POOL_CONFIG")
	}
}

// validateLoggerConfig 验证日志配置
func (v *EnhancedValidator) validateLoggerConfig(config *LoggerConfig, result *ValidationResult) {
	validLevels := []string{"debug", "info", "warn", "error"}
	if !contains(validLevels, config.Level) {
		result.addError("Logger.Level",
			fmt.Sprintf("日志级别必须是以下之一: %s", strings.Join(validLevels, ", ")),
			"INVALID_LOG_LEVEL")
	}

	validFormats := []string{"json", "text"}
	if !contains(validFormats, config.Format) {
		result.addError("Logger.Format",
			fmt.Sprintf("日志格式必须是以下之一: %s", strings.Join(validFormats, ", ")),
			"INVALID_LOG_FORMAT")
	}

	validOutputs := []string{"stdout", "stderr", "file"}
	if !contains(validOutputs, config.Output) {
		result.addError("Logger.Output",
			fmt.Sprintf("日志输出必须是以下之一: %s", strings.Join(validOutputs, ", ")),
			"INVALID_LOG_OUTPUT")
	}

	// 如果输出到文件，验证文件名
	if config.Output == "file" && config.Filename == "" {
		result.addError("Logger.Filename", "输出到文件时必须指定文件名", "REQUIRED_FILENAME")
	}

	// 验证日志轮转设置
	if config.MaxSize <= 0 {
		result.addError("Logger.MaxSize", "日志文件最大大小必须大于0", "INVALID_FILE_SIZE")
	}
	if config.MaxBackups < 0 {
		result.addError("Logger.MaxBackups", "日志备份数量不能小于0", "INVALID_BACKUP_COUNT")
	}
	if config.MaxAge < 0 {
		result.addError("Logger.MaxAge", "日志保留天数不能小于0", "INVALID_RETENTION_DAYS")
	}
}

// validateAuthConfig 验证认证配置
func (v *EnhancedValidator) validateAuthConfig(config *AuthConfig, result *ValidationResult) {
	if config.CookieName == "" {
		result.addError("Auth.CookieName", "Cookie名称不能为空", "REQUIRED_FIELD")
	}

	if config.CookiePath == "" {
		result.addError("Auth.CookiePath", "Cookie路径不能为空", "REQUIRED_FIELD")
	}

	validSameSite := []string{"Strict", "Lax", "None"}
	if !contains(validSameSite, config.CookieSameSite) {
		result.addError("Auth.CookieSameSite",
			fmt.Sprintf("Cookie SameSite必须是以下之一: %s", strings.Join(validSameSite, ", ")),
			"INVALID_SAME_SITE")
	}

	if config.SessionTimeout <= 0 {
		result.addError("Auth.SessionTimeout", "会话超时必须大于0", "INVALID_TIMEOUT")
	}
}

// ValidationResult 验证结果
type ValidationResult struct {
	IsValid bool              `json:"is_valid"`
	Errors  []ValidationError `json:"errors"`
}

// ValidationError 验证错误
type ValidationError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
	Code    string `json:"code"`
}

// addError 添加验证错误
func (r *ValidationResult) addError(field, message, code string) {
	r.IsValid = false
	r.Errors = append(r.Errors, ValidationError{
		Field:   field,
		Message: message,
		Code:    code,
	})
}

// GetErrorsByField 按字段获取错误
func (r *ValidationResult) GetErrorsByField(field string) []ValidationError {
	var errors []ValidationError
	for _, err := range r.Errors {
		if err.Field == field {
			errors = append(errors, err)
		}
	}
	return errors
}

// GetErrorMessages 获取所有错误消息
func (r *ValidationResult) GetErrorMessages() []string {
	var messages []string
	for _, err := range r.Errors {
		messages = append(messages, fmt.Sprintf("%s: %s", err.Field, err.Message))
	}
	return messages
}

// 预定义验证规则实现

// EnvironmentRule 环境验证规则
type EnvironmentRule struct{}

func (r EnvironmentRule) Name() string { return "environment" }

func (r EnvironmentRule) Validate(value interface{}) error {
	env, ok := value.(string)
	if !ok {
		return fmt.Errorf("environment must be a string")
	}

	validEnvs := []string{"development", "test", "staging", "production"}
	if !contains(validEnvs, env) {
		return fmt.Errorf("environment must be one of: %s", strings.Join(validEnvs, ", "))
	}

	return nil
}

// ServerModeRule 服务器模式验证规则
type ServerModeRule struct{}

func (r ServerModeRule) Name() string { return "server_mode" }

func (r ServerModeRule) Validate(value interface{}) error {
	mode, ok := value.(string)
	if !ok {
		return fmt.Errorf("server mode must be a string")
	}

	validModes := []string{"debug", "release", "test"}
	if !contains(validModes, mode) {
		return fmt.Errorf("server mode must be one of: %s", strings.Join(validModes, ", "))
	}

	return nil
}

// LogLevelRule 日志级别验证规则
type LogLevelRule struct{}

func (r LogLevelRule) Name() string { return "log_level" }

func (r LogLevelRule) Validate(value interface{}) error {
	level, ok := value.(string)
	if !ok {
		return fmt.Errorf("log level must be a string")
	}

	validLevels := []string{"debug", "info", "warn", "error"}
	if !contains(validLevels, level) {
		return fmt.Errorf("log level must be one of: %s", strings.Join(validLevels, ", "))
	}

	return nil
}

// LogFormatRule 日志格式验证规则
type LogFormatRule struct{}

func (r LogFormatRule) Name() string { return "log_format" }

func (r LogFormatRule) Validate(value interface{}) error {
	format, ok := value.(string)
	if !ok {
		return fmt.Errorf("log format must be a string")
	}

	validFormats := []string{"json", "text"}
	if !contains(validFormats, format) {
		return fmt.Errorf("log format must be one of: %s", strings.Join(validFormats, ", "))
	}

	return nil
}

// LogOutputRule 日志输出验证规则
type LogOutputRule struct{}

func (r LogOutputRule) Name() string { return "log_output" }

func (r LogOutputRule) Validate(value interface{}) error {
	output, ok := value.(string)
	if !ok {
		return fmt.Errorf("log output must be a string")
	}

	validOutputs := []string{"stdout", "stderr", "file"}
	if !contains(validOutputs, output) {
		return fmt.Errorf("log output must be one of: %s", strings.Join(validOutputs, ", "))
	}

	return nil
}

// HostnameRule 主机名验证规则
type HostnameRule struct{}

func (r HostnameRule) Name() string { return "hostname" }

func (r HostnameRule) Validate(value interface{}) error {
	hostname, ok := value.(string)
	if !ok {
		return fmt.Errorf("hostname must be a string")
	}

	if hostname == "" {
		return nil // 空值由required规则处理
	}

	// 检查是否为有效的主机名或IP地址
	if net.ParseIP(hostname) != nil {
		return nil // 有效的IP地址
	}

	// 验证主机名格式
	hostnameRegex := regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?(\.[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?)*$`)
	if !hostnameRegex.MatchString(hostname) {
		return fmt.Errorf("invalid hostname or IP address")
	}

	return nil
}

// URLRule URL验证规则
type URLRule struct{}

func (r URLRule) Name() string { return "url" }

func (r URLRule) Validate(value interface{}) error {
	urlStr, ok := value.(string)
	if !ok {
		return fmt.Errorf("URL must be a string")
	}

	if urlStr == "" {
		return nil // 空值由required规则处理
	}

	_, err := url.Parse(urlStr)
	if err != nil {
		return fmt.Errorf("invalid URL format")
	}

	return nil
}

// contains 检查切片是否包含指定元素
func contains(slice []string, item string) bool {
	for _, s := range slice {
		if s == item {
			return true
		}
	}
	return false
}
