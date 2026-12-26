package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestLocalGateDistribution 通过分仓真实索引检查门禁分发、目录兼容和语义反例。
func TestLocalGateDistribution(t *testing.T) {
	root := testRoot(t)
	must(t, run([]string{"create", "gates", "--module", "example.org/acme", "--source", root, "--git", "separate", "--targets", "api,admin,mobile,agent", "--platforms", "weixin", "--deploy", "none", "--skip-deps", "--yes"}, &result{}))
	t.Chdir("gates")
	for dir, kind := range map[string]string{"api_go": "api", "agent_go": "agent", "admin_react": "admin", "mobile_uniapp": "mobile", "proto": ""} {
		paths := []string{".codex/gate.py", ".codex/README.md", ".codex/hooks.json", "AGENTS.md"}
		if kind != "" {
			for _, role := range []string{"development", "review"} {
				paths = append(paths, ".agents/skills/"+kind+"-"+role+"/SKILL.md")
			}
		}
		for _, p := range paths {
			must(t, exec.Command("git", "-C", dir, "ls-files", "--error-unmatch", p).Run())
		}
		b, err := os.ReadFile(filepath.Join(dir, ".git/hooks/pre-commit"))
		must(t, err)
		if !bytes.Contains(b, []byte("gate.py staged")) {
			t.Fatal("缺少提交门禁 " + dir)
		}
		if kind == "api" || kind == "agent" {
			if out, e := exec.Command("make", "-C", dir, "arch-check").CombinedOutput(); e != nil {
				t.Fatalf("%s %v %s", dir, e, out)
			}
		}
	}
	t.Chdir("agent_go")
	const file = "internal/app/keyword.go"
	must(t, os.WriteFile(file, []byte(`package app
import "strings"
func choose(q string)string{ const tool="draft_role_menus";if strings.Contains(q,"菜单"){return tool};return ""}`), 0644))
	must(t, exec.Command("git", "add", file).Run())
	if out, e := exec.Command("git", "hook", "run", "pre-commit").CombinedOutput(); e == nil || !bytes.Contains(out, []byte("G06")) {
		t.Fatalf("关键词决策未拦截 %v %s", e, out)
	}
}

// TestLocalGateManifest 项目名可以叫 proto，不能通过删目标声明或删门禁让应用静默退出验证。
func TestLocalGateManifest(t *testing.T) {
	root := testRoot(t)
	must(t, run([]string{"create", "proto", "--module", "example.org/demo", "--source", root, "--git", "mono", "--targets", "api,admin", "--deploy", "none", "--skip-deps", "--yes"}, &result{}))
	t.Chdir("proto")
	check := func(want string) {
		t.Helper()
		out, err := exec.Command("git", "hook", "run", "pre-commit").CombinedOutput()
		if err == nil || !bytes.Contains(out, []byte(want)) {
			t.Fatalf("期望 %s 实际 %s %v", want, out, err)
		}
	}
	check("缺少本地完整验证")
	original, e := os.ReadFile("ddstarter.yaml")
	must(t, e)
	must(t, os.WriteFile("ddstarter.yaml", bytes.Replace(original, []byte(`"api",`), nil, 1), 0644))
	check("模块目录与项目声明不符 api_go")
	must(t, os.WriteFile("ddstarter.yaml", original, 0644))
	must(t, os.Remove("api_go/checks/pre-commit"))
	check("缺少本地门禁")
}
