package internal

import (
	"context"
	"errors"
	"image/png"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect"
	pb "ddstarter/proto/gen/go/system/v1"
	rpc "ddstarter/proto/gen/go/system/v1/systemv1connect"
	"github.com/dchest/captcha"
)

// TestHTTPRoutes 确认旧业务入口退役，专用验证码仍支持首次读取与刷新。
func TestHTTPRoutes(t *testing.T) {
	h := NewHandler()
	for _, path := range []string{"/api/v1/login", "/api/v1/roles", "/swagger/doc.json", "/scalar/doc.html", "/Knife4j/doc.html"} {
		for _, method := range []string{"GET", "POST"} {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest(method, path, nil))
			if w.Code != 404 {
				t.Fatalf("%s %s 返回 %d", method, path, w.Code)
			}
		}
	}
	const path = "/api/v1/captcha/image"
	id := captcha.New()
	for _, query := range []string{"?captcha_id=" + id, "?captcha_id=" + id + "&reload=1"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path+query, nil))
		if _, err := png.Decode(w.Body); err != nil || w.Code != 200 || w.Header().Get("Content-Type") != "image/png" || w.Header().Get("Cache-Control") == "" {
			t.Fatalf("验证码异常 %d %v", w.Code, err)
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
	if w.Code != 400 {
		t.Fatal("空验证码编号未拒绝")
	}
}

// TestLocalizedErrors 跨协议验证同一个未认证请求只改变提示，不改变状态和业务码。
func TestLocalizedErrors(t *testing.T) {
	server := httptest.NewServer(NewHandler())
	defer server.Close()
	for _, opts := range [][]connect.ClientOption{nil, {connect.WithGRPCWeb()}} {
		client := rpc.NewMenuServiceClient(server.Client(), server.URL, opts...)
		for header, want := range map[string]string{"": "请重新登录", "en-US": "Please sign in again."} {
			req := connect.NewRequest(&pb.ListMenusRequest{})
			req.Header().Set("Accept-Language", header)
			_, err := client.ListMenus(context.Background(), req)
			var ce *connect.Error
			if !errors.As(err, &ce) || ce.Code() != connect.CodeUnauthenticated || ce.Message() != want || ce.Meta().Get("X-Error-Code") != "LOGIN_REQUIRED" {
				t.Fatalf("%q: %v", header, err)
			}
		}
	}
}
