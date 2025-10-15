package application

import (
	"context"
	"fmt"
	"strings"
	"time"

	"moeserver/internal/domain"
)

// AuthorizationService 权限验证服务接口
type AuthorizationService interface {
	HasPermission(ctx context.Context, userID string, permission string) (bool, error)
	HasAnyPermission(ctx context.Context, userID string, permissions []string) (bool, error)
	HasAllPermissions(ctx context.Context, userID string, permissions []string) (bool, error)
	GetUserPermissions(ctx context.Context, userID string) ([]string, error)
	ValidateAPIAccess(ctx context.Context, userID string, resource string, action string) error
	ValidatePermissionRequirements(ctx context.Context, userID string, requirements []PermissionRequirement) (bool, error)
	GetUserPermissionSummary(ctx context.Context, userID string) (*UserPermissionSummary, error)
	
	// Token黑名单管理
	AddTokenToBlacklist(ctx context.Context, tokenString string, expiration time.Duration) error
	IsTokenBlacklisted(ctx context.Context, tokenString string) (bool, error)
}

// AuthorizationServiceImpl 权限验证服务实现
type AuthorizationServiceImpl struct {
	rbacRepo    domain.RBACRepository
	cacheRepo   PermissionCacheRepository
	auditLogger AuditLogger
}

// PermissionCacheRepository 权限缓存仓储接口
type PermissionCacheRepository interface {
	GetUserPermissions(ctx context.Context, userID string) ([]string, error)
	SetUserPermissions(ctx context.Context, userID string, permissions []string, ttl time.Duration) error
	InvalidateUserPermissions(ctx context.Context, userID string) error
	GetRolePermissions(ctx context.Context, roleID string) ([]string, error)
	SetRolePermissions(ctx context.Context, roleID string, permissions []string, ttl time.Duration) error
	InvalidateRolePermissions(ctx context.Context, roleID string) error
	BatchGetUserPermissions(ctx context.Context, userIDs []string) (map[string][]string, error)

	// Token黑名单管理
	AddTokenToBlacklist(ctx context.Context, tokenString string, expiration time.Duration) error
	IsTokenBlacklisted(ctx context.Context, tokenString string) (bool, error)
}

// AuditLogger 审计日志接口
type AuditLogger interface {
	LogPermissionCheck(ctx context.Context, userID, permission string, result bool, reason string)
	LogPermissionDenied(ctx context.Context, userID, permission, resource, action, reason string)
	LogAPIAccessDenied(ctx context.Context, userID, resource, action, reason string)
}

// NewAuthorizationService 创建权限验证服务实例
func NewAuthorizationService(
	rbacRepo domain.RBACRepository,
	cacheRepo PermissionCacheRepository,
	auditLogger AuditLogger,
) AuthorizationService {
	return &AuthorizationServiceImpl{
		rbacRepo:    rbacRepo,
		cacheRepo:   cacheRepo,
		auditLogger: auditLogger,
	}
}

// HasPermission 检查用户是否拥有指定权限
func (s *AuthorizationServiceImpl) HasPermission(ctx context.Context, userID string, permission string) (bool, error) {
	// 获取用户ID
	id, err := domain.NewUserIDFromString(userID)
	if err != nil {
		return false, fmt.Errorf("invalid user ID: %w", err)
	}

	// 首先尝试从缓存获取用户权限
	userPermissions, err := s.getUserPermissionsFromCache(ctx, userID)
	if err != nil {
		// 缓存失败时从数据库查询
		userPermissions, err = s.getUserPermissionsFromDB(ctx, id)
		if err != nil {
			s.auditLogger.LogPermissionCheck(ctx, userID, permission, false, "failed to get user permissions")
			return false, fmt.Errorf("failed to get user permissions: %w", err)
		}

		// 更新缓存
		if cacheErr := s.cacheRepo.SetUserPermissions(ctx, userID, userPermissions, 15*time.Minute); cacheErr != nil {
			// 缓存失败不影响权限验证
		}
	}

	// 检查权限
	hasPermission := s.containsPermission(userPermissions, permission)

	// 记录审计日志
	reason := "permission granted"
	if !hasPermission {
		reason = "permission not found"
	}
	s.auditLogger.LogPermissionCheck(ctx, userID, permission, hasPermission, reason)

	return hasPermission, nil
}

