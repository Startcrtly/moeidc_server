package domain

import (
	"regexp"
	"strings"
	"time"

	"moeserver/shared/domain"

	"github.com/google/uuid"
)

// ResourceType 资源类型枚举
type ResourceType string

const (
	ResourceTypeUser       ResourceType = "user"
	ResourceTypeRole       ResourceType = "role"
	ResourceTypeUserRole   ResourceType = "user_role"
	ResourceTypePermission ResourceType = "permission"
	ResourceTypeSystem     ResourceType = "system"
	ResourceTypeReport     ResourceType = "report"
	ResourceTypeAudit      ResourceType = "audit"
	ResourceTypeSession    ResourceType = "session"
	ResourceTypeTOTP       ResourceType = "totp"
)

// ActionType 操作类型枚举
type ActionType string

const (
	ActionTypeCreate  ActionType = "create"
	ActionTypeRead    ActionType = "read"
	ActionTypeUpdate  ActionType = "update"
	ActionTypeDelete  ActionType = "delete"
	ActionTypeList    ActionType = "list"
	ActionTypeExecute ActionType = "execute"
	ActionTypeManage  ActionType = "manage"
	ActionTypeAssign  ActionType = "assign"
	ActionTypeRemove  ActionType = "remove"
	ActionTypeView    ActionType = "view"
	ActionTypeExport  ActionType = "export"
	ActionTypeImport  ActionType = "import"
	ActionTypeEnable  ActionType = "enable"
	ActionTypeDisable ActionType = "disable"
)

// ValidResourceTypes 有效的资源类型列表
var ValidResourceTypes = []ResourceType{
	ResourceTypeUser,
	ResourceTypeRole,
	ResourceTypeUserRole,
	ResourceTypePermission,
	ResourceTypeSystem,
	ResourceTypeReport,
	ResourceTypeAudit,
	ResourceTypeSession,
	ResourceTypeTOTP,
}

// ValidActionTypes 有效的操作类型列表
var ValidActionTypes = []ActionType{
	ActionTypeCreate,
	ActionTypeRead,
	ActionTypeUpdate,
	ActionTypeDelete,
	ActionTypeList,
	ActionTypeExecute,
	ActionTypeManage,
	ActionTypeAssign,
	ActionTypeRemove,
	ActionTypeView,
	ActionTypeExport,
	ActionTypeImport,
	ActionTypeEnable,
	ActionTypeDisable,
}

// IsValidResourceType 检查资源类型是否有效
func IsValidResourceType(resource string) bool {
	for _, validType := range ValidResourceTypes {
		if string(validType) == resource {
			return true
		}
	}
	return false
}

// IsValidActionType 检查操作类型是否有效
func IsValidActionType(action string) bool {
	for _, validType := range ValidActionTypes {
		if string(validType) == action {
			return true
		}
	}
	return false
}

// Permission 权限聚合根
type Permission struct {
	*domain.BaseAggregateRoot
	id          *PermissionID
	code        *PermissionCode
	name        string
	description string
	resource    ResourceType
	action      ActionType
}

// NewPermission 创建新权限
func NewPermission(code, name, description string, resource ResourceType, action ActionType) (*Permission, error) {
	// 验证权限代码
	permissionCode, err := NewPermissionCode(code)
	if err != nil {
		return nil, err
	}

	// 验证权限名称
	if err := validatePermissionName(name); err != nil {
		return nil, err
	}

	// 验证资源类型
	if !IsValidResourceType(string(resource)) {
		return nil, domain.NewValidationError("invalid resource type")
	}

	// 验证操作类型
	if !IsValidActionType(string(action)) {
		return nil, domain.NewValidationError("invalid action type")
	}

	// 验证权限代码与资源、操作的一致性
	// 对于多级权限代码（如 rbac:role:create），检查最后两个部分是否匹配
	codeAction := permissionCode.Action()
	codeResource := permissionCode.Resource()

	// 如果是多级权限代码，提取最后一个资源部分进行比较
	if strings.Contains(codeResource, ":") {
		parts := strings.Split(codeResource, ":")
		codeResource = parts[len(parts)-1]
	}

	if codeResource != string(resource) || codeAction != string(action) {
		return nil, domain.NewValidationError("permission code does not match resource and action")
	}

	permission := &Permission{
		BaseAggregateRoot: domain.NewBaseAggregateRoot(),
		id:                NewPermissionID(),
		code:              permissionCode,
		name:              strings.TrimSpace(name),
		description:       strings.TrimSpace(description),
		resource:          resource,
		action:            action,
	}

	// 添加权限创建事件
	permission.AddDomainEvent(NewPermissionCreatedEvent(
		permission.id.Value(),
		permission.code.Value(),
		permission.name,
		permission.resource,
		permission.action,
		"",
	))

	return permission, nil
}

