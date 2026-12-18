package cli

import (
	"log/slog"
	"os"

	"ddstarter/api_go/config"
)

// NewLogger 统一系统服务与数据库的日志级别。
func NewLogger() {
	var level slog.Level
	_ = level.UnmarshalText([]byte(config.App.Log.Level))
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level})))
}
