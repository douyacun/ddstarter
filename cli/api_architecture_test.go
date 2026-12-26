package main

import (
	"bytes"
	"os"
	"os/exec"
	"testing"
)

// TestAPIGate 用生成项目的真实 Git 暂存区核验，工作区内容不能替代待提交版本。
func TestAPIGate(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("需要 POSIX shell")
	}
	cache, err := os.UserCacheDir()
	must(t, err)
	root := testRoot(t)
	if os.Getenv("GOCACHE") == "" {
		t.Setenv("GOCACHE", cache+"/go-build")
	}
	must(t, run([]string{"create", "sample", "--source", root, "--module", "example.org/app", "--targets", "api", "--deploy", "none", "--git", "mono", "--skip-deps", "--yes"}, &result{}))
	t.Chdir("sample")
	check := func(want string, cmd string, args ...string) {
		t.Helper()
		out, err := exec.Command(cmd, args...).CombinedOutput()
		if (err == nil) != (want == "") || !bytes.Contains(out, []byte(want)) {
			t.Fatalf("%s %v: %v %s", cmd, args, err, out)
		}
	}
	check("", "make", "-C", "api_go", "install-hooks")
	const file = "api_go/internal/handler/current.go"
	const baseline = "api_go/checks/baseline.txt"
	original, err := os.ReadFile(file)
	must(t, err)
	must(t, os.WriteFile(file, append(original, []byte("\nfunc extraQuery(){ _ = cli.CfDb }\n")...), 0644))
	check("", "git", "add", file)
	must(t, os.WriteFile(file, original, 0644))
	check("[A08]", "git", "commit", "-qm", "invalid")
	b, err := os.ReadFile(baseline)
	must(t, err)
	must(t, os.WriteFile(baseline, append(b, []byte("1 internal/handler/current.go A08 cli.CfDb\n")...), 0644))
	check("", "git", "add", baseline)
	check("A10", "git", "commit", "-qm", "baseline")
	check("", "git", "restore", "--staged", baseline)
	must(t, os.WriteFile(file, append(original, []byte("\n// valid change\n")...), 0644))
	check("", "git", "add", file)
	must(t, os.WriteFile(file, []byte("broken"), 0644))
	check("缺少本地完整验证", "git", "commit", "-qm", "valid")
}
