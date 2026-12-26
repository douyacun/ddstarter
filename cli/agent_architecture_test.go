package main

import (
	"bytes"
	"os"
	"os/exec"
	"testing"
)

// TestAgentHookChain 使用临时单仓验证两端门禁都读取暂存快照，保留用户钩子。
func TestAgentHookChain(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("需要 POSIX shell")
	}
	cache, err := os.UserCacheDir()
	must(t, err)
	root := testRoot(t)
	if os.Getenv("GOCACHE") == "" {
		t.Setenv("GOCACHE", cache+"/go-build")
	}
	must(t, run([]string{"create", "sample", "--source", root, "--module", "example.org/app", "--targets", "api,admin,agent", "--deploy", "none", "--git", "mono", "--skip-deps", "--yes"}, &result{}))
	t.Chdir("sample")
	check := func(want string, args ...string) {
		t.Helper()
		out, err := exec.Command(args[0], args[1:]...).CombinedOutput()
		if (err == nil) != (want == "") || !bytes.Contains(out, []byte(want)) {
			t.Fatalf("%v: %v %s", args, err, out)
		}
	}
	for _, dir := range []string{"api_go", "agent_go", "agent_go"} {
		check("", "make", "-C", dir, "install-hooks")
	}
	const file = "agent_go/internal/app/extra.go"
	must(t, os.WriteFile(file, []byte("package app\nimport _ \"example.org/app/api_go/internal/dao\"\n"), 0644))
	check("", "git", "add", file)
	must(t, os.WriteFile(file, []byte("package app\n"), 0644))
	check("G02", "git", "commit", "-qm", "invalid")
	check("", "git", "add", file)
	const api = "api_go/internal/handler/current.go"
	original, err := os.ReadFile(api)
	must(t, err)
	must(t, os.WriteFile(api, append(original, []byte("\nfunc extraQuery(){ _ = cli.CfDb }\n")...), 0644))
	check("", "git", "add", api)
	check("[A08]", "git", "commit", "-qm", "invalid")
	check("", "git", "restore", "--staged", api)
	must(t, os.WriteFile(file, []byte("broken"), 0644))
	check("缺少本地完整验证", "git", "commit", "-qm", "valid")
	const hook = ".git/hooks/pre-commit"
	const custom = "#!/bin/sh\nexit 1\n"
	must(t, os.WriteFile(hook, []byte(custom), 0755))
	check("保留已有", "make", "-C", "agent_go", "install-hooks")
	b, err := os.ReadFile(hook)
	must(t, err)
	if string(b) != custom {
		t.Fatal("自定义钩子被覆盖")
	}
}
