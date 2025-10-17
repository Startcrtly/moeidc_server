// Package infrastructure contains the auth context infrastructure layer
package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"time"

	"moeserver/internal/contexts/auth/domain"
	shareddomain "moeserver/shared/domain"
	"moeserver/shared/infrastructure/persistence"

	"gorm.io/gorm"
)

// SessionRepository 会话仓储实现
type SessionRepository struct {
	db                *gorm.DB
	queryOptimizer    *persistence.PostgreSQL18QueryOptimizer
	returningExecutor *persistence.PostgreSQL18ReturningExecutor
	auditLogger       *persistence.AuditLogger
	tracker           *persistence.DataModificationTracker
}

// SessionModel 会话数据模型
type SessionModel struct {
	ID           string `gorm:"primaryKey;type:varchar(36)"`
	SessionID    string `gorm:"uniqueIndex;type:varchar(64);not null"`
	UserID       string `gorm:"index;type:varchar(36);not null"`
	JWTToken     string `gorm:"type:text;not null"`
	RefreshToken string `gorm:"type:text"`
	ExpiresAt    int64  `gorm:"type:bigint;not null"` // Unix时间戳
	IsActive     bool   `gorm:"default:true"`
	ClientIP     string `gorm:"type:varchar(45)"`
	UserAgent    string `gorm:"type:text"`
	DeviceID     string `gorm:"type:varchar(100)"`
	CreatedAt    int64  `gorm:"autoCreateTime:milli"`
	UpdatedAt    int64  `gorm:"autoUpdateTime:milli"`
}

// TableName 指定表名
func (SessionModel) TableName() string {
	return "auth_sessions"
}

// NewSessionRepository 创建会话仓储
func NewSessionRepository(db *gorm.DB) *SessionRepository {
	return NewSessionRepositoryWithConfig(db, persistence.GetDefaultPostgreSQL18Config())
}

// NewSessionRepositoryWithConfig 创建带配置的会话仓储
func NewSessionRepositoryWithConfig(db *gorm.DB, config *persistence.PostgreSQL18Config) *SessionRepository {
	// Create PostgreSQL 18 components
	queryOptimizer, err := persistence.NewPostgreSQL18QueryOptimizer(db, config)
	if err != nil {
		// Log error but continue with basic functionality
		fmt.Printf("Warning: failed to create query optimizer: %v\n", err)
	}

	returningExecutor, err := persistence.NewPostgreSQL18ReturningExecutor(db, config)
	if err != nil {
		// Log error but continue with basic functionality
		fmt.Printf("Warning: failed to create returning executor: %v\n", err)
	}

	var auditLogger *persistence.AuditLogger
	var tracker *persistence.DataModificationTracker

	if returningExecutor != nil {
		auditLogger = persistence.NewAuditLogger(returningExecutor, db)
		tracker = persistence.NewDataModificationTracker(returningExecutor, auditLogger)
	}

	return &SessionRepository{
		db:                db,
		queryOptimizer:    queryOptimizer,
		returningExecutor: returningExecutor,
		auditLogger:       auditLogger,
		tracker:           tracker,
	}
}

// 确保SessionRepository实现了domain.SessionRepository接口
var _ domain.SessionRepository = (*SessionRepository)(nil)

// Save 保存会话
func (r *SessionRepository) Save(ctx context.Context, session *domain.Session) error {
	model := r.domainToModel(session)

	// 检查是否存在
	var existing SessionModel
	err := r.db.WithContext(ctx).Where("id = ?", model.ID).First(&existing).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		// 创建新记录
		if createErr := r.db.WithContext(ctx).Create(model).Error; createErr != nil {
			return fmt.Errorf("failed to create session: %w", createErr)
		}
	} else if err != nil {
		return fmt.Errorf("failed to check existing session: %w", err)
	} else {
		// 更新现有记录
		if updateErr := r.db.WithContext(ctx).Model(&existing).Updates(model).Error; updateErr != nil {
			return fmt.Errorf("failed to update session: %w", updateErr)
		}
	}

	return nil
}

