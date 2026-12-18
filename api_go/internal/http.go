// Package internal 组装系统服务和旧版 HTTP 入口。
package internal

import (
	"crypto/rand"
	"io"
	"net"
	"net/http"
	"strings"

	rpc "ddstarter/api_go/gen/system/v1/systemv1connect"
	"ddstarter/api_go/internal/handler"

	"connectrpc.com/connect"
	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/adaptor"
)

// NewHandler 同一端口提供标准 Connect/gRPC 路径及管理端同源 /api 前缀。Hertz 仅处理兼容请求。
func NewHandler() http.Handler {
	mux := http.NewServeMux()
	health(mux, dependenciesReady)
	handler.RegisterAgent(mux)
	handler.RegisterMembers(mux)
	svc := handler.System{}
	opt := connect.WithInterceptors(connect.UnaryInterceptorFunc(handler.RPCGuard), connect.UnaryInterceptorFunc(handler.BaseResult))
	mux.Handle(rpc.NewOperationsServiceHandler(svc, opt))
	mux.Handle(rpc.NewRoleServiceHandler(svc, opt))
	mux.Handle(rpc.NewMenuServiceHandler(svc, opt))
	mux.Handle(rpc.NewUserServiceHandler(svc, opt))
	mux.Handle(rpc.NewAccountServiceHandler(svc, opt))
	old := server.New()
	Register(old)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		c := old.NewContext()
		defer c.Reset()
		ip, _, _ := net.SplitHostPort(r.RemoteAddr)
		c.SetClientIPFunc(func(*app.RequestContext) string { return ip })
		body, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 4<<20))
		if e != nil {
			http.Error(w, "请求体过大", 413)
			return
		}
		r.Body = nil
		if adaptor.CopyToHertzRequest(r, &c.Request) != nil {
			http.Error(w, "请求无效", 400)
			return
		}
		c.Request.SetBody(body)
		old.ServeHTTP(r.Context(), c)
		c.Response.Header.VisitAll(func(k, v []byte) { w.Header().Add(string(k), string(v)) })
		w.WriteHeader(c.Response.StatusCode())
		_ = c.Response.BodyWriteTo(w)
	})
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
