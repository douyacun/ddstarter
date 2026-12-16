package internal

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestHealth 依赖故障时保留存活信号，不向请求方返回底层错误。
func TestHealth(t *testing.T) {
	mux := http.NewServeMux()
	up := false
	health(mux, func(ctx context.Context) bool {
		if _, ok := ctx.Deadline(); !ok {
			t.Fatal("缺少超时")
		}
		return up
	})
	for _, v := range []struct {
		path   string
		ready  bool
		status int
	}{{"/livez", false, 204}, {"/readyz", false, 503}, {"/readyz", true, 204}} {
		up = v.ready
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", v.path, nil))
		if w.Code != v.status || w.Body.Len() != 0 {
			t.Fatal(v.path, w.Code)
		}
	}
}