// FindByID 根据ID查找会话
func (r *SessionRepository) FindByID(ctx context.Context, id string) (*domain.Session, error) {
	var model SessionModel
	err := r.db.WithContext(ctx).Where("id = ?", id).First(&model).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, shareddomain.NewNotFoundError("session")
	}

	if err != nil {
		return nil, fmt.Errorf("failed to find session by ID: %w", err)
	}

	return r.modelToDomain(&model)
}

// FindBySessionID 根据会话ID查找会话
func (r *SessionRepository) FindBySessionID(ctx context.Context, sessionID string) (*domain.Session, error) {
	var model SessionModel
	err := r.db.WithContext(ctx).Where("session_id = ?", sessionID).First(&model).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, shareddomain.NewNotFoundError("session")
	}

	if err != nil {
		return nil, fmt.Errorf("failed to find session by session ID: %w", err)
	}

	return r.modelToDomain(&model)
}

// FindByUserID 根据用户ID查找所有会话
func (r *SessionRepository) FindByUserID(ctx context.Context, userID string) ([]*domain.Session, error) {
	var models []SessionModel
	err := r.db.WithContext(ctx).Where("user_id = ?", userID).
		Order("created_at DESC").
		Find(&models).Error

	if err != nil {
		return nil, fmt.Errorf("failed to find sessions by user ID: %w", err)
	}

	sessions, conversionErrors := r.modelsToDomainBatch(models)
	if len(conversionErrors) > 0 {
		// 记录转换错误但不完全失败，返回成功转换的会话
		for _, convErr := range conversionErrors {
			// 在实际应用中，这里应该使用日志记录器
			fmt.Printf("Warning: %v\n", convErr)
		}
	}

	return sessions, nil
}

// FindActiveByUserID 根据用户ID查找活跃会话 (使用 PostgreSQL 18 跳跃扫描优化)
func (r *SessionRepository) FindActiveByUserID(ctx context.Context, userID string) ([]*domain.Session, error) {
	var models []SessionModel
	now := time.Now().UnixMilli()

	// 使用优化后的索引 idx_auth_sessions_user_active(user_id, expires_at, is_active)
	// PostgreSQL 18的跳跃扫描可以高效处理这种查询模式
	err := r.db.WithContext(ctx).Where("user_id = ? AND is_active = ? AND expires_at > ?", userID, true, now).
		Order("created_at DESC").
		Find(&models).Error

	if err != nil {
		return nil, fmt.Errorf("failed to find active sessions by user ID: %w", err)
	}

	sessions, conversionErrors := r.modelsToDomainBatch(models)
	if len(conversionErrors) > 0 {
		for _, convErr := range conversionErrors {
			fmt.Printf("Warning: %v\n", convErr)
		}
	}

	return sessions, nil
}

// Delete 删除会话 (使用 PostgreSQL 18 RETURNING OLD 进行审计)
func (r *SessionRepository) Delete(ctx context.Context, id string) error {
	// Try to use RETURNING OLD for audit if available
	if r.tracker != nil {
		userContext := map[string]string{
			"user_id":    "system",
			"ip_address": "internal",
			"user_agent": "session_repository",
		}

		result, err := r.tracker.TrackDelete(ctx, "auth_sessions", "id = $1", []interface{}{id}, userContext)
		if err == nil {
			if result.RowsAffected == 0 {
				return shareddomain.NewNotFoundError("session")
			}
			return nil
		}
		// If RETURNING fails, fall back to standard delete
		fmt.Printf("Warning: RETURNING OLD failed, falling back to standard delete: %v\n", err)
	}

	// Standard delete
	result := r.db.WithContext(ctx).Delete(&SessionModel{}, "id = ?", id)

	if result.Error != nil {
		return fmt.Errorf("failed to delete session: %w", result.Error)
	}

	if result.RowsAffected == 0 {
		return shareddomain.NewNotFoundError("session")
	}

	return nil
}

