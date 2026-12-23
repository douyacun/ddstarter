package main

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// TestAgentImportDirection 检查目录和生产包依赖，测试代码也禁止导入业务 API。
func TestAgentImportDirection(t *testing.T) {
	const project = "ddstarter"
	allowed := map[string]map[string]bool{
		".":                      {"internal/app": true, "internal/config": true, "internal/transport": true},
		"internal/a2ui":          {"gen/agent/v1": true, "internal/contract": true},
		"internal/adkruntime":    {"gen/agent/v1": true, "internal/a2ui": true, "internal/agents": true, "internal/config": true, "internal/contract": true, "internal/mcps": true, "internal/models": true},
		"internal/agents":        {},
		"internal/app":           {"internal/observability": true, "gen/agent/v1": true, "gen/common/v1": true, "internal/a2ui": true, "internal/adkruntime": true, "internal/config": true, "internal/contract": true, "internal/delegation": true, "internal/mcps": true, "internal/models": true, "internal/storage": true},
		"internal/config":        {"internal/agents": true, "internal/contract": true},
		"internal/contract":      {},
		"internal/delegation":    {},
		"internal/mcps":          {"internal/contract": true, "internal/delegation": true},
		"internal/models":        {"internal/contract": true},
		"internal/observability": {"internal/config": true, "gen/agent/v1": true},
		"internal/storage":       {"gen/agent/v1": true, "internal/contract": true},
		"internal/transport":     {"gen/agent/v1/agentv1connect": true, "gen/common/v1": true},
	}
	// 业务目录只接收加载器支持的文件，内部包直接复用依赖表，避免两份名单漂移。
	key := "[a-z][a-z0-9]*(_[a-z0-9]+)*"
	skillDir := regexp.MustCompile("^skills/" + key + "$")
	asset := regexp.MustCompile("^(agents/" + key + "[.]yaml|skills/" + key + "/SKILL[.]md)$")
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		path = filepath.ToSlash(path)
		if d.IsDir() {
			switch path {
			case ".git", "files", "vendor": // 本地运行数据和 Go 依赖不属于项目源码。
				return filepath.SkipDir
			case "internal/app/testdata", "config", "agents", "skills", "internal", "scripts":
				return nil
			}
			if allowed[path] == nil && !skillDir.MatchString(path) {
				t.Errorf("未约定的目录 %s", path)
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			t.Errorf("不允许链接或特殊文件 %s", path)
			return nil
		}
		switch path {
		case "internal/app/testdata/a2ui-v0.9.jsonl", "internal/app/testdata/a2ui-v0.9-cases.json", "internal/app/testdata/member-text-v0.9.jsonl",
			"Dockerfile.dockerignore", ".gitignore", "AGENTS.md", "Dockerfile", "go.mod", "go.sum", "config/config.yaml", "agent_go":
			return nil
		}
		dir := filepath.ToSlash(filepath.Dir(path))
		deps := allowed[dir]
		switch {
		case asset.MatchString(path), dir == "scripts" && strings.HasSuffix(path, ".sql"):
			return nil

		case path == "main.go", path == "architecture_test.go", dir != "." && deps != nil && strings.HasSuffix(path, ".go"):
		default:
			t.Errorf("文件不符合 agent_go 目录约定 %s", path)
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}

		for _, imp := range f.Imports {
			name, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				return err
			}
			if name == project+"/api_go" || strings.HasPrefix(name, project+"/api_go/") {
				t.Errorf("%s 直接引用业务 API %s", path, name)
			}
			if protocol, ok := strings.CutPrefix(name, project+"/proto/gen/go/"); ok && !strings.HasSuffix(path, "_test.go") && !deps["gen/"+protocol] {
				t.Errorf("%s 不应依赖协议 %s", path, name)
			}
			if local, ok := strings.CutPrefix(name, project+"/agent_go/"); ok && !strings.HasSuffix(path, "_test.go") && !deps[local] {
				t.Errorf("%s 不应依赖 %s", path, local)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
