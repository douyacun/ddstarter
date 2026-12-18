package adkruntime

import (
	"testing"

	"google.golang.org/genai"
)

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
