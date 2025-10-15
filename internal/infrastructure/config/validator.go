package config

import (
	"fmt"
	"net"
	"net/url"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ValidationRule 验证规则接口
type ValidationRule interface {
	Validate(value interface{}) error
	Name() string
}

// Validator 配置验证器
type Validator struct {
	rules map[string][]ValidationRule
}

// NewValidator 创建配置验证器
func NewValidator() *Validator {
	return &Validator{
		rules: make(map[string][]ValidationRule),
	}
}

// AddRule 添加验证规则
func (v *Validator) AddRule(fieldPath string, rule ValidationRule) {
	v.rules[fieldPath] = append(v.rules[fieldPath], rule)
}

// Validate 验证配置
func (v *Validator) Validate(config *Config) error {
	var errors []string

	// 使用反射遍历配置结构
	if err := v.validateStruct(reflect.ValueOf(config).Elem(), ""); err != nil {
		errors = append(errors, err.Error())
	}

	// 执行自定义验证规则
	for fieldPath, rules := range v.rules {
		value := v.getFieldValue(config, fieldPath)
		for _, rule := range rules {
			if err := rule.Validate(value); err != nil {
				errors = append(errors, fmt.Sprintf("%s: %s", fieldPath, err.Error()))
			}
		}
	}

	if len(errors) > 0 {
		return fmt.Errorf("configuration validation failed: %s", strings.Join(errors, "; "))
	}

	return nil
}

// validateStruct 递归验证结构体
func (v *Validator) validateStruct(value reflect.Value, prefix string) error {
	if value.Kind() != reflect.Struct {
		return nil
	}

	var errors []string
	valueType := value.Type()

	for i := 0; i < value.NumField(); i++ {
		field := value.Field(i)
		fieldType := valueType.Field(i)

		// 构建字段路径
		fieldPath := fieldType.Name
		if prefix != "" {
			fieldPath = prefix + "." + fieldType.Name
		}

		// 递归处理嵌套结构体
		if field.Kind() == reflect.Struct {
			if err := v.validateStruct(field, fieldPath); err != nil {
				errors = append(errors, err.Error())
			}
			continue
		}

		// 验证字段
		if err := v.validateField(field, fieldType, fieldPath); err != nil {
			errors = append(errors, err.Error())
		}
	}

	if len(errors) > 0 {
		return fmt.Errorf("%s", strings.Join(errors, "; "))
	}

	return nil
}

// validateField 验证单个字段
func (v *Validator) validateField(field reflect.Value, fieldType reflect.StructField, fieldPath string) error {
	// 获取验证标签
	validateTag := fieldType.Tag.Get("validate")
	if validateTag == "" {
		return nil
	}

	// 解析验证规则
	rules := strings.Split(validateTag, ",")
	for _, rule := range rules {
		rule = strings.TrimSpace(rule)
		if err := v.applyValidationRule(field, rule, fieldPath); err != nil {
			return err
		}
	}

	return nil
}

// applyValidationRule 应用验证规则
func (v *Validator) applyValidationRule(field reflect.Value, rule, fieldPath string) error {
	parts := strings.SplitN(rule, "=", 2)
	ruleName := parts[0]
	ruleValue := ""
	if len(parts) > 1 {
		ruleValue = parts[1]
	}

	switch ruleName {
	case "required":
		return v.validateRequired(field, fieldPath)
	case "min":
		return v.validateMin(field, ruleValue, fieldPath)
	case "max":
		return v.validateMax(field, ruleValue, fieldPath)
	case "range":
		return v.validateRange(field, ruleValue, fieldPath)
	case "oneof":
		return v.validateOneOf(field, ruleValue, fieldPath)
	case "url":
		return v.validateURL(field, fieldPath)
	case "hostname":
		return v.validateHostname(field, fieldPath)
	case "port":
		return v.validatePort(field, fieldPath)
	case "duration":
		return v.validateDuration(field, fieldPath)
	default:
		return fmt.Errorf("unknown validation rule: %s", ruleName)
	}
}

// validateRequired 验证必填字段
func (v *Validator) validateRequired(field reflect.Value, fieldPath string) error {
	if v.isZeroValue(field) {
		return fmt.Errorf("%s is required", fieldPath)
	}
	return nil
}

// validateMin 验证最小值
func (v *Validator) validateMin(field reflect.Value, ruleValue, fieldPath string) error {
	minVal, err := strconv.ParseFloat(ruleValue, 64)
	if err != nil {
		return fmt.Errorf("invalid min rule value: %s", ruleValue)
	}

	switch field.Kind() {
	case reflect.String:
		if float64(len(field.String())) < minVal {
			return fmt.Errorf("%s must be at least %.0f characters", fieldPath, minVal)
		}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if float64(field.Int()) < minVal {
			return fmt.Errorf("%s must be at least %.0f", fieldPath, minVal)
		}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if float64(field.Uint()) < minVal {
			return fmt.Errorf("%s must be at least %.0f", fieldPath, minVal)
		}
	case reflect.Float32, reflect.Float64:
		if field.Float() < minVal {
			return fmt.Errorf("%s must be at least %f", fieldPath, minVal)
		}
	}

	return nil
}

// validateMax 验证最大值
func (v *Validator) validateMax(field reflect.Value, ruleValue, fieldPath string) error {
	maxVal, err := strconv.ParseFloat(ruleValue, 64)
	if err != nil {
		return fmt.Errorf("invalid max rule value: %s", ruleValue)
	}

	switch field.Kind() {
	case reflect.String:
		if float64(len(field.String())) > maxVal {
			return fmt.Errorf("%s must be at most %.0f characters", fieldPath, maxVal)
		}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if float64(field.Int()) > maxVal {
			return fmt.Errorf("%s must be at most %.0f", fieldPath, maxVal)
		}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if float64(field.Uint()) > maxVal {
			return fmt.Errorf("%s must be at most %.0f", fieldPath, maxVal)
		}
	case reflect.Float32, reflect.Float64:
		if field.Float() > maxVal {
			return fmt.Errorf("%s must be at most %f", fieldPath, maxVal)
		}
	}

	return nil
}

// validateRange 验证范围
func (v *Validator) validateRange(field reflect.Value, ruleValue, fieldPath string) error {
	parts := strings.Split(ruleValue, "-")
	if len(parts) != 2 {
		return fmt.Errorf("invalid range rule value: %s", ruleValue)
	}

	minVal, err := strconv.ParseFloat(parts[0], 64)
	if err != nil {
		return fmt.Errorf("invalid range min value: %s", parts[0])
	}

	maxVal, err := strconv.ParseFloat(parts[1], 64)
	if err != nil {
		return fmt.Errorf("invalid range max value: %s", parts[1])
	}

	var value float64
	switch field.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		value = float64(field.Int())
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		value = float64(field.Uint())
	case reflect.Float32, reflect.Float64:
		value = field.Float()
	default:
		return fmt.Errorf("range validation not supported for type %s", field.Kind())
	}

	if value < minVal || value > maxVal {
		return fmt.Errorf("%s must be between %.0f and %.0f", fieldPath, minVal, maxVal)
	}

	return nil
}

