// Package db 初始化 MySQL / Redis 连接。
// 本包只负责连接和连通性检查，不执行数据库结构同步或初始化数据写入。
package db

import (
	"context"
	"fmt"
	"time"

	"github.com/go-redis/redis/v8"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// NewMySQL 创建 GORM 连接，连接池参数按 B2B 后台常规负载设定。
func NewMySQL(dsn string) (*gorm.DB, error) {
	gormCfg := &gorm.Config{
		Logger:                 logger.Default.LogMode(logger.Warn),
		SkipDefaultTransaction: true,
		// MySQL limits prepared statements globally across all connections.
		// An application-wide cache can exhaust that shared limit over time,
		// especially during query-heavy batch imports.
		PrepareStmt: false,
	}
	gdb, err := gorm.Open(mysql.Open(dsn), gormCfg)
	if err != nil {
		return nil, fmt.Errorf("gorm open: %w", err)
	}
	sqlDB, err := gdb.DB()
	if err != nil {
		return nil, fmt.Errorf("sql db: %w", err)
	}
	sqlDB.SetMaxOpenConns(50)
	sqlDB.SetMaxIdleConns(10)
	sqlDB.SetConnMaxLifetime(30 * time.Minute)

	// gorm.Open 只初始化驱动，不一定会立即建立网络连接。启动时主动 Ping，
	// 否则数据库不可用会拖到第一次请求才暴露出来。
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := sqlDB.PingContext(ctx); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("mysql ping: %w", err)
	}
	return gdb, nil
}

// NewRedis 创建单节点 Redis 客户端。
func NewRedis(addr, password string, db int) (*redis.Client, error) {
	cli := redis.NewClient(&redis.Options{
		Addr:         addr,
		Password:     password,
		DB:           db,
		MinIdleConns: 4,
	})
	// 启动期试连一次，失败立即返回错误
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := cli.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("redis ping: %w", err)
	}
	return cli, nil
}
