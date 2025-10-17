package domain

import (
	"context"
	"time"
)

// RBACRepository RBAC仓储接口
type RBACRepository interface {
	RoleRepository
	PermissionRepository
	UserRoleRepository
	PermissionGroupRepository
	UserPermissionGroupRepository
	PermissionQueryRepository
	TransactionRepository
}

// RoleRepository 角色仓储接口
type RoleRepository interface {
	// SaveRole 基本CRUD操作
	SaveRole(ctx context.Context, role *Role) error
	FindRoleByID(ctx context.Context, id *RoleID) (*Role, error)
	FindRoleByName(ctx context.Context, name string) (*Role, error)
	FindAllRoles(ctx context.Context) ([]*Role, error)
	FindActiveRoles(ctx context.Context) ([]*Role, error)
	DeleteRole(ctx context.Context, id *RoleID) error

	// AssignPermissionToRole 角色权限相关
	AssignPermissionToRole(ctx context.Context, roleID *RoleID, permissionID *PermissionID) error
	RemovePermissionFromRole(ctx context.Context, roleID *RoleID, permissionID *PermissionID) error
	FindRolePermissions(ctx context.Context, roleID *RoleID) ([]*Permission, error)

	// SaveRoles 批量操作
	SaveRoles(ctx context.Context, roles []*Role) error
	FindRolesByIDs(ctx context.Context, ids []*RoleID) ([]*Role, error)

	// FindRolesByNamePattern 查询操作
	FindRolesByNamePattern(ctx context.Context, pattern string) ([]*Role, error)
	CountRoles(ctx context.Context) (int64, error)
	CountActiveRoles(ctx context.Context) (int64, error)

	// IsRoleInUse 角色使用情况
	IsRoleInUse(ctx context.Context, roleID *RoleID) (bool, error)
	CountUsersWithRole(ctx context.Context, roleID *RoleID) (int64, error)

	// GetActiveUsers 预热相关查询
	GetActiveUsers(ctx context.Context, limit int) ([]*UserRole, error)
	GetCommonRoles(ctx context.Context, limit int) ([]*Role, error)
}

// PermissionRepository 权限仓储接口
type PermissionRepository interface {
	// SavePermission 基本CRUD操作
	SavePermission(ctx context.Context, permission *Permission) error
	FindPermissionByID(ctx context.Context, id *PermissionID) (*Permission, error)
	FindPermissionByCode(ctx context.Context, code *PermissionCode) (*Permission, error)
	FindAllPermissions(ctx context.Context) ([]*Permission, error)
	DeletePermission(ctx context.Context, id *PermissionID) error

	// FindPermissionsByResource 按资源和操作查询
	FindPermissionsByResource(ctx context.Context, resource ResourceType) ([]*Permission, error)
	FindPermissionsByAction(ctx context.Context, action ActionType) ([]*Permission, error)
	FindPermissionsByResourceAndAction(ctx context.Context, resource ResourceType, action ActionType) (*Permission, error)

	// SavePermissions 批量操作
	SavePermissions(ctx context.Context, permissions []*Permission) error
	FindPermissionsByIDs(ctx context.Context, ids []*PermissionID) ([]*Permission, error)
	FindPermissionsByCodes(ctx context.Context, codes []*PermissionCode) ([]*Permission, error)

	// FindPermissionsByNamePattern 查询操作
	FindPermissionsByNamePattern(ctx context.Context, pattern string) ([]*Permission, error)
	CountPermissions(ctx context.Context) (int64, error)
	CountPermissionsByResource(ctx context.Context, resource ResourceType) (int64, error)

	// IsPermissionInUse 权限使用情况
	IsPermissionInUse(ctx context.Context, permissionID *PermissionID) (bool, error)
	CountRolesWithPermission(ctx context.Context, permissionID *PermissionID) (int64, error)
}

