package main

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestPreferences 从空目录设置偏好，验证覆盖顺序、私有权限、单键重置与配置隔离。
func TestPreferences(t *testing.T) {
	root := testRoot(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	for key, v := range map[string]string{"modulePrefix": "example.org/team", "templateSource": root, "git": "none", "deploy": "none", "packageManager": "pnpm"} {
		must(t, run([]string{"config", "set", key, v}, &result{}))
	}
	var list result
	must(t, run([]string{"config", "list", "--json"}, &list))
	if len(list.Preferences) != 5 {
		t.Fatal(list)
	}
	path := filepath.Join(home, ".ddstarter", "config.yaml")
	info, e := os.Stat(path)
	must(t, e)
	if info.Mode().Perm()&0077 != 0 {
		t.Fatal(info.Mode())
	}
	before, e := os.ReadFile(path)
	must(t, e)
	for _, args := range []string{"config set token value", "config set git other", "config set modulePrefix ../bad", "config set packageManager npm", "config set templateSource https://example.org"} {
		expectCode(t, run(strings.Fields(args), &result{}), 2)
	}
	after, e := os.ReadFile(path)
	must(t, e)
	if !bytes.Equal(before, after) {
		t.Fatal("非法偏好改写了文件")
	}
	must(t, run(strings.Fields("create mall --preset management --yes"), &result{}))
	c, e := load("mall/ddstarter.yaml")
	must(t, e)
	if c.Project.Module != "example.org/team/mall" || c.Git != "none" || c.Deploy != "none" {
		t.Fatal(c)
	}
	must(t, run(strings.Fields("create shop --preset ai --module example.net/shop --deploy docker --git mono --yes"), &result{}))
	c, e = load("shop/ddstarter.yaml")
	must(t, e)
	if c.Project.Module != "example.net/shop" || c.Git != "mono" || c.Deploy != "docker" {
		t.Fatal(c)
	}
	must(t, run(strings.Fields("config reset deploy"), &result{}))
	p, _, e := readPreferences()
	must(t, e)
	if len(p) != 4 || p["deploy"] != "" {
		t.Fatal(p)
	}
	must(t, run(strings.Fields("config reset"), &result{}))
	if _, e := os.Stat(path); !os.IsNotExist(e) {
		t.Fatal(e)
	}
}

// TestPresets 每个预设都写入普通项目声明，后续验证和补端无需理解预设名。
func TestPresets(t *testing.T) {
	root := testRoot(t)
	t.Setenv("HOME", t.TempDir())
	for _, key := range presetNames {
		name := "demo-" + key
		args := []string{"create", name, "--source", root, "--preset", key, "--module", "example.org/" + name, "--git", "none", "--yes"}
		must(t, run(args, &result{}))
		c, err := load(name + "/ddstarter.yaml")
		must(t, err)
		want := presetTargets[key]
		if key == "custom" {
			want = "api,admin"
		}
		if strings.Join(c.Targets, ",") != want {
			t.Fatal(key, c)
		}
		if has(c, "mobile") && strings.Join(c.Platforms, ",") != presetPlatforms(key) {
			t.Fatal(c)
		}
	}
	for _, args := range []string{"--preset bad", "--preset site --targets web"} {
		expectCode(t, run(strings.Fields("create demo --yes "+args), &result{}), 2)
	}
}

// TestAddMenu 使用本地模板复核原摘要，取消和预览不写入，补平台时原有平台保留。
func TestAddMenu(t *testing.T) {
	root := testRoot(t)
	t.Setenv("HOME", t.TempDir())
	must(t, run([]string{"create", "desk", "--targets", "web", "--source", root, "--git", "none", "--yes"}, &result{}))
	t.Chdir("desk")
	pick := func(input string, dry bool) error {
		old, err := load(declaration)
		must(t, err)
		initial, err := os.ReadFile(declaration)
		must(t, err)
		var out strings.Builder
		m := choiceMenu{bufio.NewReader(strings.NewReader(input)), &out, false}
		e := m.add(initial, old, options{source: root, dry: dry}, &result{})
		if !strings.Contains(out.String(), "已安装") {
			t.Fatal(out.String())
		}
		return e
	}
	expectCode(t, pick("mobile\nweixin\ncancel\n", false), 2)
	must(t, pick("mobile\nweixin\n", true))
	if _, e := os.Stat("mobile_uniapp"); !os.IsNotExist(e) {
		t.Fatal("预览不应写入")
	}
	must(t, pick("mobile\nweixin\nconfirm\n", false))
	must(t, pick("mobile\nios\nedit\nmobile\nandroid,ios\nfiles\nconfirm\n", false))
	c, e := load(declaration)
	must(t, e)
	if strings.Join(c.Platforms, ",") != "weixin,android,ios" || strings.Join(c.Targets, ",") != "web,mobile" {
		t.Fatal(c)
	}
	must(t, run([]string{"check"}, &result{}))
}
