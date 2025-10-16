package service

import (
	"context"

	"moeserver/internal/contexts/user/application/dto"
	"moeserver/internal/contexts/user/domain"
	sharedDomain "moeserver/shared/domain"
	"moeserver/shared/infrastructure"
)

// UserProfileService 用户档案服务
type UserProfileService struct {
	userRepo domain.UserRepository
	eventBus infrastructure.EventBus
}

// NewUserProfileService 创建用户档案服务
func NewUserProfileService(
	userRepo domain.UserRepository,
	eventBus infrastructure.EventBus,
) *UserProfileService {
	return &UserProfileService{
		userRepo: userRepo,
		eventBus: eventBus,
	}
}

// GetUserProfile 获取用户档案
func (s *UserProfileService) GetUserProfile(ctx context.Context, userID string) (*dto.UserResponse, error) {
	if userID == "" {
		return nil, sharedDomain.NewValidationError("用户ID不能为空")
	}

	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, sharedDomain.NewNotFoundError("用户")
	}

	return s.mapUserToResponse(user), nil
}

// UpdateUserProfile 更新用户档案
func (s *UserProfileService) UpdateUserProfile(ctx context.Context, userID string, req *dto.UpdateUserRequest) (*dto.UserResponse, error) {
	if userID == "" {
		return nil, sharedDomain.NewValidationError("用户ID不能为空")
	}

	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, sharedDomain.NewNotFoundError("用户")
	}

	// 更新邮箱
	if req.Email != nil && *req.Email != "" {
		// 检查新邮箱是否已被其他用户使用
		existingUser, err := s.userRepo.FindByEmail(ctx, *req.Email)
		if err == nil && existingUser != nil && existingUser.ID() != userID {
			return nil, sharedDomain.NewAlreadyExistsError("邮箱")
		}

		newEmail, err := sharedDomain.NewEmail(*req.Email)
		if err != nil {
			return nil, err
		}

		if err := user.UpdateEmail(newEmail); err != nil {
			return nil, err
		}
	}

	// 保存更新
	if err := s.userRepo.Save(ctx, user); err != nil {
		return nil, sharedDomain.NewInfrastructureError("更新用户档案失败")
	}

	// 发布领域事件
	if err := s.publishDomainEvents(ctx, user); err != nil {
		// 记录日志但不影响主流程
		// TODO: 添加日志记录
	}

	return s.mapUserToResponse(user), nil
}

// 私有方法

// mapUserToResponse 将用户聚合根转换为响应对象
func (s *UserProfileService) mapUserToResponse(user *domain.User) *dto.UserResponse {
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

// publishDomainEvents 发布领域事件
func (s *UserProfileService) publishDomainEvents(ctx context.Context, user *domain.User) error {
	events := user.GetUncommittedEvents()
	for _, event := range events {
		if err := s.eventBus.Publish(ctx, event); err != nil {
			return err
		}
	}
	user.MarkEventsAsCommitted()
	return nil
}
