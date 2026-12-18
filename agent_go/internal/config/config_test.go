package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ddstarter/agent_go/internal/contract"
)

// TestConfigComposition 只依赖临时技能目录，校验复用顺序、版本绑定和错误配置的原子拒绝。
func TestConfigComposition(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "skills"), 0700); err != nil {
		t.Fatal(err)
	}
	write := func(name, text string) string {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	write("skills/base.md", "通用")
	write("skills/detail.md", "专用")
	const text = `version: 2
models: {main: deepseek-example}
runtime: {workers: 1, max_llm_calls: 2, max_output_tokens: 99, timeout_seconds: 10, context_turns: 2}
skills: {base: base.md, detail: detail.md}
assistants:
  - name: assistant
    model: main
    skills: [detail, base]
    tools: [read_role]
  - name: member
    audience: member
    model: main
    skills: [base]
`
	s := new(Config)
	check := func(b string) error { return s.Load(write("config.yaml", b)) }
	if err := check(text); err != nil {
		t.Fatal(err)
	}
	if s.Find("assistant").Instruction != "专用\n\n通用" || s.Find("member").Instruction != "通用" || s.Runtime != (budgets{Workers: 1, TimeoutSeconds: 10, MaxLLMCalls: 2, MaxOutputTokens: 99, ContextTurns: 2}) {
		t.Fatal("技能组合或预算不一致")
	}
	first := s.Revision
	write("skills/base.md", "更新")
	if check(text) != nil || s.Revision == first {
		t.Fatal("未绑定技能内容")
	}
	rev := s.Revision
	for _, tc := range [][2]string{
		{"version: 2", "version: 3"}, {"version: 2", "version: 2\nextra: true"}, {"workers: 1", "workers: 0"}, {"max_llm_calls: 2", "max_llm_calls: -1"}, {"timeout_seconds: 10", "timeout_seconds: 601"}, {"max_output_tokens: 99", "max_output_tokens: 0"}, {"context_turns: 2", "context_turns: 0"},
		{"name: member", "name: assistant"}, {"model: main", "model: missing"}, {"deepseek-example", "https://example.org/"}, {"detail, base", "base, base"}, {"detail, base", "unknown"}, {"base.md", "../base.md"}, {"detail.md", "missing.md"}, {"read_role", "read_role, read_role"}, {"audience: member", "audience: member\n    tools: [read_role]"}, {"skills: [base]", "skill: base.md"}, {"version: 2", "version: 2\n---\nversion: 2"},
	} {
		if check(strings.Replace(text, tc[0], tc[1], 1)) == nil || s.Revision != rev || s.Find("member").Instruction != "更新" {
			t.Errorf("无效配置未被隔离 %v", tc)
		}
	}
	write("skills/base.md", strings.Repeat("a", 16384))
	if check(text) == nil {
		t.Fatal("组合后未限制技能总长度")
	}
	// 原配置摘要保持不变，旧项目升级二进制时无需重新生成会话。
	write("skills/base.md", "旧版")
	const legacy = "version: 1\nmodels: {flash: deepseek-flash}\nassistants: [{name: assistant, model: flash, skill: base.md}]\n"
	if check(legacy) != nil || s.Revision != contract.Digest([]byte(contract.Digest([]byte(legacy))+contract.Digest([]byte("旧版")))) || s.Runtime.ContextTurns != 6 {
		t.Fatal("旧配置兼容性异常")
	}
}
