package infrastructure

import (
	"context"
	"database/sql"
	"fmt"

	"moeserver/internal/contexts/user/domain"
	"moeserver/shared/infrastructure/database"
	"moeserver/shared/infrastructure/logging"
)

// UIDMappingRepository UID映射仓储实现
type UIDMappingRepository struct {
	db     database.Database
	logger logging.Logger
}

// NewUIDMappingRepository 创建UID映射仓储
func NewUIDMappingRepository(db database.Database, logger logging.Logger) *UIDMappingRepository {
	return &UIDMappingRepository{
		db:     db,
		logger: logger,
	}
}

// GenerateUID 为用户生成UID
func (r *UIDMappingRepository) GenerateUID(userUUID string) (*domain.UID, error) {
	query := "SELECT generate_uid_for_user($1)"

	var uidValue int64
	ctx := context.Background()
	err := r.db.QueryRow(ctx, query, userUUID).Scan(&uidValue)
	if err != nil {
		return nil, fmt.Errorf("生成UID失败: %w", err)
	}

	uid, err := domain.NewUID(uidValue)
	if err != nil {
		return nil, fmt.Errorf("创建UID值对象失败: %w", err)
	}

	return uid, nil
}

// GetUUIDByUID 通过UID获取UUID
func (r *UIDMappingRepository) GetUUIDByUID(uid *domain.UID) (string, error) {
	query := "SELECT get_uuid_by_uid($1)"

	var userUUID sql.NullString
	ctx := context.Background()
	err := r.db.QueryRow(ctx, query, uid.Value()).Scan(&userUUID)
	if err != nil {
		return "", fmt.Errorf("通过UID获取UUID失败: %w", err)
	}

	if !userUUID.Valid {
		return "", fmt.Errorf("UID不存在: %d", uid.Value())
	}

	return userUUID.String, nil
}

// GetUIDByUUID 通过UUID获取UID
func (r *UIDMappingRepository) GetUIDByUUID(userUUID string) (*domain.UID, error) {
	query := "SELECT get_uid_by_uuid($1)"

	var uidValue sql.NullInt64
	ctx := context.Background()
	err := r.db.QueryRow(ctx, query, userUUID).Scan(&uidValue)
	if err != nil {
		return nil, fmt.Errorf("通过UUID获取UID失败: %w", err)
	}

	if !uidValue.Valid {
		return nil, fmt.Errorf("用户UUID不存在映射: %s", userUUID)
	}

	uid, err := domain.NewUID(uidValue.Int64)
	if err != nil {
		return nil, fmt.Errorf("创建UID值对象失败: %w", err)
	}

	return uid, nil
}

// GetOrCreateUIDByUUID 获取或创建UID
func (r *UIDMappingRepository) GetOrCreateUIDByUUID(userUUID string) (*domain.UID, error) {
	query := "SELECT get_or_create_uid_by_uuid($1)"

	var uidValue int64
	ctx := context.Background()
	err := r.db.QueryRow(ctx, query, userUUID).Scan(&uidValue)
	if err != nil {
		return nil, fmt.Errorf("获取或创建UID失败: %w", err)
	}

	uid, err := domain.NewUID(uidValue)
	if err != nil {
		return nil, fmt.Errorf("创建UID值对象失败: %w", err)
	}

	return uid, nil
}

// BatchGenerateUIDs 批量生成UID
func (r *UIDMappingRepository) BatchGenerateUIDs(userUUIDs []string) (map[string]*domain.UID, error) {
	if len(userUUIDs) == 0 {
		return make(map[string]*domain.UID), nil
	}

	query := "SELECT user_uuid, uid FROM generate_uids_for_users($1)"

	ctx := context.Background()
	rows, err := r.db.Query(ctx, query, userUUIDs)
	if err != nil {
		return nil, fmt.Errorf("批量生成UID失败: %w", err)
	}
	defer rows.Close()

	result := make(map[string]*domain.UID)
	for rows.Next() {
		var userUUID string
		var uidValue int64

		if err := rows.Scan(&userUUID, &uidValue); err != nil {
			continue
		}

		uid, err := domain.NewUID(uidValue)
		if err != nil {
			continue
		}

		result[userUUID] = uid
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("批量UID查询结果遍历失败: %w", err)
	}

	return result, nil
}

// Save 保存UID映射
func (r *UIDMappingRepository) Save(mapping *domain.UIDMapping) error {
	query := `INSERT INTO uid_mappings (user_uuid) VALUES ($1) ON CONFLICT (user_uuid) DO NOTHING`

	ctx := context.Background()
	err := r.db.Exec(ctx, query, mapping.UserUUID())
	if err != nil {
		return fmt.Errorf("保存UID映射失败: %w", err)
	}

	return nil
}

// FindByUID 通过UID查找映射
func (r *UIDMappingRepository) FindByUID(uid *domain.UID) (*domain.UIDMapping, error) {
	query := `SELECT uid, user_uuid, created_at FROM uid_mappings WHERE uid = $1`

	var uidValue int64
	var userUUID string
	var createdAt sql.NullTime

	ctx := context.Background()
	err := r.db.QueryRow(ctx, query, uid.Value()).Scan(&uidValue, &userUUID, &createdAt)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("UID映射不存在: %d", uid.Value())
		}
		return nil, fmt.Errorf("查找UID映射失败: %w", err)
	}

	foundUID, err := domain.NewUID(uidValue)
	if err != nil {
		return nil, fmt.Errorf("创建UID值对象失败: %w", err)
	}

	mapping := domain.ReconstructUIDMapping(fmt.Sprintf("%d", uidValue), foundUID, userUUID)
	return mapping, nil
}

// FindByUserUUID 通过用户UUID查找映射
func (r *UIDMappingRepository) FindByUserUUID(userUUID string) (*domain.UIDMapping, error) {
	query := `SELECT uid, user_uuid, created_at FROM uid_mappings WHERE user_uuid = $1`

	var uidValue int64
	var foundUserUUID string
	var createdAt sql.NullTime

	ctx := context.Background()
	err := r.db.QueryRow(ctx, query, userUUID).Scan(&uidValue, &foundUserUUID, &createdAt)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("用户UUID映射不存在: %s", userUUID)
		}
		return nil, fmt.Errorf("查找用户UUID映射失败: %w", err)
	}

	uid, err := domain.NewUID(uidValue)
	if err != nil {
		return nil, fmt.Errorf("创建UID值对象失败: %w", err)
	}

	mapping := domain.ReconstructUIDMapping(fmt.Sprintf("%d", uidValue), uid, foundUserUUID)
	return mapping, nil
}

// ExistsByUID 检查UID是否存在
func (r *UIDMappingRepository) ExistsByUID(uid *domain.UID) (bool, error) {
	query := "SELECT EXISTS(SELECT 1 FROM uid_mappings WHERE uid = $1)"

	var exists bool
	ctx := context.Background()
	err := r.db.QueryRow(ctx, query, uid.Value()).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("检查UID存在性失败: %w", err)
	}

	return exists, nil
}

// ExistsByUserUUID 检查用户UUID是否已有映射
func (r *UIDMappingRepository) ExistsByUserUUID(userUUID string) (bool, error) {
	query := "SELECT EXISTS(SELECT 1 FROM uid_mappings WHERE user_uuid = $1)"

	var exists bool
	ctx := context.Background()
	err := r.db.QueryRow(ctx, query, userUUID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("检查用户UUID映射存在性失败: %w", err)
	}

	return exists, nil
}