// DeleteExpiredSessions 删除过期会话 (使用 PostgreSQL 18 RETURNING OLD 进行审计)
func (r *SessionRepository) DeleteExpiredSessions(ctx context.Context) error {
	now := time.Now().UnixMilli()

	// Try to use RETURNING OLD for audit if available
	if r.tracker != nil {
		userContext := map[string]string{
			"user_id":    "system",
			"ip_address": "internal",
			"user_agent": "cleanup_service",
		}

		_, err := r.tracker.TrackDelete(ctx, "auth_sessions", "expires_at <= $1", []interface{}{now}, userContext)
		if err == nil {
			return nil
		}
		// If RETURNING fails, fall back to standard delete
		fmt.Printf("Warning: RETURNING OLD failed, falling back to standard delete: %v\n", err)
	}

	// Standard delete
	result := r.db.WithContext(ctx).Where("expires_at <= ?", now).Delete(&SessionModel{})

	if result.Error != nil {
		return fmt.Errorf("failed to delete expired sessions: %w", result.Error)
	}

	return nil
}

// DeleteByUserID 删除用户的所有会话
func (r *SessionRepository) DeleteByUserID(ctx context.Context, userID string) error {
	result := r.db.WithContext(ctx).Where("user_id = ?", userID).Delete(&SessionModel{})

	if result.Error != nil {
		return fmt.Errorf("failed to delete sessions by user ID: %w", result.Error)
	}

	return nil
}

// InvalidateSessionsByUserID 使用户的所有会话失效 (使用 PostgreSQL 18 RETURNING OLD/NEW 进行审计)
func (r *SessionRepository) InvalidateSessionsByUserID(ctx context.Context, userID string) error {
	// Try to use RETURNING OLD/NEW for audit if available
	if r.tracker != nil {
		userContext := map[string]string{
			"user_id":    userID,
			"ip_address": "internal",
			"user_agent": "session_invalidation",
		}

		updates := map[string]interface{}{
			"is_active":  false,
			"updated_at": time.Now().UnixMilli(),
		}

		_, err := r.tracker.TrackUpdate(ctx, "auth_sessions", updates, "user_id = $1 AND is_active = $2", []interface{}{userID, true}, userContext)
		if err == nil {
			return nil
		}
		// If RETURNING fails, fall back to standard update
		fmt.Printf("Warning: RETURNING OLD/NEW failed, falling back to standard update: %v\n", err)
	}

	// Standard update
	result := r.db.WithContext(ctx).Model(&SessionModel{}).
		Where("user_id = ? AND is_active = ?", userID, true).
		Update("is_active", false)

	if result.Error != nil {
		return fmt.Errorf("failed to invalidate sessions by user ID: %w", result.Error)
	}

	return nil
}

// CountActiveSessions 统计活跃会话数量
func (r *SessionRepository) CountActiveSessions(ctx context.Context) (int64, error) {
	var count int64
	now := time.Now().UnixMilli()

	err := r.db.WithContext(ctx).Model(&SessionModel{}).
		Where("is_active = ? AND expires_at > ?", true, now).
		Count(&count).Error

	if err != nil {
		return 0, fmt.Errorf("failed to count active sessions: %w", err)
	}

	return count, nil
}

// CountActiveSessionsByUserID 统计用户的活跃会话数量
func (r *SessionRepository) CountActiveSessionsByUserID(ctx context.Context, userID string) (int64, error) {
	var count int64
	now := time.Now().UnixMilli()

	err := r.db.WithContext(ctx).Model(&SessionModel{}).
		Where("user_id = ? AND is_active = ? AND expires_at > ?", userID, true, now).
		Count(&count).Error

	if err != nil {
		return 0, fmt.Errorf("failed to count active sessions by user ID: %w", err)
	}

	return count, nil
}

