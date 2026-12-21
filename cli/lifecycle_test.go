package main

import (
	"bytes"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestSetupPlan 确认预览覆盖全部应用，任何一步预检失败都不应启动服务或写入配置。
func TestSetupPlan(t *testing.T) {
	src := testRoot(t)
	t.Setenv("DDSTARTER_ADMIN_PASSWORD", "")
	t.Setenv("DDSTARTER_ENV_DIR", "")
	must(t, run([]string{"create", "sample", "--preset", "all", "--module", "example.com/sample", "--source", src, "--git", "none", "--skip-deps", "--yes"}, &result{}))
	t.Chdir("sample")
	var r result
	must(t, run(strings.Fields("setup --infra --init-db --dry-run"), &r))
	plan := strings.Join(r.Changes, "\n")
	if r.Status != "preview" || !strings.Contains(plan, "agent_go") || strings.Count(plan, "pnpm install --frozen-lockfile") != 4 || !strings.Contains(plan, "cargo fetch --locked --target host-tuple") || !strings.Contains(plan, "init_db") {
		t.Fatal(plan)
	}
	for _, cmd := range []string{"setup", "setup --skip-deps --yes", "setup --targets api,api --dry-run", "setup --targets member --dry-run", "setup --init-db --targets web --yes", "setup --mode shared --infra --yes", "setup --mode unknown --yes"} {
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
	must(t, run([]string{"create", "demo", "--targets", "api", "--module", "example.com/demo", "--source", src, "--git", "none", "--skip-deps", "--yes"}, &result{}))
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

func clearSetupEnv(t *testing.T) {
	t.Helper()
	for _, kv := range os.Environ() {
		key, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(key, "DDSTARTER_MYSQL_") || strings.HasPrefix(key, "DDSTARTER_REDIS_") {
			t.Setenv(key, "")
			must(t, os.Unsetenv(key))
		}
	}
	for _, key := range []string{"DDSTARTER_ADMIN_PASSWORD", "DDSTARTER_ENV_DIR", "DDSTARTER_INFRA_DIR", "DDSTARTER_ENV"} {
		t.Setenv(key, "")
	}
}

// TestSetupModes 使用隔离的命令替身，禁止测试访问实际项目数据库。
func TestSetupModes(t *testing.T) {
	for _, mode := range []string{"manual", "docker", "shared"} {
		t.Run(mode, func(t *testing.T) {
			src := testRoot(t)
			clearSetupEnv(t)
			must(t, run([]string{"create", "test-api", "--targets", "api", "--module", "example.org/test", "--source", src, "--git", "none", "--skip-deps", "--yes"}, &result{}))
			t.Chdir("test-api")
			bin := t.TempDir()
			t.Setenv("PATH", bin)
			must(t, os.WriteFile(filepath.Join(bin, "docker"), []byte("#!/bin/sh\nexit 0\n"), 0700))
			must(t, os.WriteFile(filepath.Join(bin, "go"), []byte(`#!/bin/sh
if [ "$1" = run ]; then
 test -n "$DDSTARTER_ADMIN_PASSWORD" && test ! -f ../initialized || exit 1
 echo "$DDSTARTER_ADMIN_PASSWORD" > ../initialized
fi
`), 0700))
			if mode == "shared" {
				root := t.TempDir()
				t.Setenv("DDSTARTER_INFRA_DIR", root)
				must(t, os.MkdirAll(root+"/mysql/projects", 0700))
				must(t, os.MkdirAll(root+"/redis", 0700))
				ln, err := net.Listen("tcp", "127.0.0.1:0")
				must(t, err)
				defer ln.Close()
				must(t, os.WriteFile(root+"/redis/.env", []byte("REDIS_PORT="+strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)+"\nREDIS_PASSWORD=fixture-secret\n"), 0600))
				must(t, os.WriteFile(root+"/mysql/create-db.sh", []byte(`#!/bin/sh
test "$1" = test_api || exit 1
root=${0%/mysql/create-db.sh}
echo 'MYSQL_HOST=127.0.0.1
MYSQL_PORT=3306
MYSQL_USER=test_api
MYSQL_DATABASE=test_api
MYSQL_PASSWORD=test' > "$root/mysql/projects/$1.env"
`), 0700))
			}
			if mode == "manual" {
				must(t, os.Remove(filepath.Join(bin, "docker")))
			}
			var preview result
			must(t, run([]string{"setup", "--dry-run", "--json"}, &preview))
			plan := strings.Join(preview.Changes, "\n")
			if strings.Contains(plan, "init_db") != (mode != "manual") || strings.Contains(plan, "docker compose") != (mode == "docker") {
				t.Fatal(plan)
			}
			args := []string{"setup", "--mode", mode, "--skip-deps"}
			must(t, run(append(args, "--dry-run"), &result{}))
			if apiConfigured() {
				t.Fatal("预览写入了配置")
			}
			var r result
			must(t, run(append(args, "--yes"), &r))
			data, err := os.ReadFile(localAPI)
			must(t, err)
			if mode == "manual" {
				if _, err = os.Stat(adminFile); !os.IsNotExist(err) {
					t.Fatal("手动模式不能自动初始化")
				}
				t.Setenv("DDSTARTER_ADMIN_PASSWORD", "explicit-password")
				must(t, run(strings.Fields("setup --init-db --skip-deps --yes"), &result{}))
				if _, err = os.Stat(adminFile); !os.IsNotExist(err) {
					t.Fatal("自设密码不应落盘")
				}
				return
			}
			if mode == "shared" {
				p := exec.Command("go", "run")
				must(t, injectSharedRedis(p))
				if !bytes.Contains(data, []byte("db_name: \"test_api\"")) || bytes.Contains(data, []byte("fixture-secret")) || !strings.Contains(strings.Join(p.Env, "\n"), "DDSTARTER_REDIS_PASSWORD=fixture-secret") {
					t.Fatal("共享服务连接或隔离错误")
				}
			}
			cred, err := os.ReadFile(adminFile)
			must(t, err)
			pw, err := os.ReadFile("initialized")
			must(t, err)
			st, err := os.Stat(adminFile)
			must(t, err)
			if st.Mode().Perm() != 0600 || string(cred) != "DDSTARTER_ADMIN_PASSWORD="+string(pw) || strings.Contains(r.Message+strings.Join(r.Changes, ""), strings.TrimSpace(string(pw))) {
				t.Fatal("初始密码未安全传递")
			}
			must(t, run(append(args, "--yes"), &result{}))
			must(t, run([]string{"setup", "--yes"}, &result{}))
			after, err := os.ReadFile(adminFile)
			must(t, err)
			if !bytes.Equal(cred, after) {
				t.Fatal("重复初始化覆盖口令")
			}
		})
	}
}

// TestCreateBootstrap 验证分仓各自提交生成文件，随后才执行依赖安装。
func TestCreateBootstrap(t *testing.T) {
	src := testRoot(t)
	bin := t.TempDir()
	for _, tool := range []string{"go", "pnpm", "docker"} {
		must(t, os.WriteFile(filepath.Join(bin, tool), []byte(`#!/bin/sh
test "$(git log -1 --format=%s)" = 项目初始化 || exit 1
echo "$1" >> ../installed
`), 0700))
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	clearSetupEnv(t)
	args := []string{"create", "startup", "--targets", "api,admin", "--source", src, "--module", "example.org/startup", "--git", "separate", "--yes"}
	must(t, run(args, &result{}))
	t.Chdir("startup")
	for _, root := range []string{".", "api_go", "admin_react"} {
		out, err := exec.Command("git", "-C", root, "log", "-1", "--format=%D|%s").Output()
		must(t, err)
		if strings.TrimSpace(string(out)) != "HEAD -> master|项目初始化" {
			t.Fatal(root, string(out))
		}
	}
	out, err := exec.Command("git", "ls-files", "api_go", "admin_react").Output()
	must(t, err)
	if len(out) > 0 {
		t.Fatal("根仓重复提交子项目")
	}
	installed, err := os.ReadFile("installed")
	must(t, err)
	if string(installed) != "mod\nmod\ninstall\n" {
		t.Fatal(string(installed))
	}
	var r result
	must(t, run([]string{"start", "--dry-run"}, &r))
	plan := strings.Join(r.Changes, "\n")
	if !strings.Contains(plan, "go run . server") || !strings.Contains(plan, "pnpm dev") || !strings.Contains(plan, "init_db") || apiConfigured() {
		t.Fatal(plan)
	}
	var admin result
	must(t, run([]string{"start", "--targets", "admin", "--dry-run"}, &admin))
	if len(admin.Changes) != 1 || !strings.Contains(admin.Changes[0], "pnpm dev") {
		t.Fatal(admin.Changes)
	}
}

// TestInstallFailure 安装失败保留首次提交，允许在原目录补装。
func TestInstallFailure(t *testing.T) {
	src := testRoot(t)
	bin := t.TempDir()
	must(t, os.WriteFile(filepath.Join(bin, "pnpm"), []byte("#!/bin/sh\nexit 1\n"), 0700))
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	err := run([]string{"create", "retry", "--source", src, "--targets", "web", "--git", "mono", "--yes"}, &result{})
	if err == nil || !strings.Contains(err.Error(), "setup --mode deps") {
		t.Fatal(err)
	}
	out, err := exec.Command("git", "-C", "retry", "log", "-1", "--format=%s").Output()
	must(t, err)
	if strings.TrimSpace(string(out)) != "项目初始化" {
		t.Fatal(string(out))
	}
}
