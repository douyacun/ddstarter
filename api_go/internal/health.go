package internal

import (
	"context"
	"net/http"
	"time"

	"ddstarter/api_go/internal/cli"
)

// health 仅检查普通请求的必要依赖。单独部署的助手不可用时仍可登录和办理业务。
func health(mux *http.ServeMux, ready func(context.Context) bool) {
	mux.HandleFunc("GET /livez", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if !ready(ctx) {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

// dependenciesReady 复用现有连接池，避免为每次探针重新初始化客户端或输出连接参数。
func dependenciesReady(ctx context.Context) bool {
	if cli.CfDb == nil || cli.RedisClient == nil {
		return false
	}
	db, e := cli.CfDb.DB()
	return e == nil && db.PingContext(ctx) == nil && cli.RedisClient.Ping(ctx).Err() == nil
}
