package handler

import (
	"context"

	"ddstarter/api_go/internal/cli"
	"ddstarter/api_go/internal/utils"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/dchest/captcha"
)

// LoginCaptcha 根据验证码编号返回禁止缓存的 PNG，reload 为 1 时先刷新。
func LoginCaptcha(ctx context.Context, c *app.RequestContext) {
	captchaId := c.Query("captcha_id")
	reload := c.Query("reload")
	if captchaId == "" {
		utils.BadReq(c)
		return
	}
	if reload == "1" && !captcha.Reload(captchaId) {
		utils.BadReq(c)
		return
	}
	if err := captcha.WriteImage(c.Response.BodyWriter(), captchaId, 400, 160); err != nil {
		cli.Logger.CtxErrorf(ctx, "生成验证码图片失败 %T", err)
		return
	}

	c.Response.Header.Set("Cache-Control", "no-cache, no-store, must-revalidate")
	c.Response.Header.Set("Pragma", "no-cache")
	c.Response.Header.Set("Expires", "0")
	c.Response.Header.Set("Content-Type", "image/png")
}
