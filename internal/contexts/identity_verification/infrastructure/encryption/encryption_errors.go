package encryption

import (
	"moeserver/shared/domain"
)

// 加密相关错误定义

var (
	// ErrEncryptionFailed 加密失败错误
	ErrEncryptionFailed = domain.NewInfrastructureError("encryption failed")
	
	// ErrDecryptionFailed 解密失败错误
	ErrDecryptionFailed = domain.NewInfrastructureError("decryption failed")
	
	// ErrInvalidKeyVersion 无效密钥版本错误
	ErrInvalidKeyVersion = domain.NewValidationError("invalid key version")
	
	// ErrKeyNotFound 密钥未找到错误
	ErrKeyNotFound = domain.NewNotFoundError("encryption key")
	
	// ErrKeyGenerationFailed 密钥生成失败错误
	ErrKeyGenerationFailed = domain.NewInfrastructureError("key generation failed")
	
	// ErrKeyRotationFailed 密钥轮换失败错误
	ErrKeyRotationFailed = domain.NewInfrastructureError("key rotation failed")
	
	// ErrInvalidCiphertext 无效密文错误
	ErrInvalidCiphertext = domain.NewValidationError("invalid ciphertext format")
	
	// ErrEmptyPlaintext 空明文错误
	ErrEmptyPlaintext = domain.NewValidationError("plaintext cannot be empty")
	
	// ErrEmptyCiphertext 空密文错误
	ErrEmptyCiphertext = domain.NewValidationError("ciphertext cannot be empty")
)

// EncryptionError 加密错误类型
type EncryptionError struct {
	*domain.BaseDomainError
	Operation string // 操作类型：encrypt, decrypt, key_generation, etc.
	KeyVersion int   // 相关的密钥版本
}

// NewEncryptionError 创建加密错误
func NewEncryptionError(operation, message string, keyVersion int) *EncryptionError {
	return &EncryptionError{
		BaseDomainError: domain.NewDomainError("ENCRYPTION_ERROR", message),
		Operation:       operation,
		KeyVersion:      keyVersion,
	}
}

// WithOperation 设置操作类型
func (e *EncryptionError) WithOperation(operation string) *EncryptionError {
	e.Operation = operation
	return e
}

// WithKeyVersion 设置密钥版本
func (e *EncryptionError) WithKeyVersion(keyVersion int) *EncryptionError {
	e.KeyVersion = keyVersion
	return e
}

// DecryptionError 解密错误类型
type DecryptionError struct {
	*domain.BaseDomainError
	KeyVersion int
	Reason     string
}

// NewDecryptionError 创建解密错误
func NewDecryptionError(keyVersion int, reason string) *DecryptionError {
	return &DecryptionError{
		BaseDomainError: domain.NewDomainError("DECRYPTION_ERROR", "decryption failed"),
		KeyVersion:      keyVersion,
		Reason:          reason,
	}
}

// KeyManagementError 密钥管理错误类型
type KeyManagementError struct {
	*domain.BaseDomainError
	Operation string
	Version   int
}

// NewKeyManagementError 创建密钥管理错误
func NewKeyManagementError(operation, message string, version int) *KeyManagementError {
	return &KeyManagementError{
		BaseDomainError: domain.NewDomainError("KEY_MANAGEMENT_ERROR", message),
		Operation:       operation,
		Version:         version,
	}
}

// IsEncryptionError 检查是否为加密错误
func IsEncryptionError(err error) bool {
	_, ok := err.(*EncryptionError)
	return ok
}

// IsDecryptionError 检查是否为解密错误
func IsDecryptionError(err error) bool {
	_, ok := err.(*DecryptionError)
	return ok
}

// IsKeyManagementError 检查是否为密钥管理错误
func IsKeyManagementError(err error) bool {
	_, ok := err.(*KeyManagementError)
	return ok
}