package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestTemplateBoundary 打包前检查所有目标的共享清单，避免项目私有配置、压缩副本或本地构建目录进入发布包。
func TestTemplateBoundary(t *testing.T) {
	seen := map[string]bool{}
	for _, p := range strings.Fields(manifest) {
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
			case ".git", "dist", "target", "node_modules", ".next", ".umi", "agent_go":
				t.Errorf("非模板目录 %s", p)
			}
		}
	}
	// 现有项目升级时依赖全部带日期的增量脚本。新库仍只执行初始化入口。
	migrations, err := filepath.Glob("../api_go/scripts/20??????_*.sql")
	must(t, err)
	if len(migrations) == 0 {
		t.Fatal("缺少升级脚本")
	}
	for _, path := range migrations {
		if !seen["api_go/scripts/"+filepath.Base(path)] {
			t.Errorf("模板缺少迁移文件 %s", path)
		}
	}
}

// TestAdminProjectIdentity 构建独立后台时，标题、页脚和开发代理共用项目配置。
func TestAdminProjectIdentity(t *testing.T) {
	src := testRoot(t)
	const name = "青禾管理"
	const origin = "http://127.0.0.1:39554"
	must(t, run([]string{"create", "qinghe", "--module", "example.org/qinghe", "--source", src, "--name", name, "--targets", "api,admin", "--api-url", origin, "--git", "none", "--yes"}, &result{}))
	for file, want := range map[string]string{
		"config/defaultSettings.ts":       name,
		"src/manifest.json":               name,
		"src/components/Footer/index.tsx": "settings.title",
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
}
