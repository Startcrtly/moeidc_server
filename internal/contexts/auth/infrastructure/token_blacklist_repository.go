package infrastructure

import (
	"context"
	"crypto/sha256"
	"fmt"
	"strings"
	"time"

	"moeserver/internal/contexts/auth/domain"
	shareddomain "moeserver/shared/domain"
	sharedLogging "moeserver/shared/infrastructure/logging"
	"moeserver/shared/infrastructure/persistence"

	"gorm.io/gorm"
)

// TokenBlacklistModel 令牌黑名单数据模型
type TokenBlacklistModel struct {
	ID        string    `gorm:"primaryKey;type:varchar(36)" json:"id"`
	TokenHash string    `gorm:"uniqueIndex;not null;type:varchar(64)" json:"token_hash"`
	ExpiresAt time.Time `gorm:"index;not null" json:"expires_at"`
	Reason    string    `gorm:"size:255" json:"reason"`
	CreatedAt time.Time `gorm:"autoCreateTime" json:"created_at"`
}

// TableName 指定表名
func (TokenBlacklistModel) TableName() string {
	return "token_blacklist"
}

// TokenBlacklistRepository 令牌黑名单仓储实现
type TokenBlacklistRepository struct {
	db                *gorm.DB
	logger            sharedLogging.Logger
	queryOptimizer    *persistence.PostgreSQL18QueryOptimizer
	returningExecutor *persistence.PostgreSQL18ReturningExecutor
	auditLogger       *persistence.AuditLogger
	tracker           *persistence.DataModificationTracker
}

// NewTokenBlacklistRepository 创建令牌黑名单仓储
func NewTokenBlacklistRepository(db *gorm.DB, logger sharedLogging.Logger) *TokenBlacklistRepository {
	return NewTokenBlacklistRepositoryWithConfig(db, logger, persistence.GetDefaultPostgreSQL18Config())
}

// NewTokenBlacklistRepositoryWithConfig 创建带配置的令牌黑名单仓储
func NewTokenBlacklistRepositoryWithConfig(db *gorm.DB, logger sharedLogging.Logger, config *persistence.PostgreSQL18Config) *TokenBlacklistRepository {
	// Create PostgreSQL 18 components
	queryOptimizer, err := persistence.NewPostgreSQL18QueryOptimizer(db, config)
	if err != nil {
		logger.Warn("Failed to create query optimizer, continuing with basic functionality",
			sharedLogging.NewField("error", err.Error()))
	}

	returningExecutor, err := persistence.NewPostgreSQL18ReturningExecutor(db, config)
	if err != nil {
		logger.Warn("Failed to create returning executor, continuing with basic functionality",
			sharedLogging.NewField("error", err.Error()))
	}

	var auditLogger *persistence.AuditLogger
	var tracker *persistence.DataModificationTracker

	if returningExecutor != nil {
		auditLogger = persistence.NewAuditLogger(returningExecutor, db)
		tracker = persistence.NewDataModificationTracker(returningExecutor, auditLogger)
	}

	return &TokenBlacklistRepository{
		db:                db,
		logger:            logger,
		queryOptimizer:    queryOptimizer,
		returningExecutor: returningExecutor,
		auditLogger:       auditLogger,
		tracker:           tracker,
	}
}

// domainToModel 将领域对象转换为数据模型
func (r *TokenBlacklistRepository) domainToModel(blacklist *domain.TokenBlacklist) *TokenBlacklistModel {
	return &TokenBlacklistModel{
		ID:        generateID(),
		TokenHash: blacklist.TokenHash(),
		ExpiresAt: blacklist.ExpiresAt(),
		Reason:    blacklist.Reason(),
		CreatedAt: time.Now(),
	}
}

// modelToDomain 将数据模型转换为领域对象
func (r *TokenBlacklistRepository) modelToDomain(model *TokenBlacklistModel) (*domain.TokenBlacklist, error) {
	return domain.NewTokenBlacklist(model.TokenHash, model.ExpiresAt, model.Reason)
}

// generateID 生成唯一ID
func generateID() string {
	return fmt.Sprintf("%d", time.Now().UnixNano())
}

// hashToken 计算令牌哈希值
func (r *TokenBlacklistRepository) hashToken(token string) string {
	hash := sha256.Sum256([]byte(token))
	return fmt.Sprintf("%x", hash)
}

// isDuplicateKeyError 检查是否是重复键错误
func isDuplicateKeyError(err error) bool {
	if err == nil {
		return false
	}

	errStr := strings.ToLower(err.Error())
	// 检查常见的重复键错误信息
	return strings.Contains(errStr, "duplicate") ||
		strings.Contains(errStr, "unique constraint") ||
		strings.Contains(errStr, "unique constraint failed") ||
		strings.Contains(errStr, "duplicate key value")
}