// UserRoleRepository 用户角色仓储接口
type UserRoleRepository interface {
	// SaveUserRole 基本CRUD操作
	SaveUserRole(ctx context.Context, userRole *UserRole) error
	FindUserRoleByID(ctx context.Context, id *UserRoleID) (*UserRole, error)
	FindUserRoles(ctx context.Context, userID *UserID) ([]*UserRole, error)
	FindActiveUserRoles(ctx context.Context, userID *UserID) ([]*UserRole, error)
	FindRoleUsers(ctx context.Context, roleID *RoleID) ([]*UserRole, error)
	DeleteUserRole(ctx context.Context, id *UserRoleID) error

	// FindUserRoleByUserAndRole 用户角色关系
	FindUserRoleByUserAndRole(ctx context.Context, userID *UserID, roleID *RoleID) (*UserRole, error)
	RemoveUserRole(ctx context.Context, userID *UserID, roleID *RoleID) error

	// SaveUserRoles 批量操作
	SaveUserRoles(ctx context.Context, userRoles []*UserRole) error
	FindUserRolesByIDs(ctx context.Context, ids []*UserRoleID) ([]*UserRole, error)
	RemoveUserRoles(ctx context.Context, userID *UserID, roleIDs []*RoleID) error

	// FindExpiredUserRoles 过期管理
	FindExpiredUserRoles(ctx context.Context) ([]*UserRole, error)
	FindExpiringUserRoles(ctx context.Context, within time.Duration) ([]*UserRole, error)
	MarkUserRolesAsExpired(ctx context.Context, ids []*UserRoleID) error

	// CountUserRoles 查询操作
	CountUserRoles(ctx context.Context, userID *UserID) (int64, error)
	CountRoleUsers(ctx context.Context, roleID *RoleID) (int64, error)
	FindUsersByRole(ctx context.Context, roleID *RoleID) ([]*UserID, error)

	// FindUserRoleHistory 用户角色历史
	FindUserRoleHistory(ctx context.Context, userID *UserID) ([]*UserRole, error)
}

// PermissionQueryRepository 权限查询仓储接口
type PermissionQueryRepository interface {
	// FindUserPermissions 用户权限查询
	FindUserPermissions(ctx context.Context, userID *UserID) ([]*Permission, error)
	FindUserPermissionCodes(ctx context.Context, userID *UserID) ([]string, error)
	HasPermission(ctx context.Context, userID *UserID, permissionCode string) (bool, error)
	HasAnyPermission(ctx context.Context, userID *UserID, permissionCodes []string) (bool, error)
	HasAllPermissions(ctx context.Context, userID *UserID, permissionCodes []string) (bool, error)

	// ValidateUserPermission 用户权限验证
	ValidateUserPermission(ctx context.Context, userID *UserID, resource ResourceType, action ActionType) (bool, error)
	ValidateUserPermissions(ctx context.Context, userID *UserID, requirements []PermissionRequirement) (bool, error)

	// FindInheritedPermissions 权限继承查询
	FindInheritedPermissions(ctx context.Context, userID *UserID) ([]*Permission, error)
	FindDirectPermissions(ctx context.Context, userID *UserID) ([]*Permission, error)

	// FindUsersWithPermission 权限分析
	FindUsersWithPermission(ctx context.Context, permissionCode string) ([]*UserID, error)
	FindUsersWithAnyPermission(ctx context.Context, permissionCodes []string) ([]*UserID, error)
	FindUsersWithAllPermissions(ctx context.Context, permissionCodes []string) ([]*UserID, error)

	// CountUsersWithPermission 权限统计
	CountUsersWithPermission(ctx context.Context, permissionCode string) (int64, error)
	GetPermissionUsageStats(ctx context.Context) (map[string]int64, error)
	GetUserPermissionSummary(ctx context.Context, userID *UserID) (*UserPermissionSummary, error)

	// FindUserRoleNames 获取用户角色名称列表
	FindUserRoleNames(ctx context.Context, userID *UserID) ([]string, error)

	// FindRolesGrantingPermission 查找授予指定权限的角色列表
	FindRolesGrantingPermission(ctx context.Context, userID *UserID, permission string) ([]string, error)
}

// TransactionRepository 事务仓储接口
type TransactionRepository interface {
	// BeginTransaction 事务管理
	BeginTransaction(ctx context.Context) (Transaction, error)
	WithTransaction(ctx context.Context, fn func(ctx context.Context, tx Transaction) error) error
}

// Transaction 事务接口
type Transaction interface {
	Commit() error
	Rollback() error
	Context() context.Context
}

// PermissionRequirement 权限要求
type PermissionRequirement struct {
	Resource ResourceType `json:"resource"`
	Action   ActionType   `json:"action"`
	Required bool         `json:"required"` // true表示必须拥有，false表示可选
}

// UserPermissionSummary 用户权限摘要
type UserPermissionSummary struct {
	UserID                *UserID        `json:"user_id"`
	TotalRoles            int            `json:"total_roles"`
	ActiveRoles           int            `json:"active_roles"`
	ExpiredRoles          int            `json:"expired_roles"`
	TotalPermissions      int            `json:"total_permissions"`
	DirectPermissions     int            `json:"direct_permissions"`
	InheritedPermissions  int            `json:"inherited_permissions"`
	PermissionsByResource map[string]int `json:"permissions_by_resource"`
	LastUpdated           time.Time      `json:"last_updated"`
}

