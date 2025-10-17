package application

import (
	"time"
)

// CreatePermissionGroupRequest 创建权限组请求
type CreatePermissionGroupRequest struct {
	Name        string   `json:"name" validate:"required,min=2,max=100"`
	Description string   `json:"description" validate:"max=500"`
	ParentID    *string  `json:"parent_id,omitempty" validate:"omitempty,uuid"`
	RoleIDs     []string `json:"role_ids,omitempty" validate:"dive,uuid"`
	CreatedBy   string   `json:"created_by" validate:"required,uuid"`
}

// UpdatePermissionGroupRequest 更新权限组请求
type UpdatePermissionGroupRequest struct {
	ID          string  `json:"id" validate:"required,uuid"`
	Name        string  `json:"name" validate:"required,min=2,max=100"`
	Description string  `json:"description" validate:"max=500"`
	ParentID    *string `json:"parent_id,omitempty" validate:"omitempty,uuid"`
	UpdatedBy   string  `json:"updated_by" validate:"required,uuid"`
}

// AssignUserToGroupRequest 分配用户到权限组请求
type AssignUserToGroupRequest struct {
	UserID            string     `json:"user_id" validate:"required,uuid"`
	PermissionGroupID string     `json:"permission_group_id" validate:"required,uuid"`
	AssignedBy        string     `json:"assigned_by" validate:"required,uuid"`
	ExpiresAt         *time.Time `json:"expires_at,omitempty"`
}

// RemoveUserFromGroupRequest 从权限组移除用户请求
type RemoveUserFromGroupRequest struct {
	UserID            string `json:"user_id" validate:"required,uuid"`
	PermissionGroupID string `json:"permission_group_id" validate:"required,uuid"`
	RemovedBy         string `json:"removed_by" validate:"required,uuid"`
}

// BatchAssignUsersToGroupRequest 批量分配用户到权限组请求
type BatchAssignUsersToGroupRequest struct {
	UserIDs           []string   `json:"user_ids" validate:"required,dive,uuid"`
	PermissionGroupID string     `json:"permission_group_id" validate:"required,uuid"`
	AssignedBy        string     `json:"assigned_by" validate:"required,uuid"`
	ExpiresAt         *time.Time `json:"expires_at,omitempty"`
}

// ListPermissionGroupsRequest 列出权限组请求
type ListPermissionGroupsRequest struct {
	Page      int     `json:"page" validate:"min=1"`
	PageSize  int     `json:"page_size" validate:"min=1,max=100"`
	Search    string  `json:"search,omitempty"`
	ParentID  *string `json:"parent_id,omitempty" validate:"omitempty,uuid"`
	IsActive  *bool   `json:"is_active,omitempty"`
	SortBy    string  `json:"sort_by,omitempty" validate:"omitempty,oneof=name created_at updated_at"`
	SortOrder string  `json:"sort_order,omitempty" validate:"omitempty,oneof=asc desc"`
}

// PermissionGroupResponse 权限组响应
type PermissionGroupResponse struct {
	ID          string                     `json:"id"`
	Name        string                     `json:"name"`
	Description string                     `json:"description"`
	ParentID    *string                    `json:"parent_id"`
	Parent      *PermissionGroupResponse   `json:"parent,omitempty"`
	Children    []*PermissionGroupResponse `json:"children,omitempty"`
	Roles       []*RoleResponse            `json:"roles"`
	IsActive    bool                       `json:"is_active"`
	UserCount   int64                      `json:"user_count"`
	CreatedAt   time.Time                  `json:"created_at"`
	UpdatedAt   time.Time                  `json:"updated_at"`
}

// ListPermissionGroupsResponse 列出权限组响应
type ListPermissionGroupsResponse struct {
	PermissionGroups []*PermissionGroupResponse `json:"permission_groups"`
	Total            int64                      `json:"total"`
	Page             int                        `json:"page"`
	PageSize         int                        `json:"page_size"`
	TotalPages       int                        `json:"total_pages"`
}

// UserPermissionGroupResponse 用户权限组响应
type UserPermissionGroupResponse struct {
	ID              *UserPermissionGroupAssignment `json:"assignment"`
	PermissionGroup *PermissionGroupResponse       `json:"permission_group"`
}

