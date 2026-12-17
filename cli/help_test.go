package main

import (
	"bufio"
	"os"
	"strings"
	"testing"
)

// TestCreateHelp 确保不同入口共享完整说明，且不依赖工作区、Git、缓存或配置文件。
func TestCreateHelp(t *testing.T) {
	testRoot(t)
	t.Setenv("PATH", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	for _, args := range []string{"help create", "create --help", "create -h", "create mall --config missing --help"} {
		var r result
		must(t, run(strings.Fields(args), &r))
		if r.Message != createUsage || r.Command != "create" || len(r.Changes) > 0 {
			t.Fatal(args)
		}
	}
	for _, key := range strings.Fields("name module targets platforms api-url git deploy config source template-version sha256 offline dry-run yes non-interactive json verbose") {
		if !strings.Contains(createUsage, "\n  --"+key+" ") {
			t.Error("缺少创建参数", key)
		}
	}
	for _, options := range [][]string{targets, platforms, {"mono", "separate", "none", "docker", templateVersion}} {
		for _, value := range options {
			if !strings.Contains(createUsage, value) {
				t.Error("缺少选项", value)
			}
		}
	}
	for _, args := range []string{"", "help", "--help", "-h"} {
		var r result
		must(t, run(strings.Fields(args), &r))
		if r.Message != usage || !strings.Contains(r.Message, "help create") {
			t.Fatal(args)
		}
	}
	entries, e := os.ReadDir(".")
	must(t, e)
	if len(entries) != 0 {
		t.Fatal("查看帮助产生文件", entries)
	}
}

// TestCreateWizard 检查每种组合只消费相关输入，回车保留预先指定的选项。
func TestCreateWizard(t *testing.T) {
	for _, tc := range []struct{ targets, answers, module, apiURL, platform, deploy string }{
		{"api,admin", "\nnone\nnone\n", "example.org/shop", "", "", "none"},
		{"web", "none\n\n", "", "", "", ""},
		{"mobile", "android,ios\nnone\n", "", "", "android,ios", ""},
		{"admin,mobile,member", "https://api.example.org\n\nnone\n\n", "", "https://api.example.org", "weixin", ""},
	} {
		t.Run(tc.targets, func(t *testing.T) {
			c := config{Targets: []string{"api", "admin"}, Git: "mono"}
			c.Project.Name = "商店"
			c.Project.Module = tc.module
			o := options{source: "."}
			in := bufio.NewReader(strings.NewReader("\nshop\n\n" + tc.targets + "\n" + tc.answers + "end\n"))
			createWizard(in, &o, &c)
			tail, _ := in.ReadString('\n')
			if tail != "end\n" || c.Project.ID != "shop" || c.Project.Name != "商店" || c.Project.Module != tc.module || c.Git != "none" || o.apiURL != tc.apiURL || o.platforms != tc.platform || c.Deploy != tc.deploy {
				t.Fatal(c, o, tail)
			}
		})
	}
}
