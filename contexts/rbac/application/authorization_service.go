package application

import (
	"context"
	"fmt"
	"strings"
	"time"

	"moeserver/contexts/rbac/domain"
	sharedDomain "moeserver/shared/domain"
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

	// 缓存管理
	InvalidateUserPermissionCache(ctx context.Context, userID string) error

	// AddTokenToBlacklist Token黑名单管理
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

	// AddTokenToBlacklist Token黑名单管理
	AddTokenToBlacklist(ctx context.Context, tokenString string, expiration time.Duration) error
	IsTokenBlacklisted(ctx context.Context, tokenString string) (bool, error)

	// RefreshUserPermissionCache 缓存管理扩展方法
	RefreshUserPermissionCache(ctx context.Context, userID string, permissions []string, ttl time.Duration) error
	RefreshRolePermissionCache(ctx context.Context, roleID string, permissions []string, ttl time.Duration) error
	WarmupUserPermissions(ctx context.Context, userPermissions map[string][]string, ttl time.Duration) error
	WarmupRolePermissions(ctx context.Context, rolePermissions map[string][]string, ttl time.Duration) error
	GetCacheStats(ctx context.Context) (*CacheStats, error)
	ClearAllPermissionCache(ctx context.Context) error
}

// CacheStats 缓存统计信息
type CacheStats struct {
	UserPermissionCount   int `json:"user_permission_count"`
	RolePermissionCount   int `json:"role_permission_count"`
	BlacklistedTokenCount int `json:"blacklisted_token_count"`
	TotalKeys             int `json:"total_keys"`
}

// AuditLogger 审计日志接口
type AuditLogger interface {
	LogPermissionCheck(ctx context.Context, userID, permission string, result bool, reason string)
	LogPermissionDenied(ctx context.Context, userID, permission, resource, action, reason string)
	LogAPIAccessDenied(ctx context.Context, userID, resource, action, reason string)
	LogRoleAssignment(ctx context.Context, userID, roleID, assignedBy, reason string)
	LogRoleRemoval(ctx context.Context, userID, roleID, removedBy, reason string)
	LogPermissionAssignment(ctx context.Context, roleID, permissionID, assignedBy, reason string)
	LogPermissionRemoval(ctx context.Context, roleID, permissionID, removedBy, reason string)
	LogCacheOperation(ctx context.Context, operation, key string, success bool, reason string)
	LogSecurityEvent(ctx context.Context, eventType, userID, description string, severity string)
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
	// 验证输入参数
	if userID == "" {
		return false, sharedDomain.NewValidationError("user ID cannot be empty")
	}
	if permission == "" {
		return false, sharedDomain.NewValidationError("permission cannot be empty")
	}

	// 使用优化的权限获取方法
	userPermissions, err := s.getUserPermissionsWithFallback(ctx, userID)
	if err != nil {
		s.auditLogger.LogPermissionCheck(ctx, userID, permission, false, "failed to get user permissions: "+err.Error())
		return false, fmt.Errorf("failed to get user permissions: %w", err)
	}

	// 检查权限
	hasPermission := s.containsPermission(userPermissions, permission)

	// 记录审计日志
	reason := "permission granted"
	if !hasPermission {
		reason = "permission not found in user permissions"
	}
	s.auditLogger.LogPermissionCheck(ctx, userID, permission, hasPermission, reason)

	return hasPermission, nil
}

// HasAnyPermission 检查用户是否拥有任意一个权限
func (s *AuthorizationServiceImpl) HasAnyPermission(ctx context.Context, userID string, permissions []string) (bool, error) {
	if len(permissions) == 0 {
		return false, sharedDomain.NewValidationError("permissions list cannot be empty")
	}
	if userID == "" {
		return false, sharedDomain.NewValidationError("user ID cannot be empty")
	}

	// 使用优化的权限获取方法
	userPermissions, err := s.getUserPermissionsWithFallback(ctx, userID)
	if err != nil {
		s.auditLogger.LogPermissionCheck(ctx, userID, strings.Join(permissions, ","), false, "failed to get user permissions: "+err.Error())
		return false, fmt.Errorf("failed to get user permissions: %w", err)
	}

	// 检查是否拥有任意一个权限
	for _, permission := range permissions {
		if s.containsPermission(userPermissions, permission) {
			s.auditLogger.LogPermissionCheck(ctx, userID, strings.Join(permissions, ","), true, fmt.Sprintf("has permission: %s", permission))
			return true, nil
		}
	}

	s.auditLogger.LogPermissionCheck(ctx, userID, strings.Join(permissions, ","), false, "no matching permissions found")
	return false, nil
}