// NewPermissionFromRepository 从仓储创建权限（用于重建聚合根）
func NewPermissionFromRepository(id, code, name, description, resource, action string, createdAt time.Time) (*Permission, error) {
	permissionID, err := NewPermissionIDFromString(id)
	if err != nil {
		return nil, err
	}

	permissionCode, err := NewPermissionCode(code)
	if err != nil {
		return nil, err
	}

	if err := validatePermissionName(name); err != nil {
		return nil, err
	}

	if !IsValidResourceType(resource) {
		return nil, domain.NewValidationError("invalid resource type")
	}

	if !IsValidActionType(action) {
		return nil, domain.NewValidationError("invalid action type")
	}

	baseEntity := domain.NewBaseEntityWithID(id)
	baseEntity.SetCreatedAt(createdAt)

	permission := &Permission{
		BaseAggregateRoot: &domain.BaseAggregateRoot{
			BaseEntity: baseEntity,
		},
		id:          permissionID,
		code:        permissionCode,
		name:        name,
		description: description,
		resource:    ResourceType(resource),
		action:      ActionType(action),
	}

	return permission, nil
}

// PermissionID 获取权限ID
func (p *Permission) PermissionID() *PermissionID {
	return p.id
}

// Code 获取权限代码
func (p *Permission) Code() *PermissionCode {
	return p.code
}

// Name 获取权限名称
func (p *Permission) Name() string {
	return p.name
}

// Description 获取权限描述
func (p *Permission) Description() string {
	return p.description
}

// Resource 获取资源类型
func (p *Permission) Resource() ResourceType {
	return p.resource
}

// Action 获取操作类型
func (p *Permission) Action() ActionType {
	return p.action
}

// UpdateName 更新权限名称
func (p *Permission) UpdateName(name string) error {
	if err := validatePermissionName(name); err != nil {
		return err
	}

	oldName := p.name
	p.name = strings.TrimSpace(name)
	p.IncrementVersion()

	// 添加权限更新事件
	p.AddDomainEvent(NewPermissionUpdatedEvent(p.id.Value(), oldName, p.name, ""))

	return nil
}

// UpdateDescription 更新权限描述
func (p *Permission) UpdateDescription(description string) {
	p.description = strings.TrimSpace(description)
	p.IncrementVersion()
}

// Matches 检查权限是否匹配指定的资源和操作
func (p *Permission) Matches(resource ResourceType, action ActionType) bool {
	return p.resource == resource && p.action == action
}

// MatchesCode 检查权限是否匹配指定的权限代码
func (p *Permission) MatchesCode(code string) bool {
	return p.code.Value() == code
}

// IsSystemPermission 检查是否为系统权限
func (p *Permission) IsSystemPermission() bool {
	return p.resource == ResourceTypeSystem
}

// IsManagementPermission 检查是否为管理权限
func (p *Permission) IsManagementPermission() bool {
	return p.action == ActionTypeManage
}

// CanBeDeleted 检查权限是否可以被删除
func (p *Permission) CanBeDeleted() bool {
	// 业务规则：系统权限不能被删除
	return !p.IsSystemPermission()
}

// GetFullDescription 获取完整描述
func (p *Permission) GetFullDescription() string {
	if p.description != "" {
		return p.description
	}
	return p.generateDefaultDescription()
}

// generateDefaultDescription 生成默认描述
func (p *Permission) generateDefaultDescription() string {
	resourceName := p.getResourceDisplayName()
	actionName := p.getActionDisplayName()
	return actionName + resourceName
}

// getResourceDisplayName 获取资源显示名称
func (p *Permission) getResourceDisplayName() string {
	switch p.resource {
	case ResourceTypeUser:
		return "用户"
	case ResourceTypeRole:
		return "角色"
	case ResourceTypePermission:
		return "权限"
	case ResourceTypeSystem:
		return "系统"
	case ResourceTypeReport:
		return "报表"
	case ResourceTypeAudit:
		return "审计"
	case ResourceTypeSession:
		return "会话"
	case ResourceTypeTOTP:
		return "双因子认证"
	default:
		return string(p.resource)
	}
}

