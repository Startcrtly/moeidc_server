package persistence

import (
	"context"
	"fmt"
	"strings"
)

// ValidatePostgreSQL18Version 验证PostgreSQL版本是否为18
func ValidatePostgreSQL18Version(ctx context.Context, db PostgreSQL18Database) error {
	// 获取EnhancedGormDatabase实例
	gormDB, ok := db.(*EnhancedGormDatabase)
	if !ok {
		return fmt.Errorf("database is not an EnhancedGormDatabase instance")
	}

	sqlDB, err := gormDB.DB().DB()
	if err != nil {
		return fmt.Errorf("failed to get underlying sql.DB: %w", err)
	}

	// 获取PostgreSQL版本
	var version string
	err = sqlDB.QueryRowContext(ctx, "SELECT version()").Scan(&version)
	if err != nil {
		return fmt.Errorf("failed to get PostgreSQL version: %w", err)
	}

	// 检查是否为PostgreSQL 18
	if !strings.Contains(version, "PostgreSQL 18") {
		return NewPostgreSQL18Error(
			"unsupported_version",
			fmt.Sprintf("PostgreSQL 18 is required, but found: %s", version),
			"version_validation",
			"Please upgrade to PostgreSQL 18",
		)
	}

	return nil
}

// MustBePostgreSQL18 强制要求PostgreSQL 18，如果不是则panic
func MustBePostgreSQL18(ctx context.Context, db PostgreSQL18Database) {
	if err := ValidatePostgreSQL18Version(ctx, db); err != nil {
		panic(fmt.Sprintf("PostgreSQL 18 validation failed: %v", err))
	}
}
