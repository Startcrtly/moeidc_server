package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"moeserver/internal/contexts/auth/application"
	"moeserver/internal/contexts/user/domain"
	sharedDomain "moeserver/shared/domain"
	"moeserver/shared/infrastructure"
	"moeserver/shared/infrastructure/persistence"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// UserRepository 用户仓储实现
type UserRepository struct {
	db                *gorm.DB
	cache             infrastructure.Cache
	queryOptimizer    *persistence.PostgreSQL18QueryOptimizer
	returningExecutor *persistence.PostgreSQL18ReturningExecutor
	auditLogger       *persistence.AuditLogger
	tracker           *persistence.DataModificationTracker
}

// 确保UserRepository实现了domain.UserRepository接口
var _ domain.UserRepository = (*UserRepository)(nil)

// UserModel 用户数据模型
type UserModel struct {
	ID           string `gorm:"primaryKey;type:varchar(36)"`
	Username     string `gorm:"uniqueIndex;type:varchar(50);not null"`
	Email        string `gorm:"uniqueIndex;type:varchar(100);not null"`
	PasswordHash string `gorm:"type:varchar(255);not null"`
	Roles        string `gorm:"type:text"` // JSON字符串存储角色列表
	IsActive     bool   `gorm:"default:true"`
	LastLoginAt  *int64 `gorm:"type:bigint"` // Unix时间戳
	CreatedAt    int64  `gorm:"autoCreateTime:milli"`
	UpdatedAt    int64  `gorm:"autoUpdateTime:milli"`
	Version      int    `gorm:"default:1"`
}

// TableName 指定表名
func (UserModel) TableName() string {
	return "users"
}

// NewUserRepository 创建用户仓储
func NewUserRepository(db *gorm.DB, cache infrastructure.Cache) *UserRepository {
	return NewUserRepositoryWithConfig(db, cache, persistence.GetDefaultPostgreSQL18Config())
}

// NewUserRepositoryWithConfig 创建带配置的用户仓储
func NewUserRepositoryWithConfig(db *gorm.DB, cache infrastructure.Cache, config *persistence.PostgreSQL18Config) *UserRepository {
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

	return &UserRepository{
		db:                db,
		cache:             cache,
		queryOptimizer:    queryOptimizer,
		returningExecutor: returningExecutor,
		auditLogger:       auditLogger,
		tracker:           tracker,
	}
}

// Save 保存用户
func (r *UserRepository) Save(ctx context.Context, user *domain.User) error {
	model := r.domainToModel(user)

	// 提取用户上下文信息用于审计
	userContext := r.extractUserContext(ctx)

	// 检查是否存在
	var existing UserModel
	err := r.db.WithContext(ctx).Where("id = ?", model.ID).First(&existing).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		// 创建新记录 - Use RETURNING NEW for INSERT
		if r.tracker != nil {
			data := map[string]interface{}{
				"id":            model.ID,
				"username":      model.Username,
				"email":         model.Email,
				"password_hash": model.PasswordHash,
				"roles":         model.Roles,
				"is_active":     model.IsActive,
				"last_login_at": model.LastLoginAt,
				"created_at":    model.CreatedAt,
				"updated_at":    model.UpdatedAt,
				"version":       model.Version,
			}

			result, trackErr := r.tracker.TrackInsert(ctx, "users", data, userContext)
			if trackErr != nil {
				// Fall back to standard GORM create
				if createErr := r.db.WithContext(ctx).Create(model).Error; createErr != nil {
					return fmt.Errorf("failed to create user: %w", createErr)
				}
			} else {
				// Log the audit result
				fmt.Printf("User created with audit: %d rows affected\n", result.RowsAffected)
			}
		} else {
			// Standard GORM create
			if createErr := r.db.WithContext(ctx).Create(model).Error; createErr != nil {
				return fmt.Errorf("failed to create user: %w", createErr)
			}
		}
	} else if err != nil {
		return fmt.Errorf("failed to check existing user: %w", err)
	} else {
		// 更新现有记录 - Use RETURNING OLD, NEW for UPDATE
		if r.tracker != nil {
			updates := map[string]interface{}{
				"username":      model.Username,
				"email":         model.Email,
				"password_hash": model.PasswordHash,
				"roles":         model.Roles,
				"is_active":     model.IsActive,
				"last_login_at": model.LastLoginAt,
				"updated_at":    model.UpdatedAt,
				"version":       model.Version,
			}

			result, trackErr := r.tracker.TrackUpdate(ctx, "users", updates, "id = $1", []interface{}{model.ID}, userContext)
			if trackErr != nil {
				// Fall back to standard GORM update
				if updateErr := r.db.WithContext(ctx).Model(&existing).Updates(model).Error; updateErr != nil {
					return fmt.Errorf("failed to update user: %w", updateErr)
				}
			} else {
				// Log the audit result
				fmt.Printf("User updated with audit: %d rows affected\n", result.RowsAffected)
			}
		} else {
			// Standard GORM update
			if updateErr := r.db.WithContext(ctx).Model(&existing).Updates(model).Error; updateErr != nil {
				return fmt.Errorf("failed to update user: %w", updateErr)
			}
		}
	}

	// 清除缓存
	r.clearUserCache(ctx, user.ID())

	return nil
}