// HasAnyPermission 检查用户是否拥有任意一个权限
func (s *AuthorizationServiceImpl) HasAnyPermission(ctx context.Context, userID string, permissions []string) (bool, error) {
	if len(permissions) == 0 {
		return false, domain.NewValidationError("permissions list cannot be empty")
	}

	// 获取用户ID
	id, err := domain.NewUserIDFromString(userID)
	if err != nil {
		return false, fmt.Errorf("invalid user ID: %w", err)
	}

	// 获取用户权限
	userPermissions, err := s.getUserPermissionsFromCache(ctx, userID)
	if err != nil {
		userPermissions, err = s.getUserPermissionsFromDB(ctx, id)
		if err != nil {
			return false, fmt.Errorf("failed to get user permissions: %w", err)
		}

		// 更新缓存
		if cacheErr := s.cacheRepo.SetUserPermissions(ctx, userID, userPermissions, 15*time.Minute); cacheErr != nil {
			// 缓存失败不影响权限验证
		}
	}

	// 检查是否拥有任意一个权限
	for _, permission := range permissions {
		if s.containsPermission(userPermissions, permission) {
			s.auditLogger.LogPermissionCheck(ctx, userID, strings.Join(permissions, ","), true, "has any permission")
			return true, nil
		}
	}

	s.auditLogger.LogPermissionCheck(ctx, userID, strings.Join(permissions, ","), false, "no matching permissions")
	return false, nil
}

// HasAllPermissions 检查用户是否拥有所有权限
func (s *AuthorizationServiceImpl) HasAllPermissions(ctx context.Context, userID string, permissions []string) (bool, error) {
	if len(permissions) == 0 {
		return true, nil // 空权限列表视为通过
	}

	// 获取用户ID
	id, err := domain.NewUserIDFromString(userID)
	if err != nil {
		return false, fmt.Errorf("invalid user ID: %w", err)
	}

	// 获取用户权限
	userPermissions, err := s.getUserPermissionsFromCache(ctx, userID)
	if err != nil {
		userPermissions, err = s.getUserPermissionsFromDB(ctx, id)
		if err != nil {
			return false, fmt.Errorf("failed to get user permissions: %w", err)
		}

		// 更新缓存
		if cacheErr := s.cacheRepo.SetUserPermissions(ctx, userID, userPermissions, 15*time.Minute); cacheErr != nil {
			// 缓存失败不影响权限验证
		}
	}

	// 检查是否拥有所有权限
	for _, permission := range permissions {
		if !s.containsPermission(userPermissions, permission) {
			s.auditLogger.LogPermissionCheck(ctx, userID, strings.Join(permissions, ","), false, fmt.Sprintf("missing permission: %s", permission))
			return false, nil
		}
	}

	s.auditLogger.LogPermissionCheck(ctx, userID, strings.Join(permissions, ","), true, "has all permissions")
	return true, nil
}

// GetUserPermissions 获取用户权限列表
func (s *AuthorizationServiceImpl) GetUserPermissions(ctx context.Context, userID string) ([]string, error) {
	// 获取用户ID
	id, err := domain.NewUserIDFromString(userID)
	if err != nil {
		return nil, fmt.Errorf("invalid user ID: %w", err)
	}

	// 首先尝试从缓存获取
	permissions, err := s.getUserPermissionsFromCache(ctx, userID)
	if err != nil {
		// 缓存失败时从数据库查询
		permissions, err = s.getUserPermissionsFromDB(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("failed to get user permissions: %w", err)
		}

		// 更新缓存
		if cacheErr := s.cacheRepo.SetUserPermissions(ctx, userID, permissions, 15*time.Minute); cacheErr != nil {
			// 缓存失败不影响权限获取
		}
	}

	return permissions, nil
}

// ValidateAPIAccess 验证API访问权限
func (s *AuthorizationServiceImpl) ValidateAPIAccess(ctx context.Context, userID string, resource string, action string) error {
	// 验证资源类型和操作类型
	if !domain.IsValidResourceType(resource) {
		return domain.NewValidationError("invalid resource type")
	}
	if !domain.IsValidActionType(action) {
		return domain.NewValidationError("invalid action type")
	}

	// 构造权限代码
	permissionCode := fmt.Sprintf("%s:%s", resource, action)

	// 检查权限
	hasPermission, err := s.HasPermission(ctx, userID, permissionCode)
	if err != nil {
		s.auditLogger.LogAPIAccessDenied(ctx, userID, resource, action, "permission check failed")
		return fmt.Errorf("failed to check permission: %w", err)
	}

	if !hasPermission {
		s.auditLogger.LogAPIAccessDenied(ctx, userID, resource, action, "insufficient permission")
		return domain.NewForbiddenError(fmt.Sprintf("insufficient permission for %s:%s", resource, action))
	}

	return nil
}

