package application

import (
	"context"

	"moeserver/internal/contexts/user/application/dto"
)

// UserApplicationService 用户应用服务接口
type UserApplicationService interface {
	// CreateUser 用户管理
	CreateUser(ctx context.Context, req *dto.CreateUserRequest) (*dto.UserResponse, error)
	GetUser(ctx context.Context, userID string) (*dto.UserResponse, error)
	GetUserByUsername(ctx context.Context, username string) (*dto.UserResponse, error)
	GetUserByEmail(ctx context.Context, email string) (*dto.UserResponse, error)
	UpdateUser(ctx context.Context, userID string, req *dto.UpdateUserRequest) (*dto.UserResponse, error)
	DeleteUser(ctx context.Context, userID string) error
	ListUsers(ctx context.Context, req *dto.UserQueryRequest) (*dto.UserListResponse, error)

	// ChangePassword 密码管理
	ChangePassword(ctx context.Context, userID string, req *dto.ChangePasswordRequest) error

	// ActivateUser 用户状态管理
	ActivateUser(ctx context.Context, userID string) (*dto.UserResponse, error)
	DeactivateUser(ctx context.Context, userID string) (*dto.UserResponse, error)

	// RecordUserLogin 登录记录
	RecordUserLogin(ctx context.Context, userID string) error
}

// UserProfileApplicationService 用户档案应用服务接口
type UserProfileApplicationService interface {
	GetUserProfile(ctx context.Context, userID string) (*dto.UserResponse, error)
	UpdateUserProfile(ctx context.Context, userID string, req *dto.UpdateUserRequest) (*dto.UserResponse, error)
}

// UserQueryApplicationService 用户查询应用服务接口
type UserQueryApplicationService interface {
	GetUser(ctx context.Context, userID string) (*dto.UserResponse, error)
	GetUserByUsername(ctx context.Context, username string) (*dto.UserResponse, error)
	GetUserByEmail(ctx context.Context, email string) (*dto.UserResponse, error)
	ListUsers(ctx context.Context, req *dto.UserQueryRequest) (*dto.UserListResponse, error)
	GetUserStatistics(ctx context.Context) (*dto.UserStatisticsResponse, error)
}