// FindByID 根据ID查找用户
func (r *UserRepository) FindByID(ctx context.Context, id string) (*domain.User, error) {
	// 尝试从缓存获取
	if user, err := r.getUserFromCache(ctx, id); err == nil && user != nil {
		return user, nil
	}

	var model UserModel
	err := r.db.WithContext(ctx).Where("id = ?", id).First(&model).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, sharedDomain.NewNotFoundError("user")
	}

	if err != nil {
		return nil, fmt.Errorf("failed to find user by ID: %w", err)
	}

	user, err := r.modelToDomain(&model)
	if err != nil {
		return nil, err
	}

	// 缓存用户数据
	r.cacheUser(ctx, user)

	return user, nil
}

// FindByUsername 根据用户名查找用户
func (r *UserRepository) FindByUsername(ctx context.Context, username string) (*domain.User, error) {
	// 尝试从缓存获取
	if user, err := r.getUserFromCacheByUsername(ctx, username); err == nil && user != nil {
		return user, nil
	}

	var model UserModel
	err := r.db.WithContext(ctx).Where("username = ?", username).First(&model).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, sharedDomain.NewNotFoundError("user")
	}

	if err != nil {
		return nil, fmt.Errorf("failed to find user by username: %w", err)
	}

	user, err := r.modelToDomain(&model)
	if err != nil {
		return nil, err
	}

	// 缓存用户数据
	r.cacheUser(ctx, user)
	r.cacheUserByUsername(ctx, user)

	return user, nil
}

// FindByEmail 根据邮箱查找用户
func (r *UserRepository) FindByEmail(ctx context.Context, email string) (*domain.User, error) {
	// 尝试从缓存获取
	if user, err := r.getUserFromCacheByEmail(ctx, email); err == nil && user != nil {
		return user, nil
	}

	var model UserModel
	err := r.db.WithContext(ctx).Where("email = ?", email).First(&model).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, sharedDomain.NewNotFoundError("user")
	}

	if err != nil {
		return nil, fmt.Errorf("failed to find user by email: %w", err)
	}

	user, err := r.modelToDomain(&model)
	if err != nil {
		return nil, err
	}

	// 缓存用户数据
	r.cacheUser(ctx, user)
	r.cacheUserByEmail(ctx, user)

	return user, nil
}

// Delete 删除用户
func (r *UserRepository) Delete(ctx context.Context, id string) error {
	// 提取用户上下文信息用于审计
	userContext := r.extractUserContext(ctx)

	// 删除用户 - Use RETURNING OLD for DELETE
	if r.tracker != nil {
		result, trackErr := r.tracker.TrackDelete(ctx, "users", "id = $1", []interface{}{id}, userContext)
		if trackErr != nil {
			// Fall back to standard GORM delete
			result := r.db.WithContext(ctx).Delete(&UserModel{}, "id = ?", id)
			if result.Error != nil {
				return fmt.Errorf("failed to delete user: %w", result.Error)
			}
			if result.RowsAffected == 0 {
				return sharedDomain.NewNotFoundError("user")
			}
		} else {
			fmt.Printf("User deleted with audit: %d rows affected\n", result.RowsAffected)
			if result.RowsAffected == 0 {
				return sharedDomain.NewNotFoundError("user")
			}
		}
	} else {
		// Standard GORM delete
		result := r.db.WithContext(ctx).Delete(&UserModel{}, "id = ?", id)
		if result.Error != nil {
			return fmt.Errorf("failed to delete user: %w", result.Error)
		}
		if result.RowsAffected == 0 {
			return sharedDomain.NewNotFoundError("user")
		}
	}

	// 清除缓存
	r.clearUserCache(ctx, id)

	return nil
}

