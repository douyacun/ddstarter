package cli

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"gorm.io/gorm/logger"
)

// CustomLogger 是自定义的 Logger 结构体
type CustomLogger struct {
	logger.Config
}

// NewCustomLogger 构造参数脱敏的 GORM 日志器，超过一秒的查询标记为慢查询。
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
	slog.InfoContext(ctx, fmt.Sprintf(msg, data...))
}

// Warn 打印 warning 级别日志
func (c *CustomLogger) Warn(ctx context.Context, msg string, data ...interface{}) {
	slog.WarnContext(ctx, fmt.Sprintf(msg, data...))
}

// Error 打印 error 级别日志
func (c *CustomLogger) Error(ctx context.Context, msg string, data ...interface{}) {
	slog.ErrorContext(ctx, fmt.Sprintf(msg, data...))
}

// Trace 打印 trace 级别日志
func (c *CustomLogger) Trace(ctx context.Context, begin time.Time, fc func() (string, int64), err error) {
	if c.LogLevel <= 0 {
		return
	}

	elapsed := time.Since(begin)
	switch {
	case err != nil && c.LogLevel >= logger.Error:
		// MySQL 的唯一键错误可能包含登录名，保留错误类型及参数化语句。
		sql, rows := fc()
		kind := fmt.Sprintf("%T", err)
		if rows == -1 {
			slog.ErrorContext(ctx, fmt.Sprintf("%s [%.3fms] [rows:%v] %s\n", kind, float64(elapsed.Nanoseconds())/1e6, "-", sql))
		} else {
			slog.ErrorContext(ctx, fmt.Sprintf("%s [%.3fms] [rows:%v] %s\n", kind, float64(elapsed.Nanoseconds())/1e6, rows, sql))
		}
	case elapsed > c.SlowThreshold && c.SlowThreshold != 0 && c.LogLevel >= logger.Warn:
		sql, rows := fc()
		slowLog := fmt.Sprintf("SLOW SQL >= %v", c.SlowThreshold)
		if rows == -1 {
			slog.WarnContext(ctx, fmt.Sprintf("%s [%.3fms] [rows:%v] %s\n", slowLog, float64(elapsed.Nanoseconds())/1e6, "-", sql))
		} else {
			slog.WarnContext(ctx, fmt.Sprintf("%s [%.3fms] [rows:%v] %s\n", slowLog, float64(elapsed.Nanoseconds())/1e6, rows, sql))
		}
	case c.LogLevel >= logger.Info:
		sql, rows := fc()
		if rows == -1 {
			slog.InfoContext(ctx, fmt.Sprintf("[%.3fms] [rows:%v] %s\n", float64(elapsed.Nanoseconds())/1e6, "-", sql))
		} else {
			slog.InfoContext(ctx, fmt.Sprintf("[%.3fms] [rows:%v] %s\n", float64(elapsed.Nanoseconds())/1e6, rows, sql))
		}
	}
}

// ParamsFilter 保留参数化 SQL，防止日志展开密码摘要和账号资料。
func (*CustomLogger) ParamsFilter(_ context.Context, sql string, _ ...interface{}) (string, []interface{}) {
	return sql, nil
}
