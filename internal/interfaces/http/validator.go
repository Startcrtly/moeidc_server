package http

import (
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"time"
)

// RequestValidator 请求验证器
type RequestValidator struct {
	emailRegex  *regexp.Regexp
	phoneRegex  *regexp.Regexp
	domainRegex *regexp.Regexp
}

// NewRequestValidator 创建请求验证器
func NewRequestValidator() *RequestValidator {
	return &RequestValidator{
		emailRegex:  regexp.MustCompile(`^[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}$`),
		phoneRegex:  regexp.MustCompile(`^1[3-9]\d{9}$`),
		domainRegex: regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?(\.[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?)*$`),
	}
}

// ValidateStruct 验证结构体
func (v *RequestValidator) ValidateStruct(s interface{}) error {
	val := reflect.ValueOf(s)
	if val.Kind() == reflect.Ptr {
		val = val.Elem()
	}

	if val.Kind() != reflect.Struct {
		return fmt.Errorf("expected struct, got %s", val.Kind())
	}

	typ := val.Type()
	var errors []string

	for i := 0; i < val.NumField(); i++ {
		field := val.Field(i)
		fieldType := typ.Field(i)

		// 跳过未导出的字段
		if !field.CanInterface() {
			continue
		}

		// 获取验证标签
		validateTag := fieldType.Tag.Get("validate")
		if validateTag == "" {
			continue
		}

		// 解析验证规则
		rules := strings.Split(validateTag, ",")
		for _, rule := range rules {
			rule = strings.TrimSpace(rule)
			if err := v.validateField(field, fieldType.Name, rule); err != nil {
				errors = append(errors, err.Error())
			}
		}
	}

	if len(errors) > 0 {
		return fmt.Errorf("validation errors: %s", strings.Join(errors, "; "))
	}

	return nil
}

// validateField 验证字段
func (v *RequestValidator) validateField(field reflect.Value, fieldName, rule string) error {
	switch {
	case rule == "required":
		return v.validateRequired(field, fieldName)
	case strings.HasPrefix(rule, "min="):
		return v.validateMin(field, fieldName, rule)
	case strings.HasPrefix(rule, "max="):
		return v.validateMax(field, fieldName, rule)
	case rule == "email":
		return v.validateEmail(field, fieldName)
	case rule == "phone":
		return v.validatePhone(field, fieldName)
	case rule == "domain":
		return v.validateDomain(field, fieldName)
	case rule == "url":
		return v.validateURL(field, fieldName)
	default:
		return nil
	}
}

// validateRequired 验证必填字段
func (v *RequestValidator) validateRequired(field reflect.Value, fieldName string) error {
	if v.isEmpty(field) {
		return fmt.Errorf("%s is required", fieldName)
	}
	return nil
}

// validateMin 验证最小值/长度
func (v *RequestValidator) validateMin(field reflect.Value, fieldName, rule string) error {
	parts := strings.Split(rule, "=")
	if len(parts) != 2 {
		return nil
	}

	var minVal int
	if _, err := fmt.Sscanf(parts[1], "%d", &minVal); err != nil {
		return nil
	}

	switch field.Kind() {
	case reflect.String:
		if len(field.String()) < minVal {
			return fmt.Errorf("%s must be at least %d characters", fieldName, minVal)
		}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if field.Int() < int64(minVal) {
			return fmt.Errorf("%s must be at least %d", fieldName, minVal)
		}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if field.Uint() < uint64(minVal) {
			return fmt.Errorf("%s must be at least %d", fieldName, minVal)
		}
	case reflect.Float32, reflect.Float64:
		if field.Float() < float64(minVal) {
			return fmt.Errorf("%s must be at least %f", fieldName, float64(minVal))
		}
	case reflect.Slice, reflect.Array:
		if field.Len() < minVal {
			return fmt.Errorf("%s must have at least %d items", fieldName, minVal)
		}
	}

	return nil
}

// validateMax 验证最大值/长度
func (v *RequestValidator) validateMax(field reflect.Value, fieldName, rule string) error {
	parts := strings.Split(rule, "=")
	if len(parts) != 2 {
		return nil
	}

	var maxVal int
	if _, err := fmt.Sscanf(parts[1], "%d", &maxVal); err != nil {
		return nil
	}

	switch field.Kind() {
	case reflect.String:
		if len(field.String()) > maxVal {
			return fmt.Errorf("%s must be at most %d characters", fieldName, maxVal)
		}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if field.Int() > int64(maxVal) {
			return fmt.Errorf("%s must be at most %d", fieldName, maxVal)
		}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if field.Uint() > uint64(maxVal) {
			return fmt.Errorf("%s must be at most %d", fieldName, maxVal)
		}
	case reflect.Float32, reflect.Float64:
		if field.Float() > float64(maxVal) {
			return fmt.Errorf("%s must be at most %f", fieldName, float64(maxVal))
		}
	case reflect.Slice, reflect.Array:
		if field.Len() > maxVal {
			return fmt.Errorf("%s must have at most %d items", fieldName, maxVal)
		}
	}

	return nil
}

// validateEmail 验证邮箱格式
func (v *RequestValidator) validateEmail(field reflect.Value, fieldName string) error {
	if field.Kind() != reflect.String {
		return nil
	}

	email := field.String()
	if email == "" {
		return nil // 空值由required规则处理
	}

	if !v.emailRegex.MatchString(email) {
		return fmt.Errorf("%s must be a valid email address", fieldName)
	}

	return nil
}

// validatePhone 验证手机号格式
func (v *RequestValidator) validatePhone(field reflect.Value, fieldName string) error {
	if field.Kind() != reflect.String {
		return nil
	}

	phone := field.String()
	if phone == "" {
		return nil // 空值由required规则处理
	}

	if !v.phoneRegex.MatchString(phone) {
		return fmt.Errorf("%s must be a valid Chinese mobile phone number", fieldName)
	}

	return nil
}

// validateDomain 验证域名格式
func (v *RequestValidator) validateDomain(field reflect.Value, fieldName string) error {
	if field.Kind() != reflect.String {
		return nil
	}

	domain := field.String()
	if domain == "" {
		return nil // 空值由required规则处理
	}

	if !v.domainRegex.MatchString(domain) {
		return fmt.Errorf("%s must be a valid domain name", fieldName)
	}

	return nil
}

// validateURL 验证URL格式
func (v *RequestValidator) validateURL(field reflect.Value, fieldName string) error {
	if field.Kind() != reflect.String {
		return nil
	}

	url := field.String()
	if url == "" {
		return nil // 空值由required规则处理
	}

	// 简单的URL验证
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		return fmt.Errorf("%s must be a valid URL starting with http:// or https://", fieldName)
	}

	return nil
}

// isEmpty 检查字段是否为空
func (v *RequestValidator) isEmpty(field reflect.Value) bool {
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
	case reflect.Struct:
		// 对于时间类型的特殊处理
		if field.Type() == reflect.TypeOf(time.Time{}) {
			return field.Interface().(time.Time).IsZero()
		}
		return false
	default:
		return false
	}
}