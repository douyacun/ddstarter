package handler

import (
	"bytes"
	"net/http"

	"github.com/dchest/captcha"
)

// LoginCaptcha 返回不可缓存的验证码 PNG，刷新时沿用原编号。
func LoginCaptcha(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Expires", "0")
	q := r.URL.Query()
	id := q.Get("captcha_id")
	var img bytes.Buffer
	if id == "" || (q.Get("reload") == "1" && !captcha.Reload(id)) || captcha.WriteImage(&img, id, 400, 160) != nil {
		http.Error(w, "验证码无效", http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	_, _ = w.Write(img.Bytes())
}
