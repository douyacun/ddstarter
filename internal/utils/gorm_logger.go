package utils

import (
	"context"
	"fmt"
	"time"

	"github.com/go-admin-prime/go_admin_prime/internal/cli"

	"gorm.io/gorm/logger"
)

// CustomLogger 是自定义的 Logger 结构体
type CustomLogger struct {
	logger.Config
}

func NewCustomLogger() *CustomLogger {
	return &CustomLogger{
		Config: logger.Config{
			SlowThreshold:             time.Second,
			LogLevel:                  logger.Info,
			IgnoreRecordNotFoundError: true,
			Colorful:                  true,
		},
	}
}

// LogMode 设置日志级别
func (c *CustomLogger) LogMode(level logger.LogLevel) logger.Interface {
	newlogger := *c
	newlogger.LogLevel = level
	return &newlogger
}

// Info 打印 info 级别日志
func (c *CustomLogger) Info(ctx context.Context, msg string, data ...interface{}) {
	cli.Logger.CtxInfof(ctx, msg, data...)
}

// Warn 打印 warning 级别日志
func (c *CustomLogger) Warn(ctx context.Context, msg string, data ...interface{}) {
	cli.Logger.CtxWarnf(ctx, msg, data...)
}

// Error 打印 error 级别日志
func (c *CustomLogger) Error(ctx context.Context, msg string, data ...interface{}) {
	cli.Logger.CtxErrorf(ctx, msg, data...)
}

// Trace 打印 trace 级别日志
func (c *CustomLogger) Trace(ctx context.Context, begin time.Time, fc func() (string, int64), err error) {
	if c.LogLevel <= 0 {
		return
	}

	elapsed := time.Since(begin)
	switch {
	case err != nil && c.LogLevel >= logger.Error:
		sql, rows := fc()
		if rows == -1 {
			cli.Logger.CtxErrorf(ctx, "%s [%.3fms] [rows:%v] %s\n", err, float64(elapsed.Nanoseconds())/1e6, "-", sql)
		} else {
			cli.Logger.CtxErrorf(ctx, "%s [%.3fms] [rows:%v] %s\n", err, float64(elapsed.Nanoseconds())/1e6, rows, sql)
		}
	case elapsed > c.SlowThreshold && c.SlowThreshold != 0 && c.LogLevel >= logger.Warn:
		sql, rows := fc()
		slowLog := fmt.Sprintf("SLOW SQL >= %v", c.SlowThreshold)
		if rows == -1 {
			cli.Logger.CtxWarnf(ctx, "%s [%.3fms] [rows:%v] %s\n", slowLog, float64(elapsed.Nanoseconds())/1e6, "-", sql)
		} else {
			cli.Logger.CtxWarnf(ctx, "%s [%.3fms] [rows:%v] %s\n", slowLog, float64(elapsed.Nanoseconds())/1e6, rows, sql)
		}
	case c.LogLevel >= logger.Info:
		sql, rows := fc()
		if rows == -1 {
			cli.Logger.CtxInfof(ctx, "[%.3fms] [rows:%v] %s\n", float64(elapsed.Nanoseconds())/1e6, "-", sql)
		} else {
			cli.Logger.CtxInfof(ctx, "[%.3fms] [rows:%v] %s\n", float64(elapsed.Nanoseconds())/1e6, rows, sql)
		}
	}
}