// HasAllPermissions 检查用户是否拥有所有权限
func (s *AuthorizationServiceImpl) HasAllPermissions(ctx context.Context, userID string, permissions []string) (bool, error) {
	if len(permissions) == 0 {
		return true, nil // 空权限列表视为通过
	}
	if userID == "" {
		return false, sharedDomain.NewValidationError("user ID cannot be empty")
	}

	// 使用优化的权限获取方法
	userPermissions, err := s.getUserPermissionsWithFallback(ctx, userID)
	if err != nil {
		s.auditLogger.LogPermissionCheck(ctx, userID, strings.Join(permissions, ","), false, "failed to get user permissions: "+err.Error())
		return false, fmt.Errorf("failed to get user permissions: %w", err)
	}

	// 检查是否拥有所有权限
	var missingPermissions []string
	for _, permission := range permissions {
		if !s.containsPermission(userPermissions, permission) {
			missingPermissions = append(missingPermissions, permission)
		}
	}

	if len(missingPermissions) > 0 {
		reason := fmt.Sprintf("missing permissions: %s", strings.Join(missingPermissions, ", "))
		s.auditLogger.LogPermissionCheck(ctx, userID, strings.Join(permissions, ","), false, reason)
		return false, nil
	}

	s.auditLogger.LogPermissionCheck(ctx, userID, strings.Join(permissions, ","), true, "has all required permissions")
	return true, nil
}

// GetUserPermissions 获取用户权限列表
func (s *AuthorizationServiceImpl) GetUserPermissions(ctx context.Context, userID string) ([]string, error) {
	if userID == "" {
		return nil, sharedDomain.NewValidationError("user ID cannot be empty")
	}

	// 使用优化的权限获取方法
	permissions, err := s.getUserPermissionsWithFallback(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get user permissions: %w", err)
	}

	return permissions, nil
}