// AddToBlacklist 添加令牌到黑名单 (使用 PostgreSQL 18 RETURNING NEW 进行审计)
func (r *TokenBlacklistRepository) AddToBlacklist(ctx context.Context, tokenHash string, expiresAt time.Time, reason string) error {
	// 创建领域对象
	blacklist, err := domain.NewTokenBlacklist(tokenHash, expiresAt, reason)
	if err != nil {
		return shareddomain.NewValidationError(fmt.Sprintf("invalid blacklist data: %v", err))
	}

	// Try to use RETURNING NEW for audit if available
	if r.tracker != nil {
		userContext := map[string]string{
			"user_id":    "system",
			"ip_address": "internal",
			"user_agent": "token_blacklist_service",
		}

		data := map[string]interface{}{
			"id":         generateID(),
			"token_hash": blacklist.TokenHash(),
			"expires_at": blacklist.ExpiresAt(),
			"reason":     blacklist.Reason(),
			"created_at": time.Now(),
		}

		_, err := r.tracker.TrackInsert(ctx, "token_blacklist", data, userContext)
		if err == nil {
			return nil
		}

		// Check if it's a duplicate key error
		if isDuplicateKeyError(err) {
			r.logger.Warn("Attempted to add duplicate token to blacklist",
				sharedLogging.NewField("token_hash", tokenHash),
				sharedLogging.NewField("expires_at", expiresAt.UTC()),
				sharedLogging.NewField("reason", reason),
				sharedLogging.NewField("timestamp", time.Now().UTC()),
			)
			return shareddomain.NewAlreadyExistsError("token already in blacklist")
		}

		// If RETURNING fails, fall back to standard insert
		r.logger.Warn("RETURNING NEW failed, falling back to standard insert",
			sharedLogging.NewField("error", err.Error()))
	}

	// 转换为数据模型
	model := r.domainToModel(blacklist)

	// 保存到数据库
	if err := r.db.WithContext(ctx).Create(model).Error; err != nil {
		// 检查是否是重复键错误
		if isDuplicateKeyError(err) {
			r.logger.Warn("Attempted to add duplicate token to blacklist",
				sharedLogging.NewField("token_hash", tokenHash),
				sharedLogging.NewField("expires_at", expiresAt.UTC()),
				sharedLogging.NewField("reason", reason),
				sharedLogging.NewField("timestamp", time.Now().UTC()),
			)
			return shareddomain.NewAlreadyExistsError("token already in blacklist")
		}

		r.logger.Error("Failed to add token to blacklist",
			sharedLogging.NewField("token_hash", tokenHash),
			sharedLogging.NewField("expires_at", expiresAt.UTC()),
			sharedLogging.NewField("reason", reason),
			sharedLogging.NewField("error", err.Error()),
			sharedLogging.NewField("timestamp", time.Now().UTC()),
		)
		return shareddomain.NewInfrastructureError(fmt.Sprintf("failed to add token to blacklist: %v", err))
	}

	return nil
}

// AddTokenToBlacklist 添加令牌到黑名单（接受完整令牌）
func (r *TokenBlacklistRepository) AddTokenToBlacklist(ctx context.Context, token string, expiresAt time.Time, reason string) error {
	tokenHash := r.hashToken(token)
	return r.AddToBlacklist(ctx, tokenHash, expiresAt, reason)
}

// IsBlacklisted 检查令牌是否在黑名单中 (使用 PostgreSQL 18 跳跃扫描优化)
func (r *TokenBlacklistRepository) IsBlacklisted(ctx context.Context, tokenHash string) (bool, error) {
	// Try to use skip scan optimization if available
	if r.queryOptimizer != nil {
		optimizedQuery, err := r.queryOptimizer.OptimizeORConditions(ctx, "token_blacklist", []string{
			fmt.Sprintf("token_hash = '%s'", tokenHash),
			fmt.Sprintf("expires_at > '%s'", time.Now().Format(time.RFC3339)),
		})
		if err == nil {
			var count int64
			err = r.db.WithContext(ctx).Raw("SELECT COUNT(*) FROM (" + optimizedQuery + ") as optimized_query").Count(&count).Error
			if err == nil {
				return count > 0, nil
			}
			// If optimized query fails, fall back to standard query
			r.logger.Warn("Skip scan optimization failed, falling back to standard query",
				sharedLogging.NewField("error", err.Error()))
		}
	}

	var count int64

	// 查询黑名单中是否存在该令牌哈希，并且未过期
	err := r.db.WithContext(ctx).
		Model(&TokenBlacklistModel{}).
		Where("token_hash = ? AND expires_at > ?", tokenHash, time.Now()).
		Count(&count).Error

	if err != nil {
		r.logger.Error("Failed to check token blacklist status",
			sharedLogging.NewField("token_hash", tokenHash),
			sharedLogging.NewField("error", err.Error()),
			sharedLogging.NewField("timestamp", time.Now().UTC()),
		)
		return false, shareddomain.NewInfrastructureError(fmt.Sprintf("failed to check token blacklist: %v", err))
	}

	return count > 0, nil
}