// getActionDisplayName 获取操作显示名称
func (p *Permission) getActionDisplayName() string {
	switch p.action {
	case ActionTypeCreate:
		return "创建"
	case ActionTypeRead:
		return "查看"
	case ActionTypeUpdate:
		return "更新"
	case ActionTypeDelete:
		return "删除"
	case ActionTypeList:
		return "列表"
	case ActionTypeExecute:
		return "执行"
	case ActionTypeManage:
		return "管理"
	case ActionTypeView:
		return "查看"
	case ActionTypeExport:
		return "导出"
	case ActionTypeImport:
		return "导入"
	case ActionTypeEnable:
		return "启用"
	case ActionTypeDisable:
		return "禁用"
	default:
		return string(p.action)
	}
}

// validatePermissionName 验证权限名称
func validatePermissionName(name string) error {
	name = strings.TrimSpace(name)

	if name == "" {
		return domain.NewValidationError("permission name cannot be empty")
	}

	if len(name) < 2 {
		return domain.NewValidationError("permission name must be at least 2 characters long")
	}

	if len(name) > 100 {
		return domain.NewValidationError("permission name cannot exceed 100 characters")
	}

	// 检查是否包含非法字符
	if strings.ContainsAny(name, "<>\"'&") {
		return domain.NewValidationError("permission name contains invalid characters")
	}

	return nil
}

// PermissionID 权限ID值对象
type PermissionID struct {
	value string
}

// NewPermissionID 创建新的权限ID
func NewPermissionID() *PermissionID {
	return &PermissionID{
		value: uuid.New().String(),
	}
}

// NewPermissionIDFromString 从字符串创建权限ID
func NewPermissionIDFromString(id string) (*PermissionID, error) {
	if id == "" {
		return nil, domain.NewValidationError("permission ID cannot be empty")
	}

	// 验证UUID格式
	if _, err := uuid.Parse(id); err != nil {
		return nil, domain.NewValidationError("invalid permission ID format")
	}

	return &PermissionID{value: id}, nil
}

// Value 获取权限ID值
func (p *PermissionID) Value() string {
	return p.value
}

// String 实现Stringer接口
func (p *PermissionID) String() string {
	return p.value
}

// Equals 比较两个权限ID是否相等
func (p *PermissionID) Equals(other *PermissionID) bool {
	if other == nil {
		return false
	}
	return p.value == other.value
}

// PermissionCode 权限代码值对象
type PermissionCode struct {
	value string
}

// permissionCodeRegex 权限代码正则表达式 (支持多级格式，如 user:create, rbac:role:create)
var permissionCodeRegex = regexp.MustCompile(`^[a-z][a-z0-9_]*(?::[a-z][a-z0-9_]*)+$`)

// NewPermissionCode 创建新的权限代码
func NewPermissionCode(code string) (*PermissionCode, error) {
	if code == "" {
		return nil, domain.NewValidationError("permission code cannot be empty")
	}

	// 转换为小写并去除空格
	code = strings.ToLower(strings.TrimSpace(code))

	// 验证权限代码格式
	if !permissionCodeRegex.MatchString(code) {
		return nil, domain.NewValidationError("invalid permission code format, expected format: resource:action or namespace:resource:action")
	}

	return &PermissionCode{value: code}, nil
}

// Value 获取权限代码值
func (p *PermissionCode) Value() string {
	return p.value
}

// String 实现Stringer接口
func (p *PermissionCode) String() string {
	return p.value
}

// Equals 比较两个权限代码是否相等
func (p *PermissionCode) Equals(other *PermissionCode) bool {
	if other == nil {
		return false
	}
	return p.value == other.value
}

// Resource 获取权限代码中的资源部分
func (p *PermissionCode) Resource() string {
	parts := strings.Split(p.value, ":")
	if len(parts) < 2 {
		return ""
	}
	// 对于多级格式如 rbac:role:create，资源部分是除最后一个之外的所有部分
	if len(parts) > 2 {
		return strings.Join(parts[:len(parts)-1], ":")
	}
	return parts[0]
}

// Action 获取权限代码中的操作部分
func (p *PermissionCode) Action() string {
	parts := strings.Split(p.value, ":")
	if len(parts) < 2 {
		return ""
	}
	// 操作部分总是最后一个部分
	return parts[len(parts)-1]
}
