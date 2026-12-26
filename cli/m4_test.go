package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestAddPlatforms 验证品牌、配置保留、预览、重复增补和冲突前置检查。
func TestAddPlatforms(t *testing.T) {
	src := testRoot(t)
	must(t, run([]string{"create", "elm", "--source", src, "--targets", "web,mobile", "--api-url", "https://api.example.org", "--platforms", "weixin", "--git", "separate", "--skip-deps", "--yes"}, &result{}))
	t.Chdir("elm")
	for _, f := range []string{"api_go", "agent"} {
		if _, e := os.Lstat(f); !os.IsNotExist(e) {
			t.Fatal("意外资源", f)
		}
	}
	const path = "mobile_uniapp/src/manifest.json"
	m, e := read(".", path)
	must(t, e)
	must(t, os.WriteFile(path, bytes.ReplaceAll(m, []byte(`"appid": ""`), []byte(`"appid": "demo"`)), 0644))
	args := []string{"add", "mobile", "--platforms", "ios", "--source", src}
	before, e := read(".", declaration)
	must(t, e)
	must(t, run(append(args, "--dry-run"), &result{}))
	after, e := read(".", declaration)
	must(t, e)
	if !bytes.Equal(before, after) {
		t.Fatal("预览修改声明")
	}
	must(t, run(append(args, "--yes"), &result{}))
	var repeated result
	must(t, run(append(args, "--yes"), &repeated))
	b, e := read(".", path)
	must(t, e)
	if len(repeated.Changes) > 0 || !strings.Contains(string(b), "demo") || !strings.Contains(string(b), "ios") || strings.Contains(string(b), "android") {
		t.Fatal("平台合并错误")
	}
	must(t, os.Mkdir("desktop_tauri", 0755))
	must(t, os.WriteFile("desktop_tauri/index.html", []byte("业务内容"), 0644))
	args = []string{"add", "desktop", "--source", src, "--yes"}
	expectCode(t, run(args, &result{}), 3)
	if _, e = os.Stat("desktop_tauri/package.json"); !os.IsNotExist(e) {
		t.Fatal("增补污染目录")
	}
	must(t, os.Remove("desktop_tauri/index.html"))
	must(t, run(args, &result{}))
	if _, e = os.Stat("desktop_tauri/.git"); e != nil {
		t.Fatal(e)
	}
	must(t, run([]string{"add", "agent", "--api-url", "https://api.example.org", "--source", src, "--yes"}, &result{}))
	must(t, run([]string{"check"}, &result{}))
}

// TestRollback 模拟增补期间目标被占用，已写和已改文件均须恢复。
func TestRollback(t *testing.T) {
	testRoot(t)
	must(t, os.WriteFile("a", []byte("original"), 0644))
	must(t, os.WriteFile("z", []byte("occupied"), 0644))
	e := applyChanges(config{}, config{}, files{"a": []byte("original")}, files{"a": []byte("updated"), "b/new": []byte("new"), "z": []byte("collision")})
	if e == nil {
		t.Fatal("未发现并发冲突")
	}
	a, e := read(".", "a")
	must(t, e)
	if _, e = os.Stat("b"); !os.IsNotExist(e) || string(a) != "original" {
		t.Fatal("未完全回滚")
	}
}

// TestRemote 使用本机测试服务验证固定版本、摘要、拒绝损坏缓存及离线命中。
func TestRemote(t *testing.T) {
	src := testRoot(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	must(t, pack(options{source: src, output: "release.zip"}, &result{}))
	b, e := os.ReadFile("release.zip")
	must(t, e)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(b) }))
	defer srv.Close()
	args := []string{"create", "site", "--source", srv.URL, "--targets", "web", "--api-url", "https://api.example.org", "--git", "none", "--skip-deps", "--yes", "--template-version", templateVersion, "--sha256", checksum(b)}
	bad := append([]string{}, args...)
	bad[len(bad)-1] = strings.Repeat("0", 64)
	expectCode(t, run(bad, &result{}), 2)
	bad[len(bad)-3] = "0.2.0"
	expectCode(t, run(bad, &result{}), 2)
	must(t, run(args, &result{}))
	srv.Close()
	args[1] = "offline"
	must(t, run(args, &result{}))
	cache := filepath.Join(home, ".ddstarter/cache/templates", checksum(b)+".zip")
	must(t, os.WriteFile(cache, []byte("corrupt"), 0600))
	args[1] = "broken"
	if run(args, &result{}) == nil {
		t.Fatal("错误缓存未被拒绝")
	}
}

// TestAccountTargets 确保升级 CLI 不会改变旧项目的登录范围。
func TestAccountTargets(t *testing.T) {
	legacy := config{Targets: []string{"api", "web"}}
	if userLogin(legacy) {
		t.Fatal("旧静态站被开启登录")
	}
	legacy.Targets = append(legacy.Targets, "member", "agent")
	must(t, validateTargets(legacy))
	if !userLogin(legacy) {
		t.Fatal("旧用户端登录丢失")
	}
	legacy.UserAccounts = true
	if validateTargets(legacy) == nil {
		t.Fatal("新项目不应再接受独立 member 选项")
	}
}
