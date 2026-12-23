// Package internal 组装系统服务和专用 HTTP 入口。
package internal

import (
	"crypto/rand"
	"net/http"
	"strings"

	rpc "ddstarter/proto/gen/go/system/v1/systemv1connect"
	"ddstarter/api_go/internal/handler"

	"connectrpc.com/connect"
)

// NewHandler 同一端口提供标准 Connect/gRPC 路径及管理端同源 /api 前缀。
func NewHandler() http.Handler {
	mux := http.NewServeMux()
	health(mux, dependenciesReady)
	handler.RegisterAgent(mux)
	handler.RegisterMembers(mux)
	svc := handler.System{}
	opt := connect.WithInterceptors(connect.UnaryInterceptorFunc(handler.BaseResult), connect.UnaryInterceptorFunc(handler.RPCGuard))
	mux.Handle(rpc.NewOperationsServiceHandler(svc, opt))
	mux.Handle(rpc.NewRoleServiceHandler(svc, opt))
	mux.Handle(rpc.NewMenuServiceHandler(svc, opt))
	mux.Handle(rpc.NewUserServiceHandler(svc, opt))
	mux.Handle(rpc.NewAccountServiceHandler(svc, opt))
	mux.HandleFunc("GET /api/v1/captcha/image", handler.LoginCaptcha)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := rand.Text()
		w.Header().Set("X-Trace-Id", id)
		r = r.WithContext(handler.WithTrace(r.Context(), id))
		if strings.HasPrefix(r.URL.Path, "/api/member.v1.") || strings.HasPrefix(r.URL.Path, "/api/system.v1.") || strings.HasPrefix(r.URL.Path, "/api/agent.v1.") {
			http.StripPrefix("/api", mux).ServeHTTP(w, r)
			return
		}
		mux.ServeHTTP(w, r)
	})
}
