package handler

import (
	"context"

	"github.com/go-admin-prime/go_admin_prime/internal/cli"
	"github.com/go-admin-prime/go_admin_prime/internal/utils"
	"github.com/go-admin-prime/go_admin_prime/internal/utils/sensitive"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/dchest/captcha"
)

func LoginCaptchaId(ctx context.Context, c *app.RequestContext) {
	utils.SuccessResp(c, utils.H{
		"captcha_id": captcha.NewLen(4),
	})
}

func LoginPublicKey(ctx context.Context, c *app.RequestContext) {
	utils.SuccessResp(c, utils.H{"public_key": sensitive.PublicKey()})
}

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
		cli.Logger.CtxErrorf(ctx, "LoginCaptcha.captcha.WriteImage captchaId %s err: %v", captchaId, err)
		return
	}

	c.Response.Header.Set("Cache-Control", "no-cache, no-store, must-revalidate")
	c.Response.Header.Set("Pragma", "no-cache")
	c.Response.Header.Set("Expires", "0")
	c.Response.Header.Set("Content-Type", "image/png")
}
