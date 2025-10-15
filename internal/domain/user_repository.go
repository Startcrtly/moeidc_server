package domain

import "context"

// UserRepository 用户仓储接口
type UserRepository interface {
	Repository[*User]
	FindByUsername(ctx context.Context, username string) (*User, error)
	FindByEmail(ctx context.Context, email string) (*User, error)
	FindWithPagination(ctx context.Context, offset, limit int) ([]*User, error)
}