// FindWithPagination 查找所有用户（分页）
func (r *UserRepository) FindWithPagination(ctx context.Context, offset, limit int) ([]*domain.User, error) {
	var models []UserModel
	err := r.db.WithContext(ctx).
		Offset(offset).
		Limit(limit).
		Order("created_at DESC").
		Find(&models).Error

	if err != nil {
		return nil, fmt.Errorf("failed to find users: %w", err)
	}

	users := make([]*domain.User, len(models))
	for i, model := range models {
		user, err := r.modelToDomain(&model)
		if err != nil {
			return nil, fmt.Errorf("failed to convert model to domain: %w", err)
		}
		users[i] = user
	}

	return users, nil
}

// FindAll 查找所有用户
func (r *UserRepository) FindAll(ctx context.Context) ([]*domain.User, error) {
	var models []UserModel
	err := r.db.WithContext(ctx).Find(&models).Error
	if err != nil {
		return nil, fmt.Errorf("failed to find all users: %w", err)
	}

	users := make([]*domain.User, len(models))
	for i, model := range models {
		user, err := r.modelToDomain(&model)
		if err != nil {
			return nil, fmt.Errorf("failed to convert model to domain: %w", err)
		}
		users[i] = user
	}

	return users, nil
}

// Count 统计用户总数
func (r *UserRepository) Count(ctx context.Context) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&UserModel{}).Count(&count).Error
	if err != nil {
		return 0, fmt.Errorf("failed to count users: %w", err)
	}
	return count, nil
}

// Exists 检查用户是否存在
func (r *UserRepository) Exists(ctx context.Context, id string) (bool, error) {
	if id == "" {
		return false, fmt.Errorf("id cannot be empty")
	}

	var count int64
	err := r.db.WithContext(ctx).Model(&UserModel{}).Where("id = ?", id).Count(&count).Error
	if err != nil {
		return false, fmt.Errorf("failed to check user existence: %w", err)
	}

	return count > 0, nil
}

// SaveBatch 批量保存用户
func (r *UserRepository) SaveBatch(ctx context.Context, users []*domain.User) error {
	if len(users) == 0 {
		return nil
	}

	models := make([]*UserModel, len(users))
	for i, user := range users {
		models[i] = r.domainToModel(user)
	}

	// 使用事务批量保存
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, model := range models {
			var existing UserModel
			err := tx.Where("id = ?", model.ID).First(&existing).Error

			if errors.Is(err, gorm.ErrRecordNotFound) {
				// 创建新记录
				if createErr := tx.Create(model).Error; createErr != nil {
					return fmt.Errorf("failed to create user %s: %w", model.ID, createErr)
				}
			} else if err != nil {
				return fmt.Errorf("failed to check existing user %s: %w", model.ID, err)
			} else {
				// 更新现有记录
				if updateErr := tx.Model(&existing).Updates(model).Error; updateErr != nil {
					return fmt.Errorf("failed to update user %s: %w", model.ID, updateErr)
				}
			}
		}
		return nil
	})
}

// DeleteBatch 批量删除用户
func (r *UserRepository) DeleteBatch(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return nil
	}

	result := r.db.WithContext(ctx).Delete(&UserModel{}, "id IN ?", ids)
	if result.Error != nil {
		return fmt.Errorf("failed to delete users: %w", result.Error)
	}

	// 清除缓存
	for _, id := range ids {
		r.clearUserCache(ctx, id)
	}

	return nil
}

// FindByIDs 根据ID列表查找用户
func (r *UserRepository) FindByIDs(ctx context.Context, ids []string) ([]*domain.User, error) {
	if len(ids) == 0 {
		return []*domain.User{}, nil
	}

	var models []UserModel
	err := r.db.WithContext(ctx).Where("id IN ?", ids).Find(&models).Error
	if err != nil {
		return nil, fmt.Errorf("failed to find users by IDs: %w", err)
	}

	users := make([]*domain.User, len(models))
	for i, model := range models {
		user, err := r.modelToDomain(&model)
		if err != nil {
			return nil, fmt.Errorf("failed to convert model to domain: %w", err)
		}
		users[i] = user
	}

	return users, nil
}

// FindBySpecification 根据规约查找用户
func (r *UserRepository) FindBySpecification(ctx context.Context, spec sharedDomain.Specification[*domain.User]) ([]*domain.User, error) {
	// 获取所有用户，然后应用规约过滤
	// 注意：这是一个简单实现，在生产环境中应该将规约转换为SQL查询以提高性能
	allUsers, err := r.FindAll(ctx)
	if err != nil {
		return nil, err
	}

	var result []*domain.User
	for _, user := range allUsers {
		if spec.IsSatisfiedBy(user) {
			result = append(result, user)
		}
	}

	return result, nil
}

