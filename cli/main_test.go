package main

import (
	"bytes"
	"errors"
	"go/format"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func must(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}
func expectCode(t *testing.T, e error, code int) {
	t.Helper()
	var f failure
	if !errors.As(e, &f) || f.code != code {
		t.Fatalf("预期错误码 %d，实际 %v", code, e)
	}
}
func testRoot(t *testing.T) string {
	t.Helper()
	// 隔离本机个人偏好和离线模板缓存，避免开发机配置影响脚本回归。
	t.Setenv("HOME", t.TempDir())
	for _, role := range []string{"AUTHOR", "COMMITTER"} {
		t.Setenv("GIT_"+role+"_NAME", "DDStarter Test")
		t.Setenv("GIT_"+role+"_EMAIL", "test@example.org")
	}
	src, e := filepath.Abs("..")
	must(t, e)
	t.Chdir(t.TempDir())
	return src
}

func TestCreateProjects(t *testing.T) {
	src := testRoot(t)
	for _, id := range []string{"mall", "crm"} {
		args := []string{"create", id, "--targets", "api,admin,agent", "--name", "管理后台 '测试'", "--source", src, "--module", "example.com/" + id, "--skip-deps", "--non-interactive", "--git", "none"}
		var preview, result result
		must(t, run(append(args, "--dry-run"), &preview))
		entries, e := os.ReadDir(".")
		must(t, e)
		for _, p := range entries {
			if p.Name() == id || strings.HasPrefix(p.Name(), ".ddstarter-") {
				t.Fatal("预览写入文件")
			}
		}
		must(t, run(append(args, "--yes"), &result))
		if preview.Message != strings.Split(result.Message, "\n")[0] || preview.Status != "preview" {
			t.Fatal("生成计划变化")
		}
		expectCode(t, run(append(args, "--yes"), &result), 3)
		c, e := load(filepath.Join(id, declaration))
		must(t, e)
		must(t, check(id, c))
		guide, err := read(id, "admin_react/AGENTS.md")
		must(t, err)
		if !bytes.Contains(guide, []byte("pnpm tsc")) || bytes.Contains(guide, []byte("cli/bin/")) {
			t.Fatal("管理端指南范围错误")
		}
		bindings, err := read(id, "api_go/gen/system/v1/systemv1connect/system.connect.go")
		must(t, err)
		formatted, err := format.Source(bindings)
		must(t, err)
		if !bytes.Equal(bindings, formatted) {
			t.Fatal("生成项目的导入排序与插件不一致")
		}
		for _, p := range []string{"agent_go/config/config.yaml", "agent_go/skills/roles/SKILL.md", "deploy/agent.compose.yml", "api_go/gen/agent/v1/agent.pb.go", "proto/mcp/v1/role_tools.proto", "api_go/gen/mcp/v1/role_tools.pb.go", "api_go/internal/handler/agent_schema.go"} {
			if _, e := os.Stat(filepath.Join(id, p)); e != nil {
				t.Fatal(e)
			}
		}
		for _, p := range []string{".git", "api_go/config/config.yml", "admin_react/.npmrc", "admin_react/node_modules", "admin_react/dist", "admin_react/src/.umi", "admin_react/public/CNAME", "cli"} {
			if _, e := os.Lstat(filepath.Join(id, p)); !os.IsNotExist(e) {
				t.Fatal("意外复制", p)
			}
		}
		b, e := read(id, "api_go/config/config.example.yml")
		must(t, e)
		if bytes.Count(b, []byte("\""+id+"\"")) != 2 {
			t.Fatal("数据库名与前缀未隔离")
		}
		b, e = read(id, "admin_react/config/defaultSettings.ts")
		must(t, e)
		if !bytes.Contains(b, []byte(c.Project.Name)) {
			t.Fatal("品牌错误")
		}
	}
}
func TestConfigAndModelPreview(t *testing.T) {
	src := testRoot(t)
	cfg := `{"schemaVersion":1,"template":{"version":"local"},"project":{"id":"mini","module":"example.com/mini"},"targets":["api"],"git":"none"}`
	must(t, os.WriteFile("input.yaml", []byte(cfg), 0600))
	var r result
	must(t, run([]string{"create", "--config", "input.yaml", "--source", src, "--skip-deps", "--yes"}, &r))
	if _, e := os.Stat("mini/admin_react"); !os.IsNotExist(e) {
		t.Fatal("不应生成后台")
	}
	t.Chdir("mini")
	guide, err := read(".", "api_go/AGENTS.md")
	must(t, err)
	if bytes.Contains(guide, []byte("admin_react/")) || bytes.Contains(guide, []byte("cli/bin/")) || !bytes.Contains(guide, []byte("数据库设计与迁移")) {
		t.Fatal("纯 API 指南范围错误")
	}
	must(t, run([]string{"check"}, &r))
	r = result{}
	must(t, run([]string{"gen", "model", "--dry-run"}, &r))
	if len(r.Changes) != 16 {
		t.Fatal(r)
	}
	must(t, os.Rename("api_go/main.go", "api_go/renamed.go"))
	must(t, os.WriteFile("api_go/renamed.go", []byte("package main\nimport _ \"ddstarter/api_go/config\""), 0600))
	expectCode(t, run([]string{"check"}, &r), 2)
}
func TestInvalidInputs(t *testing.T) {
	src := testRoot(t)
	for _, args := range [][]string{
		{"create", "../outside", "--module", "example.com/a"}, {"create", "test", "--module", "example.com/a", "--targets", "api,unknown"},
		{"create", "test", "--module", "x/../z"}, {"create", "test", "--module", "x/y", "--git", "unknown"},
		{"create", "test"}, {"gen", "proto"},
	} {
		expectCode(t, run(append(args, "--non-interactive"), &result{}), 2)
	}
	for _, raw := range []string{`{"schemaVersion":1,"template":{"version":"local"},"fake":1}`, `{"schemaVersion":2}`, `{}{}`} {
		must(t, os.WriteFile("bad.yaml", []byte(raw), 0600))
		_, e := load("bad.yaml")
		expectCode(t, e, 2)
	}
	c := config{Targets: []string{"api"}}
	c.Template.Digest = "wrong"
	_, e := prepare(src, &c)
	expectCode(t, e, 2)
	must(t, os.Symlink(src, "link"))
	_, e = read(".", "link/api_go/main.go")
	expectCode(t, e, 2)
	if e = publish(c, files{"broken": []byte("partial")}); e == nil {
		t.Fatal("不完整计划不应交付")
	}
	matches, e := filepath.Glob(".ddstarter-*")
	must(t, e)
	if len(matches) > 0 {
		t.Fatal(matches)
	}
}
func TestRewriteImports(t *testing.T) {
	src := `package main
import (
 "ddstarter/api_go/command"
 _ "ddstarter/api_go_extra/pkg"
)
const label="ddstarter/api_go/command"
`
	b, e := imports("main.go", []byte(src), "example.com/abc/api_go")
	must(t, e)
	if string(b) != strings.Replace(src, "ddstarter/", "example.com/abc/", 1) {
		t.Fatal(string(b))
	}
}
func TestModelConflictRestoresPreviousFile(t *testing.T) {
	t.Chdir(t.TempDir())
	must(t, os.Mkdir("tmp", 0700))
	before := files{"a": []byte("a"), "b": []byte("b")}
	changed := files{"a": []byte("new"), "b": []byte("new")}
	for p, b := range before {
		must(t, os.WriteFile(p, b, 0600))
		must(t, os.WriteFile(filepath.Join("tmp", p), changed[p], 0600))
	}
	must(t, os.WriteFile("b", []byte("other"), 0600))
	expectCode(t, applyGenerated("tmp", before, changed), 3)
	a, e := os.ReadFile("a")
	must(t, e)
	b, e := os.ReadFile("b")
	must(t, e)
	if string(a) != "a" || string(b) != "other" {
		t.Fatal("回滚不正确")
	}
}

// TestAssistantSelection 生成单入口或双入口项目时，技能目录、引用和工具同时裁剪。
func TestAssistantSelection(t *testing.T) {
	src := testRoot(t)
	for _, tc := range []struct {
		id, targets   string
		admin, member bool
	}{
		{"panel", "api,admin,agent", true, false}, {"reader", "api,member,agent", false, true}, {"both", "api,admin,member,agent", true, true},
	} {
		var r result
		must(t, run([]string{"create", tc.id, "--targets", tc.targets, "--source", src, "--git", "none", "--module", "example.com/" + tc.id, "--skip-deps", "--yes"}, &r))
		for _, file := range []string{"main.go", "go.mod", "go.sum", "Dockerfile", "architecture_test.go", "buf.gen.yaml", "scripts/init.sql", "internal/app/testdata/a2ui-v0.9.jsonl", "internal/app/engine.go", "gen/agent/v1/agent.pb.go"} {
			b, err := read(tc.id, "agent_go/"+file)
			must(t, err)
			if bytes.Contains(b, []byte("ddstarter/agent_go")) {
				t.Fatal("残留模板模块名", file)
			}
		}
		b, err := read(tc.id, "agent_go/config/config.yaml")
		must(t, err)
		for _, file := range []string{"deploy/agent.compose.yml", "deploy/compose.agent.yml"} {
			compose, err := read(tc.id, file)
			must(t, err)
			for _, dir := range []string{"config", "agents", "skills"} {
				if !strings.Contains(string(compose), "../agent_go/"+dir+":/"+dir+":ro") {
					t.Fatalf("%s 缺少只读挂载 %s", file, dir)
				}
			}
		}
		for skill, expected := range map[string]bool{"common": true, "member": tc.member, "roles": tc.admin} {
			_, err := read(tc.id, "agent_go/skills/"+skill+"/SKILL.md")
			if (err == nil) != expected {
				t.Fatalf("%s 技能裁剪不一致 %s", tc.id, skill)
			}
		}
		for name, want := range map[string]bool{"admin": tc.admin, "member": tc.member} {
			_, err := read(tc.id, "agent_go/agents/"+name+".yaml")
			if (err == nil) != want || strings.Contains(string(b), "  - "+name) != want {
				t.Fatal("助手入口混用", tc.id, name)
			}
		}
	}
}

// TestAgentSourceAdd 对接已有 API 时，助手可以分仓开发，增补入口不能改写已有引擎。
func TestAgentSourceAdd(t *testing.T) {
	src := testRoot(t)
	must(t, run([]string{"create", "desk", "--source", src, "--targets", "admin", "--api-url", "https://api.example.org", "--git", "separate", "--skip-deps", "--yes"}, &result{}))
	t.Chdir("desk")
	must(t, run([]string{"add", "agent", "--source", src, "--yes"}, &result{}))
	if _, err := os.Stat("agent_go/.git"); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"api_go", "proto/mcp", "deploy/compose.agent.yml"} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("混入自建 API 文件", path)
		}
	}
	for path, want := range map[string]string{
		"agent_go/go.mod":               "module example.com/desk/agent_go",
		"agent_go/buf.gen.yaml":         "example.com/desk/agent_go/gen/",
		"agent_go/architecture_test.go": `const project = "example.com/desk"`,
		"deploy/agent.compose.yml":      "image: desk-agent:local",
	} {
		b, err := read(".", path)
		must(t, err)
		if !strings.Contains(string(b), want) {
			t.Fatal(path, want)
		}
	}
	var r result
	must(t, run(strings.Fields("docker build --targets agent --dry-run"), &r))
	if !strings.Contains(strings.Join(r.Changes, " "), "desk-agent:local") {
		t.Fatal(r)
	}
	file := "agent_go/main.go"
	b, err := read(".", file)
	must(t, err)
	custom := append(b, []byte("\n// 业务项目定制\n")...)
	must(t, os.WriteFile(file, custom, 0644))
	must(t, run([]string{"add", "member,web", "--source", src, "--yes"}, &result{}))
	got, err := read(".", file)
	must(t, err)
	if !bytes.Equal(custom, got) {
		t.Fatal("增补覆盖了业务源码")
	}
}
