package main

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

// TestAgentImportDirection 检查目录和生产包依赖，测试代码也禁止导入业务 API。
func TestAgentImportDirection(t *testing.T) {
	const project = "ddstarter"
	allowed := map[string]map[string]bool{
		".":                      {"internal/app": true, "internal/config": true, "internal/transport": true},
		"internal/a2ui":          {"gen/agent/v1": true, "internal/contract": true},
		"internal/adkruntime":    {"internal/observability": true, "gen/agent/v1": true, "internal/a2ui": true, "internal/agents": true, "internal/config": true, "internal/contract": true, "internal/mcps": true, "internal/models": true},
		"internal/agents":        {},
		"internal/app":           {"internal/observability": true, "gen/agent/v1": true, "gen/common/v1": true, "internal/a2ui": true, "internal/adkruntime": true, "internal/config": true, "internal/contract": true, "internal/delegation": true, "internal/mcps": true, "internal/models": true, "internal/storage": true},
		"internal/config":        {"internal/agents": true, "internal/contract": true},
		"internal/contract":      {},
		"internal/delegation":    {},
		"internal/mcps":          {"internal/contract": true, "internal/delegation": true},
		"internal/models":        {"internal/observability": true, "internal/contract": true},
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
			case ".git", ".agents", ".codex", "files", "vendor": // 本地运行数据和 Go 依赖不属于项目源码。
				return filepath.SkipDir
			case "docs", "checks", "internal/app/testdata", "config", "agents", "skills", "internal", "scripts":
				return nil
			}
			if allowed[path] == nil && !skillDir.MatchString(path) {
				t.Errorf("G01 未约定的目录 %s", path)
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			t.Errorf("G01 不允许链接或特殊文件 %s", path)
			return nil
		}
		switch path {
		case "internal/app/testdata/a2ui-v0.9.jsonl", "internal/app/testdata/a2ui-v0.9-cases.json", "internal/app/testdata/member-text-v0.9.jsonl",
			"GNUmakefile", "checks/install-hooks.sh", "checks/pre-commit", "docs/architecture.md", "Makefile", "Dockerfile.dockerignore", ".gitignore", "AGENTS.md", "Dockerfile", "go.mod", "go.sum", "config/config.yaml", "agent_go":
			return nil
		}
		dir := filepath.ToSlash(filepath.Dir(path))
		deps := allowed[dir]
		switch {
		case asset.MatchString(path):
			if strings.HasSuffix(path, "/SKILL.md") {
				b, e := os.ReadFile(path)
				if e != nil || len(b) > 16*1024 || len(bytes.TrimSpace(b)) == 0 || !utf8.Valid(b) {
					t.Errorf("G05 %s 应为非空 UTF-8，最多 16 KiB", path)
				}
			}
			return nil
		case dir == "scripts" && strings.HasSuffix(path, ".sql"):
			return nil

		case path == "main.go", path == "architecture_test.go", dir != "." && deps != nil && strings.HasSuffix(path, ".go"):
		default:
			t.Errorf("G01 文件不符合 agent_go 目录约定 %s", path)
			return nil
		}
		set := token.NewFileSet()
		f, err := parser.ParseFile(set, path, nil, 0)
		if err != nil {
			return err
		}

		if !strings.HasSuffix(path, "_test.go") {
			checkToolSelection(f, func(pos token.Pos) {
				t.Errorf("%s:%d G06 禁止按关键词选择业务工具，交给模型与运行时 Skill", path, set.Position(pos).Line)
			})
		}
		for _, imp := range f.Imports {
			name, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				return err
			}
			if reason := agentImportViolation(project, dir, name, deps, strings.HasSuffix(path, "_test.go")); reason != "" {
				t.Errorf("%s:%d %s，实际导入 %s", path, set.Position(imp.Pos()).Line, reason, name)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// agentImportViolation 按完整包前缀判定，别名、点导入和构建标签不改变依赖边界。
func agentImportViolation(project, dir, name string, deps map[string]bool, test bool) string {
	under := func(prefix string) bool { return name == prefix || strings.HasPrefix(name, prefix+"/") }
	if under(project + "/api_go") {
		return "G02 业务 API 只能通过签名 MCP 调用"
	}
	if under(project + "/proto") {
		protocol := strings.TrimPrefix(name, project+"/proto/gen/go/")
		switch protocol {
		case "agent/v1", "agent/v1/agentv1connect", "common/v1":
			if test || deps["gen/"+protocol] {
				return ""
			}
		}
		return "G02 协议超出本包的引擎契约，工具 Schema 由 API 提供"
	}
	if test {
		return ""
	}
	if local, ok := strings.CutPrefix(name, project+"/agent_go/"); ok && !deps[local] {
		return "G03 违反引擎包依赖方向，请核对职责归属"
	}
	switch {
	case under("gorm.io"), under("github.com/go-sql-driver/mysql"), under("google.golang.org/adk/v2/session/database"):
		if dir != "internal/storage" {
			return "G04 数据库驱动与会话存储放在 storage"
		}
	case under("database/sql"):
		if dir != "internal/storage" && dir != "internal/app" && dir != "internal/transport" {
			return "G04 仅存储、运行事务与探针可使用 SQL"
		}
	case under("github.com/modelcontextprotocol/go-sdk"), under("google.golang.org/adk/v2/tool/mcptoolset"):
		if dir != "internal/mcps" {
			return "G04 MCP 客户端集中在 mcps"
		}
	case under("google.golang.org/adk/v2/runner"), under("google.golang.org/adk/v2/agent/llmagent"):
		if dir != "internal/adkruntime" {
			return "G04 ADK 执行入口集中在 adkruntime"
		}
	case strings.HasPrefix(name, "google.golang.org/adk/v2/model/"), under("github.com/openai/openai-go"), under("github.com/anthropics/anthropic-sdk-go"):
		if dir != "internal/models" {
			return "G04 模型适配器集中在 models"
		}
	case under("google.golang.org/genai"):
		if dir != "internal/models" && dir != "internal/adkruntime" && dir != "internal/observability" {
			return "G04 模型消息仅供适配、运行和追踪使用"
		}
	}
	return ""
}

// TestAgentBoundaryExamples 对比生产代码和测试，覆盖重命名项目、协议隔离及驱动归属。
func TestAgentBoundaryExamples(t *testing.T) {
	const root = "example.org/customer"
	for _, c := range []struct {
		pkg, dep, want string
		test           bool
	}{
		{"app", root + "/api_go/internal/dao", "G02", true},
		{"app", root + "/proto/gen/go/system/v1", "G02", false},
		{"app", root + "/proto/gen/go/mcp/v1", "G02", true},
		{"app", root + "/proto/gen/go/agent/v1", "", false},
		{"mcps", root + "/agent_go/internal/app", "G03", false},
		{"mcps", "github.com/modelcontextprotocol/go-sdk/mcp", "", false},
		{"agents", "database/sql", "G04", false},
		{"storage", "gorm.io/gorm", "", false},
		{"app", "gorm.io/gorm", "G04", false},
		{"app", "google.golang.org/adk/v2/runner", "G04", false},
		{"mcps", "google.golang.org/adk/v2/model/openaimodel", "G04", false},
		{"models", "google.golang.org/adk/v2/model/openaimodel", "", false},
	} {
		got := agentImportViolation(root, "internal/"+c.pkg, c.dep, map[string]bool{"gen/agent/v1": true}, c.test)
		if strings.Split(got, " ")[0] != c.want {
			t.Errorf("%s → %s 得到 %q，期望 %q", c.pkg, c.dep, got, c.want)
		}
	}
}

// checkToolSelection 只拦截文本匹配后直接返回或指派工具标识符的明显分支，普通协议判断仍允许。
func checkToolSelection(f *ast.File, report func(token.Pos)) {
	aliases := map[string]bool{}
	for _, imp := range f.Imports {
		if imp.Path.Value == `"strings"` {
			alias := "strings"
			if imp.Name != nil {
				alias = imp.Name.Name
			}
			aliases[alias] = true
		}
	}
	tool := regexp.MustCompile(`^(draft|list|get|query|create|update|delete|submit|approve|search|execute|call|send|save|set)(_[a-z0-9]+)+$`)
	ast.Inspect(f, func(n ast.Node) bool {
		branch, ok := n.(*ast.IfStmt)
		if !ok {
			return true
		}
		match := false
		ast.Inspect(branch.Cond, func(node ast.Node) bool {
			s, ok := node.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			id, ok := s.X.(*ast.Ident)
			if ok && aliases[id.Name] {
				switch s.Sel.Name {
				case "Contains", "HasPrefix", "HasSuffix", "EqualFold":
					match = true
				}
			}
			return true
		})
		if !match {
			return true
		}
		for _, stmt := range branch.Body.List {
			var values []ast.Expr
			switch v := stmt.(type) {
			case *ast.ReturnStmt:
				values = v.Results
			case *ast.AssignStmt:
				values = v.Rhs
			}
			for _, v := range values {
				if id, ok := v.(*ast.Ident); ok && id.Obj != nil && id.Obj.Kind == ast.Con {
					if decl, ok := id.Obj.Decl.(*ast.ValueSpec); ok && len(decl.Values) == 1 {
						v = decl.Values[0]
					}
				}
				if lit, ok := v.(*ast.BasicLit); ok && lit.Kind == token.STRING {
					name, _ := strconv.Unquote(lit.Value)
					if tool.MatchString(name) {
						report(lit.Pos())
					}
				}
			}
		}
		return true
	})
}

// TestKeywordRouting 验证工具选择反例和合法文本判断。
func TestKeywordRouting(t *testing.T) {
	for _, s := range []string{"draft_role_menus", "invalid_request"} {
		f, e := parser.ParseFile(token.NewFileSet(), "demo.go", `package app; import x "strings";func choose(q string)string{if x.Contains(q,"菜单"){return "`+s+`"};return ""}`, 0)
		if e != nil {
			t.Fatal(e)
		}
		hit := false
		checkToolSelection(f, func(token.Pos) { hit = true })
		if hit != (s == "draft_role_menus") {
			t.Errorf("工具判断错误 %s", s)
		}
	}
}
