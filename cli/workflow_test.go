package main

import (
	"bytes"
	"os"
	"slices"
	"strings"
	"testing"
)

// TestProjectWorkflow 从实际生成项目检查各端的指南和验证命令，避免出现仓库专用的死路径。
func TestProjectWorkflow(t *testing.T) {
	root := testRoot(t)
	for _, tc := range []struct {
		name    string
		targets string
		want    []string
		omit    []string
	}{
		{"backend", "api", []string{"操作", "guardRole", "gen model --check", "go vet ./...", "proto --targets api"}, []string{"admin_react/", "agent_go", "pnpm build"}},
		{"panel", "api,admin,agent", []string{"SaveForm.tsx", "systemActions.UpdateRole", "mcp.v1.tool", "agent_go/config/config.yaml", "pnpm test --runInBand"}, []string{"web_nextjs/", "cli/bin/", "会员助手"}},
		{"standalone", "admin", []string{"pnpm arch:check", "admin-review"}, []string{"agent_go/", "api_go/", "管理助手"}},
		{"external", "admin,agent", []string{"管理助手", "MenuDiff", "agent_go/config/config.yaml"}, []string{"api_go/", "会员助手"}},
		{"website", "web", []string{"gen proto", "pnpm build"}, []string{"api_go/", "admin_react/", "数据库设计与迁移", "静态导出", "agent_go"}},
		{"portable", "mobile", []string{"pnpm arch:check", "mobile-review", "## 微信小程序"}, []string{"agent_go/", "api_go/", "admin_react/", "会员助手", "## Android"}},
		{"members", "api,web,mobile", []string{"web_nextjs/lib/backend.ts", "mobile_uniapp/src/account/index.vue", "proto --targets api,web,mobile"}, []string{"在一个仓库中", "admin_react/", "## Android", "## iOS", "会员助手", "静态导出"}},
		{"personal", "api,web,mobile,desktop,agent", []string{"agent_go/skills/member/SKILL.md", "TextResult", "## 微信小程序"}, []string{"管理助手", "roles/SKILL.md", "## iOS"}},
		{"desktopapp", "desktop", []string{"cargo test --locked", "desktop_tauri/src-tauri/src/main.rs"}, []string{"api_go/", "pnpm tsc", "gen proto"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := []string{"create", tc.name, "--source", root, "--targets", tc.targets, "--module", "example.org/" + tc.name, "--git", "none", "--skip-deps", "--yes"}
			if !strings.HasPrefix(tc.targets, "api") {
				args = append(args, "--api-url", "https://api.example.org")
			}
			if strings.Contains(tc.targets, "mobile") {
				args = append(args, "--platforms", "weixin")
			}
			must(t, run(args, &result{}))
			t.Chdir(tc.name)
			b, err := read(".", "AGENTS.md")
			must(t, err)
			selected := strings.Split(tc.targets, ",")

			links := string(b)
			admin := slices.Contains(selected, "admin")
			api := slices.Contains(selected, "api")
			agent := slices.Contains(selected, "agent")
			mobile := slices.Contains(selected, "mobile")
			for path, want := range map[string]bool{
				".agents/skills/api-development/SKILL.md":    api,
				".agents/skills/api-review/SKILL.md":         api,
				".github/workflows/api-verify.yml":           api,
				".codex/hooks.json":                          api || agent || admin || mobile,
				".github/workflows/mobile-verify.yml":        mobile,
				".agents/skills/mobile-development/SKILL.md": mobile,
				".agents/skills/mobile-review/SKILL.md":      mobile,
				"mobile_uniapp/GNUmakefile":                  mobile,
				"mobile_uniapp/checks/pre-commit":            mobile,
				"mobile_uniapp/checks/architecture.cjs":      mobile,
				"mobile_uniapp/checks/architecture.test.cjs": mobile,
				"mobile_uniapp/checks/session.test.mjs":      mobile,
				"mobile_uniapp/docs/architecture.md":         mobile,
				".github/workflows/admin-verify.yml":         admin,
				".agents/skills/admin-development/SKILL.md":  admin,
				".agents/skills/admin-review/SKILL.md":       admin,
				"admin_react/GNUmakefile":                    admin,
				"admin_react/checks/pre-commit":              admin,
				"admin_react/tests/check-architecture.cjs":   admin,
				"admin_react/tests/architecture.cjs":         admin,
				"admin_react/docs/architecture.md":           admin,
				".github/workflows/agent-verify.yml":         agent,
				".agents/skills/agent-development/SKILL.md":  agent,
				".agents/skills/agent-review/SKILL.md":       agent,
				"agent_go/GNUmakefile":                       agent,
				"agent_go/docs/architecture.md":              agent,
				"agent_go/checks/pre-commit":                 agent,
				"agent_go/internal/config/project_test.go":   agent,
				"api_go/checks/pre-commit":                   api,
				"api_go/checks/baseline.txt":                 api,
				"api_go/architecture_test.go":                api,
				"api_go/GNUmakefile":                         api,
				"api_go/docs/architecture.md":                api,
				"proto/mcp/v1/role_tools.proto":              api || admin,
				"proto/buf.gen.yaml":                         api,
				"api_go/internal/handler/agent_approval.go":  api,
				"proto/buf.web.yaml":                         admin,
				"admin_react/src/pages/Assistant/Review.tsx": admin && slices.Contains(selected, "agent"),
			} {
				if _, err := os.Stat(path); (err == nil) != want {
					t.Fatalf("工具契约或审批入口裁剪错误 %s", path)
				}
			}
			const langSkill = ".agents/skills/i18n/SKILL.md"
			if strings.Contains(links, "("+langSkill+")") != (api || admin) || strings.Contains(links, "## API 中英文") != api || strings.Contains(links, "## 后台中英文") != admin {
				t.Fatal("按端分发中英文开发约定")
			}
			for path, want := range map[string]bool{langSkill: api || admin, ".agents/skills/i18n/agents/openai.yaml": api || admin, "admin_react/tests/check-i18n.cjs": admin, "api_go/internal/i18n/locales/en-US.json": api, "api_go/internal/i18n/locales/zh-CN.json": api} {
				if _, err := os.Stat(path); want && err != nil || !want && !os.IsNotExist(err) {
					t.Fatalf("中英文检查分发错误 %s %v", path, err)
				}
			}
			ui := slices.Contains(selected, "admin") || slices.Contains(selected, "web")
			skill := ".agents/skills/responsive-ui/SKILL.md"
			if strings.Contains(links, "("+skill+")") != ui {
				t.Fatal("大屏与手机开发约定应与界面应用一起分发")
			}
			for _, path := range []string{skill, ".agents/skills/responsive-ui/agents/openai.yaml"} {
				if _, err := os.Stat(path); (ui && err != nil) || (!ui && !os.IsNotExist(err)) {
					t.Fatalf("界面 Skill 选择错误 %s %v", path, err)
				}
			}
			if !strings.Contains(links, "test -f ../.agents/skills/ddstarter-feedback/SKILL.md") || strings.Contains(links, "/Users/") {
				t.Fatal("项目指南应通过相对路径指向可选的工作区反哺流程")
			}
			for target, dir := range map[string]string{
				"api": "api_go", "admin": "admin_react", "agent": "agent_go",
				"web": "web_nextjs", "desktop": "desktop_tauri", "mobile": "mobile_uniapp",
				"cli": "cli",
			} {
				path := dir + "/AGENTS.md"
				want := slices.Contains(selected, target)
				guide, err := os.ReadFile(path)
				if strings.Contains(links, "("+path+")") != want || (want && err != nil) || (!want && !os.IsNotExist(err)) {
					t.Fatalf("指南与所选应用不一致 %s %v", path, err)
				}
				b = append(b, guide...)
			}
			var r result
			must(t, run([]string{"verify", "--dry-run", "--json"}, &r))
			text := string(b) + strings.Join(r.Changes, "\n")
			if r.Status != "preview" || !strings.Contains(text, "ddstarter verify") {
				t.Fatal(r)
			}
			for _, v := range tc.want {
				if !strings.Contains(text, v) {
					t.Error("应包含", v)
				}
			}
			for _, v := range tc.omit {
				if strings.Contains(text, v) {
					t.Error("不应包含", v)
				}
			}
			for i, s := range strings.Split(string(b), "\x60") {
				if i%2 == 0 || !strings.Contains(s, "/") || strings.ContainsAny(s, " *") || strings.HasSuffix(s, "/") {
					continue
				}
				if _, err := os.Stat(s); err != nil {
					t.Error(err)
				}
			}
		})
	}
}