// CountBySpecification 根据规约统计用户数量
func (r *UserRepository) CountBySpecification(ctx context.Context, spec sharedDomain.Specification[*domain.User]) (int64, error) {
	// 获取所有用户，然后应用规约过滤并计数
	// 注意：这是一个简单实现，在生产环境中应该将规约转换为SQL查询以提高性能
	allUsers, err := r.FindAll(ctx)
	if err != nil {
		return 0, err
	}

	var count int64
	for _, user := range allUsers {
		if spec.IsSatisfiedBy(user) {
			count++
		}
	}

	return count, nil
}

// domainToModel 将领域对象转换为数据模型
func (r *UserRepository) domainToModel(user *domain.User) *UserModel {
	model := &UserModel{
		ID:           user.ID(),
		Username:     user.Username().Value(),
		Email:        user.Email().Value(),
		PasswordHash: user.PasswordHash().HashedValue(),
		IsActive:     user.IsActive(),
		Version:      user.Version(),
	}

	// 转换角色列表为JSON字符串
	if roles := user.Roles(); len(roles) > 0 {
		rolesJSON, err := json.Marshal(roles)
		if err != nil {
			// 如果序列化失败，记录错误并使用简单格式
			fmt.Printf("Warning: failed to marshal roles for user %s: %v\n", user.ID(), err)
			rolesJSON = []byte(`["User (普通用户)"]`)
		}
		model.Roles = string(rolesJSON)
	} else {
		model.Roles = `[]`
	}

	// 转换最后登录时间
	if lastLogin := user.LastLoginAt(); lastLogin != nil {
		timestamp := lastLogin.UnixMilli()
		model.LastLoginAt = &timestamp
	}

	// 设置时间戳
	model.CreatedAt = user.CreatedAt().UnixMilli()
	model.UpdatedAt = user.UpdatedAt().UnixMilli()

	return model
}

// modelToDomain 将数据模型转换为领域对象
func (r *UserRepository) modelToDomain(model *UserModel) (*domain.User, error) {
	// 创建用户名值对象
	username, err := sharedDomain.NewUsername(model.Username)
	if err != nil {
		return nil, fmt.Errorf("invalid username in database: %w", err)
	}

	// 创建邮箱值对象
	email, err := sharedDomain.NewEmail(model.Email)
	if err != nil {
		return nil, fmt.Errorf("invalid email in database: %w", err)
	}

	// 创建密码值对象
	password, err := sharedDomain.NewPassword(model.PasswordHash)
	if err != nil {
		return nil, fmt.Errorf("invalid password hash in database: %w", err)
	}

	// 解析角色列表
	roles := []string{"User (普通用户)"} // 修改默认角色名称与RBAC系统保持一致
	if model.Roles != "" && model.Roles != "[]" {
		// 使用标准JSON解析方法
		var parsedRoles []string
		if err := json.Unmarshal([]byte(model.Roles), &parsedRoles); err != nil {
			// 如果JSON解析失败，记录错误并使用默认角色
			fmt.Printf("Warning: failed to parse roles JSON for user %s: %v\n", model.ID, err)
		} else {
			roles = parsedRoles
		}
	}

	// 转换最后登录时间
	var lastLoginAt *time.Time
	if model.LastLoginAt != nil {
		t := time.UnixMilli(*model.LastLoginAt)
		lastLoginAt = &t
	}

	// 使用ReconstructUser重建用户对象
	user := domain.ReconstructUser(
		model.ID,
		username,
		email,
		password,
		roles,
		model.IsActive,
		lastLoginAt,
	)

	// 设置时间戳和版本
	user.SetCreatedAt(time.UnixMilli(model.CreatedAt))
	user.SetUpdatedAt(time.UnixMilli(model.UpdatedAt))
	user.SetVersion(model.Version)

	return user, nil
}

// 缓存相关方法

// cacheUser 缓存用户数据
func (r *UserRepository) cacheUser(ctx context.Context, user *domain.User) {
	if r.cache == nil {
		return
	}

	key := fmt.Sprintf("user:id:%s", user.ID())
	_ = r.cache.Set(ctx, key, user, 30*time.Minute)
}

// cacheUserByUsername 按用户名缓存用户数据
func (r *UserRepository) cacheUserByUsername(ctx context.Context, user *domain.User) {
	if r.cache == nil {
		return
	}

	key := fmt.Sprintf("user:username:%s", user.Username().Value())
	_ = r.cache.Set(ctx, key, user, 30*time.Minute)
}

