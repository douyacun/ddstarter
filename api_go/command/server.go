package command

import (
	"errors"
	"net/http"
	"time"

	"ddstarter/api_go/config"
	"ddstarter/api_go/internal"
	"ddstarter/api_go/internal/cli"

	"github.com/spf13/cobra"
)

// ServerCmd 启动同端口的 RPC 服务和专用 HTTP 路由。
var ServerCmd = &cobra.Command{
	Use:   "server",
	Short: "http server",
	RunE:  StartServer,
}

// StartServer 在监听前检查表结构与令牌，任一初始化失败即停止。
func StartServer(cmd *cobra.Command, args []string) error {
	if !cli.CfDb.Migrator().HasTable("admin_user") {
		return errors.New("未检测到 admin_user 表，请检查数据库连接和权限，空库请先执行 init_db")
	}
	if cli.CfDb.Migrator().HasColumn("admin_menu_resource", "method") {
		return errors.New("请先核对权限并执行 scripts/20261218_02_菜单资源改用RPC.sql")
	}
	if !cli.CfDb.Migrator().HasColumn("admin_menu_resource", "permission") {
		return errors.New("请先执行 migrate_permissions 和 audit_permissions")
	}
	for _, table := range []string{"admin_session", "admin_audit", "admin_option"} {
		if !cli.CfDb.Migrator().HasTable(table) {
			return errors.New("后台管理表缺失，请核对并执行 scripts/20261218_后台会话审计和运营管理.sql")
		}
	}

	srv := &http.Server{Addr: config.App.ServerAddr, Handler: internal.NewHandler(), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 90 * time.Second}
	srv.Protocols = new(http.Protocols)
	srv.Protocols.SetHTTP1(true)
	srv.Protocols.SetUnencryptedHTTP2(true)
	return srv.ListenAndServe()
}
