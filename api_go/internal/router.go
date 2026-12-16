package internal

import (
	"ddstarter/api_go/config"
	"ddstarter/api_go/internal/handler"
	"ddstarter/api_go/internal/middleware"

	"github.com/cloudwego/hertz/pkg/app/server"
)

// Register 注册兼容接口，生产环境不开放调试文档。
func Register(route *server.Hertz) {
	if config.App.Env != "prod" {
		// swagger 核心数据
		route.GET("/swagger/doc.json", handler.SwaggerDoc)
		// scalar 接口文档
		route.GET("/scalar/doc.html", handler.ScalarDoc)
		// Knife4j 接口文档, /Knife4j/doc.html 是入口文件
		Knife4j := route.Group("/Knife4j")
		{
			Knife4j.GET("/swagger/doc.json", handler.SwaggerDoc)
			// 提供 /swagger/doc.json 路由配置，并且指定分组
			Knife4j.GET("/services.json", handler.Knife4jServices)
			// vue3打包出来项目，实际使用建议将 swagger-ui/Knife4j 转至CDN
			Knife4j.Static("/", "./swagger-ui/")
		}
	}

	group := route.Group("/api/v1")
	handler.RegisterREST(group)
	group.GET("/captcha/image", handler.LoginCaptcha)
	registerBusinessRoutes(route.Group("/api/v1", middleware.Auth()))
}
