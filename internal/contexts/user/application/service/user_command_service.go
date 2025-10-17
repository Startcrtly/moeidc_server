package service

import (
	"context"
	"fmt"
	"time"

	"moeserver/internal/contexts/user/application/dto"
	"moeserver/internal/contexts/user/domain"
	sharedDomain "moeserver/shared/domain"
	"moeserver/shared/infrastructure"
)

// UserCommandService 用户命令服务（写操作）
type UserCommandService struct {
	userRepo     domain.UserRepository
	eventBus     infrastructure.EventBus
	passwordHash PasswordHasher
	logger       infrastructure.Logger
}

// PasswordHasher 密码哈希接口
type PasswordHasher interface {
	Hash(password string) (string, error)
	Verify(password, hash string) error
}

// NewUserCommandService 创建用户命令服务
func NewUserCommandService(
	userRepo domain.UserRepository,
	eventBus infrastructure.EventBus,
	passwordHash PasswordHasher,
	logger infrastructure.Logger,
) *UserCommandService {
	return &UserCommandService{
		userRepo:     userRepo,
		eventBus:     eventBus,
		passwordHash: passwordHash,
		logger:       logger,
	}
}

// CreateUser 创建用户
func (s *UserCommandService) CreateUser(ctx context.Context, req *dto.CreateUserRequest) (*dto.UserResponse, error) {
	// 验证请求
	if err := s.validateCreateUserRequest(req); err != nil {
		return nil, err
	}

	// 检查用户名是否已存在
	existingUser, err := s.userRepo.FindByUsername(ctx, req.Username)
	if err == nil && existingUser != nil {
		return nil, sharedDomain.NewAlreadyExistsError("用户名")
	}

	// 检查邮箱是否已存在
	existingUser, err = s.userRepo.FindByEmail(ctx, req.Email)
	if err == nil && existingUser != nil {
		return nil, sharedDomain.NewAlreadyExistsError("邮箱")
	}

	// 创建值对象
	username, err := sharedDomain.NewUsername(req.Username)
	if err != nil {
		return nil, err
	}

	email, err := sharedDomain.NewEmail(req.Email)
	if err != nil {
		return nil, err
	}

	// 哈希密码
	hashedPassword, err := s.passwordHash.Hash(req.Password)
	if err != nil {
		return nil, sharedDomain.NewInfrastructureError("密码哈希失败")
	}

	password, err := sharedDomain.NewPassword(hashedPassword)
	if err != nil {
		return nil, err
	}

	// 创建用户聚合根
	user, err := domain.NewUser(username, email, password)
	if err != nil {
		return nil, err
	}

	// 保存用户
	if err := s.userRepo.Save(ctx, user); err != nil {
		return nil, sharedDomain.NewInfrastructureError("保存用户失败")
	}

	// 发布领域事件
	if err := s.publishDomainEvents(ctx, user); err != nil {
		// 记录日志但不影响主流程
		s.logger.Error("Failed to publish domain events after user creation",
			infrastructure.Field{Key: "user_id", Value: user.ID()},
			infrastructure.Field{Key: "username", Value: user.Username().Value()},
			infrastructure.Field{Key: "error", Value: err.Error()},
		)
	}

	// 返回响应
	return s.mapUserToResponse(user), nil
}

// UpdateUser 更新用户
func (s *UserCommandService) UpdateUser(ctx context.Context, userID string, req *dto.UpdateUserRequest) (*dto.UserResponse, error) {
	if userID == "" {
		return nil, sharedDomain.NewValidationError("用户ID不能为空")
	}

	// 获取现有用户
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
		return nil, sharedDomain.NewInfrastructureError("更新用户失败")
	}

	// 发布领域事件
	if err := s.publishDomainEvents(ctx, user); err != nil {
		// 记录日志但不影响主流程
		s.logger.Error("Failed to publish domain events after user update",
			infrastructure.Field{Key: "user_id", Value: user.ID()},
			infrastructure.Field{Key: "username", Value: user.Username().Value()},
			infrastructure.Field{Key: "error", Value: err.Error()},
		)
	}

	return s.mapUserToResponse(user), nil
}