// FindAll 查找所有会话
func (r *SessionRepository) FindAll(ctx context.Context) ([]*domain.Session, error) {
	var models []SessionModel
	err := r.db.WithContext(ctx).Find(&models).Error
	if err != nil {
		return nil, fmt.Errorf("failed to find all sessions: %w", err)
	}

	sessions, conversionErrors := r.modelsToDomainBatch(models)
	if len(conversionErrors) > 0 {
		// 记录转换错误但不完全失败，返回成功转换的会话
		for _, convErr := range conversionErrors {
			// 在实际应用中，这里应该使用日志记录器
			fmt.Printf("Warning: %v\n", convErr)
		}
	}

	return sessions, nil
}

// Count 统计会话总数
func (r *SessionRepository) Count(ctx context.Context) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&SessionModel{}).Count(&count).Error
	if err != nil {
		return 0, fmt.Errorf("failed to count sessions: %w", err)
	}
	return count, nil
}

// FindBySpecification 根据规约查找会话
func (r *SessionRepository) FindBySpecification(ctx context.Context, spec shareddomain.Specification[*domain.Session]) ([]*domain.Session, error) {
	// 获取所有会话，然后应用规约过滤
	// 注意：这是一个简单的实现，在生产环境中应该将规约转换为SQL查询以提高性能
	allSessions, err := r.FindAll(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to find sessions for specification: %w", err)
	}

	var result []*domain.Session
	for _, session := range allSessions {
		if spec.IsSatisfiedBy(session) {
			result = append(result, session)
		}
	}

	return result, nil
}

// CountBySpecification 根据规约统计会话数量
func (r *SessionRepository) CountBySpecification(ctx context.Context, spec shareddomain.Specification[*domain.Session]) (int64, error) {
	// 获取所有会话，然后应用规约过滤并计数
	// 注意：这是一个简单的实现，在生产环境中应该将规约转换为SQL查询以提高性能
	sessions, err := r.FindBySpecification(ctx, spec)
	if err != nil {
		return 0, fmt.Errorf("failed to count sessions by specification: %w", err)
	}

	return int64(len(sessions)), nil
}

// Exists 检查会话是否存在
func (r *SessionRepository) Exists(ctx context.Context, id string) (bool, error) {
	if id == "" {
		return false, fmt.Errorf("id cannot be empty")
	}

	var count int64
	err := r.db.WithContext(ctx).Model(&SessionModel{}).Where("id = ?", id).Count(&count).Error
	if err != nil {
		return false, fmt.Errorf("failed to check session existence: %w", err)
	}

	return count > 0, nil
}

// SaveBatch 批量保存会话
func (r *SessionRepository) SaveBatch(ctx context.Context, sessions []*domain.Session) error {
	if len(sessions) == 0 {
		return nil
	}

	models := make([]*SessionModel, len(sessions))
	for i, session := range sessions {
		models[i] = r.domainToModel(session)
	}

	// 使用批量插入或更新
	if err := r.db.WithContext(ctx).Save(models).Error; err != nil {
		return fmt.Errorf("failed to save sessions batch: %w", err)
	}

	return nil
}

// DeleteBatch 批量删除会话
func (r *SessionRepository) DeleteBatch(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return nil
	}

	result := r.db.WithContext(ctx).Where("id IN ?", ids).Delete(&SessionModel{})
	if result.Error != nil {
		return fmt.Errorf("failed to delete sessions batch: %w", result.Error)
	}

	return nil
}

// FindByIDs 根据ID列表查找会话
func (r *SessionRepository) FindByIDs(ctx context.Context, ids []string) ([]*domain.Session, error) {
	if len(ids) == 0 {
		return []*domain.Session{}, nil
	}

	var models []SessionModel
	err := r.db.WithContext(ctx).Where("id IN ?", ids).Find(&models).Error
	if err != nil {
		return nil, fmt.Errorf("failed to find sessions by IDs: %w", err)
	}

	sessions, conversionErrors := r.modelsToDomainBatch(models)
	if len(conversionErrors) > 0 {
		// 记录转换错误但不完全失败，返回成功转换的会话
		for _, convErr := range conversionErrors {
			// 在实际应用中，这里应该使用日志记录器
			fmt.Printf("Warning: %v\n", convErr)
		}
	}

	return sessions, nil
}

