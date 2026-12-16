package cli

import (
	"context"
	"io"

	"ddstarter/api_go/config"

	"github.com/cloudwego/hertz/pkg/common/hlog"
	hertzslog "github.com/hertz-contrib/logger/slog"
)

// Logger 供命令和业务代码共享，必须在数据库连接前初始化。
var Logger ILogger

// ILogger 定义带请求上下文的日志能力，不向消息传入凭据或完整请求。
type ILogger interface {
	Tracef(format string, v ...any)
	Debugf(format string, v ...any)
	Infof(format string, v ...any)
	Noticef(format string, v ...any)
	Warnf(format string, v ...any)
	Errorf(format string, v ...any)
	Fatalf(format string, v ...any)
	CtxTracef(ctx context.Context, format string, v ...any)
	CtxDebugf(ctx context.Context, format string, v ...any)
	CtxInfof(ctx context.Context, format string, v ...any)
	CtxNoticef(ctx context.Context, format string, v ...any)
	CtxWarnf(ctx context.Context, format string, v ...any)
	CtxErrorf(ctx context.Context, format string, v ...any)
	CtxFatalf(ctx context.Context, format string, v ...any)
	SetLevel(level hlog.Level)
	SetOutput(writer io.Writer)
}

// NewLogger 根据已加载配置初始化进程日志器。
func NewLogger() {
	Logger = hertzslog.NewLogger()
	switch config.App.Log.Level {
	case "debug":
		Logger.SetLevel(hlog.LevelDebug)
	case "info":
		Logger.SetLevel(hlog.LevelInfo)
	case "error":
		Logger.SetLevel(hlog.LevelError)
	}
}
