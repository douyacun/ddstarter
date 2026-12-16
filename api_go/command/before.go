package command

import (
	"github.com/go-admin-prime/go_admin_prime/config"
	"github.com/go-admin-prime/go_admin_prime/internal/cli"
)

func Before() {
	var err error
	// 加载配置文件
	config.LoadConfig("")

	// 初始化日志
	cli.NewLogger()

	// 初始化数据库连接
	cli.CfDb, err = cli.NewDbClient(config.App.CfMysql)
	if err != nil {
		panic(err)
	}
	// 初始化redis连接
	cli.RedisClient = cli.NewRedisClient(config.App.Redis)
}
