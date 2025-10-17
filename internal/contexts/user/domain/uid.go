package domain

import (
	"strconv"

	"moeserver/shared/domain"
)

// UID 用户友好的数字ID值对象
type UID struct {
	value int64
}

// NewUID 创建新的UID值对象
func NewUID(value int64) (*UID, error) {
	if value <= 0 {
		return nil, domain.NewValidationError("UID必须为正整数")
	}

	return &UID{value: value}, nil
}

// Value 获取UID值
func (u *UID) Value() int64 {
	return u.value
}

// String 返回UID的字符串表示
func (u *UID) String() string {
	return strconv.FormatInt(u.value, 10)
}

// Equals 比较两个UID是否相等
func (u *UID) Equals(other *UID) bool {
	if other == nil {
		return false
	}
	return u.value == other.value
}

// UIDMapping UID映射聚合根
type UIDMapping struct {
	*domain.BaseAggregateRoot
	uid      *UID
	userUUID string
}

// NewUIDMapping 创建新的UID映射
func NewUIDMapping(uid *UID, userUUID string) (*UIDMapping, error) {
	if uid == nil {
		return nil, domain.NewValidationError("UID不能为空")
	}

	if userUUID == "" {
		return nil, domain.NewValidationError("用户UUID不能为空")
	}

	mapping := &UIDMapping{
		BaseAggregateRoot: domain.NewBaseAggregateRoot(),
		uid:               uid,
		userUUID:          userUUID,
	}

	// 发布UID映射创建事件
	mapping.AddDomainEvent(NewUIDMappingCreatedEvent(mapping.ID(), uid.Value(), userUUID))

	return mapping, nil
}

// UID 获取UID
func (m *UIDMapping) UID() *UID {
	return m.uid
}

// UserUUID 获取用户UUID
func (m *UIDMapping) UserUUID() string {
	return m.userUUID
}

// ReconstructUIDMapping 重建UID映射对象（从数据库加载时使用）
func ReconstructUIDMapping(id string, uid *UID, userUUID string) *UIDMapping {
	baseAggregate := domain.NewBaseAggregateRootWithID(id)
	return &UIDMapping{
		BaseAggregateRoot: baseAggregate,
		uid:               uid,
		userUUID:          userUUID,
	}
}

// UIDMappingRepository UID映射仓储接口
type UIDMappingRepository interface {
	// GenerateUID 为用户生成UID
	GenerateUID(userUUID string) (*UID, error)

	// GetUUIDByUID 通过UID获取UUID
	GetUUIDByUID(uid *UID) (string, error)

	// GetUIDByUUID 通过UUID获取UID
	GetUIDByUUID(userUUID string) (*UID, error)

	// GetOrCreateUIDByUUID 获取或创建UID
	GetOrCreateUIDByUUID(userUUID string) (*UID, error)

	// BatchGenerateUIDs 批量生成UID
	BatchGenerateUIDs(userUUIDs []string) (map[string]*UID, error)

	// Save 保存UID映射
	Save(mapping *UIDMapping) error

	// FindByUID 通过UID查找映射
	FindByUID(uid *UID) (*UIDMapping, error)

	// FindByUserUUID 通过用户UUID查找映射
	FindByUserUUID(userUUID string) (*UIDMapping, error)

	// ExistsByUID 检查UID是否存在
	ExistsByUID(uid *UID) (bool, error)

	// ExistsByUserUUID 检查用户UUID是否已有映射
	ExistsByUserUUID(userUUID string) (bool, error)
}
