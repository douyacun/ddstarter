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
	env, err := os.ReadFile(localEnv)
	must(t, err)
	for _, line := range strings.Split(string(env), "\n") {
		k, v, _ := strings.Cut(line, "=")
		if (k == "MYSQL_LOCAL_PORT" || k == "REDIS_LOCAL_PORT") && !bytes.Contains(data, []byte("port: "+v+"\n")) {
			t.Fatal("端口不匹配")
		}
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
			fakeGenerators(t, bin)
			t.Setenv("PATH", bin)
			must(t, os.WriteFile(filepath.Join(bin, "docker"), []byte("#!/bin/sh\necho present\n"), 0700))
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
			if r.initialPassword != strings.TrimSpace(string(pw)) || bytes.Contains(encode(r), bytes.TrimSpace(pw)) || st.Mode().Perm() != 0600 || string(cred) != "DDSTARTER_ADMIN_PASSWORD="+string(pw) || strings.Contains(r.Message+strings.Join(r.Changes, ""), strings.TrimSpace(string(pw))) {
				t.Fatal("初始密码未安全传递")
			}
			var repeated result
			must(t, run(append(args, "--yes"), &repeated))
			if repeated.initialPassword != "" {
				t.Fatal("重复执行泄露初始密码")
			}
			must(t, run([]string{"setup", "--yes"}, &result{}))
			after, err := os.ReadFile(adminFile)
			must(t, err)
			if !bytes.Equal(cred, after) {
				t.Fatal("重复初始化覆盖口令")
			}
			if mode == "shared" {
				// 同名项目重新生成，已有凭据但本地配置丢失。禁止调用建库脚本和 init_db。
				must(t, os.Remove(localAPI))
				must(t, os.Remove(adminFile))
				root := infraRoot()
				must(t, os.WriteFile(root+"/mysql/create-db.sh", []byte("#!/bin/sh\nexit 1\n"), 0700))
				must(t, os.WriteFile(filepath.Join(bin, "docker"), []byte(`#!/bin/sh
IFS= read -r pw
test "$pw" = test || exit 1
IFS= read -r sql || :
case "$sql" in
 'SELECT '*|'SHOW TABLES;') echo present;;
 *) exit 1;;
esac
`), 0700))
				var reuse result
				must(t, run(append(args, "--dry-run"), &reuse))
				if strings.Contains(strings.Join(reuse.Changes, " "), "init_db") || apiConfigured() {
					t.Fatal("复用预览不应初始化")
				}
				env, err := os.ReadFile(root + "/mysql/projects/test_api.env")
				must(t, err)
				must(t, os.WriteFile(root+"/mysql/projects/test_api.env", bytes.ReplaceAll(env, []byte("test_api"), []byte("wrong")), 0600))
				expectCode(t, run(append(args, "--yes"), &result{}), 3)
				if apiConfigured() {
					t.Fatal("错误凭据写入项目")
				}
				must(t, os.WriteFile(root+"/mysql/projects/test_api.env", env, 0600))
				must(t, run(append(args, "--yes"), &result{}))
				if !apiConfigured() {
					t.Fatal("未恢复连接")
				}
				if _, err := os.Stat(adminFile); !os.IsNotExist(err) {
					t.Fatal("复用时不应创建管理员密码")
				}
				must(t, os.MkdirAll("agent_go/scripts", 0700))
				must(t, os.WriteFile("agent_go/scripts/init.sql", []byte("CREATE TABLE forbidden"), 0600))
				must(t, os.WriteFile(root+"/mysql/projects/test_api_agent.env", bytes.ReplaceAll(env, []byte("test_api"), []byte("test_api_agent")), 0600))
				c, err := load(declaration)
				must(t, err)
				must(t, setupAgentDB(c, sharedReady))
				saved, err := os.ReadFile(".env.agent")
				must(t, err)
				if !bytes.Contains(saved, []byte("/test_api_agent?")) {
					t.Fatal("未恢复助手库")
				}
			}

		})
	}
}

