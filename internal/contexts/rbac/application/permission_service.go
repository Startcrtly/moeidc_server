package application

import (
	"context"
	"fmt"

	"moeserver/internal/contexts/rbac/domain"
	sharedDomain "moeserver/shared/domain"
)

// PermissionService 权限服务接口
type PermissionService interface {
	CreatePermission(ctx context.Context, req *CreatePermissionRequest) (*PermissionResponse, error)
	UpdatePermission(ctx context.Context, req *UpdatePermissionRequest) (*PermissionResponse, error)
	DeletePermission(ctx context.Context, permissionID string) error
	GetPermission(ctx context.Context, permissionID string) (*PermissionResponse, error)
	ListPermissions(ctx context.Context, req *ListPermissionsRequest) (*ListPermissionsResponse, error)
	ListPermissionsByResource(ctx context.Context, resource string) (*ListPermissionsResponse, error)
	GetPermissionByCode(ctx context.Context, code string) (*PermissionResponse, error)
}

// PermissionServiceImpl 权限服务实现
type PermissionServiceImpl struct {
	rbacRepo domain.RBACRepository
}

// NewPermissionService 创建权限服务实例
func NewPermissionService(rbacRepo domain.RBACRepository) PermissionService {
	return &PermissionServiceImpl{
		rbacRepo: rbacRepo,
	}
}

// CreatePermission 创建权限
func (s *PermissionServiceImpl) CreatePermission(ctx context.Context, req *CreatePermissionRequest) (*PermissionResponse, error) {
	// 验证请求
	if err := req.Validate(); err != nil {
		return nil, err
	}

	// 检查权限代码是否已存在
	permissionCode, err := domain.NewPermissionCode(req.Code)
	if err != nil {
		return nil, fmt.Errorf("invalid permission code: %w", err)
	}

	existingPermission, err := s.rbacRepo.FindPermissionByCode(ctx, permissionCode)
	if err != nil && !sharedDomain.IsNotFoundError(err) {
		return nil, fmt.Errorf("failed to check permission existence: %w", err)
	}
	if existingPermission != nil {
		return nil, sharedDomain.NewBusinessRuleError("permission code already exists")
	}

	// 验证资源类型和操作类型
	if !domain.IsValidResourceType(req.Resource) {
		return nil, sharedDomain.NewValidationError("invalid resource type")
	}
	if !domain.IsValidActionType(req.Action) {
		return nil, sharedDomain.NewValidationError("invalid action type")
	}

	// 创建权限聚合根
	permission, err := domain.NewPermission(
		req.Code,
		req.Name,
		req.Description,
		domain.ResourceType(req.Resource),
		domain.ActionType(req.Action),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create permission: %w", err)
	}

	// 保存权限
	if err := s.rbacRepo.SavePermission(ctx, permission); err != nil {
		return nil, fmt.Errorf("failed to save permission: %w", err)
	}

	// 返回响应
	return s.mapPermissionToResponse(permission), nil
}

// UpdatePermission 更新权限
func (s *PermissionServiceImpl) UpdatePermission(ctx context.Context, req *UpdatePermissionRequest) (*PermissionResponse, error) {
	// 验证请求
	if err := req.Validate(); err != nil {
		return nil, err
	}

	// 获取权限ID
	permissionID, err := domain.NewPermissionIDFromString(req.ID)
	if err != nil {
		return nil, fmt.Errorf("invalid permission ID: %w", err)
	}

	// 查找权限
	permission, err := s.rbacRepo.FindPermissionByID(ctx, permissionID)
	if err != nil {
		if sharedDomain.IsNotFoundError(err) {
			return nil, sharedDomain.NewNotFoundError("permission not found")
		}
		return nil, fmt.Errorf("failed to find permission: %w", err)
	}

	// 更新权限名称
	if req.Name != nil && *req.Name != permission.Name() {
		if err := permission.UpdateName(*req.Name); err != nil {
			return nil, fmt.Errorf("failed to update permission name: %w", err)
		}
	}

	// 更新权限描述
	if req.Description != nil {
		permission.UpdateDescription(*req.Description)
	}

	// 保存权限
	if err := s.rbacRepo.SavePermission(ctx, permission); err != nil {
		return nil, fmt.Errorf("failed to save permission: %w", err)
	}

	// 返回响应
	return s.mapPermissionToResponse(permission), nil
}

// DeletePermission 删除权限
func (s *PermissionServiceImpl) DeletePermission(ctx context.Context, permissionID string) error {
	// 获取权限ID
	id, err := domain.NewPermissionIDFromString(permissionID)
	if err != nil {
		return fmt.Errorf("invalid permission ID: %w", err)
	}

	// 查找权限
	permission, err := s.rbacRepo.FindPermissionByID(ctx, id)
	if err != nil {
		if sharedDomain.IsNotFoundError(err) {
			return sharedDomain.NewNotFoundError("permission not found")
		}
		return fmt.Errorf("failed to find permission: %w", err)
	}

	// 检查权限是否可以删除
	if !permission.CanBeDeleted() {
		return sharedDomain.NewBusinessRuleError("cannot delete system permission")
	}

	// 检查权限是否被角色使用
	inUse, err := s.rbacRepo.IsPermissionInUse(ctx, id)
	if err != nil {
		return fmt.Errorf("failed to check permission usage: %w", err)
	}
	if inUse {
		return sharedDomain.NewBusinessRuleError("cannot delete permission that is assigned to roles")
	}

	// 删除权限
	if err := s.rbacRepo.DeletePermission(ctx, id); err != nil {
		return fmt.Errorf("failed to delete permission: %w", err)
	}

	return nil
}

