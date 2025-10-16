package persistence

import (
	"context"
	"fmt"

	"gorm.io/gorm"
)

// GormUnitOfWork GORM工作单元实现
type GormUnitOfWork struct {
	*BaseUnitOfWork
	db *gorm.DB
	tx *gorm.DB
}

// NewGormUnitOfWork 创建GORM工作单元
func NewGormUnitOfWork(db *gorm.DB) UnitOfWork {
	return &GormUnitOfWork{
		BaseUnitOfWork: NewBaseUnitOfWork(),
		db:             db,
	}
}

// Begin 开始GORM事务
func (u *GormUnitOfWork) Begin(ctx context.Context) error {
	if err := u.BaseUnitOfWork.Begin(ctx); err != nil {
		return err
	}
	
	tx := u.db.WithContext(ctx).Begin()
	if tx.Error != nil {
		u.BaseUnitOfWork.Rollback(ctx)
		return fmt.Errorf("failed to begin GORM transaction: %w", tx.Error)
	}
	
	u.tx = tx
	return nil
}

// Commit 提交GORM事务
func (u *GormUnitOfWork) Commit(ctx context.Context) error {
	if u.tx != nil {
		if err := u.tx.Commit().Error; err != nil {
			return fmt.Errorf("failed to commit GORM transaction: %w", err)
		}
		u.tx = nil
	}
	
	return u.BaseUnitOfWork.Commit(ctx)
}

// Rollback 回滚GORM事务
func (u *GormUnitOfWork) Rollback(ctx context.Context) error {
	if u.tx != nil {
		if err := u.tx.Rollback().Error; err != nil {
			return fmt.Errorf("failed to rollback GORM transaction: %w", err)
		}
		u.tx = nil
	}
	
	return u.BaseUnitOfWork.Rollback(ctx)
}

// GetDB 获取当前的数据库连接（事务或普通连接）
func (u *GormUnitOfWork) GetDB() *gorm.DB {
	if u.tx != nil {
		return u.tx
	}
	return u.db
}