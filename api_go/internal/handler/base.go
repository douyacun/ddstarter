package handler

import (
	"context"
	"errors"
	"strings"

	"connectrpc.com/connect"
	common "ddstarter/api_go/gen/common/v1"
	"google.golang.org/protobuf/proto"
)

// BaseResult 在业务处理完成后填充成功响应。错误仍由 Connect 传输，代理保留下游已设置的业务结果。
func BaseResult(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
		res, err := next(ctx, req)
		if err != nil {
			var ce *connect.Error
			if errors.As(err, &ce) {
				// 部分工具共享错误常量。复制元数据，避免不同请求之间串号。
				result := connect.NewError(ce.Code(), ce.Unwrap())
				copyErr := *ce
				for key, values := range copyErr.Meta() {
					result.Meta()[key] = append([]string(nil), values...)
				}
				for _, d := range ce.Details() {
					result.AddDetail(d)
				}
				if result.Meta().Get("X-Error-Code") == "" {
					result.Meta().Set("X-Error-Code", strings.ToUpper(ce.Code().String()))
				}
				return nil, result
			}
			return res, err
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
