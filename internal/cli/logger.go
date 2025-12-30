package cli

import (
	"github.com/go-admin-prime/go_admin_prime/config"

	"github.com/cloudwego/hertz/pkg/common/hlog"
	hertzslog "github.com/hertz-contrib/logger/slog"
)

var Logger *hertzslog.Logger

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
