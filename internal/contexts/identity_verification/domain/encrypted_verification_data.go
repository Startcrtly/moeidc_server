package domain

import (
	"crypto/sha256"
	"fmt"
	"moeserver/shared/domain"
	"regexp"
	"strings"
)

// EncryptedVerificationData 加密的实名认证数据值对象
type EncryptedVerificationData struct {
	encryptedRealName    string // AES-256-GCM加密的真实姓名
	encryptedIDNumber    string // AES-256-GCM加密的身份证号码
	hashedRealName       string // 用于搜索的姓名哈希值
	hashedIDNumber       string // 用于去重的身份证号码哈希值
	encryptionKeyVersion int    // 加密密钥版本
}

// idNumberRegex 中国身份证号码正则表达式
var idNumberRegex = regexp.MustCompile(`^[1-9]\d{5}(18|19|20)\d{2}((0[1-9])|(1[0-2]))(([0-2][1-9])|10|20|30|31)\d{3}[0-9Xx]$`)

// NewEncryptedVerificationData 创建新的加密认证数据
func NewEncryptedVerificationData(
	encryptedRealName,
	encryptedIDNumber,
	hashedRealName,
	hashedIDNumber string,
	encryptionKeyVersion int,
) (*EncryptedVerificationData, error) {
	if encryptedRealName == "" {
		return nil, domain.NewValidationError("encrypted real name cannot be empty")
	}
	
	if encryptedIDNumber == "" {
		return nil, domain.NewValidationError("encrypted ID number cannot be empty")
	}
	
	if hashedRealName == "" {
		return nil, domain.NewValidationError("hashed real name cannot be empty")
	}
	
	if hashedIDNumber == "" {
		return nil, domain.NewValidationError("hashed ID number cannot be empty")
	}
	
	if encryptionKeyVersion <= 0 {
		return nil, domain.NewValidationError("encryption key version must be positive")
	}
	
	return &EncryptedVerificationData{
		encryptedRealName:    encryptedRealName,
		encryptedIDNumber:    encryptedIDNumber,
		hashedRealName:       hashedRealName,
		hashedIDNumber:       hashedIDNumber,
		encryptionKeyVersion: encryptionKeyVersion,
	}, nil
}

// EncryptedRealName 获取加密的真实姓名
func (e *EncryptedVerificationData) EncryptedRealName() string {
	return e.encryptedRealName
}

// EncryptedIDNumber 获取加密的身份证号码
func (e *EncryptedVerificationData) EncryptedIDNumber() string {
	return e.encryptedIDNumber
}

// HashedRealName 获取姓名哈希值
func (e *EncryptedVerificationData) HashedRealName() string {
	return e.hashedRealName
}

// HashedIDNumber 获取身份证号码哈希值
func (e *EncryptedVerificationData) HashedIDNumber() string {
	return e.hashedIDNumber
}

// EncryptionKeyVersion 获取加密密钥版本
func (e *EncryptedVerificationData) EncryptionKeyVersion() int {
	return e.encryptionKeyVersion
}

// Equals 比较两个加密数据是否相等
func (e *EncryptedVerificationData) Equals(other domain.ValueObject) bool {
	if otherData, ok := other.(*EncryptedVerificationData); ok {
		return e.hashedRealName == otherData.hashedRealName &&
			e.hashedIDNumber == otherData.hashedIDNumber &&
			e.encryptionKeyVersion == otherData.encryptionKeyVersion
	}
	return false
}

// String 实现Stringer接口（不返回敏感信息）
func (e *EncryptedVerificationData) String() string {
	return fmt.Sprintf("[ENCRYPTED_DATA:version=%d]", e.encryptionKeyVersion)
}

// ValidateRealName 验证真实姓名格式（在加密前调用）
func ValidateRealName(realName string) error {
	if realName == "" {
		return domain.NewValidationError("real name cannot be empty")
	}
	
	// 去除首尾空格
	realName = strings.TrimSpace(realName)
	
	// 检查长度（中文姓名通常2-4个字符）
	if len([]rune(realName)) < 2 || len([]rune(realName)) > 10 {
		return domain.NewValidationError("real name must be between 2 and 10 characters")
	}
	
	// 检查是否包含特殊字符（只允许中文、英文字母和·）
	for _, r := range realName {
		if !((r >= 0x4e00 && r <= 0x9fff) || // 中文字符
			(r >= 'a' && r <= 'z') || // 小写英文
			(r >= 'A' && r <= 'Z') || // 大写英文
			r == '·') { // 中间点（用于少数民族姓名）
			return domain.NewValidationError("real name contains invalid characters")
		}
	}
	
	return nil
}

// ValidateIDNumber 验证身份证号码格式（在加密前调用）
func ValidateIDNumber(idNumber string) error {
	if idNumber == "" {
		return domain.NewValidationError("ID number cannot be empty")
	}
	
	// 去除空格
	idNumber = strings.ReplaceAll(idNumber, " ", "")
	
	// 验证格式
	if !idNumberRegex.MatchString(idNumber) {
		return domain.NewValidationError("invalid ID number format")
	}
	
	// 验证校验码
	if !validateIDNumberChecksum(idNumber) {
		return domain.NewValidationError("invalid ID number checksum")
	}
	
	return nil
}

// validateIDNumberChecksum 验证身份证号码校验码
func validateIDNumberChecksum(idNumber string) bool {
	if len(idNumber) != 18 {
		return false
	}
	
	// 权重因子
	weights := []int{7, 9, 10, 5, 8, 4, 2, 1, 6, 3, 7, 9, 10, 5, 8, 4, 2}
	// 校验码对应表
	checksums := []string{"1", "0", "X", "9", "8", "7", "6", "5", "4", "3", "2"}
	
	sum := 0
	for i := 0; i < 17; i++ {
		digit := int(idNumber[i] - '0')
		sum += digit * weights[i]
	}
	
	expectedChecksum := checksums[sum%11]
	actualChecksum := strings.ToUpper(string(idNumber[17]))
	
	return expectedChecksum == actualChecksum
}

// HashString 生成字符串的SHA-256哈希值
func HashString(input string) string {
	hash := sha256.Sum256([]byte(input))
	return fmt.Sprintf("%x", hash)
}

// CreateHashedData 创建哈希数据（用于搜索和去重）
func CreateHashedData(realName, idNumber string) (hashedRealName, hashedIDNumber string, err error) {
	if err := ValidateRealName(realName); err != nil {
		return "", "", err
	}
	
	if err := ValidateIDNumber(idNumber); err != nil {
		return "", "", err
	}
	
	// 标准化处理
	realName = strings.TrimSpace(realName)
	idNumber = strings.ReplaceAll(idNumber, " ", "")
	idNumber = strings.ToUpper(idNumber) // 确保X为大写
	
	// 生成哈希值
	hashedRealName = HashString(realName)
	hashedIDNumber = HashString(idNumber)
	
	return hashedRealName, hashedIDNumber, nil
}