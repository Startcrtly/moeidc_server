package infrastructure

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"moeserver/internal/contexts/auth/domain"
	shareddomain "moeserver/shared/domain"

	"gorm.io/gorm"
)

// TwoFactorSessionModel 双因子认证会话数据模型
type TwoFactorSessionModel struct {
	ID            string    `gorm:"primaryKey;type:varchar(255)"`
	SessionID     string    `gorm:"uniqueIndex;type:varchar(255);not null"`
	UserID        string    `gorm:"index;type:varchar(255);not null"`
	Username      string    `gorm:"type:varchar(255);not null"`
	Email         string    `gorm:"type:varchar(255);not null"`
	Roles         string    `gorm:"type:text"` // JSON array
	Permissions   string    `gorm:"type:text"` // JSON array
	IsActive      bool      `gorm:"not null"`
	Status        string    `gorm:"type:varchar(50);not null"`
	ClientInfo    string    `gorm:"type:text"` // JSON object
	ExpiresAt     time.Time `gorm:"not null"`
	CompletedAt   *time.Time
	TOTPRequired  bool `gorm:"not null"`
	TOTPCompleted bool `gorm:"not null"`
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// TableName 指定表名
func (TwoFactorSessionModel) TableName() string {
	return "two_factor_sessions"
}

// TwoFactorSessionRepository 双因子认证会话仓储实现
type TwoFactorSessionRepository struct {
	db *gorm.DB
}

// NewTwoFactorSessionRepository 创建双因子认证会话仓储
func NewTwoFactorSessionRepository(db *gorm.DB) domain.TwoFactorSessionRepository {
	return &TwoFactorSessionRepository{
		db: db,
	}
}

// FindBySessionID 根据会话ID查找双因子认证会话
func (r *TwoFactorSessionRepository) FindBySessionID(ctx context.Context, sessionID string) (*domain.TwoFactorSession, error) {
	var model TwoFactorSessionModel
	err := r.db.WithContext(ctx).Where("session_id = ?", sessionID).First(&model).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("two factor session not found")
		}
		return nil, fmt.Errorf("failed to find two factor session: %w", err)
	}

	return r.modelToDomain(&model)
}

// FindByUserID 根据用户ID查找双因子认证会话
func (r *TwoFactorSessionRepository) FindByUserID(ctx context.Context, userID string) ([]*domain.TwoFactorSession, error) {
	var models []TwoFactorSessionModel
	err := r.db.WithContext(ctx).Where("user_id = ?", userID).Find(&models).Error
	if err != nil {
		return nil, fmt.Errorf("failed to find two factor sessions by user ID: %w", err)
	}

	sessions := make([]*domain.TwoFactorSession, len(models))
	for i, model := range models {
		session, err := r.modelToDomain(&model)
		if err != nil {
			return nil, err
		}
		sessions[i] = session
	}

	return sessions, nil
}

// FindPendingByUserID 根据用户ID查找待验证的双因子认证会话
func (r *TwoFactorSessionRepository) FindPendingByUserID(ctx context.Context, userID string) ([]*domain.TwoFactorSession, error) {
	var models []TwoFactorSessionModel
	err := r.db.WithContext(ctx).Where("user_id = ? AND status = ?", userID, "pending").Find(&models).Error
	if err != nil {
		return nil, fmt.Errorf("failed to find pending two factor sessions: %w", err)
	}

	sessions := make([]*domain.TwoFactorSession, len(models))
	for i, model := range models {
		session, err := r.modelToDomain(&model)
		if err != nil {
			return nil, err
		}
		sessions[i] = session
	}

	return sessions, nil
}

// DeleteExpiredSessions 删除过期的双因子认证会话
func (r *TwoFactorSessionRepository) DeleteExpiredSessions(ctx context.Context) error {
	err := r.db.WithContext(ctx).Where("expires_at < ?", time.Now()).Delete(&TwoFactorSessionModel{}).Error
	if err != nil {
		return fmt.Errorf("failed to delete expired two factor sessions: %w", err)
	}
	return nil
}

// DeleteByUserID 删除用户的所有双因子认证会话
func (r *TwoFactorSessionRepository) DeleteByUserID(ctx context.Context, userID string) error {
	err := r.db.WithContext(ctx).Where("user_id = ?", userID).Delete(&TwoFactorSessionModel{}).Error
	if err != nil {
		return fmt.Errorf("failed to delete two factor sessions by user ID: %w", err)
	}
	return nil
}

// CountPendingSessions 统计待验证的双因子认证会话数量
func (r *TwoFactorSessionRepository) CountPendingSessions(ctx context.Context) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&TwoFactorSessionModel{}).Where("status = ?", "pending").Count(&count).Error
	if err != nil {
		return 0, fmt.Errorf("failed to count pending two factor sessions: %w", err)
	}
	return count, nil
}

