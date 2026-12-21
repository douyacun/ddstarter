package command

import (
	"context"
	"fmt"
	"time"

	"ddstarter/api_go/config"
	"ddstarter/api_go/internal/cli"

	"github.com/spf13/cobra"
)

// Before 按子命令检查依赖，配置无效时不连接数据库。
func Before(cmd *cobra.Command) error {
	path, err := cmd.Flags().GetString("config")
	if err != nil {
		return err
	}
	if err = config.LoadConfig(path); err != nil {
		return err
	}
	server := cmd == ServerCmd
	if server {
		if err = config.App.EnsureLocalJWTKey(); err != nil {
			return err
		}
	}
	if err = config.App.Validate(server); err != nil {
		return err
	}
	cli.NewLogger()
	cli.CfDb, err = cli.NewDbClient(config.App.CfMysql)
	if err != nil {
		return fmt.Errorf("连接 MySQL 失败: %w", err)
	}
	if server {
		cli.RedisClient = cli.NewRedisClient(config.App.Redis)
		ctx, cancel := context.WithTimeout(cmd.Context(), 5*time.Second)
		defer cancel()
		if err := cli.RedisClient.Ping(ctx).Err(); err != nil {
			return fmt.Errorf("连接 Redis 失败: %w", err)
		}
	}
	return nil
}