// TestVerifyTargets 对端和平台选择执行与 build 相同的校验，功能开关不能单独作为命令执行。
func TestVerifyTargets(t *testing.T) {
	c := config{Targets: []string{"api", "admin", "mobile", "member", "agent"}, Platforms: []string{"weixin", "ios"}}
	jobs, err := verificationPlan(c, options{targets: "mobile", platforms: "ios", against: "baseline"})
	must(t, err)
	if len(jobs) != 3 || strings.Join(jobs[0].args, " ") != "ddstarter gen proto --check --targets mobile --against baseline" || jobs[2].args[1] != "build:ios" {
		t.Fatal(jobs)
	}
	jobs, err = verificationPlan(c, options{targets: "agent"})
	must(t, err)
	if len(jobs) != 4 || jobs[1].dir != "agent_go" || strings.Join(jobs[0].args, " ") != "ddstarter gen proto --check --targets agent" {
		t.Fatal(jobs)
	}
	c.Archive = configOnlySHA
	_, err = verificationPlan(c, options{targets: "agent"})
	expectCode(t, err, 2)
	for _, o := range []options{{targets: "api,api"}, {targets: "member"}, {targets: "web"}, {targets: "mobile", platforms: "android"}, {targets: "api", platforms: "weixin"}} {
		_, err = verificationPlan(c, o)
		expectCode(t, err, 2)
	}
}

