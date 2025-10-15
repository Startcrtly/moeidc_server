package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"moeserver/shared/infrastructure"
	"moeserver/shared/infrastructure/cache"
)

func main() {
	// PostgreSQL配置
	pgConfig := infrastructure.DatabaseConfig{
		Host:            "localhost",
		Port:            5432,
		Database:        "moeserver",
		Username:        "postgres",
		Password:        "password",
		SSLMode:         "disable",
		Timezone:        "Asia/Shanghai",
		MaxOpenConns:    25,
		MaxIdleConns:    5,
		ConnMaxLifetime: 5 * time.Minute,
		ConnMaxIdleTime: 10 * time.Minute,
		LogLevel:        "info",
		SlowThreshold:   200 * time.Millisecond,
	}

	// DragonflyDB配置
	dfConfig := cache.DefaultDragonflyConfig()
	dfConfig.Host = "localhost"
	dfConfig.Port = 6379

	// 创建完整数据库设置
	dbSetup := infrastructure.NewFullDatabaseSetup(pgConfig, dfConfig)

	// 初始化数据库连接
	if err := dbSetup.Initialize(); err != nil {
		log.Fatalf("Failed to initialize database setup: %v", err)
	}
	defer dbSetup.Close()

	ctx := context.Background()

	// 运行PostgreSQL迁移
	fmt.Println("Running PostgreSQL migrations...")
	if err := dbSetup.PostgreSQL.Initializer.Initialize(ctx); err != nil {
		log.Fatalf("PostgreSQL migration failed: %v", err)
	}

	// 运行DragonflyDB迁移
	fmt.Println("Running DragonflyDB migrations...")
	if err := dbSetup.Dragonfly.MigrationManager.Migrate(ctx); err != nil {
		log.Fatalf("DragonflyDB migration failed: %v", err)
	}

	// 打印迁移状态
	fmt.Println("\n=== PostgreSQL Migration Status ===")
	if err := dbSetup.PostgreSQL.Initializer.PrintMigrationStatus(ctx); err != nil {
		log.Printf("Failed to print PostgreSQL migration status: %v", err)
	}

	fmt.Println("\n=== DragonflyDB Migration Status ===")
	status, err := dbSetup.Dragonfly.MigrationManager.GetMigrationStatus(ctx)
	if err != nil {
		log.Printf("Failed to get DragonflyDB migration status: %v", err)
	} else {
		fmt.Printf("Total migrations: %d\n", status["total_migrations"])
		fmt.Printf("Applied: %d\n", status["applied_count"])
		fmt.Printf("Pending: %d\n", status["pending_count"])
	}

	// 测试数据库连接
	fmt.Println("\n=== Database Health Check ===")
	
	// PostgreSQL健康检查
	if err := dbSetup.PostgreSQL.Manager.HealthCheck(); err != nil {
		log.Printf("PostgreSQL health check failed: %v", err)
	} else {
		fmt.Println("PostgreSQL: OK")
	}

	// DragonflyDB健康检查
	if err := dbSetup.Dragonfly.Client.HealthCheck(); err != nil {
		log.Printf("DragonflyDB health check failed: %v", err)
	} else {
		fmt.Println("DragonflyDB: OK")
	}

	fmt.Println("\nDatabase migration example completed successfully!")
}