// UserPermissionGroupAssignment 用户权限组分配信息
type UserPermissionGroupAssignment struct {
	ID         string     `json:"id"`
	UserID     string     `json:"user_id"`
	AssignedBy string     `json:"assigned_by"`
	AssignedAt time.Time  `json:"assigned_at"`
	ExpiresAt  *time.Time `json:"expires_at"`
	IsActive   bool       `json:"is_active"`
	IsExpired  bool       `json:"is_expired"`
}

// GetUserPermissionGroupsResponse 获取用户权限组响应
type GetUserPermissionGroupsResponse struct {
	UserID           string                         `json:"user_id"`
	PermissionGroups []*UserPermissionGroupResponse `json:"permission_groups"`
	Total            int                            `json:"total"`
}

// GetPermissionGroupUsersResponse 获取权限组用户响应
type GetPermissionGroupUsersResponse struct {
	PermissionGroupID string                           `json:"permission_group_id"`
	Users             []*PermissionGroupUserAssignment `json:"users"`
	Total             int                              `json:"total"`
}

// PermissionGroupUserAssignment 权限组用户分配信息
type PermissionGroupUserAssignment struct {
	UserID     string     `json:"user_id"`
	AssignedBy string     `json:"assigned_by"`
	AssignedAt time.Time  `json:"assigned_at"`
	ExpiresAt  *time.Time `json:"expires_at"`
	IsActive   bool       `json:"is_active"`
	IsExpired  bool       `json:"is_expired"`
}

// GetUserEffectiveRolesResponse 获取用户有效角色响应
type GetUserEffectiveRolesResponse struct {
	UserID         string                `json:"user_id"`
	DirectRoles    []*RoleAssignmentInfo `json:"direct_roles"`
	InheritedRoles []*InheritedRoleInfo  `json:"inherited_roles"`
	AllRoles       []*RoleResponse       `json:"all_roles"`
	Total          int                   `json:"total"`
}

// RoleAssignmentInfo 角色分配信息
type RoleAssignmentInfo struct {
	Role       *RoleResponse `json:"role"`
	AssignedBy string        `json:"assigned_by"`
	AssignedAt time.Time     `json:"assigned_at"`
	ExpiresAt  *time.Time    `json:"expires_at"`
	IsActive   bool          `json:"is_active"`
	IsExpired  bool          `json:"is_expired"`
}

// InheritedRoleInfo 继承角色信息
type InheritedRoleInfo struct {
	Role            *RoleResponse            `json:"role"`
	PermissionGroup *PermissionGroupResponse `json:"permission_group"`
	AssignedBy      string                   `json:"assigned_by"`
	AssignedAt      time.Time                `json:"assigned_at"`
	ExpiresAt       *time.Time               `json:"expires_at"`
	IsActive        bool                     `json:"is_active"`
	IsExpired       bool                     `json:"is_expired"`
}

// PermissionGroupTemplate 权限组模板
type PermissionGroupTemplate struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	RoleNames   []string `json:"role_names"`
}

// GetPermissionGroupTemplatesResponse 获取权限组模板响应
type GetPermissionGroupTemplatesResponse struct {
	Templates []*PermissionGroupTemplate `json:"templates"`
}

// CreatePermissionGroupFromTemplateRequest 从模板创建权限组请求
type CreatePermissionGroupFromTemplateRequest struct {
	TemplateName string  `json:"template_name" validate:"required"`
	Name         string  `json:"name" validate:"required,min=2,max=100"`
	Description  string  `json:"description" validate:"max=500"`
	ParentID     *string `json:"parent_id,omitempty" validate:"omitempty,uuid"`
	CreatedBy    string  `json:"created_by" validate:"required,uuid"`
}

// PermissionGroupHierarchyResponse 权限组层级响应
type PermissionGroupHierarchyResponse struct {
	Root     *PermissionGroupResponse `json:"root"`
	MaxDepth int                      `json:"max_depth"`
}

// ValidatePermissionGroupHierarchyRequest 验证权限组层级请求
type ValidatePermissionGroupHierarchyRequest struct {
	PermissionGroupID string  `json:"permission_group_id" validate:"required,uuid"`
	ParentID          *string `json:"parent_id,omitempty" validate:"omitempty,uuid"`
}

