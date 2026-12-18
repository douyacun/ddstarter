package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestSetupPlan 确认预览覆盖全部应用，任何一步预检失败都不应启动服务或写入配置。
func TestSetupPlan(t *testing.T) {
	src := testRoot(t)
	t.Setenv("DDSTARTER_ADMIN_PASSWORD", "")
	t.Setenv("DDSTARTER_ENV_DIR", "")
	must(t, run([]string{"create", "sample", "--preset", "all", "--module", "example.com/sample", "--source", src, "--git", "none", "--yes"}, &result{}))
	t.Chdir("sample")
	var r result
	must(t, run(strings.Fields("setup --infra --init-db --dry-run"), &r))
	plan := strings.Join(r.Changes, "\n")
	if r.Status != "preview" || !strings.Contains(plan, "agent_go") || strings.Count(plan, "pnpm install --frozen-lockfile") != 4 || !strings.Contains(plan, "cargo fetch --locked --target host-tuple") || !strings.Contains(plan, "init_db") {
		t.Fatal(plan)
	}
	for _, cmd := range []string{"setup", "setup --skip-deps --yes", "setup --targets api,api --dry-run", "setup --targets member --dry-run", "setup --init-db --targets web --yes", "setup --init-db --infra --yes"} {
		expectCode(t, run(strings.Fields(cmd), &result{}), 2)
	}
	for _, path := range []string{localAPI, localEnv} {
		if _, e := os.Stat(path); !os.IsNotExist(e) {
			t.Fatal(path)
		}
	}
	t.Setenv("PATH", t.TempDir())
	must(t, run(strings.Fields("doctor --targets web"), &r))
	if !strings.Contains(r.Message, "缺少依赖") || strings.Contains(r.Message, "rustc") {
		t.Fatal(r.Message)
	}
	must(t, run(strings.Fields("info --json"), &r))
	if r.Project == nil || r.Project.Project.ID != "sample" || r.CLI != version {
		t.Fatal("项目声明丢失")
	}
}

// TestLocalSetup 用无副作用的 Compose 替身验证权限、重复执行和配置冲突。
func TestLocalSetup(t *testing.T) {
	src := testRoot(t)
	t.Setenv("DDSTARTER_ENV_DIR", "")
	must(t, run([]string{"create", "demo", "--targets", "api", "--module", "example.com/demo", "--source", src, "--git", "none", "--yes"}, &result{}))
	t.Chdir("demo")
	bin := t.TempDir()
	must(t, os.WriteFile(filepath.Join(bin, "docker"), []byte("#!/bin/sh\ntest -z \"$DDSTARTER_ADMIN_PASSWORD\" && test \"$1\" = compose\n"), 0700))
	t.Setenv("PATH", bin)
	t.Setenv("DDSTARTER_ADMIN_PASSWORD", "test-only")
	args := strings.Fields("setup --infra --skip-deps --yes")
	var r result
	must(t, run(args, &r))
	for _, path := range []string{localAPI, localEnv} {
		st, e := os.Stat(path)
		must(t, e)
		if st.Mode().Perm() != 0600 {
			t.Fatal(path)
		}
	}
	c, e := load(declaration)
	must(t, e)
	pending, e := localConfigs(c, true)
	must(t, e)
	if len(pending) != 0 {
		t.Fatal("已有配置不能覆写")
	}
	data, e := os.ReadFile(localAPI)
	must(t, e)
	if !bytes.Contains(data, []byte("port: 13306")) || !bytes.Contains(data, []byte("port: 16379")) {
		t.Fatal("端口不匹配")
	}
	custom := append(data, []byte("# 自定义\n")...)
	must(t, os.WriteFile(localAPI, custom, 0600))
	must(t, run(args, &result{}))
	expectCode(t, run(strings.Fields("setup --infra --init-db --dry-run"), &result{}), 3)
	after, e := os.ReadFile(localAPI)
	must(t, e)
	if !bytes.Equal(custom, after) {
		t.Fatal("覆盖自定义配置")
	}
	must(t, os.Rename(localAPI, "saved"))
	must(t, os.Symlink("saved", localAPI))
	expectCode(t, run(args, &result{}), 2)
}