// TestWorkflowAdd 自动更新未改动的指南，同时保留已经写入业务约定的项目文件。
func TestWorkflowAdd(t *testing.T) {
	src := testRoot(t)
	must(t, run([]string{"create", "shop", "--module", "example.org/shop", "--targets", "api", "--source", src, "--git", "none", "--skip-deps", "--yes"}, &result{}))
	t.Chdir("shop")
	must(t, run([]string{"add", "admin", "--source", src, "--yes"}, &result{}))
	b, err := read(".", "AGENTS.md")
	must(t, err)
	panel, err := read(".", "admin_react/AGENTS.md")
	must(t, err)
	if !bytes.Contains(b, []byte("admin_react/AGENTS.md")) || !bytes.Contains(panel, []byte("SaveForm.tsx")) || bytes.Contains(panel, []byte("管理助手")) {
		t.Fatal("未补入后台说明")
	}
	panel = append(panel, []byte("后台自定义规则\n")...)
	must(t, os.WriteFile("admin_react/AGENTS.md", panel, 0644))
	must(t, run([]string{"add", "agent", "--source", src, "--yes"}, &result{}))
	current, err := read(".", "admin_react/AGENTS.md")
	must(t, err)
	api, err := read(".", "api_go/AGENTS.md")
	must(t, err)
	if !bytes.Equal(current, panel) || !bytes.Contains(api, []byte("管理助手")) {
		t.Fatal("补助手时未保留定制指南或未刷新 API 指南")
	}
	b, err = read(".", "AGENTS.md")
	must(t, err)
	b = append(b, []byte("\n项目专用规则\n")...)
	must(t, os.WriteFile("AGENTS.md", b, 0644))
	must(t, run([]string{"add", "web", "--source", src, "--yes"}, &result{}))
	got, err := read(".", "AGENTS.md")
	must(t, err)
	if !bytes.Equal(b, got) {
		t.Fatal("覆盖了项目约定")
	}
}

