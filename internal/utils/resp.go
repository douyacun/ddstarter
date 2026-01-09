package utils

import (
	"net/http"

	"github.com/cloudwego/hertz/pkg/app"
)

type BaseResp struct {
	ErrorCode    int    `json:"errorCode"`
	ErrorMessage string `json:"errorMessage"`
	Data         any    `json:"data"`
	Success      bool   `json:"success"`
	Total        int64  `json:"total"`
}

func Resp(ctx *app.RequestContext, code int, msg string, data any) {
	ctx.JSON(http.StatusOK, BaseResp{
		ErrorCode:    http.StatusOK,
		ErrorMessage: "成功",
		Data:         data,
		Success:      true,
	})
	return
}

func SuccessResp(ctx *app.RequestContext, data any) {
	ctx.JSON(http.StatusOK, BaseResp{
		ErrorCode:    http.StatusOK,
		ErrorMessage: "成功",
		Data:         data,
		Success:      true,
	})
	return
}

func ListResp(ctx *app.RequestContext, data any, total int64) {
	ctx.JSON(http.StatusOK, BaseResp{
		ErrorCode:    http.StatusOK,
		ErrorMessage: "成功",
		Data:         data,
		Success:      true,
		Total:        total,
	})
}

func BadResp(ctx *app.RequestContext, code int, msg string) {
	ctx.JSON(http.StatusOK, BaseResp{
		ErrorCode:    code,
		ErrorMessage: msg,
		Success:      false,
	})
	return
}

func ErrorResp(ctx *app.RequestContext) {
	ctx.JSON(http.StatusOK, BaseResp{
		ErrorCode:    http.StatusInternalServerError,
		ErrorMessage: "服务出错了",
		Success:      false,
	})
	return
}

func BadReq(ctx *app.RequestContext) {
	ctx.JSON(http.StatusOK, BaseResp{
		ErrorCode:    http.StatusBadRequest,
		ErrorMessage: "参数异常",
		Success:      false,
	})
	return
}

func BadReqWith(ctx *app.RequestContext, code int, msg string) {
	ctx.JSON(http.StatusOK, BaseResp{
		ErrorCode:    code,
		ErrorMessage: msg,
		Success:      false,
	})
	return
}

func UnAuthResp(ctx *app.RequestContext, code int, msg string) {
	ctx.JSON(http.StatusOK, BaseResp{
		ErrorCode:    code,
		ErrorMessage: msg,
		Success:      false,
	})
}

type H map[string]interface{}
