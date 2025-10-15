package persistence

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"moeserver/internal/domain"

	"gorm.io/gorm"
)

// UserRepository 用户仓储实现
type UserRepository struct {
	db *gorm.DB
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
func NewUserRepository(db *gorm.DB) *UserRepository {
	return &UserRepository{
		db: db,
	}
}

// Save 保存用户
func (r *UserRepository) Save(ctx context.Context, user *domain.User) error {
	model := r.domainToModel(user)

	// 检查是否存在
	var existing UserModel
	err := r.db.WithContext(ctx).Where("id = ?", model.ID).First(&existing).Error

	if err == gorm.ErrRecordNotFound {
		// 创建新记录
		if createErr := r.db.WithContext(ctx).Create(model).Error; createErr != nil {
			return fmt.Errorf("failed to create user: %w", createErr)
		}
	} else if err != nil {
		return fmt.Errorf("failed to check existing user: %w", err)
	} else {
		// 更新现有记录
		if updateErr := r.db.WithContext(ctx).Model(&existing).Updates(model).Error; updateErr != nil {
			return fmt.Errorf("failed to update user: %w", updateErr)
		}
	}

	return nil
}

// FindByID 根据ID查找用户
func (r *UserRepository) FindByID(ctx context.Context, id string) (*domain.User, error) {
	var model UserModel
	err := r.db.WithContext(ctx).Where("id = ?", id).First(&model).Error

	if err == gorm.ErrRecordNotFound {
		return nil, domain.NewNotFoundError("user")
	}

	if err != nil {
		return nil, fmt.Errorf("failed to find user by ID: %w", err)
	}

	return r.modelToDomain(&model)
}

// FindByUsername 根据用户名查找用户
func (r *UserRepository) FindByUsername(ctx context.Context, username string) (*domain.User, error) {
	var model UserModel
	err := r.db.WithContext(ctx).Where("username = ?", username).First(&model).Error

	if err == gorm.ErrRecordNotFound {
		return nil, domain.NewNotFoundError("user")
	}

	if err != nil {
		return nil, fmt.Errorf("failed to find user by username: %w", err)
	}

	return r.modelToDomain(&model)
}

// FindByEmail 根据邮箱查找用户
func (r *UserRepository) FindByEmail(ctx context.Context, email string) (*domain.User, error) {
	var model UserModel
	err := r.db.WithContext(ctx).Where("email = ?", email).First(&model).Error

	if err == gorm.ErrRecordNotFound {
		return nil, domain.NewNotFoundError("user")
	}

	if err != nil {
		return nil, fmt.Errorf("failed to find user by email: %w", err)
	}

	return r.modelToDomain(&model)
}

// Delete 删除用户
func (r *UserRepository) Delete(ctx context.Context, id string) error {
	result := r.db.WithContext(ctx).Delete(&UserModel{}, "id = ?", id)

	if result.Error != nil {
		return fmt.Errorf("failed to delete user: %w", result.Error)
	}

	if result.RowsAffected == 0 {
		return domain.NewNotFoundError("user")
	}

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

// Count 统计用户总数
func (r *UserRepository) Count(ctx context.Context) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&UserModel{}).Count(&count).Error
	if err != nil {
		return 0, fmt.Errorf("failed to count users: %w", err)
	}
	return count, nil
}

// domainToModel 将领域对象转换为数据模型
func (r *UserRepository) domainToModel(user *domain.User) *UserModel {
	model := &UserModel{
		ID:           user.ID(),
		Username:     user.Username(),
		Email:        user.Email().Value(),
		PasswordHash: user.PasswordHash(),
		IsActive:     user.IsActive(),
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

	return model
}

// modelToDomain 将数据模型转换为领域对象
func (r *UserRepository) modelToDomain(model *UserModel) (*domain.User, error) {
	// 创建邮箱值对象
	email, err := domain.NewEmail(model.Email)
	if err != nil {
		return nil, fmt.Errorf("invalid email in database: %w", err)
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
	return domain.ReconstructUser(
		model.ID,
		model.Username,
		email,
		model.PasswordHash,
		roles,
		model.IsActive,
		lastLoginAt,
	), nil
}

// 实现Repository[*User]接口的其他方法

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

// FindBySpecification 根据规格查找用户
func (r *UserRepository) FindBySpecification(ctx context.Context, spec domain.Specification[*domain.User]) ([]*domain.User, error) {
	if spec == nil {
		return r.FindAll(ctx)
	}

	// 获取SQL WHERE子句
	whereClause, args := spec.ToSQLWhere()
	if whereClause == "" {
		return r.FindAll(ctx)
	}

	var models []UserModel
	err := r.db.WithContext(ctx).Where(whereClause, args...).Find(&models).Error
	if err != nil {
		return nil, fmt.Errorf("failed to find users by specification: %w", err)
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

// FindOneBySpecification 根据规格查找单个用户
func (r *UserRepository) FindOneBySpecification(ctx context.Context, spec domain.Specification[*domain.User]) (*domain.User, error) {
	users, err := r.FindBySpecification(ctx, spec)
	if err != nil {
		return nil, err
	}

	if len(users) == 0 {
		return nil, domain.NewNotFoundError("user")
	}

	if len(users) > 1 {
		return nil, fmt.Errorf("multiple users found, expected one")
	}

	return users[0], nil
}

// CountBySpecification 根据规格统计用户数量
func (r *UserRepository) CountBySpecification(ctx context.Context, spec domain.Specification[*domain.User]) (int64, error) {
	if spec == nil {
		return r.Count(ctx)
	}

	// 获取SQL WHERE子句
	whereClause, args := spec.ToSQLWhere()
	if whereClause == "" {
		return r.Count(ctx)
	}

	var count int64
	err := r.db.WithContext(ctx).Model(&UserModel{}).Where(whereClause, args...).Count(&count).Error
	if err != nil {
		return 0, fmt.Errorf("failed to count users by specification: %w", err)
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

// DeleteBySpecification 根据规格删除用户
func (r *UserRepository) DeleteBySpecification(ctx context.Context, spec domain.Specification[*domain.User]) error {
	if spec == nil {
		return fmt.Errorf("specification cannot be nil")
	}

	// 获取SQL WHERE子句
	whereClause, args := spec.ToSQLWhere()
	if whereClause == "" {
		return fmt.Errorf("specification must provide SQL WHERE clause")
	}

	result := r.db.WithContext(ctx).Where(whereClause, args...).Delete(&UserModel{})
	if result.Error != nil {
		return fmt.Errorf("failed to delete users by specification: %w", result.Error)
	}

	return nil
}