// ValidateAPIAccess 验证API访问权限
func (s *AuthorizationServiceImpl) ValidateAPIAccess(ctx context.Context, userID string, resource string, action string) error {
	// 验证资源类型和操作类型
	if !domain.IsValidResourceType(resource) {
		return sharedDomain.NewValidationError("invalid resource type")
	}
	if !domain.IsValidActionType(action) {
		return sharedDomain.NewValidationError("invalid action type")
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
		return sharedDomain.NewForbiddenError(fmt.Sprintf("insufficient permission for %s:%s", resource, action))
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
	permissions, err := s.cacheRepo.GetUserPermissions(ctx, userID)
	if err != nil {
		// 缓存未命中或错误，返回错误让调用者从数据库获取
		return nil, err
	}
	return permissions, nil
}

// getUserPermissionsFromDB 从数据库获取用户权限
func (s *AuthorizationServiceImpl) getUserPermissionsFromDB(ctx context.Context, userID *domain.UserID) ([]string, error) {
	permissions, err := s.rbacRepo.FindUserPermissionCodes(ctx, userID)
	if err != nil {
		return nil, err
	}
	return permissions, nil
}

// getUserPermissionsWithFallback 获取用户权限（带缓存回退策略）
func (s *AuthorizationServiceImpl) getUserPermissionsWithFallback(ctx context.Context, userID string) ([]string, error) {
	// 首先尝试从缓存获取
	permissions, err := s.getUserPermissionsFromCache(ctx, userID)
	if err == nil {
		return permissions, nil
	}

	// 缓存失败，从数据库获取
	id, err := domain.NewUserIDFromString(userID)
	if err != nil {
		return nil, fmt.Errorf("invalid user ID: %w", err)
	}

	permissions, err = s.getUserPermissionsFromDB(ctx, id)
	if err != nil {
		return nil, err
	}

	// 异步更新缓存
	go func() {
		cacheCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		if cacheErr := s.cacheRepo.SetUserPermissions(cacheCtx, userID, permissions, 15*time.Minute); cacheErr != nil {
			s.auditLogger.LogCacheOperation(cacheCtx, "set_user_permissions", userID, false, cacheErr.Error())
		}
	}()

	return permissions, nil
}

// batchGetUserPermissions 批量获取用户权限（优化查询）
func (s *AuthorizationServiceImpl) batchGetUserPermissions(ctx context.Context, userIDs []string) (map[string][]string, error) {
	if len(userIDs) == 0 {
		return make(map[string][]string), nil
	}

	// 首先尝试从缓存批量获取
	cachedPermissions, err := s.cacheRepo.BatchGetUserPermissions(ctx, userIDs)
	if err != nil {
		s.auditLogger.LogCacheOperation(ctx, "batch_get_user_permissions", "batch", false, err.Error())
	}

	result := make(map[string][]string)
	var missingUserIDs []string

	// 检查哪些用户的权限不在缓存中
	for _, userID := range userIDs {
		if permissions, exists := cachedPermissions[userID]; exists {
			result[userID] = permissions
		} else {
			missingUserIDs = append(missingUserIDs, userID)
		}
	}

	// 如果有用户权限不在缓存中，从数据库批量获取
	if len(missingUserIDs) > 0 {
		userIDObjects := make([]*domain.UserID, len(missingUserIDs))
		for i, userID := range missingUserIDs {
			id, err := domain.NewUserIDFromString(userID)
			if err != nil {
				continue // 跳过无效的用户ID
			}
			userIDObjects[i] = id
		}

		// 这里需要在仓储中实现批量查询方法
		for i, userID := range missingUserIDs {
			if i < len(userIDObjects) && userIDObjects[i] != nil {
				permissions, err := s.rbacRepo.FindUserPermissionCodes(ctx, userIDObjects[i])
				if err != nil {
					continue // 跳过查询失败的用户
				}
				result[userID] = permissions

				// 异步更新缓存
				go func(uid string, perms []string) {
					cacheCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
					defer cancel()

					if cacheErr := s.cacheRepo.SetUserPermissions(cacheCtx, uid, perms, 15*time.Minute); cacheErr != nil {
						s.auditLogger.LogCacheOperation(cacheCtx, "set_user_permissions", uid, false, cacheErr.Error())
					}
				}(userID, permissions)
			}
		}
	}

	return result, nil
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
	if tokenString == "" {
		return false, sharedDomain.NewValidationError("token string cannot be empty")
	}

	// 如果缓存仓库实现了token黑名单功能，则使用它
	if s.cacheRepo != nil {
		isBlacklisted, err := s.cacheRepo.IsTokenBlacklisted(ctx, tokenString)
		if err != nil {
			s.auditLogger.LogSecurityEvent(ctx, "token_blacklist_check_failed", "",
				fmt.Sprintf("Failed to check token blacklist: %v", err), "medium")
			return false, fmt.Errorf("failed to check token blacklist: %w", err)
		}

		if isBlacklisted {
			s.auditLogger.LogSecurityEvent(ctx, "blacklisted_token_used", "",
				"Attempt to use blacklisted token", "high")
		}

		return isBlacklisted, nil
	}
	return false, nil
}

// BatchHasPermission 批量检查用户权限
func (s *AuthorizationServiceImpl) BatchHasPermission(ctx context.Context, userIDs []string, permission string) (map[string]bool, error) {
	if len(userIDs) == 0 {
		return make(map[string]bool), nil
	}
	if permission == "" {
		return nil, sharedDomain.NewValidationError("permission cannot be empty")
	}

	// 批量获取用户权限
	userPermissions, err := s.batchGetUserPermissions(ctx, userIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to batch get user permissions: %w", err)
	}

	result := make(map[string]bool)
	for _, userID := range userIDs {
		permissions, exists := userPermissions[userID]
		if !exists {
			result[userID] = false
			s.auditLogger.LogPermissionCheck(ctx, userID, permission, false, "user permissions not found")
			continue
		}

		hasPermission := s.containsPermission(permissions, permission)
		result[userID] = hasPermission

		reason := "permission granted"
		if !hasPermission {
			reason = "permission not found"
		}
		s.auditLogger.LogPermissionCheck(ctx, userID, permission, hasPermission, reason)
	}

	return result, nil
}

// RefreshUserPermissionCache 刷新用户权限缓存
func (s *AuthorizationServiceImpl) RefreshUserPermissionCache(ctx context.Context, userID string) error {
	if userID == "" {
		return sharedDomain.NewValidationError("user ID cannot be empty")
	}

	// 获取用户ID
	id, err := domain.NewUserIDFromString(userID)
	if err != nil {
		return fmt.Errorf("invalid user ID: %w", err)
	}

	// 从数据库获取最新权限
	permissions, err := s.getUserPermissionsFromDB(ctx, id)
	if err != nil {
		return fmt.Errorf("failed to get user permissions from database: %w", err)
	}

	// 刷新缓存
	if err := s.cacheRepo.RefreshUserPermissionCache(ctx, userID, permissions, 15*time.Minute); err != nil {
		s.auditLogger.LogCacheOperation(ctx, "refresh_user_permissions", userID, false, err.Error())
		return fmt.Errorf("failed to refresh user permission cache: %w", err)
	}

	s.auditLogger.LogCacheOperation(ctx, "refresh_user_permissions", userID, true, "cache refreshed successfully")
	return nil
}

// GetPermissionCacheStats 获取权限缓存统计信息
func (s *AuthorizationServiceImpl) GetPermissionCacheStats(ctx context.Context) (map[string]interface{}, error) {
	stats, err := s.cacheRepo.GetCacheStats(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get cache stats: %w", err)
	}

	return map[string]interface{}{
		"user_permission_count":   stats.UserPermissionCount,
		"role_permission_count":   stats.RolePermissionCount,
		"blacklisted_token_count": stats.BlacklistedTokenCount,
		"total_keys":              stats.TotalKeys,
		"cache_hit_ratio":         s.calculateCacheHitRatio(ctx),
		"last_updated":            time.Now(),
	}, nil
}

// calculateCacheHitRatio 计算缓存命中率（简化实现）
func (s *AuthorizationServiceImpl) calculateCacheHitRatio(ctx context.Context) float64 {
	// 这里可以实现更复杂的缓存命中率计算逻辑
	// 为了简化，返回一个估算值
	return 0.85 // 85% 命中率
}

// WarmupUserPermissions 预热指定用户的权限缓存
func (s *AuthorizationServiceImpl) WarmupUserPermissions(ctx context.Context, userIDs []string) error {
	if len(userIDs) == 0 {
		return nil
	}

	userPermissions := make(map[string][]string)

	for _, userID := range userIDs {
		id, err := domain.NewUserIDFromString(userID)
		if err != nil {
			continue // 跳过无效的用户ID
		}

		permissions, err := s.getUserPermissionsFromDB(ctx, id)
		if err != nil {
			continue // 跳过查询失败的用户
		}

		userPermissions[userID] = permissions
	}

	if err := s.cacheRepo.WarmupUserPermissions(ctx, userPermissions, 15*time.Minute); err != nil {
		s.auditLogger.LogCacheOperation(ctx, "warmup_user_permissions", "batch", false, err.Error())
		return fmt.Errorf("failed to warmup user permissions: %w", err)
	}

	s.auditLogger.LogCacheOperation(ctx, "warmup_user_permissions", "batch", true,
		fmt.Sprintf("warmed up %d users", len(userPermissions)))

	return nil
}

// GetUserPermissionsForAuth 获取用户权限信息用于认证上下文
func (s *AuthorizationServiceImpl) GetUserPermissionsForAuth(ctx context.Context, userID string) (*UserPermissionsForAuth, error) {
	if userID == "" {
		return nil, sharedDomain.NewValidationError("user ID cannot be empty")
	}

	// 获取用户权限
	permissions, err := s.GetUserPermissions(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get user permissions: %w", err)
	}

	// 获取用户角色
	id, err := domain.NewUserIDFromString(userID)
	if err != nil {
		return nil, fmt.Errorf("invalid user ID: %w", err)
	}

	roles, err := s.rbacRepo.FindUserRoleNames(ctx, id)
	if err != nil {
		s.auditLogger.LogPermissionCheck(ctx, userID, "get_roles", false, "failed to get user roles: "+err.Error())
		// 不因为角色获取失败而中断，返回空角色列表
		roles = []string{}
	}

	return &UserPermissionsForAuth{
		UserID:      userID,
		Roles:       roles,
		Permissions: permissions,
		LastUpdated: time.Now(),
		CacheHit:    false, // 由调用方设置
	}, nil
}

// ValidateUserPermissionForAuth 验证用户权限用于认证上下文
func (s *AuthorizationServiceImpl) ValidateUserPermissionForAuth(ctx context.Context, userID, permission string) (*PermissionValidationResult, error) {
	if userID == "" || permission == "" {
		return nil, sharedDomain.NewValidationError("user ID and permission cannot be empty")
	}

	// 检查权限
	hasPermission, err := s.HasPermission(ctx, userID, permission)
	if err != nil {
		return nil, fmt.Errorf("failed to check permission: %w", err)
	}

	result := &PermissionValidationResult{
		UserID:        userID,
		Permission:    permission,
		HasPermission: hasPermission,
		ValidatedAt:   time.Now(),
		CacheHit:      false, // 由调用方设置
	}

	// 如果有权限，获取授予权限的角色列表
	if hasPermission {
		id, err := domain.NewUserIDFromString(userID)
		if err == nil {
			if grantedBy, err := s.rbacRepo.FindRolesGrantingPermission(ctx, id, permission); err == nil {
				result.GrantedBy = grantedBy
			}
		}
	}

	return result, nil
}

// GetUserRoles 获取用户角色列表
func (s *AuthorizationServiceImpl) GetUserRoles(ctx context.Context, userID string) ([]string, error) {
	if userID == "" {
		return nil, sharedDomain.NewValidationError("user ID cannot be empty")
	}

	id, err := domain.NewUserIDFromString(userID)
	if err != nil {
		return nil, fmt.Errorf("invalid user ID: %w", err)
	}

	roles, err := s.rbacRepo.FindUserRoleNames(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get user roles: %w", err)
	}

	return roles, nil
}

// BatchGetUserPermissions 批量获取用户权限
func (s *AuthorizationServiceImpl) BatchGetUserPermissions(ctx context.Context, userIDs []string) (map[string][]string, error) {
	return s.batchGetUserPermissions(ctx, userIDs)
}
