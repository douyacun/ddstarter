package handler

import (
	"connectrpc.com/connect"
	"context"
	agent "ddstarter/proto/gen/go/agent/v1"
	common "ddstarter/proto/gen/go/common/v1"
	member "ddstarter/proto/gen/go/member/v1"
	system "ddstarter/proto/gen/go/system/v1"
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

// TestAgentResult 要求一元和流式响应均携带引擎原始结果。
func TestAgentResult(t *testing.T) {
	if connect.CodeOf(checkAgentResult(&agent.ListAgentsResponse{})) != connect.CodeDataLoss || connect.CodeOf(checkAgentResult(&agent.StreamEventsResponse{})) != connect.CodeDataLoss {
		t.Fatal("缺失公共结果应拒绝")
	}
	if err := checkAgentResult(&agent.StreamEventsResponse{BaseResp: &common.BaseResp{Code: 200}}); err != nil {
		t.Fatal(err)
	}
}

// TestBaseResult 检查无关联标识和带关联标识的请求，禁止覆盖下游结果。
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

// TestTranslatedConflict 本地化不能更改共享错误和已发布角色冲突码。
func TestTranslatedConflict(t *testing.T) {
	source := roleChanged.rpc()
	english := rpcError(source, "en").(*connect.Error)
	if english.Code() != connect.CodeAborted || english.Meta().Get("X-Error-Code") != "ROLE_VERSION_CONFLICT" || english.Message() == source.Message() {
		t.Fatal(english)
	}
	english.Meta().Set("X-Error-Code", "changed")
	if source.Meta().Get("X-Error-Code") != "ROLE_VERSION_CONFLICT" {
		t.Fatal("共享元数据被修改")
	}
	upstream := agentError(connect.NewError(connect.CodePermissionDenied, source))
	if got := rpcError(upstream, "en").(*connect.Error); got.Message() != "You do not have access to this resource." || got.Meta().Get("X-Error-Code") != "AGENT_DENIED" {
		t.Fatal(got)
	}
}