// CountPendingSessionsByUserID 统计用户待验证的双因子认证会话数量
func (r *TwoFactorSessionRepository) CountPendingSessionsByUserID(ctx context.Context, userID string) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&TwoFactorSessionModel{}).Where("user_id = ? AND status = ?", userID, "pending").Count(&count).Error
	if err != nil {
		return 0, fmt.Errorf("failed to count pending two factor sessions by user ID: %w", err)
	}
	return count, nil
}

// CleanupExpiredSessions 清理过期会话
func (r *TwoFactorSessionRepository) CleanupExpiredSessions(ctx context.Context) error {
	return r.DeleteExpiredSessions(ctx)
}

// Save 保存双因子认证会话
func (r *TwoFactorSessionRepository) Save(ctx context.Context, session *domain.TwoFactorSession) error {
	model, err := r.domainToModel(session)
	if err != nil {
		return fmt.Errorf("failed to convert domain to model: %w", err)
	}

	// 检查是否已存在
	var existing TwoFactorSessionModel
	err = r.db.WithContext(ctx).Where("id = ?", model.ID).First(&existing).Error
	if err == gorm.ErrRecordNotFound {
		// 创建新记录
		err = r.db.WithContext(ctx).Create(model).Error
	} else if err == nil {
		// 更新现有记录
		err = r.db.WithContext(ctx).Save(model).Error
	}

	if err != nil {
		return fmt.Errorf("failed to save two factor session: %w", err)
	}

	return nil
}

// Delete 删除双因子认证会话
func (r *TwoFactorSessionRepository) Delete(ctx context.Context, id string) error {
	err := r.db.WithContext(ctx).Where("id = ?", id).Delete(&TwoFactorSessionModel{}).Error
	if err != nil {
		return fmt.Errorf("failed to delete two factor session: %w", err)
	}
	return nil
}

// FindByID 根据ID查找双因子认证会话
func (r *TwoFactorSessionRepository) FindByID(ctx context.Context, id string) (*domain.TwoFactorSession, error) {
	var model TwoFactorSessionModel
	err := r.db.WithContext(ctx).Where("id = ?", id).First(&model).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("two factor session not found")
		}
		return nil, fmt.Errorf("failed to find two factor session: %w", err)
	}

	return r.modelToDomain(&model)
}

// domainToModel 将领域对象转换为数据模型
func (r *TwoFactorSessionRepository) domainToModel(session *domain.TwoFactorSession) (*TwoFactorSessionModel, error) {
	rolesJSON, err := json.Marshal(session.Roles())
	if err != nil {
		return nil, fmt.Errorf("failed to marshal roles: %w", err)
	}

	permissionsJSON, err := json.Marshal(session.Permissions())
	if err != nil {
		return nil, fmt.Errorf("failed to marshal permissions: %w", err)
	}

	clientInfoJSON, err := json.Marshal(session.ClientInfo())
	if err != nil {
		return nil, fmt.Errorf("failed to marshal client info: %w", err)
	}

	return &TwoFactorSessionModel{
		ID:            session.ID(),
		SessionID:     session.SessionID(),
		UserID:        session.UserID(),
		Username:      session.Username(),
		Email:         session.Email(),
		Roles:         string(rolesJSON),
		Permissions:   string(permissionsJSON),
		IsActive:      session.IsActive(),
		Status:        string(session.Status()),
		ClientInfo:    string(clientInfoJSON),
		ExpiresAt:     session.ExpiresAt(),
		CompletedAt:   session.CompletedAt(),
		TOTPRequired:  session.TOTPRequired(),
		TOTPCompleted: session.TOTPCompleted(),
		CreatedAt:     session.CreatedAt(),
		UpdatedAt:     session.UpdatedAt(),
	}, nil
}

// modelToDomain 将数据模型转换为领域对象
func (r *TwoFactorSessionRepository) modelToDomain(model *TwoFactorSessionModel) (*domain.TwoFactorSession, error) {
	var roles []string
	if err := json.Unmarshal([]byte(model.Roles), &roles); err != nil {
		return nil, fmt.Errorf("failed to unmarshal roles: %w", err)
	}

	var permissions []string
	if err := json.Unmarshal([]byte(model.Permissions), &permissions); err != nil {
		return nil, fmt.Errorf("failed to unmarshal permissions: %w", err)
	}

	var clientInfo domain.ClientInfo
	if err := json.Unmarshal([]byte(model.ClientInfo), &clientInfo); err != nil {
		return nil, fmt.Errorf("failed to unmarshal client info: %w", err)
	}

	return domain.ReconstructTwoFactorSession(
		model.ID,
		model.SessionID,
		model.UserID,
		model.Username,
		model.Email,
		roles,
		permissions,
		model.IsActive,
		domain.TwoFactorSessionStatus(model.Status),
		&clientInfo,
		model.ExpiresAt,
		model.CompletedAt,
		model.TOTPRequired,
		model.TOTPCompleted,
	), nil
}