// TestSelfSwitch 用隔离安装前缀模拟正式包。错误摘要、错误版本、并发和回退文件变更均不能切换入口。
func TestSelfSwitch(t *testing.T) {
	testRoot(t)
	prefix := t.TempDir()
	root := filepath.Join(prefix, "lib", "ddstarter")
	entry := filepath.Join(prefix, "bin", "ddstarter")
	old := filepath.Join(root, "1.3.1", "ddstarter")
	must(t, os.MkdirAll(filepath.Dir(old), 0700))
	must(t, os.MkdirAll(filepath.Dir(entry), 0700))
	fake := func(v string) []byte { return []byte("#!/bin/sh\necho 'ddstarter " + v + " · schema 1'\n") }
	must(t, os.WriteFile(old, fake("1.3.1"), 0700))
	must(t, os.Symlink(old, entry))
	must(t, os.WriteFile("new", fake("1.4.1"), 0700))
	invoke := func(args ...string) error {
		return run(append([]string{"self", args[0], "--prefix", prefix}, args[1:]...), &result{})
	}
	assertLink := func(want string) {
		t.Helper()
		v, e := os.Readlink(entry)
		must(t, e)
		if v != want {
			t.Fatal(v)
		}
	}
	sha := checksum(fake("1.4.1"))
	expectCode(t, invoke("upgrade", "--version", "1.3.0", "--sha256", sha, "--yes"), 2)
	expectCode(t, invoke("upgrade", "--version", "1.4.1", "--sha256", sha, "--offline", "--yes"), 3)
	expectCode(t, invoke("upgrade", "--version", "1.4.1", "--sha256", checksum(nil), "--binary", "new", "--yes"), 3)
	expectCode(t, invoke("upgrade", "--version", "1.4.2", "--sha256", sha, "--binary", "new", "--yes"), 3)
	must(t, invoke("upgrade", "--version", "1.4.1", "--sha256", sha, "--binary", "new", "--dry-run"))
	assertLink(old)
	must(t, invoke("upgrade", "--version", "1.4.1", "--sha256", sha, "--binary", "new", "--yes"))
	next := filepath.Join(root, "1.4.1", "ddstarter")
	assertLink(next)
	must(t, invoke("upgrade", "--version", "1.4.1", "--sha256", sha, "--offline", "--yes"))
	must(t, os.Mkdir(filepath.Join(root, "lock"), 0700))
	expectCode(t, invoke("rollback", "--yes"), 3)
	must(t, os.Remove(filepath.Join(root, "lock")))
	must(t, os.WriteFile(old, append(fake("1.3.1"), '\n'), 0700))
	expectCode(t, invoke("rollback", "--yes"), 3)
	assertLink(next)
	must(t, os.WriteFile(old, fake("1.3.1"), 0700))
	must(t, invoke("rollback", "--yes"))
	assertLink(old)
	must(t, invoke("rollback", "--yes"))
	assertLink(next)
}

// TestCompletion 加载实际脚本并模拟逗号续选，避免补全重复应用。
func TestCompletion(t *testing.T) {
	for _, shell := range []string{"bash", "zsh"} {
		t.Run(shell, func(t *testing.T) {
			if _, e := exec.LookPath(shell); e != nil {
				t.Skip(shell)
			}
			var r result
			must(t, run([]string{"completion", shell}, &r))
			code := r.Message + "\nCOMP_WORDS=(ddstarter setup --targets api,);COMP_CWORD=3;_ddstarter;echo \"${COMPREPLY[@]}\""
			if shell == "zsh" {
				code = "compdef(){ :; };compadd(){ echo \"$@\"; };\n" + r.Message + "\nwords=(ddstarter setup --targets api,);CURRENT=4;_ddstarter"
			}
			out, e := exec.Command(shell, "-c", code).CombinedOutput()
			if e != nil || !bytes.Contains(out, []byte("api,admin")) || bytes.Contains(out, []byte("api,api")) || bytes.Contains(out, []byte("api,agent")) {
				t.Fatalf("%s %v", out, e)
			}
		})
	}
}
