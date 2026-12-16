package main

import (
	"net/http"
	"os"
	"time"

	"ddstarter/api_go/command"

	"github.com/spf13/cobra"
)

// @title DDStarter API
// @version 1.0
// @description 接口文档

// @license.name Apache 2.0
// @license.url http://www.apache.org/licenses/LICENSE-2.0.html

// @host localhost:8080
// @BasePath /
// @schemes http
func main() {
	// 由镜像直接执行探针，不初始化业务进程、加载模型或争用实例锁。
	if len(os.Args) == 2 && os.Args[1] == "healthcheck" {
		if !probe() {
			os.Exit(1)
		}
		return
	}
	var rootCmd = &cobra.Command{
		Use:          "ddstarter-api",
		SilenceUsage: true,
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			return command.Before(cmd)
		},
	}
	rootCmd.PersistentFlags().String("config", "", "配置文件路径，默认读取 config/config.yml 或 config/config.example.yml")
	rootCmd.AddCommand(command.InitDB, command.GenModel, command.MigratePermissions, command.AuditPermissions)
	rootCmd.AddCommand(command.ResetPassword)
	rootCmd.AddCommand(command.ServerCmd)
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

// probe 仅向容器自身的约定端口查询就绪状态，精简运行镜像无需额外命令行工具。
func probe() bool {
	protocols := new(http.Protocols)
	protocols.SetUnencryptedHTTP2(true)
	c := http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{Protocols: protocols}}
	res, e := c.Get("http://127.0.0.1:8080/readyz")
	if e != nil {
		return false
	}
	defer res.Body.Close()
	return res.StatusCode == http.StatusNoContent
}
