package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"moeserver/shared/infrastructure"
)

func main() {
	var (
		action    = flag.String("action", "migrate", "Action to perform: migrate, status, validate, force")
		context   = flag.String("context", "", "Specific context to migrate: auth, user, rbac")
		migration = flag.String("migration", "", "Specific migration ID for force action")
		host      = flag.String("host", "localhost", "Database host")
		port      = flag.Int("port", 5432, "Database port")
		database  = flag.String("database", "moeserver", "Database name")
		username  = flag.String("username", "postgres", "Database username")
		password  = flag.String("password", "password", "Database password")
		sslmode   = flag.String("sslmode", "disable", "SSL mode")
		timeout   = flag.Duration("timeout", 5*time.Minute, "Migration timeout")
	)
	flag.Parse()

	// 创建数据库配置
	dbConfig := infrastructure.DatabaseConfig{
		Host:            *host,
		Port:            *port,
		Database:        *database,
		Username:        *username,
		Password:        *password,
		SSLMode:         *sslmode,
		Timezone:        "Asia/Shanghai",
		MaxOpenConns:    25,
		MaxIdleConns:    5,
		ConnMaxLifetime: 5 * time.Minute,
		ConnMaxIdleTime: 10 * time.Minute,
		LogLevel:        "info",
		SlowThreshold:   200 * time.Millisecond,
	}

	// 创建迁移配置
	migrationConfig := infrastructure.MigrationConfig{
		AutoMigrate:      true,
		Timeout:          *timeout,
		EnableValidation: true,
		Contexts:         []string{"auth", "user", "rbac"},
	}

	// 如果指定了特定上下文，只迁移该上下文
	if *context != "" {
		migrationConfig.Contexts = []string{*context}
	}

	// 创建数据库设置
	dbSetup := infrastructure.NewDatabaseSetup(dbConfig, migrationConfig)
	if err := dbSetup.Initialize(); err != nil {
		log.Fatalf("Failed to initialize database setup: %v", err)
	}
	defer dbSetup.Close()

	// 创建上下文
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	// 执行指定的操作
	switch *action {
	case "migrate":
		if err := runMigrations(ctx, dbSetup.Initializer); err != nil {
			log.Fatalf("Migration failed: %v", err)
		}
		fmt.Println("Migration completed successfully")

	case "status":
		if err := printMigrationStatus(ctx, dbSetup.Initializer); err != nil {
			log.Fatalf("Failed to get migration status: %v", err)
		}

	case "validate":
		if err := validateSchema(ctx, dbSetup.Initializer); err != nil {
			log.Fatalf("Schema validation failed: %v", err)
		}
		fmt.Println("Schema validation passed")

	case "force":
		if *migration == "" {
			log.Fatal("Migration ID is required for force action")
		}
		if err := forceMigration(ctx, dbSetup.Initializer, *migration); err != nil {
			log.Fatalf("Force migration failed: %v", err)
		}

	default:
		fmt.Printf("Unknown action: %s\n", *action)
		fmt.Println("Available actions: migrate, status, validate, force")
		os.Exit(1)
	}
}

// runMigrations 运行迁移
func runMigrations(ctx context.Context, initializer *infrastructure.MigrationInitializer) error {
	fmt.Println("Starting database migrations...")
	
	if err := initializer.Initialize(ctx); err != nil {
		return fmt.Errorf("migration initialization failed: %w", err)
	}

	return nil
}

// printMigrationStatus 打印迁移状态
func printMigrationStatus(ctx context.Context, initializer *infrastructure.MigrationInitializer) error {
	return initializer.PrintMigrationStatus(ctx)
}

// validateSchema 验证数据库架构
func validateSchema(ctx context.Context, initializer *infrastructure.MigrationInitializer) error {
	status, err := initializer.GetMigrationStatus(ctx)
	if err != nil {
		return err
	}

	pendingCount := status["pending_count"].(int)
	if pendingCount > 0 {
		return fmt.Errorf("schema validation failed: %d pending migrations found", pendingCount)
	}

	fmt.Println("All migrations are up to date")
	return nil
}

// forceMigration 强制运行特定迁移
func forceMigration(ctx context.Context, initializer *infrastructure.MigrationInitializer, migrationID string) error {
	fmt.Printf("Force running migration: %s\n", migrationID)
	
	if err := initializer.ForceRunMigration(ctx, migrationID); err != nil {
		return fmt.Errorf("failed to force run migration: %w", err)
	}

	return nil
}