// ValidatePermissionGroupHierarchyResponse 验证权限组层级响应
type ValidatePermissionGroupHierarchyResponse struct {
	IsValid         bool   `json:"is_valid"`
	HasCircularRef  bool   `json:"has_circular_ref"`
	ErrorMessage    string `json:"error_message,omitempty"`
	MaxDepthReached bool   `json:"max_depth_reached"`
	CurrentDepth    int    `json:"current_depth"`
} // BatchRemoveUsersFromGroupRequest 批量从权限组移除用户请求

type BatchRemoveUsersFromGroupRequest struct {
	UserIDs           []string `json:"user_ids" validate:"required,dive,uuid"`
	PermissionGroupID string   `json:"permission_group_id" validate:"required,uuid"`
	RemovedBy         string   `json:"removed_by" validate:"required,uuid"`
}

// ExtendUserPermissionGroupExpirationRequest 延长用户权限组过期时间请求
type ExtendUserPermissionGroupExpirationRequest struct {
	UserID            string     `json:"user_id" validate:"required,uuid"`
	PermissionGroupID string     `json:"permission_group_id" validate:"required,uuid"`
	NewExpiresAt      *time.Time `json:"new_expires_at,omitempty"`
	ExtendedBy        string     `json:"extended_by" validate:"required,uuid"`
}

// DeactivateUserPermissionGroupRequest 停用用户权限组请求
type DeactivateUserPermissionGroupRequest struct {
	UserID            string `json:"user_id" validate:"required,uuid"`
	PermissionGroupID string `json:"permission_group_id" validate:"required,uuid"`
	DeactivatedBy     string `json:"deactivated_by" validate:"required,uuid"`
}

// ActivateUserPermissionGroupRequest 激活用户权限组请求
type ActivateUserPermissionGroupRequest struct {
	UserID            string `json:"user_id" validate:"required,uuid"`
	PermissionGroupID string `json:"permission_group_id" validate:"required,uuid"`
	ActivatedBy       string `json:"activated_by" validate:"required,uuid"`
}

// GetUserPermissionGroupHistoryResponse 获取用户权限组历史响应
type GetUserPermissionGroupHistoryResponse struct {
	UserID  string                            `json:"user_id"`
	History []*UserPermissionGroupHistoryItem `json:"history"`
	Total   int                               `json:"total"`
}

// UserPermissionGroupHistoryItem 用户权限组历史项
type UserPermissionGroupHistoryItem struct {
	ID                  string     `json:"id"`
	PermissionGroupID   string     `json:"permission_group_id"`
	PermissionGroupName string     `json:"permission_group_name"`
	AssignedBy          string     `json:"assigned_by"`
	AssignedAt          time.Time  `json:"assigned_at"`
	ExpiresAt           *time.Time `json:"expires_at"`
	IsActive            bool       `json:"is_active"`
	IsExpired           bool       `json:"is_expired"`
	IsDeleted           bool       `json:"is_deleted"`
}

// ProcessExpiredUserPermissionGroupsResponse 处理过期用户权限组响应
type ProcessExpiredUserPermissionGroupsResponse struct {
	ProcessedCount int                               `json:"processed_count"`
	ExpiredGroups  []*ExpiredUserPermissionGroupInfo `json:"expired_groups"`
	ProcessedAt    time.Time                         `json:"processed_at"`
}

// ExpiredUserPermissionGroupInfo 过期用户权限组信息
type ExpiredUserPermissionGroupInfo struct {
	UserID            string    `json:"user_id"`
	PermissionGroupID string    `json:"permission_group_id"`
	ExpiredAt         time.Time `json:"expired_at"`
}

// GetExpiringUserPermissionGroupsResponse 获取即将过期用户权限组响应
type GetExpiringUserPermissionGroupsResponse struct {
	ExpiringGroups []*ExpiringUserPermissionGroupInfo `json:"expiring_groups"`
	Total          int                                `json:"total"`
	Within         string                             `json:"within"`
}

// ExpiringUserPermissionGroupInfo 即将过期用户权限组信息
type ExpiringUserPermissionGroupInfo struct {
	UserID              string        `json:"user_id"`
	PermissionGroupID   string        `json:"permission_group_id"`
	PermissionGroupName string        `json:"permission_group_name"`
	ExpiresAt           time.Time     `json:"expires_at"`
	RemainingTime       time.Duration `json:"remaining_time"`
}

