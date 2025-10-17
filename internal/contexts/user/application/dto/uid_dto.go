package dto

import "time"

// UIDMappingDTO UID映射数据传输对象
type UIDMappingDTO struct {
	UID       int64     `json:"uid"`
	UserUUID  string    `json:"user_uuid"`
	CreatedAt time.Time `json:"created_at"`
}

// UIDLookupRequest UID查询请求
type UIDLookupRequest struct {
	UID      *int64 `json:"uid,omitempty"`
	UserUUID string `json:"user_uuid,omitempty"`
}

// UIDLookupResponse UID查询响应
type UIDLookupResponse struct {
	UID      int64  `json:"uid"`
	UserUUID string `json:"user_uuid"`
	Found    bool   `json:"found"`
}

// BatchUIDLookupRequest 批量UID查询请求
type BatchUIDLookupRequest struct {
	UIDs      []int64  `json:"uids,omitempty"`
	UserUUIDs []string `json:"user_uuids,omitempty"`
}

// BatchUIDLookupResponse 批量UID查询响应
type BatchUIDLookupResponse struct {
	Mappings []UIDMappingDTO `json:"mappings"`
	NotFound []interface{}   `json:"not_found"` // 可以是UID或UUID
}

// UIDGenerationRequest UID生成请求
type UIDGenerationRequest struct {
	UserUUID string `json:"user_uuid" validate:"required,uuid"`
}

// UIDGenerationResponse UID生成响应
type UIDGenerationResponse struct {
	UID      int64  `json:"uid"`
	UserUUID string `json:"user_uuid"`
	Created  bool   `json:"created"` // true表示新创建，false表示已存在
}

// BatchUIDGenerationRequest 批量UID生成请求
type BatchUIDGenerationRequest struct {
	UserUUIDs []string `json:"user_uuids" validate:"required,min=1,dive,uuid"`
}

// BatchUIDGenerationResponse 批量UID生成响应
type BatchUIDGenerationResponse struct {
	Mappings    []UIDMappingDTO `json:"mappings"`
	TotalCount  int             `json:"total_count"`
	CreatedCount int            `json:"created_count"`
	ExistingCount int           `json:"existing_count"`
}

// UIDStatsResponse UID统计响应
type UIDStatsResponse struct {
	TotalMappings int64                  `json:"total_mappings"`
	MaxUID        int64                  `json:"max_uid"`
	ServiceStatus string                 `json:"service_status"`
	CacheStats    map[string]interface{} `json:"cache_stats,omitempty"`
}

// UserWithUIDDTO 带UID的用户信息
type UserWithUIDDTO struct {
	UserUUID  string    `json:"user_uuid"`
	UID       int64     `json:"uid"`
	Username  string    `json:"username"`
	Email     string    `json:"email"`
	IsActive  bool      `json:"is_active"`
	CreatedAt time.Time `json:"created_at"`
}

// UIDSearchRequest UID搜索请求
type UIDSearchRequest struct {
	UIDPattern string `json:"uid_pattern,omitempty"` // 支持模糊搜索，如 "123*"
	Limit      int    `json:"limit,omitempty"`
	Offset     int    `json:"offset,omitempty"`
}

// UIDSearchResponse UID搜索响应
type UIDSearchResponse struct {
	Users      []UserWithUIDDTO `json:"users"`
	TotalCount int              `json:"total_count"`
	Limit      int              `json:"limit"`
	Offset     int              `json:"offset"`
}