// ChangePassword 修改密码
func (s *UserCommandService) ChangePassword(ctx context.Context, userID string, req *dto.ChangePasswordRequest) error {
	if userID == "" {
		return sharedDomain.NewValidationError("用户ID不能为空")
	}

	// 验证请求
	if err := s.validateChangePasswordRequest(req); err != nil {
		return err
	}

	// 获取用户
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return sharedDomain.NewNotFoundError("用户")
	}

	// 验证旧密码
	if err := s.passwordHash.Verify(req.OldPassword, user.PasswordHash().HashedValue()); err != nil {
		return sharedDomain.NewValidationError("旧密码不正确")
	}

	// 哈希新密码
	hashedPassword, err := s.passwordHash.Hash(req.NewPassword)
	if err != nil {
		return sharedDomain.NewInfrastructureError("密码哈希失败")
	}

	newPassword, err := sharedDomain.NewPassword(hashedPassword)
	if err != nil {
		return err
	}

	// 修改密码
	if err := user.ChangePassword(newPassword); err != nil {
		return err
	}

	// 保存更新
	if err := s.userRepo.Save(ctx, user); err != nil {
		return sharedDomain.NewInfrastructureError("保存用户失败")
	}

	// 发布领域事件
	if err := s.publishDomainEvents(ctx, user); err != nil {
		// 记录日志但不影响主流程
		s.logger.Error("Failed to publish domain events after password change",
			infrastructure.Field{Key: "user_id", Value: user.ID()},
			infrastructure.Field{Key: "username", Value: user.Username().Value()},
			infrastructure.Field{Key: "error", Value: err.Error()},
		)
	}

	return nil
}

// ActivateUser 激活用户
func (s *UserCommandService) ActivateUser(ctx context.Context, userID string) (*dto.UserResponse, error) {
	if userID == "" {
		return nil, sharedDomain.NewValidationError("用户ID不能为空")
	}

	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, sharedDomain.NewNotFoundError("用户")
	}

	if err := user.Activate(); err != nil {
		return nil, err
	}

	if err := s.userRepo.Save(ctx, user); err != nil {
		return nil, sharedDomain.NewInfrastructureError("保存用户失败")
	}

	// 发布领域事件
	if err := s.publishDomainEvents(ctx, user); err != nil {
		// 记录日志但不影响主流程
		s.logger.Error("Failed to publish domain events after user activation",
			infrastructure.Field{Key: "user_id", Value: user.ID()},
			infrastructure.Field{Key: "username", Value: user.Username().Value()},
			infrastructure.Field{Key: "error", Value: err.Error()},
		)
	}

	return s.mapUserToResponse(user), nil
}

// DeactivateUser 停用用户
func (s *UserCommandService) DeactivateUser(ctx context.Context, userID string) (*dto.UserResponse, error) {
	if userID == "" {
		return nil, sharedDomain.NewValidationError("用户ID不能为空")
	}

	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, sharedDomain.NewNotFoundError("用户")
	}

	if err := user.Deactivate(); err != nil {
		return nil, err
	}

	if err := s.userRepo.Save(ctx, user); err != nil {
		return nil, sharedDomain.NewInfrastructureError("保存用户失败")
	}

	// 发布领域事件
	if err := s.publishDomainEvents(ctx, user); err != nil {
		// 记录日志但不影响主流程
		s.logger.Error("Failed to publish domain events after user deactivation",
			infrastructure.Field{Key: "user_id", Value: user.ID()},
			infrastructure.Field{Key: "username", Value: user.Username().Value()},
			infrastructure.Field{Key: "error", Value: err.Error()},
		)
	}

	return s.mapUserToResponse(user), nil
}

// DeleteUser 删除用户
func (s *UserCommandService) DeleteUser(ctx context.Context, userID string) error {
	if userID == "" {
		return sharedDomain.NewValidationError("用户ID不能为空")
	}

	_, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return sharedDomain.NewNotFoundError("用户")
	}

	if err := s.userRepo.Delete(ctx, userID); err != nil {
		return sharedDomain.NewInfrastructureError("删除用户失败")
	}

	// 发布用户删除事件
	deleteEvent := sharedDomain.NewEvent("user.deleted", map[string]interface{}{
		"user_id": userID,
		"deleted_at": time.Now().UTC(),
	})
	
	if err := s.eventBus.Publish(ctx, deleteEvent); err != nil {
		s.logger.Error("Failed to publish user deletion event",
			infrastructure.Field{Key: "user_id", Value: userID},
			infrastructure.Field{Key: "error", Value: err.Error()},
		)
	}

	return nil
}

// RecordUserLogin 记录用户登录
func (s *UserCommandService) RecordUserLogin(ctx context.Context, userID string) error {
	if userID == "" {
		return sharedDomain.NewValidationError("用户ID不能为空")
	}

	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return sharedDomain.NewNotFoundError("用户")
	}

	user.RecordLogin()

	if err := s.userRepo.Save(ctx, user); err != nil {
		return sharedDomain.NewInfrastructureError("保存用户失败")
	}

	// 发布领域事件
	if err := s.publishDomainEvents(ctx, user); err != nil {
		// 记录日志但不影响主流程
		s.logger.Error("Failed to publish domain events after user login record",
			infrastructure.Field{Key: "user_id", Value: user.ID()},
			infrastructure.Field{Key: "username", Value: user.Username().Value()},
			infrastructure.Field{Key: "error", Value: err.Error()},
		)
	}

	return nil
}