// IsTokenBlacklisted 检查完整令牌是否在黑名单中
func (r *TokenBlacklistRepository) IsTokenBlacklisted(ctx context.Context, token string) (bool, error) {
	tokenHash := r.hashToken(token)
	return r.IsBlacklisted(ctx, tokenHash)
}

// GetBlacklistEntry 获取黑名单条目详情
func (r *TokenBlacklistRepository) GetBlacklistEntry(ctx context.Context, tokenHash string) (*domain.TokenBlacklist, error) {
	var model TokenBlacklistModel

	err := r.db.WithContext(ctx).
		Where("token_hash = ? AND expires_at > ?", tokenHash, time.Now()).
		First(&model).Error

	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, shareddomain.NewNotFoundError("token not in blacklist")
		}
		return nil, shareddomain.NewInfrastructureError(fmt.Sprintf("failed to get blacklist entry: %v", err))
	}

	return r.modelToDomain(&model)
}

// CleanupExpiredEntries 清理过期的黑名单条目 (使用 PostgreSQL 18 RETURNING OLD 进行审计)
func (r *TokenBlacklistRepository) CleanupExpiredEntries(ctx context.Context) error {
	// Try to use RETURNING OLD for audit if available
	if r.tracker != nil {
		userContext := map[string]string{
			"user_id":    "system",
			"ip_address": "internal",
			"user_agent": "cleanup_service",
		}

		result, err := r.tracker.TrackDelete(ctx, "token_blacklist", "expires_at <= $1", []interface{}{time.Now()}, userContext)
		if err == nil {
			if result.RowsAffected > 0 {
				r.logger.Info("Cleaned up expired blacklist entries with audit",
					sharedLogging.NewField("entries_cleaned", result.RowsAffected),
					sharedLogging.NewField("timestamp", time.Now().UTC()),
				)
			}
			return nil
		}
		// If RETURNING fails, fall back to standard delete
		r.logger.Warn("RETURNING OLD failed, falling back to standard delete",
			sharedLogging.NewField("error", err.Error()))
	}

	// 批量删除过期条目
	result := r.db.WithContext(ctx).
		Where("expires_at <= ?", time.Now()).
		Delete(&TokenBlacklistModel{})

	if result.Error != nil {
		r.logger.Error("Failed to cleanup expired blacklist entries",
			sharedLogging.NewField("error", result.Error.Error()),
			sharedLogging.NewField("timestamp", time.Now().UTC()),
		)
		return shareddomain.NewInfrastructureError(fmt.Sprintf("failed to cleanup expired blacklist entries: %v", result.Error))
	}

	// 记录清理的条目数量（用于监控）
	if result.RowsAffected > 0 {
		r.logger.Info("Cleaned up expired blacklist entries",
			sharedLogging.NewField("entries_cleaned", result.RowsAffected),
			sharedLogging.NewField("timestamp", time.Now().UTC()),
		)
	}

	return nil
}

// CleanupExpiredEntriesBatch 批量清理过期条目（分批处理大量数据）
func (r *TokenBlacklistRepository) CleanupExpiredEntriesBatch(ctx context.Context, batchSize int) error {
	if batchSize <= 0 {
		batchSize = 1000 // 默认批次大小
	}

	for {
		// 分批删除过期条目
		result := r.db.WithContext(ctx).
			Where("expires_at <= ?", time.Now()).
			Limit(batchSize).
			Delete(&TokenBlacklistModel{})

		if result.Error != nil {
			return shareddomain.NewInfrastructureError(fmt.Sprintf("failed to cleanup expired blacklist entries in batch: %v", result.Error))
		}

		// 如果删除的行数少于批次大小，说明已经清理完毕
		if result.RowsAffected < int64(batchSize) {
			break
		}

		// 检查上下文是否被取消
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
			// 继续下一批
		}
	}

	return nil
}

// GetExpiredEntriesCount 获取过期条目数量
func (r *TokenBlacklistRepository) GetExpiredEntriesCount(ctx context.Context) (int64, error) {
	var count int64

	err := r.db.WithContext(ctx).
		Model(&TokenBlacklistModel{}).
		Where("expires_at <= ?", time.Now()).
		Count(&count).Error

	if err != nil {
		return 0, shareddomain.NewInfrastructureError(fmt.Sprintf("failed to count expired blacklist entries: %v", err))
	}

	return count, nil
}