// RBACDomainService RBAC领域服务接口
type RBACDomainService interface {
	// CreateRole 角色管理
	CreateRole(ctx context.Context, name, description string) (*Role, error)
	UpdateRole(ctx context.Context, roleID *RoleID, name, description string) error
	DeleteRole(ctx context.Context, roleID *RoleID) error
	ActivateRole(ctx context.Context, roleID *RoleID) error
	DeactivateRole(ctx context.Context, roleID *RoleID) error

	// CreatePermission 权限管理
	CreatePermission(ctx context.Context, code, name, description string, resource ResourceType, action ActionType) (*Permission, error)
	UpdatePermission(ctx context.Context, permissionID *PermissionID, name, description string) error
	DeletePermission(ctx context.Context, permissionID *PermissionID) error

	// AssignPermissionToRole 角色权限管理
	AssignPermissionToRole(ctx context.Context, roleID *RoleID, permissionID *PermissionID) error
	RemovePermissionFromRole(ctx context.Context, roleID *RoleID, permissionID *PermissionID) error
	AssignPermissionsToRole(ctx context.Context, roleID *RoleID, permissionIDs []*PermissionID) error
	RemovePermissionsFromRole(ctx context.Context, roleID *RoleID, permissionIDs []*PermissionID) error

	// AssignRoleToUser 用户角色管理
	AssignRoleToUser(ctx context.Context, userID *UserID, roleID *RoleID, assignedBy *UserID, expiresAt *time.Time) error
	RemoveRoleFromUser(ctx context.Context, userID *UserID, roleID *RoleID, removedBy *UserID) error
	AssignRolesToUser(ctx context.Context, userID *UserID, roleIDs []*RoleID, assignedBy *UserID, expiresAt *time.Time) error
	RemoveRolesFromUser(ctx context.Context, userID *UserID, roleIDs []*RoleID, removedBy *UserID) error

	// ValidateUserPermission 权限验证
	ValidateUserPermission(ctx context.Context, userID *UserID, permissionCode string) (bool, error)
	ValidateUserPermissions(ctx context.Context, userID *UserID, permissionCodes []string, requireAll bool) (bool, error)
	ValidateAPIAccess(ctx context.Context, userID *UserID, resource ResourceType, action ActionType) (bool, error)

	// GetUserPermissions 权限查询
	GetUserPermissions(ctx context.Context, userID *UserID) ([]*Permission, error)
	GetUserRoles(ctx context.Context, userID *UserID) ([]*Role, error)
	GetRolePermissions(ctx context.Context, roleID *RoleID) ([]*Permission, error)

	// ProcessExpiredUserRoles 过期管理
	ProcessExpiredUserRoles(ctx context.Context) error
	ExtendUserRoleExpiration(ctx context.Context, userRoleID *UserRoleID, newExpiresAt *time.Time) error

	// ValidateRoleIntegrity 数据一致性
	ValidateRoleIntegrity(ctx context.Context, roleID *RoleID) error
	ValidatePermissionIntegrity(ctx context.Context, permissionID *PermissionID) error
	ValidateUserRoleIntegrity(ctx context.Context, userID *UserID) error
}

// PermissionGroupRepository 权限组仓储接口
type PermissionGroupRepository interface {
	// SavePermissionGroup 基本CRUD操作
	SavePermissionGroup(ctx context.Context, group *PermissionGroup) error
	FindPermissionGroupByID(ctx context.Context, id *PermissionGroupID) (*PermissionGroup, error)
	FindPermissionGroupByName(ctx context.Context, name string) (*PermissionGroup, error)
	FindAllPermissionGroups(ctx context.Context) ([]*PermissionGroup, error)
	FindActivePermissionGroups(ctx context.Context) ([]*PermissionGroup, error)
	DeletePermissionGroup(ctx context.Context, id *PermissionGroupID) error

	// FindChildPermissionGroups 层级结构查询
	FindChildPermissionGroups(ctx context.Context, parentID *PermissionGroupID) ([]*PermissionGroup, error)
	FindRootPermissionGroups(ctx context.Context) ([]*PermissionGroup, error)
	FindPermissionGroupHierarchy(ctx context.Context, id *PermissionGroupID) ([]*PermissionGroup, error)
	CheckCircularReference(ctx context.Context, id *PermissionGroupID, parentID *PermissionGroupID) (bool, error)

	// SavePermissionGroups 批量操作
	SavePermissionGroups(ctx context.Context, groups []*PermissionGroup) error
	FindPermissionGroupsByIDs(ctx context.Context, ids []*PermissionGroupID) ([]*PermissionGroup, error)

	// FindPermissionGroupsByNamePattern 查询操作
	FindPermissionGroupsByNamePattern(ctx context.Context, pattern string) ([]*PermissionGroup, error)
	CountPermissionGroups(ctx context.Context) (int64, error)
	CountActivePermissionGroups(ctx context.Context) (int64, error)

	// IsPermissionGroupInUse 权限组使用情况
	IsPermissionGroupInUse(ctx context.Context, groupID *PermissionGroupID) (bool, error)
	CountUsersWithPermissionGroup(ctx context.Context, groupID *PermissionGroupID) (int64, error)
}

