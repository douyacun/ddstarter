package app

import (
	"crypto/rand"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	pb "ddstarter/proto/gen/go/agent/v1"
)

// treeFixture 使用两个后台入口及一个内部节点，模拟业务项目自定义配置。
func treeFixture(t *testing.T, asTool bool) (string, func(string, string)) {
	t.Helper()
	dir := t.TempDir()
	write := func(p, b string) {
		t.Helper()
		path := filepath.Join(dir, p)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(b), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("config/config.yaml", "version: 3\nmodels: {flash: deepseek-flash, pro: deepseek-v4-pro}\nentries: [admin, extra]\n")
	for _, key := range []string{"admin", "extra", "expert"} {
		model := "flash"
		if key == "expert" {
			model = "pro"
		}
		body := fmt.Sprintf("name: %s\naudience: admin\nmodel: %s\ndescription: %s\ninstruction: 审阅文本\n", key, model, key)
		if key == "admin" {
			body += fmt.Sprintf("sub_agents: [{file: expert, as_tool: %t}]\n", asTool)
		}
		write("agents/"+key+".yaml", body)
	}
	return filepath.Join(dir, "config", "config.yaml"), write
}

// TestTreeIsolation 非法配置不能覆盖旧快照，内部节点不得直接创建会话。
func TestTreeIsolation(t *testing.T) {
	file, write := treeFixture(t, true)
	s := new(Engine)
	if err := s.cfg.Load(file); err != nil {
		t.Fatal(err)
	}
	if len(s.cfg.Assistants) != 2 || s.cfg.Find("expert") != nil || s.cfg.Find("admin").Visible("demo:member-1") {
		t.Fatal("入口越界")
	}
	first := s.cfg.Revision
	const child = "name: expert\naudience: admin\nmodel: pro\ndescription: expert\ninstruction: 审阅文本\n"
	write("agents/expert.yaml", strings.Replace(child, "审阅文本", "新指令", 1))
	if err := s.cfg.Load(file); err != nil || first == s.cfg.Revision {
		t.Fatal("子助手未绑定版本", err)
	}
	rev := s.cfg.Revision
	for _, bad := range []string{
		strings.Replace(child, "name: expert", "name: extra", 1),
		strings.Replace(child, "admin", "member", 1),
		strings.Replace(child, "审阅文本", strings.Repeat("a", 16385), 1),
		child + "sub_agents: [{file: admin}]",
		child + "mcps: [unknown]\ntools: [read_role]",
		child + "tools: [read_role,read_role]",
		child + `tools: ["*"]`,
		child + `tools: ["*", read_role]`,
		child + "skills: [missing]",
		child + "extra: 1",
		child + "local_tools: [unknown]",
		child + "skills: [../admin]",
		child + "sub_agents: [{file: ../admin}]",
	} {
		write("agents/expert.yaml", bad)
		if s.cfg.Load(file) == nil || s.cfg.Revision != rev {
			t.Errorf("未拒绝 %s", bad)
		}
	}
}

// TestTreeExecution 通过合成模型响应执行真实 ADK Transfer 和 AgentTool，验证节点模型和共享预算。
func TestTreeExecution(t *testing.T) {
	for _, tc := range []struct {
		name   string
		asTool bool
		budget int
	}{{"transfer", false, 5}, {"tool", true, 5}, {"limit", true, 1}} {
		t.Run(tc.name, func(t *testing.T) {
			s := testEngine(t, "")
			file, _ := treeFixture(t, tc.asTool)
			if err := s.cfg.Load(file); err != nil {
				t.Fatal(err)
			}
			s.cfg.Runtime.MaxLLMCalls = tc.budget
			ctx := t.Context()
			if _, err := s.CreateSession(ctx, signed(&pb.CreateSessionRequest{Agent: "expert", RequestId: rand.Text()})); err == nil {
				t.Fatal("允许直接访问子助手")
			}
			c, err := s.CreateSession(ctx, signed(&pb.CreateSessionRequest{Agent: "admin", RequestId: rand.Text()}))
			if err != nil {
				t.Fatal(err)
			}
			x, err := s.CreateRun(ctx, signed(&pb.CreateRunRequest{SessionId: c.Msg.Item.SessionId, RequestId: rand.Text(), Prompt: "合成数据"}))
			if err != nil {
				t.Fatal(err)
			}
			r, err := s.change(ctx, "demo:1", x.Msg.Run.RunId, "", func(r *pb.Run, _ string) (bool, error) { r.State = "running"; return true, nil })
			if err != nil {
				t.Fatal(err)
			}
			var calls atomic.Int32
			s.modelTransport = transport(func(req *http.Request) (*http.Response, error) {
				b, _ := io.ReadAll(req.Body)
				n := calls.Add(1)
				if strings.Contains(string(b), "deepseek-v4-pro") != (n == 2) {
					t.Error("模型选择错误", n)
				}
				delta, reason := `{"role":"assistant","content":"完成"}`, "stop"
				if n == 1 {
					fn, args := "transfer_to_agent", `{"agent_name":"expert"}`
					if tc.asTool {
						fn, args = "expert", `{"request":"请处理"}`
					}
					delta = fmt.Sprintf(`{"role":"assistant","tool_calls":[{"index":0,"id":"test","type":"function","function":{"name":%q,"arguments":%q}}]}`, fn, args)
					reason = "tool_calls"
				}
				stream := fmt.Sprintf(`data: {"id":"demo","object":"chat.completion.chunk","choices":[{"index":0,"delta":%s,"finish_reason":null}]}

data: {"id":"demo","object":"chat.completion.chunk","choices":[{"index":0,"delta":{},"finish_reason":%q}],"usage":{"prompt_tokens":8,"completion_tokens":2,"total_tokens":10}}

data: [DONE]

`, delta, reason)
				return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(stream)), Request: req}, nil
			})
			err = s.generate(ctx, "demo:1", r)
			got, _, loadErr := s.Load(ctx, "demo:1", r.RunId, nil)
			if loadErr != nil {
				t.Fatal(loadErr)
			}
			if tc.budget == 1 {
				if calls.Load() != 1 || err == nil {
					t.Fatalf("预算未限制 %d %v", calls.Load(), err)
				}
				return
			}
			want := 2
			if tc.asTool {
				want = 3
			}
			if err != nil || len(got.Usage) != want || got.Text != "完成" || got.Usage[1].Model != "deepseek-v4-pro" {
				t.Fatalf("执行失败 %v 请求 %d 用量 %v 回复 %q", err, calls.Load(), got.Usage, got.Text)
			}
		})
	}
}

// TestDefinitionBoundary 助手文件不得通过链接读取同项目其他目录中的内容。
func TestDefinitionBoundary(t *testing.T) {
	file, _ := treeFixture(t, false)
	dir := filepath.Dir(file)
	node := filepath.Join(dir, "..", "agents", "expert.yaml")
	if err := os.Rename(node, filepath.Join(dir, "expert.yaml")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../config/expert.yaml", node); err != nil {
		t.Fatal(err)
	}
	s := new(Engine)
	if s.cfg.Load(file) == nil {
		t.Fatal("助手定义越过 agents 目录")
	}
}