// UserPermissionGroupStatsResponse 用户权限组统计响应
type UserPermissionGroupStatsResponse struct {
	TotalAssignments   int64                `json:"total_assignments"`
	ActiveAssignments  int64                `json:"active_assignments"`
	ExpiredAssignments int64                `json:"expired_assignments"`
	AssignmentsByGroup map[string]int64     `json:"assignments_by_group"`
	AssignmentsByUser  map[string]int64     `json:"assignments_by_user"`
	ExpirationStats    *ExpirationStatsInfo `json:"expiration_stats"`
	LastUpdated        time.Time            `json:"last_updated"`
}

// ExpirationStatsInfo 过期统计信息
type ExpirationStatsInfo struct {
	ExpiringIn24Hours int64 `json:"expiring_in_24_hours"`
	ExpiringIn7Days   int64 `json:"expiring_in_7_days"`
	ExpiringIn30Days  int64 `json:"expiring_in_30_days"`
	NeverExpires      int64 `json:"never_expires"`
}

// PermissionGroupUsageStatsResponse 权限组使用统计响应
type PermissionGroupUsageStatsResponse struct {
	TotalGroups     int64                       `json:"total_groups"`
	ActiveGroups    int64                       `json:"active_groups"`
	GroupUsageStats []*PermissionGroupUsageInfo `json:"group_usage_stats"`
	MostUsedGroups  []*PermissionGroupUsageInfo `json:"most_used_groups"`
	LeastUsedGroups []*PermissionGroupUsageInfo `json:"least_used_groups"`
	LastUpdated     time.Time                   `json:"last_updated"`
}

// PermissionGroupUsageInfo 权限组使用信息
type PermissionGroupUsageInfo struct {
	PermissionGroupID   string  `json:"permission_group_id"`
	PermissionGroupName string  `json:"permission_group_name"`
	UserCount           int64   `json:"user_count"`
	ActiveUserCount     int64   `json:"active_user_count"`
	UsagePercentage     float64 `json:"usage_percentage"`
}

// UserPermissionSourcesResponse 用户权限来源响应
type UserPermissionSourcesResponse struct {
	UserID        string              `json:"user_id"`
	Permission    string              `json:"permission"`
	HasPermission bool                `json:"has_permission"`
	Sources       []*PermissionSource `json:"sources"`
	Total         int                 `json:"total"`
}

// PermissionSource 权限来源
type PermissionSource struct {
	Type       string     `json:"type"` // "direct_role" 或 "permission_group"
	SourceID   string     `json:"source_id"`
	SourceName string     `json:"source_name"`
	RoleID     string     `json:"role_id,omitempty"`
	RoleName   string     `json:"role_name,omitempty"`
	AssignedBy string     `json:"assigned_by"`
	AssignedAt time.Time  `json:"assigned_at"`
	ExpiresAt  *time.Time `json:"expires_at"`
	IsActive   bool       `json:"is_active"`
}

// UserPermissionInheritanceValidationResponse 用户权限继承验证响应
type UserPermissionInheritanceValidationResponse struct {
	UserID      string                        `json:"user_id"`
	IsValid     bool                          `json:"is_valid"`
	Issues      []*PermissionInheritanceIssue `json:"issues"`
	Summary     *PermissionInheritanceSummary `json:"summary"`
	ValidatedAt time.Time                     `json:"validated_at"`
}

// PermissionInheritanceIssue 权限继承问题
type PermissionInheritanceIssue struct {
	Type        string `json:"type"` // "error", "warning", "info"
	Description string `json:"description"`
	Severity    string `json:"severity"` // "high", "medium", "low"
}

// PermissionInheritanceSummary 权限继承摘要
type PermissionInheritanceSummary struct {
	DirectRoles             int `json:"direct_roles"`
	ExpiredDirectRoles      int `json:"expired_direct_roles"`
	PermissionGroups        int `json:"permission_groups"`
	ExpiredPermissionGroups int `json:"expired_permission_groups"`
	InheritedRoles          int `json:"inherited_roles"`
	TotalPermissions        int `json:"total_permissions"`
}