// TestCreateBootstrap 验证分仓各自提交生成文件，随后才执行依赖安装。
func TestCreateBootstrap(t *testing.T) {
	src := testRoot(t)
	bin := t.TempDir()
	fakeGenerators(t, bin)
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
	for _, lang := range []string{"go", "ts"} {
		_, e := os.Stat("proto/gen/" + lang + "/fixture")
		must(t, e)
		must(t, exec.Command("git", "-C", "proto", "check-ignore", "gen/"+lang+"/fixture").Run())
	}
	for _, root := range []string{"proto", "deploy", "api_go", "admin_react"} {
		out, err := exec.Command("git", "-C", root, "log", "-1", "--format=%D|%s").Output()
		must(t, err)
		if strings.TrimSpace(string(out)) != "HEAD -> master|项目初始化" {
			t.Fatal(root, string(out))
		}
	}
	if _, err := os.Lstat(".git"); !os.IsNotExist(err) {
		t.Fatal("分仓工作区不应初始化根仓")
	}
	installed, err := os.ReadFile("installed")
	must(t, err)
	if string(installed) != "mod\nmod\ninstall\n" {
		t.Fatal(string(installed))
	}
	var r result
	must(t, run([]string{"start", "--dry-run"}, &r))
	plan := strings.Join(r.Changes, "\n")
	if !strings.Contains(plan, "go run . server") || !strings.Contains(plan, "pnpm dev") || strings.Contains(plan, "init_db") || !strings.Contains(plan, "ddstarter setup") || apiConfigured() {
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
	err := run([]string{"create", "retry", "--source", src, "--targets", "web", "--api-url", "https://api.example.org", "--git", "mono", "--yes"}, &result{})
	if err == nil || !strings.Contains(err.Error(), "setup --mode deps") {
		t.Fatal(err)
	}
	out, err := exec.Command("git", "-C", "retry", "log", "-1", "--format=%s").Output()
	must(t, err)
	if strings.TrimSpace(string(out)) != "项目初始化" {
		t.Fatal(string(out))
	}
}

// fakeGenerators 在隔离 PATH 验证创建和初始化会先生成产物，不下载工具。
func fakeGenerators(t *testing.T, bin string) {
	t.Helper()
	for name, v := range map[string]string{"buf": "1.54.0", "protoc-gen-go": "1.36.6", "protoc-gen-connect-go": "1.18.1", "protoc-gen-es": "2.5.1"} {
		script := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo " + v + "; exit; fi\n" + `
if [ "$1" = generate ]; then
 case "$4" in
  *web*) dir=ts ;;
  *) dir=go ;;
 esac
 /bin/mkdir -p "$6/proto/gen/$dir"
 echo "// Code generated by protoc-gen-fixture" > "$6/proto/gen/$dir/fixture"
fi
`
		must(t, os.WriteFile(filepath.Join(bin, name), []byte(script), 0700))
	}
}

// TestSharedProtoLifecycle 验证缺失恢复、缓存失效、手写文件保护和按语言清理。
func TestSharedProtoLifecycle(t *testing.T) {
	src := testRoot(t)
	bin := t.TempDir()
	fakeGenerators(t, bin)
	must(t, run(append(strings.Fields("create sample --git none --module example.org/sample --targets api,admin --skip-deps --yes --source"), src), &result{}))
	t.Chdir("sample")
	t.Setenv("PATH", bin)
	apps := []string{"api", "admin"}
	must(t, ensureProto(".", apps, false))
	const goFile = "proto/gen/go/fixture"
	const tsFile = "proto/gen/ts/fixture"
	must(t, os.Remove(filepath.Join(bin, "buf")))
	must(t, ensureProto(".", apps, true))
	fakeGenerators(t, bin)
	must(t, os.Remove(goFile))
	must(t, ensureProto(".", apps, true))
	_, err := read(".", goFile)
	must(t, err)
	must(t, os.WriteFile("proto/gen/go/old.pb.go", []byte("// Code generated by protoc-gen-go"), 0644))
	must(t, os.WriteFile(tsFile, []byte("handwritten"), 0644))
	if protoGen(options{targets: "api", check: true}, &result{}) == nil {
		t.Fatal("检查未发现过期文件")
	}
	_, err = read(".", "proto/gen/go/old.pb.go")
	must(t, err)
	must(t, protoGen(options{targets: "api"}, &result{}))
	if _, err = os.Stat("proto/gen/go/old.pb.go"); !os.IsNotExist(err) {
		t.Fatal("未移除过期的生成文件")
	}
	if protoGen(options{targets: "admin"}, &result{}) == nil {
		t.Fatal("应保护手写文件")
	}
	data, err := read(".", tsFile)
	must(t, err)
	if string(data) != "handwritten" {
		t.Fatal("误写其他端文件")
	}
}

// TestCreateServices 验证稍后配置不触发隐式建库、切换失败回滚和备份。
func TestCreateServices(t *testing.T) {
	src := testRoot(t)
	clearSetupEnv(t)
	args := []string{"create", "pilot", "--source", src, "--targets", "api", "--module", "example.org/pilot", "--git", "none", "--skip-deps", "--yes", "--services"}
	expectCode(t, run(append(args, "invalid"), &result{}), 2)
	must(t, run(append(args, "later"), &result{}))
	t.Chdir("pilot")
	c, err := load(declaration)
	must(t, err)
	expectCode(t, checkStartDatabases(c, options{}, &result{}, true, false), 2)
	if apiConfigured() {
		t.Fatal("未选择配置却写入了连接")
	}
	must(t, run(strings.Fields("setup --mode manual --skip-deps --yes"), &result{}))
	custom := []byte("# custom connection")
	must(t, os.WriteFile(localAPI, custom, 0600))
	t.Setenv("DDSTARTER_INFRA_DIR", t.TempDir())
	if run(strings.Fields("setup --reconfigure --mode shared --skip-deps --yes"), &result{}) == nil {
		t.Fatal("共享服务不存在")
	}
	data, err := os.ReadFile(localAPI)
	must(t, err)
	if !bytes.Equal(data, custom) {
		t.Fatal("未还原旧配置")
	}
	var r result
	must(t, run(strings.Fields("setup --reconfigure --mode manual --skip-deps --yes"), &r))
	backup, err := filepath.Glob(".env.backup-*/config.yml")
	must(t, err)
	if len(backup) != 1 {
		t.Fatal("缺少备份")
	}
	data, err = os.ReadFile(backup[0])
	must(t, err)
	if !bytes.Equal(data, custom) {
		t.Fatal("备份不完整")
	}
}

// TestOccupiedPort 模拟两个项目使用同一默认端口。
func TestOccupiedPort(t *testing.T) {
	occupied, err := net.Listen("tcp4", "127.0.0.1:0")
	must(t, err)
	defer occupied.Close()
	ln, err := localListener(strconv.Itoa(occupied.Addr().(*net.TCPAddr).Port))
	must(t, err)
	defer ln.Close()
	if occupied.Addr().String() == ln.Addr().String() {
		t.Fatal("重复端口")
	}
}

// TestSeparateAdd 从纯桌面项目增补网站，仅提交新增仓库的模板文件。
func TestSeparateAdd(t *testing.T) {
	src := testRoot(t)
	must(t, run([]string{"create", "addon", "--targets", "desktop", "--api-url", "https://api.example.org", "--git", "separate", "--source", src, "--yes", "--skip-deps"}, &result{}))
	t.Chdir("addon")
	for _, d := range []string{".git", "proto", "deploy"} {
		if _, err := os.Lstat(d); !os.IsNotExist(err) {
			t.Fatal("意外目录", d)
		}
	}
	must(t, os.Mkdir("web_nextjs", 0755))
	must(t, os.WriteFile("web_nextjs/private.txt", []byte("local"), 0600))
	must(t, run([]string{"add", "web", "--source", src, "--yes"}, &result{}))
	for _, d := range []string{"desktop_tauri", "web_nextjs", "proto", "deploy"} {
		out, err := exec.Command("git", "-C", d, "log", "-1", "--format=%s").Output()
		must(t, err)
		if strings.TrimSpace(string(out)) != "项目初始化" {
			t.Fatal(d, string(out))
		}
	}
	out, err := exec.Command("git", "-C", "web_nextjs", "ls-files", "private.txt").Output()
	must(t, err)
	if len(out) > 0 {
		t.Fatal("提交了已有文件")
	}
}

// TestSharedInspection 只有明确的未知库错误才允许重建，不能将认证或表结构问题当成空库。
func TestSharedInspection(t *testing.T) {
	testRoot(t)
	root := t.TempDir()
	t.Setenv("DDSTARTER_INFRA_DIR", root)
	t.Setenv("PATH", root)
	must(t, os.MkdirAll(root+"/mysql/projects", 0700))
	must(t, os.WriteFile(root+"/mysql/projects/sample.env", []byte("MYSQL_HOST=127.0.0.1\nMYSQL_PORT=3306\nMYSQL_USER=sample\nMYSQL_DATABASE=sample\nMYSQL_PASSWORD=test\n"), 0600))
	must(t, os.WriteFile(root+"/docker", []byte(`#!/bin/sh
IFS= read -r pw
IFS= read -r sql || :
case "$STATE" in
 missing) echo "ERROR 1049 (42000): Unknown database 'sample'" >&2; exit 1;;
 denied) echo "ERROR 1045 (28000): Access denied" >&2; exit 1;;
 empty) exit 0;;
 partial) test "$sql" = 'SHOW TABLES;' || exit 1; echo present;;
 ready) echo present;;
 *) exit 1;;
