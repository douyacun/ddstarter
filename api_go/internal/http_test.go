package internal

import (
	"image/png"
	"net/http/httptest"
	"testing"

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
