package internal

import "github.com/cloudwego/hertz/pkg/route"

// registerBusinessRoutes 仅供兼容路由。扩展时需同步注册服务端授权声明，未登记的路径默认拒绝。
func registerBusinessRoutes(apiV1 *route.RouterGroup) {}
