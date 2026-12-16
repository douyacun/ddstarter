package handler

import (
	"context"
	"fmt"
	"net/http"

	"ddstarter/api_go/docs"

	"github.com/cloudwego/hertz/pkg/app"
)

// ScalarDoc 渲染API文档界面
func ScalarDoc(ctx context.Context, c *app.RequestContext) {
	// 1. 明确设置响应头（非常关键）
	c.Header("Content-Type", "text/html; charset=utf-8")

	swaggerJSONPath := "/swagger/doc.json"

	// 配置文档：https://scalar.com/products/api-references/configuration
	htmlContent := fmt.Sprintf(`
	<!doctype html>
	<html>
	  <head>
	    <title>API Reference</title>
	    <meta charset="utf-8" />
	    <meta name="viewport" content="width=device-width, initial-scale=1" />
	    <style> body { margin: 0; } </style>
	  </head>
	  <body>
	    <script
	      id="api-reference"
	      data-url="%s"
	      data-configuration='{"theme":"purple","layout":"Modern", "defaultOpenAllTags": true, "expandAllResponses": true, "hideClientButton": true}'></script>
	    <script src="https://cdn.jsdelivr.net/npm/@scalar/api-reference"></script>
	  </body>
	</html>`, swaggerJSONPath)

	// 2. 使用 c.Data 确保以字节流形式发送，不被二次转义
	c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(htmlContent))
}

// Knife4jServices 输出兼容文档分组，供开发环境加载 Swagger。
func Knife4jServices(ctx context.Context, c *app.RequestContext) {
	data := []map[string]string{
		{
			"name":           "v1路由",
			"url":            "/swagger/doc.json",
			"swaggerVersion": "2.0",
			"location":       "/swagger/doc.json",
		},
	}
	c.JSON(http.StatusOK, data)
}

// SwaggerDoc 返回已有 REST 文档，系统 RPC 以 Proto 描述符为准。
func SwaggerDoc(ctx context.Context, c *app.RequestContext) {
	c.Write([]byte(docs.SwaggerInfo.ReadDoc()))
}
