package service

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"moeserver/internal/contexts/user/application/dto"
	"moeserver/internal/contexts/user/domain"
	"moeserver/shared/infrastructure"
	"moeserver/shared/infrastructure/logging"
)

// UIDQueryService UID查询服务
type UIDQueryService struct {
	repo   domain.UIDMappingRepository
	cache  infrastructure.Cache
	logger logging.Logger
}

// NewUIDQueryService 创建UID查询服务
func NewUIDQueryService(
	repo domain.UIDMappingRepository,
	cache infrastructure.Cache,
	logger logging.Logger,
) *UIDQueryService {
	return &UIDQueryService{
		repo:   repo,
		cache:  cache,
		logger: logger,
	}
}

// GetUUIDByUID 通过UID获取UUID
func (s *UIDQueryService) GetUUIDByUID(ctx context.Context, uidValue int64) (*dto.UIDLookupResponse, error) {
	uid, err := domain.NewUID(uidValue)
	if err != nil {
		return &dto.UIDLookupResponse{
			UID:   uidValue,
			Found: false,
		}, fmt.Errorf("无效的UID: %w", err)
	}

	userUUID, err := s.repo.GetUUIDByUID(uid)
	if err != nil {
		s.logger.Debug("通过UID获取UUID失败", logging.NewField("uid", uidValue), logging.NewField("error", err))
		return &dto.UIDLookupResponse{
			UID:   uidValue,
			Found: false,
		}, nil
	}

	return &dto.UIDLookupResponse{
		UID:      uidValue,
		UserUUID: userUUID,
		Found:    true,
	}, nil
}

// GetUIDByUUID 通过UUID获取UID
func (s *UIDQueryService) GetUIDByUUID(ctx context.Context, userUUID string) (*dto.UIDLookupResponse, error) {
	if userUUID == "" {
		return &dto.UIDLookupResponse{
			UserUUID: userUUID,
			Found:    false,
		}, fmt.Errorf("用户UUID不能为空")
	}

	uid, err := s.repo.GetUIDByUUID(userUUID)
	if err != nil {
		s.logger.Debug("通过UUID获取UID失败", logging.NewField("user_uuid", userUUID), logging.NewField("error", err))
		return &dto.UIDLookupResponse{
			UserUUID: userUUID,
			Found:    false,
		}, nil
	}

	return &dto.UIDLookupResponse{
		UID:      uid.Value(),
		UserUUID: userUUID,
		Found:    true,
	}, nil
}

// BatchGetUUIDsByUIDs 批量通过UID获取UUID
func (s *UIDQueryService) BatchGetUUIDsByUIDs(ctx context.Context, uidValues []int64) (*dto.BatchUIDLookupResponse, error) {
	response := &dto.BatchUIDLookupResponse{
		Mappings: make([]dto.UIDMappingDTO, 0),
		NotFound: make([]interface{}, 0),
	}

	for _, uidValue := range uidValues {
		uid, err := domain.NewUID(uidValue)
		if err != nil {
			response.NotFound = append(response.NotFound, uidValue)
			continue
		}

		userUUID, err := s.repo.GetUUIDByUID(uid)
		if err != nil {
			response.NotFound = append(response.NotFound, uidValue)
			continue
		}

		response.Mappings = append(response.Mappings, dto.UIDMappingDTO{
			UID:      uidValue,
			UserUUID: userUUID,
		})
	}

	s.logger.Debug("批量UID查询完成", logging.NewField("requested", len(uidValues)), logging.NewField("found", len(response.Mappings)), logging.NewField("not_found", len(response.NotFound)))
	return response, nil
}

// BatchGetUIDsByUUIDs 批量通过UUID获取UID
func (s *UIDQueryService) BatchGetUIDsByUUIDs(ctx context.Context, userUUIDs []string) (*dto.BatchUIDLookupResponse, error) {
	response := &dto.BatchUIDLookupResponse{
		Mappings: make([]dto.UIDMappingDTO, 0),
		NotFound: make([]interface{}, 0),
	}

	for _, userUUID := range userUUIDs {
		if userUUID == "" {
			response.NotFound = append(response.NotFound, userUUID)
			continue
		}

		uid, err := s.repo.GetUIDByUUID(userUUID)
		if err != nil {
			response.NotFound = append(response.NotFound, userUUID)
			continue
		}

		response.Mappings = append(response.Mappings, dto.UIDMappingDTO{
			UID:      uid.Value(),
			UserUUID: userUUID,
		})
	}

	s.logger.Debug("批量UUID查询完成", logging.NewField("requested", len(userUUIDs)), logging.NewField("found", len(response.Mappings)), logging.NewField("not_found", len(response.NotFound)))
	return response, nil
}

// GetOrCreateUIDByUUID 获取或创建UID
func (s *UIDQueryService) GetOrCreateUIDByUUID(ctx context.Context, userUUID string) (*dto.UIDGenerationResponse, error) {
	if userUUID == "" {
		return nil, fmt.Errorf("用户UUID不能为空")
	}

	// 先检查是否已存在
	existingUID, err := s.repo.GetUIDByUUID(userUUID)
	if err == nil {
		return &dto.UIDGenerationResponse{
			UID:      existingUID.Value(),
			UserUUID: userUUID,
			Created:  false,
		}, nil
	}

	// 不存在则创建新的
	newUID, err := s.repo.GenerateUID(userUUID)
	if err != nil {
		return nil, fmt.Errorf("生成UID失败: %w", err)
	}

	return &dto.UIDGenerationResponse{
		UID:      newUID.Value(),
		UserUUID: userUUID,
		Created:  true,
	}, nil
}