// TestModelWorkflow 模拟生成器在两次预览之间新增字段，旧确认不能写入新内容。
func TestModelWorkflow(t *testing.T) {
	testRoot(t)
	p := modelDir + "/example.gen.go"
	must(t, os.MkdirAll(modelDir, 0700))
	must(t, os.MkdirAll("stage/"+modelDir, 0700))
	data := []byte("// Code generated by gorm.io/gen. DO NOT EDIT.\npackage model\n")
	must(t, os.WriteFile("stage/"+p, data, 0600))
	expectCode(t, compareModels("stage", files{}, options{check: true}, &result{}), 3)
	preview := func() string {
		var r result
		must(t, compareModels("stage", files{}, options{}, &r))
		if r.Status != "preview" || len(r.Changes) != 1 || r.Changes[0] != p {
			t.Fatal(r)
		}
		fields := strings.Fields(r.Message)
		return fields[len(fields)-1]
	}
	old := preview()
	data = append(data, []byte("type Item struct{ ID int }\n")...)
	must(t, os.WriteFile("stage/"+p, data, 0600))
	expectCode(t, compareModels("stage", files{}, options{apply: old}, &result{}), 3)
	if _, e := os.Stat(p); !os.IsNotExist(e) {
		t.Fatal("未确认就写入了模型")
	}
	sum := preview()
	must(t, compareModels("stage", files{}, options{apply: sum}, &result{}))
	got, e := os.ReadFile(p)
	must(t, e)
	if !bytes.Equal(got, data) {
		t.Fatal("模型与确认内容不一致")
	}
	expectCode(t, compareModels("stage", files{p: data}, options{apply: sum}, &result{}), 3)
}

// TestModelConflict 手写文件或并发编辑不得被覆盖，后续文件冲突时也要撤销本批新增。
func TestModelConflict(t *testing.T) {
	testRoot(t)
	p, q := modelDir+"/old.gen.go", modelDir+"/new.gen.go"
	must(t, os.MkdirAll(modelDir, 0700))
	must(t, os.MkdirAll("stage/"+modelDir, 0700))
	data := []byte("// Code generated by gorm.io/gen. DO NOT EDIT.\npackage model\n")
	custom := []byte("package model\n")
	must(t, os.WriteFile(p, custom, 0600))
	for _, path := range []string{p, q} {
		must(t, os.WriteFile("stage/"+path, data, 0600))
	}
	expectCode(t, compareModels("stage", files{p: custom}, options{}, &result{}), 3)
	expectCode(t, publishGenerated("stage", files{p: []byte("old")}, files{p: data, q: data}, []string{q, p}), 3)
	if _, e := os.Stat(q); !os.IsNotExist(e) {
		t.Fatal("新增文件未回滚")
	}
	got, e := os.ReadFile(p)
	must(t, e)
	if !bytes.Equal(got, custom) {
		t.Fatal("手写内容被覆盖")
	}
}

// TestVerifyIntegrationReport 只列未配置的集成环境名称，避免把已设置的值输出给机器调用方。
func TestVerifyIntegrationReport(t *testing.T) {
	t.Setenv("DDSTARTER_INIT_TEST_DSN", "")
	t.Setenv("DDSTARTER_TEST_REDIS_PORT", "12345")
	t.Setenv("PRIME_ROLE_TEST_DSN", "")
	var r result
	r.recordIntegration()
	if strings.Join(r.MissingIntegration, ",") != "DDSTARTER_INIT_TEST_DSN,PRIME_ROLE_TEST_DSN" {
		t.Fatal(r)
	}
}

// TestLegacyGuide 确保旧版单文件模板无需模块指南也能得到完整示例。
func TestLegacyGuide(t *testing.T) {
	source := []byte("# DDStarter 开发约定\n\n## 模板仓库专用\n")
	b, err := projectGuide(source, config{Targets: []string{"api", "admin"}})
	must(t, err)
	if !bytes.Contains(b, []byte("guardRole")) || !bytes.Contains(b, []byte("SaveForm.tsx")) || bytes.Contains(b, []byte("/AGENTS.md")) {
		t.Fatal("旧模板缺少内嵌示例或引用了不存在的模块指南")
	}
}
