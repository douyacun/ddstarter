package command

import (
	"errors"
	"net/http"
	"time"

	"ddstarter/api_go/config"
	"ddstarter/api_go/internal"
	"ddstarter/api_go/internal/cli"
	"ddstarter/api_go/internal/middleware"

	"github.com/spf13/cobra"
)

// ServerCmd 启动同端口的 RPC 服务和旧 HTTP 路由。
var ServerCmd = &cobra.Command{
	Use:   "server",
	Short: "http server",
	RunE:  StartServer,
}

// StartServer 在监听前检查表结构、令牌与授权模式，任一初始化失败即停止。
func StartServer(cmd *cobra.Command, args []string) error {
	// 适配器会自动建策略表，先检查基础表，避免误启动占用尚待初始化的空库。
	if !cli.CfDb.Migrator().HasTable("admin_user") {
		return errors.New("未检测到 admin_user 表，请检查数据库连接和权限，空库请先执行 init_db")
	}
	// jwt
	if !cli.CfDb.Migrator().HasColumn("admin_menu_resource", "permission") {
		return errors.New("请先执行 migrate_permissions 和 audit_permissions")
	}
	middleware.NewJwtMiddleware()
	if err := middleware.InitCasbin(); err != nil {
		return err
	}
	if _, err := middleware.Mode(""); err != nil {
		return err
	}
	srv := &http.Server{Addr: config.App.ServerAddr, Handler: internal.NewHandler(), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 90 * time.Second}
	srv.Protocols = new(http.Protocols)
	srv.Protocols.SetHTTP1(true)
	srv.Protocols.SetUnencryptedHTTP2(true)
	return srv.ListenAndServe()
}