// BatchGetOrCreateUIDs 批量获取或创建UID
func (s *UIDQueryService) BatchGetOrCreateUIDs(ctx context.Context, userUUIDs []string) (*dto.BatchUIDGenerationResponse, error) {
	if len(userUUIDs) == 0 {
		return &dto.BatchUIDGenerationResponse{
			Mappings:      make([]dto.UIDMappingDTO, 0),
			TotalCount:    0,
			CreatedCount:  0,
			ExistingCount: 0,
		}, nil
	}

	// 使用仓储的批量方法
	uidMap, err := s.repo.BatchGenerateUIDs(userUUIDs)
	if err != nil {
		return nil, fmt.Errorf("批量生成UID失败: %w", err)
	}

	mappings := make([]dto.UIDMappingDTO, 0, len(uidMap))
	for userUUID, uid := range uidMap {
		mappings = append(mappings, dto.UIDMappingDTO{
			UID:      uid.Value(),
			UserUUID: userUUID,
		})
	}

	return &dto.BatchUIDGenerationResponse{
		Mappings:      mappings,
		TotalCount:    len(mappings),
		CreatedCount:  len(mappings), // 简化处理，实际应该区分新创建和已存在
		ExistingCount: 0,
	}, nil
}

// ValidateUID 验证UID是否存在
func (s *UIDQueryService) ValidateUID(ctx context.Context, uidValue int64) (bool, error) {
	uid, err := domain.NewUID(uidValue)
	if err != nil {
		return false, fmt.Errorf("无效的UID: %w", err)
	}

	exists, err := s.repo.ExistsByUID(uid)
	if err != nil {
		return false, fmt.Errorf("验证UID失败: %w", err)
	}

	return exists, nil
}

// ValidateUserUUID 验证用户UUID是否有UID映射
func (s *UIDQueryService) ValidateUserUUID(ctx context.Context, userUUID string) (bool, error) {
	if userUUID == "" {
		return false, fmt.Errorf("用户UUID不能为空")
	}

	exists, err := s.repo.ExistsByUserUUID(userUUID)
	if err != nil {
		return false, fmt.Errorf("验证用户UUID映射失败: %w", err)
	}

	return exists, nil
}

// SearchUIDsByPattern 按模式搜索UID
func (s *UIDQueryService) SearchUIDsByPattern(ctx context.Context, request *dto.UIDSearchRequest) (*dto.UIDSearchResponse, error) {
	// 这是一个简化的实现，实际应该在数据库层面实现模式匹配
	response := &dto.UIDSearchResponse{
		Users:      make([]dto.UserWithUIDDTO, 0),
		TotalCount: 0,
		Limit:      request.Limit,
		Offset:     request.Offset,
	}

	if request.UIDPattern == "" {
		return response, nil
	}

	// 简单的数字模式匹配
	if strings.Contains(request.UIDPattern, "*") {
		// 模糊匹配逻辑（简化实现）
		s.logger.Debug("执行UID模糊搜索", logging.NewField("pattern", request.UIDPattern))
		// 实际实现应该调用数据库的模糊搜索功能
		return response, nil
	}

	// 精确匹配
	if uidValue, err := strconv.ParseInt(request.UIDPattern, 10, 64); err == nil {
		lookupResponse, err := s.GetUUIDByUID(ctx, uidValue)
		if err != nil {
			return response, err
		}

		if lookupResponse.Found {
			response.Users = append(response.Users, dto.UserWithUIDDTO{
				UserUUID: lookupResponse.UserUUID,
				UID:      lookupResponse.UID,
				// 其他用户信息需要从用户服务获取
			})
			response.TotalCount = 1
		}
	}

	return response, nil
}

// GetUIDStats 获取UID统计信息
func (s *UIDQueryService) GetUIDStats(ctx context.Context) (*dto.UIDStatsResponse, error) {
	stats := &dto.UIDStatsResponse{
		ServiceStatus: "active",
		CacheStats:    make(map[string]interface{}),
	}

	// 这里可以添加更多统计信息的获取逻辑
	// 比如从数据库查询总映射数、最大UID值等

	return stats, nil
}

// GetMappingByUID 获取完整的UID映射信息
func (s *UIDQueryService) GetMappingByUID(ctx context.Context, uidValue int64) (*dto.UIDMappingDTO, error) {
	uid, err := domain.NewUID(uidValue)
	if err != nil {
		return nil, fmt.Errorf("无效的UID: %w", err)
	}

	mapping, err := s.repo.FindByUID(uid)
	if err != nil {
		return nil, fmt.Errorf("查找UID映射失败: %w", err)
	}

	return &dto.UIDMappingDTO{
		UID:      mapping.UID().Value(),
		UserUUID: mapping.UserUUID(),
		// CreatedAt 需要从映射对象获取，这里简化处理
	}, nil
}

// GetMappingByUserUUID 获取完整的用户UUID映射信息
func (s *UIDQueryService) GetMappingByUserUUID(ctx context.Context, userUUID string) (*dto.UIDMappingDTO, error) {
	if userUUID == "" {
		return nil, fmt.Errorf("用户UUID不能为空")
	}

	mapping, err := s.repo.FindByUserUUID(userUUID)
	if err != nil {
		return nil, fmt.Errorf("查找用户UUID映射失败: %w", err)
	}

	return &dto.UIDMappingDTO{
		UID:      mapping.UID().Value(),
		UserUUID: mapping.UserUUID(),
		// CreatedAt 需要从映射对象获取，这里简化处理
	}, nil
}