// FindAll 查找所有双因子认证会话
func (r *TwoFactorSessionRepository) FindAll(ctx context.Context) ([]*domain.TwoFactorSession, error) {
	var models []TwoFactorSessionModel
	err := r.db.WithContext(ctx).Find(&models).Error
	if err != nil {
		return nil, fmt.Errorf("failed to find all two factor sessions: %w", err)
	}

	sessions := make([]*domain.TwoFactorSession, len(models))
	for i, model := range models {
		session, err := r.modelToDomain(&model)
		if err != nil {
			return nil, err
		}
		sessions[i] = session
	}

	return sessions, nil
}

// Count 统计双因子认证会话总数
func (r *TwoFactorSessionRepository) Count(ctx context.Context) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&TwoFactorSessionModel{}).Count(&count).Error
	if err != nil {
		return 0, fmt.Errorf("failed to count two factor sessions: %w", err)
	}
	return count, nil
}

// Exists 检查双因子认证会话是否存在
func (r *TwoFactorSessionRepository) Exists(ctx context.Context, id string) (bool, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&TwoFactorSessionModel{}).Where("id = ?", id).Count(&count).Error
	if err != nil {
		return false, fmt.Errorf("failed to check two factor session existence: %w", err)
	}
	return count > 0, nil
}

// FindBySpecification 根据规约查找双因子认证会话
func (r *TwoFactorSessionRepository) FindBySpecification(ctx context.Context, spec shareddomain.Specification[*domain.TwoFactorSession]) ([]*domain.TwoFactorSession, error) {
	// This is a placeholder implementation - you would need to implement specification pattern
	return r.FindAll(ctx)
}

// CountBySpecification 根据规约统计双因子认证会话数量
func (r *TwoFactorSessionRepository) CountBySpecification(ctx context.Context, spec shareddomain.Specification[*domain.TwoFactorSession]) (int64, error) {
	// This is a placeholder implementation - you would need to implement specification pattern
	return r.Count(ctx)
}

// SaveBatch 批量保存双因子认证会话
func (r *TwoFactorSessionRepository) SaveBatch(ctx context.Context, sessions []*domain.TwoFactorSession) error {
	models := make([]*TwoFactorSessionModel, len(sessions))
	for i, session := range sessions {
		model, err := r.domainToModel(session)
		if err != nil {
			return fmt.Errorf("failed to convert domain to model: %w", err)
		}
		models[i] = model
	}

	err := r.db.WithContext(ctx).CreateInBatches(models, 100).Error
	if err != nil {
		return fmt.Errorf("failed to save two factor sessions batch: %w", err)
	}

	return nil
}

// DeleteBatch 批量删除双因子认证会话
func (r *TwoFactorSessionRepository) DeleteBatch(ctx context.Context, ids []string) error {
	err := r.db.WithContext(ctx).Where("id IN ?", ids).Delete(&TwoFactorSessionModel{}).Error
	if err != nil {
		return fmt.Errorf("failed to delete two factor sessions batch: %w", err)
	}
	return nil
}

// FindByIDs 根据ID列表查找双因子认证会话
func (r *TwoFactorSessionRepository) FindByIDs(ctx context.Context, ids []string) ([]*domain.TwoFactorSession, error) {
	var models []TwoFactorSessionModel
	err := r.db.WithContext(ctx).Where("id IN ?", ids).Find(&models).Error
	if err != nil {
		return nil, fmt.Errorf("failed to find two factor sessions by IDs: %w", err)
	}

	sessions := make([]*domain.TwoFactorSession, len(models))
	for i, model := range models {
		session, err := r.modelToDomain(&model)
		if err != nil {
			return nil, err
		}
		sessions[i] = session
	}

	return sessions, nil
}

// FindWithPagination 分页查找双因子认证会话
func (r *TwoFactorSessionRepository) FindWithPagination(ctx context.Context, offset, limit int) ([]*domain.TwoFactorSession, error) {
	var models []TwoFactorSessionModel
	err := r.db.WithContext(ctx).Offset(offset).Limit(limit).Find(&models).Error
	if err != nil {
		return nil, fmt.Errorf("failed to find two factor sessions with pagination: %w", err)
	}

	sessions := make([]*domain.TwoFactorSession, len(models))
	for i, model := range models {
		session, err := r.modelToDomain(&model)
		if err != nil {
			return nil, err
		}
		sessions[i] = session
	}

	return sessions, nil
}
