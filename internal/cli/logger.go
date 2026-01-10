package cli

import (
	"context"
	"github.com/cloudwego/hertz/pkg/common/hlog"
	"github.com/go-admin-prime/go_admin_prime/config"
	hertzslog "github.com/hertz-contrib/logger/slog"
	"io"
)

var Logger ILogger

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
