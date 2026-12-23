// Package transport 提供内部 RPC、公共响应拦截器和容器探针。
package transport

import (
	"context"
	"database/sql"
	"net/http"
	"os"
	"strings"
	"time"

	"connectrpc.com/connect"
	rpc "ddstarter/proto/gen/go/agent/v1/agentv1connect"
)

// Serve 注册 Connect 生成的处理器，限制为内部 gRPC 和只读探针。
func Serve(s rpc.AgentServiceHandler, db *sql.DB) error {
	mux := http.NewServeMux()
	mux.Handle(rpc.NewAgentServiceHandler(s, connect.WithInterceptors(connect.UnaryInterceptorFunc(BaseResult)), connect.WithReadMaxBytes(128<<10)))
	protocols := new(http.Protocols)
	protocols.SetUnencryptedHTTP2(true)
	addr := os.Getenv("AGENT_LISTEN")
	if addr == "" {
		addr = "127.0.0.1:9081"
	}
	server := http.Server{Addr: addr, Protocols: protocols, ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 同一 h2c 端口仅对两个只读探针放行，业务仍要求 gRPC。
		if r.Method == http.MethodGet && (r.URL.Path == "/livez" || r.URL.Path == "/readyz") {
			if r.URL.Path == "/readyz" {
				check, cancel := context.WithTimeout(r.Context(), 2*time.Second)
				defer cancel()
				if db.PingContext(check) != nil {
					w.WriteHeader(http.StatusServiceUnavailable)
					return
				}
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/grpc") || strings.HasPrefix(r.Header.Get("Content-Type"), "application/grpc-web") {
			http.Error(w, "仅支持 gRPC", 415)
			return
		}
		mux.ServeHTTP(w, r)
	})}
	return server.ListenAndServe()
}

// Probe 仅向容器自身的约定端口查询就绪状态，精简运行镜像无需额外命令行工具。
func Probe() bool {
	protocols := new(http.Protocols)
	protocols.SetUnencryptedHTTP2(true)
	c := http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{Protocols: protocols}}
	res, e := c.Get("http://127.0.0.1:9081/readyz")
	if e != nil {
		return false
	}
	defer res.Body.Close()
	return res.StatusCode == http.StatusNoContent
}
