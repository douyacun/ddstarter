package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestTemplateBoundary 打包前检查所有目标的共享清单，避免项目私有配置、压缩副本或本地构建目录进入发布包。
func TestTemplateBoundary(t *testing.T) {
	seen := map[string]bool{}
	for _, p := range strings.Fields(manifest) {
		if strings.Contains(p, "/gen/") {
			t.Fatalf("不得将协议产物加入模板清单 %s", p)
		}
		if seen[p] {
			t.Fatalf("清单重复 %s", p)
		}
		seen[p] = true
		name := filepath.Base(p)
		if name == "config.yml" || name == ".npmrc" || name == "CNAME" || name == "oneapi.json" || strings.HasSuffix(name, ".gz") ||
			strings.HasSuffix(name, ".env") || strings.HasPrefix(name, ".env.") && name != ".env.example" {
			t.Errorf("清单不应包含 %s", p)
		}
		for _, part := range strings.Split(p, "/") {
			switch part {
			case "agent_go":
				rel := strings.TrimPrefix(p, "agent_go/")
				switch rel {
				case "internal/app/testdata/a2ui-v0.9.jsonl", "internal/app/testdata/a2ui-v0.9-cases.json", "internal/app/testdata/member-text-v0.9.jsonl",
					"GNUmakefile", "checks/install-hooks.sh", "checks/pre-commit", "docs/architecture.md",
					"AGENTS.md", "main.go", "architecture_test.go", "Dockerfile", "Makefile", "Dockerfile.dockerignore", ".gitignore", "go.mod", "go.sum", "scripts/init.sql",
					"scripts/20261221_01_会话软删除.sql", "scripts/20261221_02_会话分支.sql":
					continue
				}
				if !bundleFile(p) && !(strings.HasPrefix(rel, "internal/") && strings.HasSuffix(rel, ".go")) {
					t.Errorf("引擎文件越界 %s", p)
				}
			case ".git", "dist", "target", "node_modules", ".next", ".umi":
				t.Errorf("非模板目录 %s", p)
			}
		}
	}
	// 现有项目升级时依赖全部带日期的增量脚本。新库仍只执行初始化入口。
	for _, dir := range []string{"api_go/scripts/", "agent_go/scripts/"} {
		migrations, err := filepath.Glob("../" + dir + "20??????_*.sql")
		must(t, err)
		if len(migrations) == 0 {
			t.Fatal("缺少升级脚本 " + dir)
		}
		for _, path := range migrations {
			if !seen[dir+filepath.Base(path)] {
				t.Errorf("模板缺少迁移文件 %s", path)
			}
		}
	}
}

// TestAdminProjectIdentity 构建独立后台时，标题、页脚和开发代理共用项目配置。
func TestAdminProjectIdentity(t *testing.T) {
	src := testRoot(t)
	const name = "青禾管理"
	const origin = "http://127.0.0.1:39554"
	must(t, run([]string{"create", "qinghe", "--module", "example.org/qinghe", "--source", src, "--name", name, "--targets", "api,admin", "--api-url", origin, "--git", "none", "--skip-deps", "--yes"}, &result{}))
	for file, want := range map[string]string{
		"config/defaultSettings.ts":       name,
		"src/manifest.json":               name,
		"src/components/Footer/index.tsx": "settings.title",
		"src/pages/user/login/index.tsx":  "Settings.logo",
		"src/locales/zh-CN/pages.ts":      "pages.login.theme.system",
		"src/locales/en-US/pages.ts":      "pages.login.theme.system",
		"config/proxy.ts":                 origin,
		"package.json":                    "qinghe-admin",
	} {
		b, err := os.ReadFile(filepath.Join("qinghe", "admin_react", file))
		must(t, err)
		if !strings.Contains(string(b), want) {
			t.Errorf("%s 未使用项目配置 %s", file, want)
		}
		for _, old := range []string{"Go Admin Prime", "go-admin-prime", "preview.pro.ant.design", "gh-pages", "your pre url"} {
			if strings.Contains(string(b), old) {
				t.Errorf("%s 残留示例配置 %s", file, old)
			}
		}
	}
	// 后台独立于助手功能，所有尺寸的品牌图标都应随端完整分发。
	for _, file := range []string{"logo.svg", "favicon.ico", "icons/icon-128x128.png", "icons/icon-192x192.png", "icons/icon-512x512.png"} {
		path := filepath.Join("admin_react", "public", file)
		want, err := os.ReadFile(filepath.Join(src, path))
		must(t, err)
		got, err := os.ReadFile(filepath.Join("qinghe", path))
		must(t, err)
		if !bytes.Equal(got, want) {
			t.Errorf("后台图标与模板不一致 %s", file)
		}
	}
}

