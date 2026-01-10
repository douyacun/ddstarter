package internal

import (
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/go-admin-prime/go_admin_prime/internal/handler"
	"github.com/go-admin-prime/go_admin_prime/internal/middleware"
)

func Register(route *server.Hertz) {
	//route.GET("/swagger/*any", adaptor.HertzHandler(httpSwagger.WrapHandler))

	apiV1 := route.Group("/api/v1", middleware.Auth())
	{
		apiV1.GET("/captcha/id", handler.LoginCaptchaId)
		apiV1.GET("/captcha/image", handler.LoginCaptcha)
		apiV1.POST("/login", middleware.AuthMiddleware.LoginHandler)

		current := apiV1.Group("/current")
		{
			current.GET("/user", handler.CurrentUser)
			current.PUT("/user", handler.CurrentUserUpdate)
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