// validateOneOf 验证枚举值
func (v *Validator) validateOneOf(field reflect.Value, ruleValue, fieldPath string) error {
	if field.Kind() != reflect.String {
		return fmt.Errorf("oneof validation only supports string fields")
	}

	allowedValues := strings.Split(ruleValue, " ")
	fieldValue := field.String()

	for _, allowed := range allowedValues {
		if fieldValue == allowed {
			return nil
		}
	}

	return fmt.Errorf("%s must be one of: %s", fieldPath, strings.Join(allowedValues, ", "))
}

// validateURL 验证URL格式
func (v *Validator) validateURL(field reflect.Value, fieldPath string) error {
	if field.Kind() != reflect.String {
		return fmt.Errorf("url validation only supports string fields")
	}

	urlStr := field.String()
	if urlStr == "" {
		return nil // 空值由required规则处理
	}

	_, err := url.Parse(urlStr)
	if err != nil {
		return fmt.Errorf("%s must be a valid URL", fieldPath)
	}

	return nil
}

// validateHostname 验证主机名
func (v *Validator) validateHostname(field reflect.Value, fieldPath string) error {
	if field.Kind() != reflect.String {
		return fmt.Errorf("hostname validation only supports string fields")
	}

	hostname := field.String()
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
		return fmt.Errorf("%s must be a valid hostname or IP address", fieldPath)
	}

	return nil
}