// cacheUserByEmail 按邮箱缓存用户数据
func (r *UserRepository) cacheUserByEmail(ctx context.Context, user *domain.User) {
	if r.cache == nil {
		return
	}

	key := fmt.Sprintf("user:email:%s", user.Email().Value())
	_ = r.cache.Set(ctx, key, user, 30*time.Minute)
}

// getUserFromCache 从缓存获取用户数据
func (r *UserRepository) getUserFromCache(ctx context.Context, id string) (*domain.User, error) {
	if r.cache == nil {
		return nil, fmt.Errorf("cache not available")
	}

	key := fmt.Sprintf("user:id:%s", id)
	cached, err := r.cache.Get(ctx, key)
	if err != nil {
		return nil, err
	}

	if user, ok := cached.(*domain.User); ok {
		return user, nil
	}

	return nil, fmt.Errorf("cached data is not a user")
}

// getUserFromCacheByUsername 从缓存按用户名获取用户数据
func (r *UserRepository) getUserFromCacheByUsername(ctx context.Context, username string) (*domain.User, error) {
	if r.cache == nil {
		return nil, fmt.Errorf("cache not available")
	}

	key := fmt.Sprintf("user:username:%s", username)
	cached, err := r.cache.Get(ctx, key)
	if err != nil {
		return nil, err
	}

	if user, ok := cached.(*domain.User); ok {
		return user, nil
	}

	return nil, fmt.Errorf("cached data is not a user")
}

// getUserFromCacheByEmail 从缓存按邮箱获取用户数据
func (r *UserRepository) getUserFromCacheByEmail(ctx context.Context, email string) (*domain.User, error) {
	if r.cache == nil {
		return nil, fmt.Errorf("cache not available")
	}

	key := fmt.Sprintf("user:email:%s", email)
	cached, err := r.cache.Get(ctx, key)
	if err != nil {
		return nil, err
	}

	if user, ok := cached.(*domain.User); ok {
		return user, nil
	}

	return nil, fmt.Errorf("cached data is not a user")
}

// clearUserCache 清除用户缓存
func (r *UserRepository) clearUserCache(ctx context.Context, id string) {
	if r.cache == nil {
		return
	}

	// 清除ID缓存
	idKey := fmt.Sprintf("user:id:%s", id)
	_ = r.cache.Delete(ctx, idKey)

	// 由于我们不知道用户名和邮箱，我们需要先获取用户信息来清除相关缓存
	// 这里可以考虑使用缓存模式匹配来清除相关缓存
	pattern := "user:*"
	if keys, err := r.cache.Keys(ctx, pattern); err == nil {
		for _, key := range keys {
			if cached, err := r.cache.Get(ctx, key); err == nil {
				if user, ok := cached.(*domain.User); ok && user.ID() == id {
					_ = r.cache.Delete(ctx, key)
				}
			}
		}
	}
}

// ============================================================================
// 辅助方法
// ============================================================================

// extractUserContext 从上下文中提取用户信息用于审计
func (r *UserRepository) extractUserContext(ctx context.Context) map[string]string {
	userContext := map[string]string{
		"user_id":    "system",
		"ip_address": "127.0.0.1",
		"user_agent": "system",
	}

	// 尝试从上下文中提取Gin上下文
	if ginCtx, ok := ctx.Value("gin_context").(*gin.Context); ok {
		// 提取用户ID
		if userID := application.GetCurrentUserID(ginCtx); userID != "" {
			userContext["user_id"] = userID
		}

		// 提取客户端信息
		clientInfo := application.ExtractClientInfo(ginCtx)
		if clientInfo.IPAddress != "" {
			userContext["ip_address"] = clientInfo.IPAddress
		}
		if clientInfo.UserAgent != "" {
			userContext["user_agent"] = clientInfo.UserAgent
		}
	}

	// 尝试从标准上下文值中提取
	if userID := ctx.Value("user_id"); userID != nil {
		if userIDStr, ok := userID.(string); ok && userIDStr != "" {
			userContext["user_id"] = userIDStr
		}
	}

	if clientIP := ctx.Value("client_ip"); clientIP != nil {
		if clientIPStr, ok := clientIP.(string); ok && clientIPStr != "" {
			userContext["ip_address"] = clientIPStr
		}
	}

	if userAgent := ctx.Value("user_agent"); userAgent != nil {
		if userAgentStr, ok := userAgent.(string); ok && userAgentStr != "" {
			userContext["user_agent"] = userAgentStr
		}
	}

	return userContext
}