// UserPermissionGroupRepository 用户权限组仓储接口
type UserPermissionGroupRepository interface {
	// SaveUserPermissionGroup 基本CRUD操作
	SaveUserPermissionGroup(ctx context.Context, userGroup *UserPermissionGroup) error
	FindUserPermissionGroupByID(ctx context.Context, id *UserPermissionGroupID) (*UserPermissionGroup, error)
	FindUserPermissionGroups(ctx context.Context, userID *UserID) ([]*UserPermissionGroup, error)
	FindActiveUserPermissionGroups(ctx context.Context, userID *UserID) ([]*UserPermissionGroup, error)
	FindPermissionGroupUsers(ctx context.Context, groupID *PermissionGroupID) ([]*UserPermissionGroup, error)
	DeleteUserPermissionGroup(ctx context.Context, id *UserPermissionGroupID) error

	// FindUserPermissionGroupByUserAndGroup 用户权限组关系
	FindUserPermissionGroupByUserAndGroup(ctx context.Context, userID *UserID, groupID *PermissionGroupID) (*UserPermissionGroup, error)
	RemoveUserPermissionGroup(ctx context.Context, userID *UserID, groupID *PermissionGroupID) error

	// SaveUserPermissionGroups 批量操作
	SaveUserPermissionGroups(ctx context.Context, userGroups []*UserPermissionGroup) error
	FindUserPermissionGroupsByIDs(ctx context.Context, ids []*UserPermissionGroupID) ([]*UserPermissionGroup, error)
	RemoveUserPermissionGroups(ctx context.Context, userID *UserID, groupIDs []*PermissionGroupID) error

	// FindExpiredUserPermissionGroups 过期管理
	FindExpiredUserPermissionGroups(ctx context.Context) ([]*UserPermissionGroup, error)
	FindExpiringUserPermissionGroups(ctx context.Context, within time.Duration) ([]*UserPermissionGroup, error)
	MarkUserPermissionGroupsAsExpired(ctx context.Context, ids []*UserPermissionGroupID) error

	// CountUserPermissionGroups 查询操作
	CountUserPermissionGroups(ctx context.Context, userID *UserID) (int64, error)
	CountPermissionGroupUsers(ctx context.Context, groupID *PermissionGroupID) (int64, error)
	FindUsersByPermissionGroup(ctx context.Context, groupID *PermissionGroupID) ([]*UserID, error)

	// FindUserPermissionGroupHistory 用户权限组历史
	FindUserPermissionGroupHistory(ctx context.Context, userID *UserID) ([]*UserPermissionGroup, error)
}

// RBACQueryService RBAC查询服务接口
type RBACQueryService interface {
	// GetUserPermissionCodes 权限查询
	GetUserPermissionCodes(ctx context.Context, userID *UserID) ([]string, error)
	GetUserPermissionsByResource(ctx context.Context, userID *UserID, resource ResourceType) ([]*Permission, error)
	CheckUserPermission(ctx context.Context, userID *UserID, permissionCode string) (bool, error)

	// GetUserActiveRoles 角色查询
	GetUserActiveRoles(ctx context.Context, userID *UserID) ([]*Role, error)
	GetRoleUsers(ctx context.Context, roleID *RoleID) ([]*UserID, error)

	// GetUserEffectiveRoles 权限组相关查询
	GetUserEffectiveRoles(ctx context.Context, userID *UserID) ([]*Role, error)
	GetUserPermissionGroups(ctx context.Context, userID *UserID) ([]*PermissionGroup, error)
	GetPermissionGroupRoles(ctx context.Context, groupID *PermissionGroupID) ([]*Role, error)
	GetUserEffectivePermissions(ctx context.Context, userID *UserID) ([]*Permission, error)
	GetUserInheritedRoles(ctx context.Context, userID *UserID) ([]*Role, error)
	GetUserDirectRoles(ctx context.Context, userID *UserID) ([]*Role, error)

	// GetPermissionUsageStatistics 统计查询
	GetPermissionUsageStatistics(ctx context.Context) (map[string]int64, error)
	GetRoleUsageStatistics(ctx context.Context) (map[string]int64, error)
	GetUserPermissionSummary(ctx context.Context, userID *UserID) (*UserPermissionSummary, error)

	// SearchRoles 搜索查询
	SearchRoles(ctx context.Context, query string, limit, offset int) ([]*Role, int64, error)
	SearchPermissions(ctx context.Context, query string, limit, offset int) ([]*Permission, int64, error)
	SearchUserRoles(ctx context.Context, userID *UserID, query string, limit, offset int) ([]*UserRole, int64, error)
	SearchPermissionGroups(ctx context.Context, query string, limit, offset int) ([]*PermissionGroup, int64, error)
}
