package transport

import (
	"context"

	"connectrpc.com/connect"
	common "ddstarter/agent_go/gen/common/v1"
	"google.golang.org/protobuf/proto"
)

// BaseResult 在业务处理完成后填充成功响应。错误仍由 Connect 传输，代理保留下游已设置的业务结果。
func BaseResult(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
		res, err := next(ctx, req)
		if err != nil {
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
