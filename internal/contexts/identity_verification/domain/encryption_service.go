package domain

import (
	"context"
)

// EncryptionService 加密服务接口
type EncryptionService interface {
	// EncryptData 加密数据
	EncryptData(ctx context.Context, plaintext string) (ciphertext string, keyVersion int, err error)

	// DecryptData 解密数据
	DecryptData(ctx context.Context, ciphertext string, keyVersion int) (plaintext string, err error)

	// GetCurrentKeyVersion 获取当前密钥版本
	GetCurrentKeyVersion(ctx context.Context) (int, error)

	// RotateKey 轮换密钥
	RotateKey(ctx context.Context) error

	// ValidateKeyVersion 验证密钥版本是否有效
	ValidateKeyVersion(ctx context.Context, keyVersion int) error
}

// KeyManager 密钥管理接口
type KeyManager interface {
	// GetKey 根据版本获取密钥
	GetKey(ctx context.Context, version int) ([]byte, error)

	// GetCurrentKey 获取当前密钥
	GetCurrentKey(ctx context.Context) ([]byte, error)

	// GetCurrentVersion 获取当前密钥版本
	GetCurrentVersion(ctx context.Context) (int, error)

	// CreateNewKey 创建新密钥
	CreateNewKey(ctx context.Context) (version int, err error)

	// IsValidVersion 检查版本是否有效
	IsValidVersion(ctx context.Context, version int) (bool, error)
}
