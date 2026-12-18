package handler

import (
	"connectrpc.com/connect"
	"context"
	agent "ddstarter/api_go/gen/agent/v1"
	common "ddstarter/api_go/gen/common/v1"
	member "ddstarter/api_go/gen/member/v1"
	system "ddstarter/api_go/gen/system/v1"
	"google.golang.org/protobuf/reflect/protoreflect"
	"testing"
)

// TestBaseFields 从方法描述符覆盖所有 RPC，包括空消息和流式事件。
func TestBaseFields(t *testing.T) {
	for _, file := range []protoreflect.FileDescriptor{agent.File_agent_v1_agent_proto, member.File_member_v1_member_proto, system.File_system_v1_system_proto} {
		services := file.Services()
		for i := 0; i < services.Len(); i++ {
			methods := services.Get(i).Methods()
			for j := 0; j < methods.Len(); j++ {
				m := methods.Get(j)
				check := func(msg protoreflect.MessageDescriptor, name protoreflect.Name, typ protoreflect.FullName) {
					f := msg.Fields().ByNumber(255)
					if f == nil || f.Name() != name || f.Kind() != protoreflect.MessageKind || f.IsList() || f.Message().FullName() != typ {
						t.Errorf("%s 缺少公共字段 %s", msg.FullName(), name)
					}
				}
				check(m.Input(), "base_param", "common.v1.BaseParam")
				check(m.Output(), "base_resp", "common.v1.BaseResp")
			}
		}
	}
}

// TestBaseResult 检查旧客户端和带关联标识的请求，禁止覆盖下游结果。
func TestBaseResult(t *testing.T) {
	for _, param := range []*common.BaseParam{nil, {RequestId: "trace"}} {
		resp := &system.LogoutResponse{}
		next := BaseResult(func(context.Context, connect.AnyRequest) (connect.AnyResponse, error) {
			return connect.NewResponse(resp), nil
		})
		req := connect.NewRequest(&system.LogoutRequest{BaseParam: param})
		if _, err := next(context.Background(), req); err != nil || resp.BaseResp.GetCode() != 200 || resp.BaseResp.GetRequestId() != param.GetRequestId() {
			t.Fatal(resp, err)
		}
		resp.BaseResp.Code = 409
		if _, err := next(context.Background(), req); err != nil || resp.BaseResp.Code != 409 {
			t.Fatal(resp, err)
		}
	}
}
