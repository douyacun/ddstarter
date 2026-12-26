package adkruntime

import (
	"testing"
	"time"

	"ddstarter/agent_go/internal/agents"
	"google.golang.org/adk/v2/model"
	"google.golang.org/genai"
)

// TestBeijingTime 验证跨日时间和工具回执不污染原始历史。
func TestBeijingTime(t *testing.T) {
	zone, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	history := []*genai.Content{genai.NewContentFromText("今天", genai.RoleUser), {Role: "user", Parts: []*genai.Part{{FunctionResponse: &genai.FunctionResponse{Name: "read_role"}}}}}
	got := withBeijingTime(history, time.Date(2026, 12, 31, 16, 1, 2, 0, time.UTC).In(zone))
	if got[0].Parts[0].Text != "今天\n\n系统时间：2027-01-01 00:01:02\n时区：Asia/Shanghai (UTC+08:00)" || history[0].Parts[0].Text != "今天" || got[1] != history[1] {
		t.Fatal("北京时间或历史隔离错误")
	}
}

// TestCompactTools 工具响应不能被误算成用户轮次，裁剪后调用及其结果保持在同一轮。
func TestCompactTools(t *testing.T) {
	history := []*genai.Content{genai.NewContentFromText("前一轮", "user"), genai.NewContentFromText("问题", "user"), {Role: "model", Parts: []*genai.Part{{FunctionCall: &genai.FunctionCall{Name: "read_role"}}}}, {Role: "user", Parts: []*genai.Part{{FunctionResponse: &genai.FunctionResponse{Name: "read_role"}}}}}
	if got := compact(history, 1); len(got) != 3 || got[0] != history[1] {
		t.Fatal("工具响应破坏完整上下文")
	}
}

// TestContextTurns 核对多轮对话截断位置。
func TestContextTurns(t *testing.T) {
	var contents []*genai.Content
	for range 10 {
		contents = append(contents, genai.NewContentFromText("输入", "user"), genai.NewContentFromText("回答", "model"))
	}
	if got := compact(contents, 6); len(got) != 12 || got[0] != contents[8] {
		t.Fatal("上下文裁剪破坏轮次")
	}
}

// TestStripIdentity 保留技能原文、相似句子和 ADK 追加的移交说明。
func TestStripIdentity(t *testing.T) {
	a := &agents.Definition{Name: "assistant", Description: "后台助手"}
	const identity = `You are an agent. Your internal name is "assistant". The description about you is "后台助手".`
	for _, prefix := range []string{"原文", "原文\n", "原文\n\n", "原文\r\n", "原文\n\n" + identity} {
		for _, tail := range []string{"", "\n\n移交说明"} {
			checkIdentity(t, a, prefix+"\n\n"+identity+tail, prefix+tail)
		}
	}
	checkIdentity(t, a, identity+"\n\n移交说明", "移交说明")
	for _, s := range []string{"业务引用：" + identity, "原文\n\n" + identity + "保留", "原文\n\n其他内容"} {
		checkIdentity(t, a, s, s)
	}
	a.Description = ""
	checkIdentity(t, a, "原文\n\n"+`You are an agent. Your internal name is "assistant".`, "原文")
}

func checkIdentity(t *testing.T, a *agents.Definition, input, want string) {
	t.Helper()
	system := genai.NewContentFromText(input, genai.RoleUser)
	req := &model.LLMRequest{Config: &genai.GenerateContentConfig{SystemInstruction: system}}
	stripIdentity(req, a)
	if got := system.Parts[0].Text; got != want {
		t.Errorf("过滤结果 %q，期望 %q", got, want)
	}
}
