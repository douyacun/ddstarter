package command

import (
	"context"

	"github.com/go-admin-prime/go_admin_prime/config"
	"github.com/go-admin-prime/go_admin_prime/internal"
	"github.com/go-admin-prime/go_admin_prime/internal/cli"
	"github.com/go-admin-prime/go_admin_prime/internal/middleware"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/hertz-contrib/logger/accesslog"
	"github.com/hertz-contrib/requestid"
	"github.com/spf13/cobra"
)

var ServerCmd = &cobra.Command{
	Use:   "server",
	Short: "http server",
	Run:   StartServer,
}

func StartServer(cmd *cobra.Command, args []string) {
	h := server.Default(server.WithHostPorts(config.App.ServerAddr))

	// jwt
	middleware.NewJwtMiddleware()
	// casbin
	middleware.InitCasbin()

	//store := cookie.NewStore([]byte("secret"))
	//h.Use(sessions.New("session", store))

	h.Use(
		// 自定义 request id 生成逻辑
		requestid.New(
			requestid.WithGenerator(func(ctx context.Context, c *app.RequestContext) string {
				return "cf_project"
			}),
			// 自定义 request id 响应头键值
			requestid.WithCustomHeaderStrKey("x-trace-id"),
		),
	)

	// 请求日志
	h.Use(accesslog.New(accesslog.WithAccessLogFunc(cli.Logger.CtxInfof)))

	// 跨域配置
	//h.Use(cors.New(cors.Config{
	//	AllowOrigins:     []string{"https://cf_project.com"},
	//	AllowMethods:     []string{"PUT", "PATCH"},
	//	AllowHeaders:     []string{"Origin", "x-trace-id"},
	//	ExposeHeaders:    []string{"Content-Length"},
	//	AllowCredentials: true,
	//	AllowOriginFunc: func(origin string) bool {
	//		return origin == "https://cf_project.com"
	//	},
	//	MaxAge: 12 * time.Hour,
	//}))
	internal.Register(h)
	h.Spin()
}