// TestAssistantAdd 先从无助手项目移除路由和页面，再通过正式增补流程恢复完整工作台。
func TestAssistantAdd(t *testing.T) {
	src := testRoot(t)
	must(t, run([]string{"create", "plain", "--module", "example.org/plain", "--source", src, "--targets", "api,admin", "--git", "none", "--skip-deps", "--yes"}, &result{}))
	t.Chdir("plain")
	for _, enabled := range []bool{false, true} {
		if enabled {
			must(t, run([]string{"add", "agent", "--source", src, "--yes"}, &result{}))
		}
		routes, e := os.ReadFile("admin_react/config/routes.ts")
		must(t, e)
		if strings.Contains(string(routes), "component: './Assistant',") != enabled ||
			strings.Contains(string(routes), "./Assistant/Home") != enabled ||
			strings.Contains(string(routes), "redirect: '/welcome'") == enabled {
			t.Fatal("助手路由与选择不一致")
		}
		layout, e := os.ReadFile("admin_react/src/app.tsx")
		must(t, e)
		if strings.Contains(string(layout), "useAssistantLayout") != enabled {
			t.Fatal("助手侧栏与选择不一致")
		}
		for _, lang := range []string{"zh-CN", "en-US"} {
			entry, e := os.ReadFile("admin_react/src/locales/" + lang + ".ts")
			must(t, e)
			for _, group := range []string{"chat", "cards"} {
				_, e = os.Stat("admin_react/src/locales/" + lang + "/" + group + ".ts")
				if strings.Contains(string(entry), "..."+group+",") != enabled || enabled && e != nil || !enabled && !os.IsNotExist(e) {
					t.Fatal("助手语言包与选择不一致", lang, group)
				}
			}
		}
		for _, file := range []string{"index.tsx", "Home.tsx", "surface.ts", "Card.tsx", "Markdown.tsx", "Navigation.tsx", "Navigation.less", "timeline.ts", "skills.ts"} {
			_, e = os.Stat("admin_react/src/pages/Assistant/" + file)
			if enabled && e != nil || !enabled && !os.IsNotExist(e) {
				t.Fatal("助手文件未按目标裁剪", file)
			}
		}
	}
}

// TestMemberSurface 验证分仓可独立编译，且三个端使用相同的目录校验与回退规则。
func TestMemberSurface(t *testing.T) {
	src := testRoot(t)
	read := func(path string) string { b, e := os.ReadFile(filepath.Join(src, path)); must(t, e); return string(b) }
	for _, p := range []string{"desktop_tauri/src/", "web_nextjs/components/"} {
		if read(p+"memberSurface.ts") != read("mobile_uniapp/src/assistant/memberSurface.ts") || read(p+"MemberResult.tsx") != read("web_nextjs/components/MemberResult.tsx") {
			t.Fatal("会员目录适配器分叉", p)
		}
	}
	must(t, run([]string{"create", "cards", "--module", "example.org/cards", "--source", src, "--targets", "api,web,mobile,desktop", "--platforms", "weixin", "--git", "none", "--skip-deps", "--yes"}, &result{}))
	t.Chdir("cards")
	for _, enabled := range []bool{false, true} {
		if enabled {
			must(t, run([]string{"add", "agent", "--source", src, "--yes"}, &result{}))
		}
		for _, path := range []string{"web_nextjs/components/desk.tsx", "desktop_tauri/src/Member.tsx"} {
			data, e := os.ReadFile(path)
			must(t, e)
			if strings.Contains(string(data), "MemberResult") != enabled || strings.Contains(string(data), "ui: capability") != enabled {
				t.Fatal("会员工作台引用未按功能裁剪", path)
			}
		}
		for _, path := range []string{"mobile_uniapp/src/assistant/memberSurface.ts", "web_nextjs/components/MemberResult.tsx", "desktop_tauri/src/MemberResult.tsx"} {
			_, e := os.Stat(path)
			if enabled && e != nil || !enabled && !os.IsNotExist(e) {
				t.Fatal("会员工作台文件未按功能裁剪", path)
			}
		}
	}
}

// TestRemovedProjectFiles 同一份业务文件在创建时必须交付，交付后允许删除或迁移。
func TestRemovedProjectFiles(t *testing.T) {
	src := testRoot(t)
	must(t, run([]string{"create", "custom", "--source", src, "--targets", "api,admin,agent", "--module", "example.org/custom", "--git", "none", "--skip-deps", "--yes"}, &result{}))
	t.Chdir("custom")
	c, err := load(declaration)
	must(t, err)
	for _, path := range []string{
		"admin_react/src/locales/en-US.ts", "admin_react/src/locales/zh-CN/records.ts",
		"admin_react/src/components/Footer/index.tsx", "admin_react/public/logo.svg",
		"admin_react/src/pages/system/Operations/Login.tsx", "admin_react/src/services/system/permissions.test.ts",
		"api_go/command/connect_test.go", "agent_go/architecture_test.go",
	} {
		must(t, os.Rename(path, path+".bak"))
		if err := checkGenerated(".", c); !os.IsNotExist(err) {
			t.Fatalf("创建阶段应拒绝缺失 %s，得到 %v", path, err)
		}
		must(t, os.Rename(path+".bak", path))
	}
	must(t, os.RemoveAll("admin_react/src"))
	must(t, os.Remove("api_go/command/connect_test.go"))
	must(t, os.Remove("agent_go/architecture_test.go"))
	for _, cmd := range []string{"doctor", "check", "start --targets admin --dry-run", "build --dry-run"} {
		must(t, run(strings.Fields(cmd), &result{}))
	}
	for _, path := range []string{"admin_react/package.json", "api_go/go.mod", "agent_go/go.mod"} {
		must(t, os.Rename(path, path+".bak"))
		if err := check(".", c); !os.IsNotExist(err) {
			t.Fatalf("已有项目仍须检查 %s，得到 %v", path, err)
		}
		must(t, os.Rename(path+".bak", path))
	}
}

// TestAdminBuildChecks 确保构建脚本调用的检查工具随模板及容器上下文一起交付。
func TestAdminBuildChecks(t *testing.T) {
	ignore, err := os.ReadFile("../admin_react/Dockerfile.dockerignore")
	must(t, err)
	for _, file := range []string{"check-architecture.cjs", "check-i18n.cjs"} {
		path := "admin_react/tests/" + file + "\n"
		if !strings.Contains(manifest, "\n"+path) || !bytes.Contains(ignore, []byte("\n!"+path)) {
			t.Errorf("后台构建缺少检查脚本 %s", path)
		}
	}
}