// ValidatePermissionRequirements 验证权限要求
func (s *AuthorizationServiceImpl) ValidatePermissionRequirements(ctx context.Context, userID string, requirements []PermissionRequirement) (bool, error) {
	if len(requirements) == 0 {
		return true, nil
	}

	// 获取用户权限
	userPermissions, err := s.GetUserPermissions(ctx, userID)
	if err != nil {
		return false, fmt.Errorf("failed to get user permissions: %w", err)
	}

	// 验证每个权限要求
	for _, req := range requirements {
		permissionCode := fmt.Sprintf("%s:%s", req.Resource, req.Action)
		hasPermission := s.containsPermission(userPermissions, permissionCode)

		if req.Required && !hasPermission {
			s.auditLogger.LogPermissionDenied(ctx, userID, permissionCode, req.Resource, req.Action, "required permission missing")
			return false, nil
		}
	}

	return true, nil
}

// GetUserPermissionSummary 获取用户权限摘要
func (s *AuthorizationServiceImpl) GetUserPermissionSummary(ctx context.Context, userID string) (*UserPermissionSummary, error) {
	// 获取用户ID
	id, err := domain.NewUserIDFromString(userID)
	if err != nil {
		return nil, fmt.Errorf("invalid user ID: %w", err)
	}

	// 获取用户权限摘要
	summary, err := s.rbacRepo.GetUserPermissionSummary(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get user permission summary: %w", err)
	}

	// 转换为应用层DTO
	return &UserPermissionSummary{
		UserID:                summary.UserID.Value(),
		TotalRoles:            summary.TotalRoles,
		ActiveRoles:           summary.ActiveRoles,
		ExpiredRoles:          summary.ExpiredRoles,
		TotalPermissions:      summary.TotalPermissions,
		DirectPermissions:     summary.DirectPermissions,
		InheritedPermissions:  summary.InheritedPermissions,
		PermissionsByResource: summary.PermissionsByResource,
		LastUpdated:           summary.LastUpdated,
	}, nil
}

// getUserPermissionsFromCache 从缓存获取用户权限
func (s *AuthorizationServiceImpl) getUserPermissionsFromCache(ctx context.Context, userID string) ([]string, error) {
	return s.cacheRepo.GetUserPermissions(ctx, userID)
}

// getUserPermissionsFromDB 从数据库获取用户权限
func (s *AuthorizationServiceImpl) getUserPermissionsFromDB(ctx context.Context, userID *domain.UserID) ([]string, error) {
	return s.rbacRepo.FindUserPermissionCodes(ctx, userID)
}

// containsPermission 检查权限列表是否包含指定权限
func (s *AuthorizationServiceImpl) containsPermission(permissions []string, permission string) bool {
	for _, p := range permissions {
		if p == permission {
			return true
		}
	}
	return false
}

// InvalidateUserPermissionCache 使用户权限缓存失效
func (s *AuthorizationServiceImpl) InvalidateUserPermissionCache(ctx context.Context, userID string) error {
	return s.cacheRepo.InvalidateUserPermissions(ctx, userID)
}

// InvalidateRolePermissionCache 使角色权限缓存失效
func (s *AuthorizationServiceImpl) InvalidateRolePermissionCache(ctx context.Context, roleID string) error {
	return s.cacheRepo.InvalidateRolePermissions(ctx, roleID)
}

// AddTokenToBlacklist 将JWT token添加到黑名单
func (s *AuthorizationServiceImpl) AddTokenToBlacklist(ctx context.Context, tokenString string, expiration time.Duration) error {
	// 如果缓存仓库实现了token黑名单功能，则使用它
	if s.cacheRepo != nil {
		return s.cacheRepo.AddTokenToBlacklist(ctx, tokenString, expiration)
	}
	return nil
}

// IsTokenBlacklisted 检查JWT token是否在黑名单中
func (s *AuthorizationServiceImpl) IsTokenBlacklisted(ctx context.Context, tokenString string) (bool, error) {
	// 如果缓存仓库实现了token黑名单功能，则使用它
	if s.cacheRepo != nil {
		return s.cacheRepo.IsTokenBlacklisted(ctx, tokenString)
	}
	return false, nil
}