// BatchActivateUsers 批量激活用户
func (s *UserCommandService) BatchActivateUsers(ctx context.Context, req *dto.BatchUserOperationRequest) (*dto.BatchUserOperationResponse, error) {
	if req.Operation != "activate" {
		return nil, sharedDomain.NewValidationError("操作类型必须为activate")
	}

	response := &dto.BatchUserOperationResponse{
		Errors: make([]string, 0),
	}

	for _, userID := range req.UserIDs {
		_, err := s.ActivateUser(ctx, userID)
		if err != nil {
			response.FailureCount++
			response.Errors = append(response.Errors, fmt.Sprintf("激活用户 %s 失败: %s", userID, err.Error()))
		} else {
			response.SuccessCount++
		}
	}

	return response, nil
}

// BatchDeactivateUsers 批量停用用户
func (s *UserCommandService) BatchDeactivateUsers(ctx context.Context, req *dto.BatchUserOperationRequest) (*dto.BatchUserOperationResponse, error) {
	if req.Operation != "deactivate" {
		return nil, sharedDomain.NewValidationError("操作类型必须为deactivate")
	}

	response := &dto.BatchUserOperationResponse{
		Errors: make([]string, 0),
	}

	for _, userID := range req.UserIDs {
		_, err := s.DeactivateUser(ctx, userID)
		if err != nil {
			response.FailureCount++
			response.Errors = append(response.Errors, fmt.Sprintf("停用用户 %s 失败: %s", userID, err.Error()))
		} else {
			response.SuccessCount++
		}
	}

	return response, nil
}

// BatchDeleteUsers 批量删除用户
func (s *UserCommandService) BatchDeleteUsers(ctx context.Context, req *dto.BatchUserOperationRequest) (*dto.BatchUserOperationResponse, error) {
	if req.Operation != "delete" {
		return nil, sharedDomain.NewValidationError("操作类型必须为delete")
	}

	response := &dto.BatchUserOperationResponse{
		Errors: make([]string, 0),
	}

	for _, userID := range req.UserIDs {
		err := s.DeleteUser(ctx, userID)
		if err != nil {
			response.FailureCount++
			response.Errors = append(response.Errors, fmt.Sprintf("删除用户 %s 失败: %s", userID, err.Error()))
		} else {
			response.SuccessCount++
		}
	}

	return response, nil
}

// 私有方法

// validateCreateUserRequest 验证创建用户请求
func (s *UserCommandService) validateCreateUserRequest(req *dto.CreateUserRequest) error {
	if req == nil {
		return sharedDomain.NewValidationError("请求不能为空")
	}

	if req.Username == "" {
		return sharedDomain.NewValidationError("用户名不能为空")
	}

	if req.Email == "" {
		return sharedDomain.NewValidationError("邮箱不能为空")
	}

	if req.Password == "" {
		return sharedDomain.NewValidationError("密码不能为空")
	}

	if len(req.Password) < 6 {
		return sharedDomain.NewValidationError("密码长度不能少于6位")
	}

	return nil
}

// validateChangePasswordRequest 验证修改密码请求
func (s *UserCommandService) validateChangePasswordRequest(req *dto.ChangePasswordRequest) error {
	if req == nil {
		return sharedDomain.NewValidationError("请求不能为空")
	}

	if req.OldPassword == "" {
		return sharedDomain.NewValidationError("旧密码不能为空")
	}

	if req.NewPassword == "" {
		return sharedDomain.NewValidationError("新密码不能为空")
	}

	if len(req.NewPassword) < 6 {
		return sharedDomain.NewValidationError("新密码长度不能少于6位")
	}

	if req.OldPassword == req.NewPassword {
		return sharedDomain.NewValidationError("新密码必须与旧密码不同")
	}

	return nil
}

// mapUserToResponse 将用户聚合根转换为响应对象
func (s *UserCommandService) mapUserToResponse(user *domain.User) *dto.UserResponse {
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
func (s *UserCommandService) publishDomainEvents(ctx context.Context, user *domain.User) error {
	events := user.GetUncommittedEvents()
	for _, event := range events {
		if err := s.eventBus.Publish(ctx, event); err != nil {
			return fmt.Errorf("发布事件失败: %w", err)
		}
	}
	user.MarkEventsAsCommitted()
	return nil
}