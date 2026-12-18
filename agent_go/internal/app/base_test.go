package app

import (
	"testing"

	pb "ddstarter/agent_go/gen/agent/v1"
	common "ddstarter/agent_go/gen/common/v1"
	"ddstarter/agent_go/internal/delegation"
)

// TestBusinessInput 签名绑定本次请求，幂等摘要只比较业务内容。
func TestBusinessInput(t *testing.T) {
	m := &pb.CreateRunRequest{RequestId: "operation", Prompt: "hello"}
	original := string(delegation.Body(m))
	m.BaseParam = &common.BaseParam{RequestId: "trace"}
	if businessInput(m) != original || string(delegation.Body(m)) == original {
		t.Fatal("关联信息影响幂等或被原地删除")
	}
	m.Prompt = "changed"
	if businessInput(m) == original {
		t.Fatal("未识别业务变更")
	}
}
