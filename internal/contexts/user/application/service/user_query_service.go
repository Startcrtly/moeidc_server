package service

import (
	"context"
	"math"
	"time"

	"moeserver/internal/contexts/user/application/dto"
	"moeserver/internal/contexts/user/domain"
	sharedDomain "moeserver/shared/domain"
)

// UserQueryService 用户查询服务（只读操作）
type UserQueryService struct {
	userRepo domain.UserRepository
}

// NewUserQueryService 创建用户查询服务
func NewUserQueryService(userRepo domain.UserRepository) *UserQueryService {
	return &UserQueryService{
		userRepo: userRepo,
	}
}

// GetUser 获取用户
func (s *UserQueryService) GetUser(ctx context.Context, userID string) (*dto.UserResponse, error) {
	if userID == "" {
		return nil, sharedDomain.NewValidationError("用户ID不能为空")
	}

	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, sharedDomain.NewNotFoundError("用户")
	}

	return s.mapUserToResponse(user), nil
}

// GetUserByUsername 根据用户名获取用户
func (s *UserQueryService) GetUserByUsername(ctx context.Context, username string) (*dto.UserResponse, error) {
	if username == "" {
		return nil, sharedDomain.NewValidationError("用户名不能为空")
	}

	user, err := s.userRepo.FindByUsername(ctx, username)
	if err != nil {
		return nil, sharedDomain.NewNotFoundError("用户")
	}

	return s.mapUserToResponse(user), nil
}

// GetUserByEmail 根据邮箱获取用户
func (s *UserQueryService) GetUserByEmail(ctx context.Context, email string) (*dto.UserResponse, error) {
	if email == "" {
		return nil, sharedDomain.NewValidationError("邮箱不能为空")
	}

	user, err := s.userRepo.FindByEmail(ctx, email)
	if err != nil {
		return nil, sharedDomain.NewNotFoundError("用户")
	}

	return s.mapUserToResponse(user), nil
}

// ListUsers 获取用户列表
func (s *UserQueryService) ListUsers(ctx context.Context, req *dto.UserQueryRequest) (*dto.UserListResponse, error) {
	// 验证分页参数
	if req.Page <= 0 {
		req.Page = 1
	}
	if req.PageSize <= 0 {
		req.PageSize = 10
	}
	if req.PageSize > 100 {
		req.PageSize = 100
	}

	offset := (req.Page - 1) * req.PageSize

	// 获取用户列表
	users, err := s.userRepo.FindWithPagination(ctx, offset, req.PageSize)
	if err != nil {
		return nil, sharedDomain.NewInfrastructureError("查询用户列表失败")
	}

	// 获取总数
	total, err := s.userRepo.Count(ctx)
	if err != nil {
		return nil, sharedDomain.NewInfrastructureError("查询用户总数失败")
	}

	// 转换为响应对象
	userResponses := make([]dto.UserResponse, len(users))
	for i, user := range users {
		userResponses[i] = *s.mapUserToResponse(user)
	}

	totalPages := int(math.Ceil(float64(total) / float64(req.PageSize)))

	return &dto.UserListResponse{
		Users:      userResponses,
		Total:      total,
		Page:       req.Page,
		PageSize:   req.PageSize,
		TotalPages: totalPages,
	}, nil
}

// GetUserStatistics 获取用户统计信息
func (s *UserQueryService) GetUserStatistics(ctx context.Context) (*dto.UserStatisticsResponse, error) {
	// 获取总用户数
	totalUsers, err := s.userRepo.Count(ctx)
	if err != nil {
		return nil, sharedDomain.NewInfrastructureError("查询用户总数失败")
	}

	// 获取所有用户来计算统计信息
	// 注意：在实际生产环境中，这些统计应该通过专门的查询方法或缓存来实现
	allUsers, err := s.userRepo.FindAll(ctx)
	if err != nil {
		return nil, sharedDomain.NewInfrastructureError("查询用户列表失败")
	}

	var activeUsers, inactiveUsers int64
	var newUsersToday, newUsersThisWeek, newUsersThisMonth int64

	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	weekStart := today.AddDate(0, 0, -int(today.Weekday()))
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())

	for _, user := range allUsers {
		// 统计活跃/非活跃用户
		if user.IsActive() {
			activeUsers++
		} else {
			inactiveUsers++
		}

		// 统计新用户
		createdAt := user.CreatedAt()
		if createdAt.After(today) {
			newUsersToday++
		}
		if createdAt.After(weekStart) {
			newUsersThisWeek++
		}
		if createdAt.After(monthStart) {
			newUsersThisMonth++
		}
	}

	return &dto.UserStatisticsResponse{
		TotalUsers:        totalUsers,
		ActiveUsers:       activeUsers,
		InactiveUsers:     inactiveUsers,
		NewUsersToday:     newUsersToday,
		NewUsersThisWeek:  newUsersThisWeek,
		NewUsersThisMonth: newUsersThisMonth,
	}, nil
}

// 私有方法

// mapUserToResponse 将用户聚合根转换为响应对象
func (s *UserQueryService) mapUserToResponse(user *domain.User) *dto.UserResponse {
	return &dto.UserResponse{
		ID:          user.ID(),
		Username:    user.Username().Value(),
		Email:       user.Email().Value(),
		Roles:       user.Roles(),
		IsActive:    user.IsActive(),
		LastLoginAt: user.LastLoginAt(),
		CreatedAt:   user.CreatedAt(),
		UpdatedAt:   user.UpdatedAt(),
	}
}
