// Package utils 提供兼容 HTTP 响应封装。
package utils

import (
	"net/http"

	"github.com/cloudwego/hertz/pkg/app"
)

// BaseResp 是旧客户端使用的响应结构，业务状态与 HTTP 状态独立。
type BaseResp struct {
	ErrorCode    int    `json:"errorCode"`
	ErrorMessage string `json:"errorMessage"`
	Data         any    `json:"data"`
	Success      bool   `json:"success"`
	Total        int64  `json:"total"`
}

// Resp 保留历史签名，始终返回成功，错误响应应调用 BadResp。
func Resp(ctx *app.RequestContext, code int, msg string, data any) {
	ctx.JSON(http.StatusOK, BaseResp{
		ErrorCode:    http.StatusOK,
		ErrorMessage: "成功",
		Data:         data,
		Success:      true,
	})
	return
}

// SuccessResp 使用兼容格式写入单条成功数据。
func SuccessResp(ctx *app.RequestContext, data any) {
	ctx.JSON(http.StatusOK, BaseResp{
		ErrorCode:    http.StatusOK,
		ErrorMessage: "成功",
		Data:         data,
		Success:      true,
	})
	return
}

// ListResp 写入列表和符合条件的记录总数。
func ListResp(ctx *app.RequestContext, data any, total int64) {
	ctx.JSON(http.StatusOK, BaseResp{
		ErrorCode:    http.StatusOK,
		ErrorMessage: "成功",
		Data:         data,
		Success:      true,
		Total:        total,
	})
}

// BadResp 将安全的业务码和提示写入 HTTP 200 响应。
func BadResp(ctx *app.RequestContext, code int, msg string) {
	ctx.JSON(http.StatusOK, BaseResp{
		ErrorCode:    code,
		ErrorMessage: msg,
		Success:      false,
	})
	return
}

// ErrorResp 隐藏内部错误细节并返回通用失败信息。
func ErrorResp(ctx *app.RequestContext) {
	ctx.JSON(http.StatusOK, BaseResp{
		ErrorCode:    http.StatusInternalServerError,
		ErrorMessage: "服务出错了",
		Success:      false,
	})
	return
}

// BadReq 返回兼容协议中的参数错误。
func BadReq(ctx *app.RequestContext) {
	ctx.JSON(http.StatusOK, BaseResp{
		ErrorCode:    http.StatusBadRequest,
		ErrorMessage: "参数异常",
		Success:      false,
	})
	return
}

// BadReqWith 按指定业务码返回可公开的参数提示。
func BadReqWith(ctx *app.RequestContext, code int, msg string) {
	ctx.JSON(http.StatusOK, BaseResp{
		ErrorCode:    code,
		ErrorMessage: msg,
		Success:      false,
	})
	return
}

// UnAuthResp 写入身份或权限失败的业务码，调用方负责终止后续处理。
func UnAuthResp(ctx *app.RequestContext, code int, msg string) {
	ctx.JSON(http.StatusOK, BaseResp{
		ErrorCode:    code,
		ErrorMessage: msg,
		Success:      false,
	})
}

// H 用于构造兼容接口的非固定响应字段。
type H map[string]interface{}
