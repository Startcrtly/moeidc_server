package totp

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// TOTPValidator TOTP验证器
type TOTPValidator struct {
	generator *TOTPGenerator
	config    *TOTPConfig
}

// NewTOTPValidator 创建TOTP验证器
func NewTOTPValidator(config *TOTPConfig) *TOTPValidator {
	return &TOTPValidator{
		generator: NewTOTPGenerator(config),
		config:    config,
	}
}

// ValidateCode 验证TOTP代码
func (v *TOTPValidator) ValidateCode(secret, code string, timestamp time.Time) (*ValidationResult, error) {
	result := &ValidationResult{
		Valid:     false,
		Timestamp: timestamp,
		Window:    0,
	}

	// 验证输入参数
	if err := v.validateInput(secret, code); err != nil {
		result.Error = err.Error()
		return result, err
	}

	// 获取时间窗口列表
	windows := v.generator.GetTimeWindows(timestamp)

	// 在每个时间窗口中验证代码
	for i, window := range windows {
		windowTime := time.Unix(window*int64(v.config.Period), 0)
		expectedCode, err := v.generator.GenerateCode(secret, windowTime)
		if err != nil {
			result.Error = fmt.Sprintf("failed to generate code for window %d: %v", window, err)
			continue
		}

		// 使用常量时间比较防止时间攻击
		if v.constantTimeCompare(code, expectedCode) {
			result.Valid = true
			result.Window = i - v.config.Skew // 相对于当前窗口的偏移
			return result, nil
		}
	}

	result.Error = "invalid TOTP code"
	return result, nil
}

// ValidateCurrentCode 验证当前时间的TOTP代码
func (v *TOTPValidator) ValidateCurrentCode(secret, code string) (*ValidationResult, error) {
	return v.ValidateCode(secret, code, time.Now())
}

// ValidateCodeWithSkew 使用自定义时间偏移验证TOTP代码
func (v *TOTPValidator) ValidateCodeWithSkew(secret, code string, timestamp time.Time, skew int) (*ValidationResult, error) {
	// 临时修改配置中的skew值
	originalSkew := v.config.Skew
	v.config.Skew = skew
	defer func() {
		v.config.Skew = originalSkew
	}()

	return v.ValidateCode(secret, code, timestamp)
}

// IsCodeExpired 检查代码是否已过期
func (v *TOTPValidator) IsCodeExpired(timestamp time.Time, maxAge time.Duration) bool {
	return time.Since(timestamp) > maxAge
}

// GetNextValidTime 获取下一个有效时间窗口的开始时间
func (v *TOTPValidator) GetNextValidTime(timestamp time.Time) time.Time {
	currentWindow := timestamp.Unix() / int64(v.config.Period)
	nextWindow := currentWindow + 1
	return time.Unix(nextWindow*int64(v.config.Period), 0)
}

// GetRemainingTime 获取当前时间窗口的剩余时间
func (v *TOTPValidator) GetRemainingTime(timestamp time.Time) time.Duration {
	nextValidTime := v.GetNextValidTime(timestamp)
	return nextValidTime.Sub(timestamp)
}

// validateInput 验证输入参数
func (v *TOTPValidator) validateInput(secret, code string) error {
	// 验证密钥格式
	if err := v.generator.ValidateSecretFormat(secret); err != nil {
		return fmt.Errorf("invalid secret: %w", err)
	}

	// 验证代码格式
	if err := v.validateCodeFormat(code); err != nil {
		return fmt.Errorf("invalid code format: %w", err)
	}

	return nil
}

// validateCodeFormat 验证TOTP代码格式
func (v *TOTPValidator) validateCodeFormat(code string) error {
	// 移除空格和特殊字符
	code = strings.TrimSpace(code)
	
	if len(code) != v.config.Digits {
		return fmt.Errorf("code must be %d digits, got %d", v.config.Digits, len(code))
	}

	// 验证是否为纯数字
	if _, err := strconv.Atoi(code); err != nil {
		return fmt.Errorf("code must contain only digits: %w", err)
	}

	return nil
}

// constantTimeCompare 常量时间字符串比较，防止时间攻击
func (v *TOTPValidator) constantTimeCompare(a, b string) bool {
	if len(a) != len(b) {
		return false
	}

	var result byte
	for i := 0; i < len(a); i++ {
		result |= a[i] ^ b[i]
	}

	return result == 0
}

// ValidateCodeStrength 验证代码强度（检查是否为弱代码）
func (v *TOTPValidator) ValidateCodeStrength(code string) error {
	// 检查是否为连续数字
	if v.isSequentialDigits(code) {
		return fmt.Errorf("code contains sequential digits")
	}

	// 检查是否为重复数字
	if v.isRepeatingDigits(code) {
		return fmt.Errorf("code contains repeating digits")
	}

	return nil
}

// isSequentialDigits 检查是否为连续数字
func (v *TOTPValidator) isSequentialDigits(code string) bool {
	if len(code) < 3 {
		return false
	}

	for i := 0; i < len(code)-2; i++ {
		if code[i+1] == code[i]+1 && code[i+2] == code[i]+2 {
			return true
		}
	}

	return false
}

// isRepeatingDigits 检查是否为重复数字
func (v *TOTPValidator) isRepeatingDigits(code string) bool {
	if len(code) < 3 {
		return false
	}

	charCount := make(map[rune]int)
	for _, char := range code {
		charCount[char]++
		if charCount[char] >= 3 {
			return true
		}
	}

	return false
}