// FindWithPagination 分页查找会话
func (r *SessionRepository) FindWithPagination(ctx context.Context, offset, limit int) ([]*domain.Session, error) {
	var models []SessionModel
	err := r.db.WithContext(ctx).
		Offset(offset).
		Limit(limit).
		Order("created_at DESC").
		Find(&models).Error

	if err != nil {
		return nil, fmt.Errorf("failed to find sessions with pagination: %w", err)
	}

	sessions, conversionErrors := r.modelsToDomainBatch(models)
	if len(conversionErrors) > 0 {
		// 记录转换错误但不完全失败，返回成功转换的会话
		for _, convErr := range conversionErrors {
			// 在实际应用中，这里应该使用日志记录器
			fmt.Printf("Warning: %v\n", convErr)
		}
	}

	return sessions, nil
}

// domainToModel 将领域对象转换为数据模型
func (r *SessionRepository) domainToModel(session *domain.Session) *SessionModel {
	model := &SessionModel{
		ID:           session.ID(),
		SessionID:    session.SessionID(),
		UserID:       session.UserID(),
		JWTToken:     session.JWTToken(),
		RefreshToken: session.RefreshToken(),
		ExpiresAt:    session.ExpiresAt().UnixMilli(),
		IsActive:     session.IsActive(),
	}

	// 设置客户端信息
	if clientInfo := session.ClientInfo(); clientInfo != nil {
		model.ClientIP = clientInfo.IPAddress
		model.UserAgent = clientInfo.UserAgent
		model.DeviceID = clientInfo.DeviceID
	}

	return model
}

// modelToDomain 将数据模型转换为领域对象
func (r *SessionRepository) modelToDomain(model *SessionModel) (*domain.Session, error) {
	// 数据验证
	if model == nil {
		return nil, fmt.Errorf("session model cannot be nil")
	}

	if model.ID == "" {
		return nil, fmt.Errorf("session model ID cannot be empty")
	}

	if model.SessionID == "" {
		return nil, fmt.Errorf("session model SessionID cannot be empty")
	}

	if model.UserID == "" {
		return nil, fmt.Errorf("session model UserID cannot be empty")
	}

	if model.JWTToken == "" {
		return nil, fmt.Errorf("session model JWTToken cannot be empty")
	}

	// 创建客户端信息
	clientInfo := &domain.ClientInfo{
		IPAddress: model.ClientIP,
		UserAgent: model.UserAgent,
		DeviceID:  model.DeviceID,
	}

	// 转换过期时间，添加验证
	if model.ExpiresAt <= 0 {
		return nil, fmt.Errorf("invalid expires_at timestamp: %d", model.ExpiresAt)
	}

	expiresAt := time.UnixMilli(model.ExpiresAt)

	// 重建会话对象
	session := domain.ReconstructSession(
		model.ID,
		model.SessionID,
		model.UserID,
		model.JWTToken,
		model.RefreshToken,
		expiresAt,
		model.IsActive,
		clientInfo,
	)

	if session == nil {
		return nil, fmt.Errorf("failed to reconstruct session from model data")
	}

	return session, nil
}

// modelsToDomainBatch 批量将数据模型转换为领域对象，优化性能并处理单个失败
func (r *SessionRepository) modelsToDomainBatch(models []SessionModel) ([]*domain.Session, []error) {
	if len(models) == 0 {
		return []*domain.Session{}, []error{}
	}

	sessions := make([]*domain.Session, 0, len(models))
	errors := make([]error, 0)

	for i, model := range models {
		session, err := r.modelToDomain(&model)
		if err != nil {
			// 记录转换失败的详细信息，但不影响其他数据的转换
			conversionErr := fmt.Errorf("failed to convert model at index %d (ID: %s, SessionID: %s): %w",
				i, model.ID, model.SessionID, err)
			errors = append(errors, conversionErr)
			continue
		}
		sessions = append(sessions, session)
	}

	return sessions, errors
}