esac
`), 0700))
	for state, want := range map[string]sharedState{"missing": sharedMissing, "empty": sharedEmpty, "denied": "", "partial": "", "ready": sharedReady} {
		t.Setenv("STATE", state)
		for _, agent := range []bool{true, false} {
			got, err := inspectShared("sample", agent, nil)
			if got != want || (err != nil) != (want == "") {
				t.Fatalf("%s %v: %s %v", state, agent, got, err)
			}
		}
	}
	// 真实启动入口复用相同判断，预览和无人值守都不能写库。
	clearSetupEnv(t)
	t.Setenv("DDSTARTER_INFRA_DIR", root)
	must(t, os.MkdirAll("api_go/config", 0700))
	must(t, os.WriteFile(localAPI, []byte(sharedMarker+`mysql:
  host: 127.0.0.1
  port: 3306
  user: "sample"
  password: "test"
  db_name: "sample"
`), 0600))
	var c config
	c.Project.ID = "sample"
	for _, state := range []string{"missing", "empty", "ready", "partial", "denied"} {
		t.Setenv("STATE", state)
		var preview result
		err := checkStartDatabases(c, options{dry: true}, &preview, true, false)
		needsInit := state == "missing" || state == "empty"
		if (err != nil) != (state == "partial" || state == "denied") || strings.Contains(strings.Join(preview.Changes, " "), "需确认") != needsInit {
			t.Fatal(state, err, preview.Changes)
		}
		err = checkStartDatabases(c, options{noninteractive: true}, &result{}, true, false)
		if (err == nil) != (state == "ready") {
			t.Fatal(state, err)
		}
		if _, err := os.Lstat(adminFile); !os.IsNotExist(err) {
			t.Fatal("未确认时生成密码")
		}
	}
	if _, err := inspectShared("sample", true, []byte("AGENT_DSN=external\n")); err == nil {
		t.Fatal("助手连接归属错误未被拦截")
	}
}

// TestResetPassword 在隔离目录验证预览、确认、失败保护和口令输出边界。
func TestResetPassword(t *testing.T) {
	src := testRoot(t)
	clearSetupEnv(t)
	must(t, run([]string{"create", "demo", "--targets", "api", "--source", src, "--module", "example.com/demo", "--git", "none", "--skip-deps", "--yes"}, &result{}))
	t.Chdir("demo")
	must(t, privateFile(localAPI, []byte(sharedMarker)))
	old := []byte("DDSTARTER_ADMIN_PASSWORD=old\n")
	must(t, privateFile(adminFile, old))
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	must(t, run([]string{"reset-password", "--dry-run"}, &result{}))
	expectCode(t, run([]string{"reset-password", "--json"}, &result{}), 2)
	expectCode(t, run([]string{"reset-password", "--yes"}, &result{}), 2)
	data, err := read(".", adminFile)
	must(t, err)
	if !bytes.Equal(old, data) {
		t.Fatal("失败覆盖了原密码文件")
	}
	must(t, os.WriteFile(bin+"/go", []byte("#!/bin/sh\nIFS= read -r pw || :\ntest -n \"$pw\"\n"), 0700))
	var r result
	must(t, run([]string{"reset-password", "--yes", "--json"}, &r))
	data, err = read(".", adminFile)
	must(t, err)
	if r.initialPassword == "" || string(data) != "DDSTARTER_ADMIN_PASSWORD="+r.initialPassword+"\n" || bytes.Contains(encode(r), []byte(r.initialPassword)) {
		t.Fatal("密码文件或输出错误")
	}
	t.Setenv("DDSTARTER_ENV", "prod")
	expectCode(t, run([]string{"reset-password", "--yes"}, &result{}), 2)
}
