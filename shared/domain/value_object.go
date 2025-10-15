package domain

import (
	"fmt"
	"regexp"
	"strings"
)

// ValueObject 值对象基接口
type ValueObject interface {
	Equals(other ValueObject) bool
	String() string
}

// Email 邮箱值对象
type Email struct {
	value string
}

// emailRegex 邮箱正则表达式
var emailRegex = regexp.MustCompile(`^[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}$`)

// NewEmail 创建新的邮箱值对象
func NewEmail(email string) (*Email, error) {
	if email == "" {
		return nil, NewValidationError("email cannot be empty")
	}

	// 去除首尾空格并转为小写
	email = strings.ToLower(strings.TrimSpace(email))

	// 验证邮箱格式
	if !emailRegex.MatchString(email) {
		return nil, NewValidationError("invalid email format")
	}

	return &Email{value: email}, nil
}

// Value 获取邮箱值
func (e *Email) Value() string {
	return e.value
}

// String 实现Stringer接口
func (e *Email) String() string {
	return e.value
}

// Equals 比较两个邮箱是否相等
func (e *Email) Equals(other ValueObject) bool {
	if otherEmail, ok := other.(*Email); ok {
		return e.value == otherEmail.value
	}
	return false
}

// Domain 获取邮箱域名
func (e *Email) Domain() string {
	parts := strings.Split(e.value, "@")
	if len(parts) != 2 {
		return ""
	}
	return parts[1]
}

// LocalPart 获取邮箱本地部分
func (e *Email) LocalPart() string {
	parts := strings.Split(e.value, "@")
	if len(parts) != 2 {
		return ""
	}
	return parts[0]
}

// PhoneNumber 手机号值对象
type PhoneNumber struct {
	value string
}

// phoneRegex 中国手机号正则表达式
var phoneRegex = regexp.MustCompile(`^1[3-9]\d{9}$`)

// NewPhoneNumber 创建新的手机号值对象
func NewPhoneNumber(phone string) (*PhoneNumber, error) {
	if phone == "" {
		return nil, NewValidationError("phone number cannot be empty")
	}

	// 去除空格和特殊字符
	phone = strings.ReplaceAll(phone, " ", "")
	phone = strings.ReplaceAll(phone, "-", "")
	phone = strings.ReplaceAll(phone, "+86", "")

	// 验证手机号格式
	if !phoneRegex.MatchString(phone) {
		return nil, NewValidationError("invalid phone number format")
	}

	return &PhoneNumber{value: phone}, nil
}

// Value 获取手机号值
func (p *PhoneNumber) Value() string {
	return p.value
}

// String 实现Stringer接口
func (p *PhoneNumber) String() string {
	return p.value
}

// Equals 比较两个手机号是否相等
func (p *PhoneNumber) Equals(other ValueObject) bool {
	if otherPhone, ok := other.(*PhoneNumber); ok {
		return p.value == otherPhone.value
	}
	return false
}

// Formatted 获取格式化的手机号
func (p *PhoneNumber) Formatted() string {
	if len(p.value) == 11 {
		return fmt.Sprintf("%s-%s-%s", p.value[:3], p.value[3:7], p.value[7:])
	}
	return p.value
}

// Username 用户名值对象
type Username struct {
	value string
}

// usernameRegex 用户名正则表达式（字母、数字、下划线，3-20位）
var usernameRegex = regexp.MustCompile(`^[a-zA-Z0-9_]{3,20}$`)

// NewUsername 创建新的用户名值对象
func NewUsername(username string) (*Username, error) {
	if username == "" {
		return nil, NewValidationError("username cannot be empty")
	}

	// 去除首尾空格
	username = strings.TrimSpace(username)

	// 验证用户名格式
	if !usernameRegex.MatchString(username) {
		return nil, NewValidationError("username must be 3-20 characters long and contain only letters, numbers, and underscores")
	}

	return &Username{value: username}, nil
}

// Value 获取用户名值
func (u *Username) Value() string {
	return u.value
}

// String 实现Stringer接口
func (u *Username) String() string {
	return u.value
}

// Equals 比较两个用户名是否相等
func (u *Username) Equals(other ValueObject) bool {
	if otherUsername, ok := other.(*Username); ok {
		return u.value == otherUsername.value
	}
	return false
}

// Password 密码值对象
type Password struct {
	hashedValue string
}

// NewPassword 创建新的密码值对象（需要传入已哈希的密码）
func NewPassword(hashedPassword string) (*Password, error) {
	if hashedPassword == "" {
		return nil, NewValidationError("password hash cannot be empty")
	}

	return &Password{hashedValue: hashedPassword}, nil
}

// HashedValue 获取哈希后的密码值
func (p *Password) HashedValue() string {
	return p.hashedValue
}

// String 实现Stringer接口（不返回实际密码）
func (p *Password) String() string {
	return "[PROTECTED]"
}

// Equals 比较两个密码是否相等
func (p *Password) Equals(other ValueObject) bool {
	if otherPassword, ok := other.(*Password); ok {
		return p.hashedValue == otherPassword.hashedValue
	}
	return false
}