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
	if strings.Contains(createUsage, "member") || strings.Join(targets, ",") != "api,admin,web,mobile,desktop,agent" {
		t.Fatal("创建仅提供五个应用和 AI 助手")
	}
	for _, key := range strings.Fields("name module preset targets platforms api-url git deploy services config source template-version sha256 offline skip-deps dry-run yes non-interactive json verbose") {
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
	root := testRoot(t)
	for _, tc := range []struct{ scenario, answers, targets, platforms, apiURL, deploy string }{
		{"management", "\nnone\nnone\nsetup-manual\n", "api,admin", "", "", "none"},
		{"site", "https://api.example.org\nnone\n\n", "web", "", "https://api.example.org", "docker"},
		{"app", "\nandroid,ios\nnone\n\nsetup-later\n", "api,admin,mobile", "android,ios", "", "docker"},
		{"custom", "https://api.example.org\n\nnone\n\n", "admin,mobile", "weixin", "https://api.example.org", "docker"},
	} {
		t.Run(tc.scenario, func(t *testing.T) {
			name := "shop-" + tc.scenario
			answers := "\n\n" + name + "\n\n" + tc.targets + "\n" + tc.answers + "confirm\n"
			c, out := createWithInput(t, root, name, answers)
			if strings.Join(c.Targets, ",") != tc.targets || strings.Join(c.Platforms, ",") != tc.platforms || c.Git != "none" || c.APIURL != tc.apiURL || c.Deploy != tc.deploy || c.Project.Name != name {
				t.Fatal(c, out)
			}
		})
	}
}

// createWithInput 在真实模板上验证向导最终写入的项目声明。
func createWithInput(t *testing.T, root, name, input string) (config, string) {
	t.Helper()
	var out strings.Builder
	m := choiceMenu{bufio.NewReader(strings.NewReader(input)), &out, false}
	c := config{Schema: 1, UserAccounts: true, Targets: []string{"api", "admin"}, Git: "mono"}
	c.Template.Version = "local"
	if e := m.create(c, options{source: root, skipDeps: true}, preferences{"modulePrefix": "example.org"}, &result{}); e != nil {
		t.Fatal(e, out.String())
	}
	if strings.Contains(out.String(), "项目预设") || !strings.Contains(out.String(), "应用和功能") {
		t.Fatal("填写名称后应直接选择应用和功能", out.String())
	}
	got, e := load(name + "/" + declaration)
	must(t, e)
	return got, out.String()
}

// TestMenuKeys 复现多选、单选和取消，不修改测试进程所在终端。
func TestMenuKeys(t *testing.T) {
	for _, tc := range []struct {
		name, input, want string
		multi             bool
	}{
		{"默认", "\r", "api,admin", true},
		{"取消后台并选网站", "\x1b[B \x1b[B \n", "api,web", true},
		{"空选后重新勾选", "12\n4\n", "mobile", true},
		{"向上循环", "\x1bOA\r", "agent", false},
		{"取消", "q", "", true},
		{"中断", "\x03", "", true},
		{"输入结束", "", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out strings.Builder
			m := choiceMenu{in: bufio.NewReader(strings.NewReader(tc.input)), out: &out}
			defaults := []string{"api", "admin"}
			if !tc.multi {
				defaults = defaults[:1]
			}
			result, err := m.navigate("应用和功能", targets, defaults, tc.multi)
			if tc.want == "" {
				expectCode(t, err, 2)
				return
			}
			must(t, err)
			if strings.Join(result, ",") != tc.want {
				t.Fatal(result)
			}
			if tc.name == "空选后重新勾选" && !strings.Contains(out.String(), "请至少选择一项") {
				t.Fatal(out.String())
			}
		})
	}
}

// TestMenuNumbered 简易终端拒绝重复编号和无效功能，并允许用户保留已有输入重新选择。
func TestMenuNumbered(t *testing.T) {
	root := testRoot(t)
	c, out := createWithInput(t, root, "shop", "\n\nBAD\nshop\n\n1,1\n6\n1，2，6\n\n3\n2\nsetup-later\nfiles\nedit\nb\n3\n2\nsetup-later\nconfirm\n")
	if strings.Join(c.Targets, ",") != "api,admin,agent" || c.Git != "none" || c.Deploy != "none" || c.Project.Module != "example.org/shop" {
		t.Fatal(c)
	}
	for _, want := range []string{"项目 ID 须", "选择无效", "助手需要", "api_go/go.mod"} {
		if !strings.Contains(out, want) {
			t.Fatal(want, out)
		}
	}
}