// validatePort 验证端口号
func (v *Validator) validatePort(field reflect.Value, fieldPath string) error {
	var port int64

	switch field.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		port = field.Int()
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		port = int64(field.Uint())
	default:
		return fmt.Errorf("port validation only supports integer fields")
	}

	if port < 1 || port > 65535 {
		return fmt.Errorf("%s must be a valid port number (1-65535)", fieldPath)
	}

	return nil
}

// validateDuration 验证时间间隔
func (v *Validator) validateDuration(field reflect.Value, fieldPath string) error {
	if field.Type() != reflect.TypeOf(time.Duration(0)) {
		return fmt.Errorf("duration validation only supports time.Duration fields")
	}

	duration := time.Duration(field.Int())
	if duration < 0 {
		return fmt.Errorf("%s must be a positive duration", fieldPath)
	}

	return nil
}

// isZeroValue 检查是否为零值
func (v *Validator) isZeroValue(field reflect.Value) bool {
	switch field.Kind() {
	case reflect.String:
		return field.String() == ""
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return field.Int() == 0
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return field.Uint() == 0
	case reflect.Float32, reflect.Float64:
		return field.Float() == 0
	case reflect.Bool:
		return !field.Bool()
	case reflect.Ptr, reflect.Interface, reflect.Slice, reflect.Map, reflect.Chan, reflect.Func:
		return field.IsNil()
	default:
		return false
	}
}

// getFieldValue 根据字段路径获取字段值
func (v *Validator) getFieldValue(config *Config, fieldPath string) interface{} {
	parts := strings.Split(fieldPath, ".")
	value := reflect.ValueOf(config).Elem()

	for _, part := range parts {
		if value.Kind() == reflect.Struct {
			value = value.FieldByName(part)
			if !value.IsValid() {
				return nil
			}
		} else {
			return nil
		}
	}

	return value.Interface()
}

// 预定义的验证规则

// RequiredRule 必填规则
type RequiredRule struct{}

func (r RequiredRule) Name() string { return "required" }

func (r RequiredRule) Validate(value interface{}) error {
	if value == nil {
		return fmt.Errorf("value is required")
	}

	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.String:
		if v.String() == "" {
			return fmt.Errorf("value is required")
		}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if v.Int() == 0 {
			return fmt.Errorf("value is required")
		}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if v.Uint() == 0 {
			return fmt.Errorf("value is required")
		}
	case reflect.Float32, reflect.Float64:
		if v.Float() == 0 {
			return fmt.Errorf("value is required")
		}
	case reflect.Bool:
		// 布尔值不需要验证必填
	default:
		if v.IsNil() {
			return fmt.Errorf("value is required")
		}
	}

	return nil
}

// PortRangeRule 端口范围规则
type PortRangeRule struct{}

func (r PortRangeRule) Name() string { return "port_range" }

func (r PortRangeRule) Validate(value interface{}) error {
	port, ok := value.(int)
	if !ok {
		return fmt.Errorf("port must be an integer")
	}

	if port < 1 || port > 65535 {
		return fmt.Errorf("port must be between 1 and 65535")
	}

	return nil
}

// DatabaseDriverRule 数据库驱动规则
type DatabaseDriverRule struct{}

func (r DatabaseDriverRule) Name() string { return "database_driver" }

func (r DatabaseDriverRule) Validate(value interface{}) error {
	driver, ok := value.(string)
	if !ok {
		return fmt.Errorf("database driver must be a string")
	}

	allowedDrivers := []string{"postgres", "postgresql"}
	for _, allowed := range allowedDrivers {
		if driver == allowed {
			return nil
		}
	}

	return fmt.Errorf("database driver must be one of: %s", strings.Join(allowedDrivers, ", "))
}
