package internal

import (
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/go-admin-prime/go_admin_prime/config"
	"github.com/go-admin-prime/go_admin_prime/internal/handler"
	"github.com/go-admin-prime/go_admin_prime/internal/middleware"
	// 生成的 docs 路径
	_ "github.com/go-admin-prime/go_admin_prime/docs"
)

func Register(route *server.Hertz) {
	if config.App.Env != "prod" {
		// swagger 核心数据
		route.GET("/swagger/doc.json", handler.SwaggerDoc)
		// swagger 默认文档
		//route.GET("/swagger/doc.json", adaptor.HertzHandler(httpSwagger.WrapHandler))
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

	route.GET("/api/v1/login/public-key", handler.LoginPublicKey)

	apiV1 := route.Group("/api/v1", middleware.Auth())
	{
		apiV1.GET("/captcha/id", handler.LoginCaptchaId)
		apiV1.GET("/captcha/image", handler.LoginCaptcha)
		apiV1.POST("/login", middleware.AuthMiddleware.LoginHandler)

		current := apiV1.Group("/current")
		{
			current.GET("/user", handler.CurrentUser)
			current.PUT("/user", handler.CurrentUserUpdate)
			current.PUT("/password", handler.CurrentPasswordUpdate)
			current.GET("/menus", handler.CurrentMenu)
			current.POST("/logout", middleware.AuthMiddleware.LogoutHandler)
		}

		menus := apiV1.Group("/menus")
		{
			menus.GET("", handler.AdminMenuList)
			menus.GET(":id", handler.AdminMenuInfo)
			menus.PUT(":id", handler.AdminMenuEdit)
			menus.DELETE(":id", handler.AdminMenuDelete)
			menus.POST("", handler.AdminMenuAdd)
		}

		roles := apiV1.Group("/roles")
		{
			roles.GET("", handler.AdminRoleList)
			roles.POST("", handler.AdminRoleAdd)
			roles.PUT(":id", handler.AdminRoleUpdate)
			roles.DELETE(":id", handler.AdminRoleDelete)
			roles.GET(":id", handler.AdminRoleInfo)
		}

		users := apiV1.Group("/users")
		{
			users.GET("", handler.AdminUserList)
			users.POST("", handler.AdminUserAdd)
			users.PUT(":id", handler.AdminUserUpdate)
			users.DELETE(":id", handler.AdminUserDelete)
			users.GET(":id", handler.AdminUserInfo)
		}
	}
}
