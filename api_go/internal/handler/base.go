package handler

import (
	"context"
	"errors"
	"strings"

	"connectrpc.com/connect"
	common "ddstarter/proto/gen/go/common/v1"
	"ddstarter/api_go/internal/i18n"
	"google.golang.org/protobuf/proto"
)

// BaseResult 在业务处理完成后填充成功响应。错误仍由 Connect 传输，代理保留下游已设置的业务结果。
func BaseResult(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
		res, err := next(ctx, req)
		if err != nil {
			return res, rpcError(err, req.Header().Get("Accept-Language"))
		}
		in := req.Any().(interface{ GetBaseParam() *common.BaseParam })
		out := res.Any().(proto.Message).ProtoReflect()
		field := out.Descriptor().Fields().ByName("base_resp")
		if !out.Has(field) {
			base := out.Mutable(field).Message().Interface().(*common.BaseResp)
			base.Code = 200
			base.RequestId = in.GetBaseParam().GetRequestId()
		}
		return res, nil
	}
}

// rpcError 保留状态、业务码和详情，不修改共享错误，也不翻译下游返回的未知文案。
func rpcError(err error, header string) error {
	if err == nil {
		return nil
	}
	var ce *connect.Error
	if !errors.As(err, &ce) {
		return err
	}
	cause := ce.Unwrap()
	var key i18n.Code
	if errors.As(cause, &key) {
		cause = errors.New(key.Text(header))
	}
	result := connect.NewError(ce.Code(), cause)
	copyErr := *ce
	for name, values := range copyErr.Meta() {
		result.Meta()[name] = append([]string(nil), values...)
	}
	for _, d := range ce.Details() {
		result.AddDetail(d)
	}
	if result.Meta().Get("X-Error-Code") == "" {
		code := string(key)
		if code == "" {
			code = strings.ToUpper(ce.Code().String())
		}
		result.Meta().Set("X-Error-Code", code)
	}
	return result
}