// GetPermission 获取权限
func (s *PermissionServiceImpl) GetPermission(ctx context.Context, permissionID string) (*PermissionResponse, error) {
	// 获取权限ID
	id, err := domain.NewPermissionIDFromString(permissionID)
	if err != nil {
		return nil, fmt.Errorf("invalid permission ID: %w", err)
	}

	// 查找权限
	permission, err := s.rbacRepo.FindPermissionByID(ctx, id)
	if err != nil {
		if sharedDomain.IsNotFoundError(err) {
			return nil, sharedDomain.NewNotFoundError("permission not found")
		}
		return nil, fmt.Errorf("failed to find permission: %w", err)
	}

	// 返回响应
	return s.mapPermissionToResponse(permission), nil
}

// GetPermissionByCode 根据代码获取权限
func (s *PermissionServiceImpl) GetPermissionByCode(ctx context.Context, code string) (*PermissionResponse, error) {
	// 创建权限代码值对象
	permissionCode, err := domain.NewPermissionCode(code)
	if err != nil {
		return nil, fmt.Errorf("invalid permission code: %w", err)
	}

	// 查找权限
	permission, err := s.rbacRepo.FindPermissionByCode(ctx, permissionCode)
	if err != nil {
		if sharedDomain.IsNotFoundError(err) {
			return nil, sharedDomain.NewNotFoundError("permission not found")
		}
		return nil, fmt.Errorf("failed to find permission: %w", err)
	}

	// 返回响应
	return s.mapPermissionToResponse(permission), nil
}

// ListPermissions 列出权限
func (s *PermissionServiceImpl) ListPermissions(ctx context.Context, req *ListPermissionsRequest) (*ListPermissionsResponse, error) {
	// 验证请求
	if err := req.Validate(); err != nil {
		return nil, err
	}

	var permissions []*domain.Permission
	var err error

	// 根据请求参数查询权限
	if req.Resource != "" {
		// 验证资源类型
		if !domain.IsValidResourceType(req.Resource) {
			return nil, sharedDomain.NewValidationError("invalid resource type")
		}
		permissions, err = s.rbacRepo.FindPermissionsByResource(ctx, domain.ResourceType(req.Resource))
	} else if req.Action != "" {
		// 验证操作类型
		if !domain.IsValidActionType(req.Action) {
			return nil, sharedDomain.NewValidationError("invalid action type")
		}
		permissions, err = s.rbacRepo.FindPermissionsByAction(ctx, domain.ActionType(req.Action))
	} else {
		permissions, err = s.rbacRepo.FindAllPermissions(ctx)
	}

	if err != nil {
		return nil, fmt.Errorf("failed to list permissions: %w", err)
	}

	// 转换为响应格式
	permissionResponses := make([]*PermissionResponse, 0, len(permissions))
	for _, permission := range permissions {
		permResp := s.mapPermissionToResponse(permission)
		permissionResponses = append(permissionResponses, permResp)
	}

	return &ListPermissionsResponse{
		Permissions: permissionResponses,
		Total:       len(permissionResponses),
	}, nil
}

// ListPermissionsByResource 按资源分组查询权限
func (s *PermissionServiceImpl) ListPermissionsByResource(ctx context.Context, resource string) (*ListPermissionsResponse, error) {
	// 验证资源类型
	if !domain.IsValidResourceType(resource) {
		return nil, sharedDomain.NewValidationError("invalid resource type")
	}

	// 查询权限
	permissions, err := s.rbacRepo.FindPermissionsByResource(ctx, domain.ResourceType(resource))
	if err != nil {
		return nil, fmt.Errorf("failed to list permissions by resource: %w", err)
	}

	// 转换为响应格式
	permissionResponses := make([]*PermissionResponse, 0, len(permissions))
	for _, permission := range permissions {
		permResp := s.mapPermissionToResponse(permission)
		permissionResponses = append(permissionResponses, permResp)
	}

	return &ListPermissionsResponse{
		Permissions: permissionResponses,
		Total:       len(permissionResponses),
	}, nil
}

// mapPermissionToResponse 将权限聚合根转换为响应DTO
func (s *PermissionServiceImpl) mapPermissionToResponse(permission *domain.Permission) *PermissionResponse {
	return &PermissionResponse{
		ID:          permission.PermissionID().Value(),
		Code:        permission.Code().Value(),
		Name:        permission.Name(),
		Resource:    string(permission.Resource()),
		Action:      string(permission.Action()),
		Description: permission.Description(),
		CreatedAt:   permission.CreatedAt(),
	}
}
