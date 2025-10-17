package domain

import (
	"moeserver/shared/domain"
)

// UIDMappingCreatedEvent UID映射创建事件
type UIDMappingCreatedEvent struct {
	*domain.BaseDomainEvent
	MappingID string `json:"mapping_id"`
	UID       int64  `json:"uid"`
	UserUUID  string `json:"user_uuid"`
}

// NewUIDMappingCreatedEvent 创建UID映射创建事件
func NewUIDMappingCreatedEvent(mappingID string, uid int64, userUUID string) *UIDMappingCreatedEvent {
	return &UIDMappingCreatedEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("uid_mapping.created", mappingID, "uid_mapping", 1),
		MappingID:       mappingID,
		UID:             uid,
		UserUUID:        userUUID,
	}
}

// UIDGeneratedEvent UID生成事件
type UIDGeneratedEvent struct {
	*domain.BaseDomainEvent
	UID      int64  `json:"uid"`
	UserUUID string `json:"user_uuid"`
}

// NewUIDGeneratedEvent 创建UID生成事件
func NewUIDGeneratedEvent(uid int64, userUUID string) *UIDGeneratedEvent {
	return &UIDGeneratedEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("uid.generated", userUUID, "user", 1),
		UID:             uid,
		UserUUID:        userUUID,
	}
}

// UIDLookupEvent UID查询事件
type UIDLookupEvent struct {
	*domain.BaseDomainEvent
	UID        *int64 `json:"uid,omitempty"`
	UserUUID   string `json:"user_uuid,omitempty"`
	LookupType string `json:"lookup_type"` // "uid_to_uuid" or "uuid_to_uid"
	Success    bool   `json:"success"`
}

// NewUIDLookupEvent 创建UID查询事件
func NewUIDLookupEvent(lookupType string, success bool, uid *int64, userUUID string) *UIDLookupEvent {
	aggregateID := userUUID
	if uid != nil {
		aggregateID = string(rune(*uid))
	}

	return &UIDLookupEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("uid.lookup", aggregateID, "uid_lookup", 1),
		UID:             uid,
		UserUUID:        userUUID,
		LookupType:      lookupType,
		Success:         success,
	}
}
