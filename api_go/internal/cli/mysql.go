// Package cli 为服务及命令提供数据库、缓存和日志连接。
package cli

import (
	"context"
	"net"
	"time"
	_ "time/tzdata" // 精简镜像没有系统时区文件时仍能解析北京时间。

	"ddstarter/api_go/config"

	driver "github.com/go-sql-driver/mysql"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

const (
	// SessionKey 标识上下文中的事务句柄。
	SessionKey = "__session__"
)

// CfDb 是进程级连接池，业务查询应通过 Session 获取事务连接。
var CfDb *gorm.DB

// Begin 开启事务并返回绑定它的新上下文，调用方检查 tx.Error 并负责提交或回滚。
func Begin(ctx context.Context) (context.Context, *gorm.DB) {
	tx := CfDb.WithContext(ctx).Begin()
	ctx = context.WithValue(ctx, SessionKey, tx)
	return ctx, tx
}

// Session 优先复用上下文绑定的事务，事务外返回带取消信号的数据库会话。
func Session(ctx context.Context) *gorm.DB {
	if tx, ok := ctx.Value(SessionKey).(*gorm.DB); ok {
		return tx.WithContext(ctx)
	} else {
		return CfDb.WithContext(ctx)
	}
}

// NewDbClient 使用驱动生成连接串，避免数据库名中的特殊字符改变连接参数。
func NewDbClient(cfg config.Mysql) (*gorm.DB, error) {
	dsn := driver.NewConfig()
	dsn.Net = "tcp"
	dsn.Addr = net.JoinHostPort(cfg.Host, cfg.Port)
	dsn.User, dsn.Passwd, dsn.DBName = cfg.User, cfg.Password, cfg.DbName
	dsn.ParseTime = true
	// DATETIME 本身没有时区，驱动解析与 CURRENT_TIMESTAMP 必须使用同一北京时间。
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		return nil, err
	}
	dsn.Loc = loc
	dsn.Timeout = 5 * time.Second
	dsn.Params = map[string]string{"charset": "utf8mb4", "time_zone": "'+08:00'"}
	return gorm.Open(mysql.Open(dsn.FormatDSN()), &gorm.Config{Logger: NewCustomLogger()})
}
