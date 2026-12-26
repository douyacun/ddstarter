package main

import (
	"crypto/sha256"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// 独立文件只用标准库，干净检出和暂存快照都无需先生成协议。
type layer struct{ kind, module string }

func classify(dir string) layer {
	switch dir {
	case ".", "command", "config", "scripts", "internal", "internal/bootstrap":
		return layer{kind: "assembly"}
	case "internal/handler", "internal/middleware", "internal/access", "internal/delegation",
		"internal/transport/rpc", "internal/transport/http", "internal/transport/mcp", "internal/transport/middleware":
		return layer{kind: "transport"}
	case "internal/dao":
		return layer{kind: "repository"}
	case "internal/cli", "internal/model", "internal/query", "internal/infrastructure/database", "internal/infrastructure/redis", "internal/infrastructure/logger", "internal/infrastructure/model":
		return layer{kind: "infra"}
	case "internal/utils/sensitive", "internal/i18n", "internal/shared/identity", "internal/shared/errors", "internal/shared/i18n":
		return layer{kind: "shared"}
	}
	p := strings.Split(dir, "/")
	if len(p) == 4 && p[0] == "internal" && p[1] == "modules" && slices.Contains([]string{"auth", "rbac", "member", "assistant", "operations"}, p[2]) && slices.Contains([]string{"service", "domain", "repository"}, p[3]) {
		return layer{p[3], p[2]}
	}
	return layer{}
}

func dependency(from layer, dep string) string {
	local := strings.HasPrefix(dep, "@/")
	to := classify(strings.TrimPrefix(dep, "@/"))
	if from.kind == "assembly" {
		return ""
	}
	if local && to.kind == "repository" && to.module != "" && from.module != "" && from.module != to.module {
		return "A05"
	}
	db := strings.HasPrefix(dep, "gorm.io/") || strings.HasPrefix(dep, "github.com/go-sql-driver/") || strings.HasPrefix(dep, "github.com/redis/") || dep == "database/sql" || strings.HasPrefix(dep, "database/sql/")
	protocol := strings.HasPrefix(dep, "proto/") || strings.HasPrefix(dep, "connectrpc.com/") || strings.HasPrefix(dep, "google.golang.org/grpc") || strings.HasPrefix(dep, "google.golang.org/protobuf") || strings.HasPrefix(dep, "net/http")
	if local && to.kind == "shared" {
		return ""
	}
	switch from.kind {
	case "transport":
		if db || local && to.kind != "transport" && to.kind != "service" {
			return "A01"
		}
	case "service":
		if db || protocol || local && !(to.kind == "service" || from.module == to.module && (to.kind == "domain" || to.kind == "repository")) {
			return "A02"
		}
	case "domain":
		if db || protocol || dep == "net" || strings.HasPrefix(dep, "net/") || dep == "os" || strings.HasPrefix(dep, "os/") || dep == "io/ioutil" || dep == "syscall" || dep == "path/filepath" || local && to != from {
			return "A03"
		}
	case "repository":
		if protocol || local && to.kind != "infra" && to != from && !(to.kind == "domain" && to.module == from.module) {
			return "A04"
		}
	case "infra", "shared":
		if from.kind == "shared" && (db || protocol) || local && to.kind != from.kind {
			return "A06"
		}
	}
	return ""
}

var advice = map[string]string{
	"A01": "入口调用 Service，持久化下移到 Repository",
	"A02": "用例通过本模块仓储和领域类型执行，协议转换留在入口",
	"A03": "领域只处理纯业务值，将 I/O 移出领域",
	"A04": "仓储使用业务参数，协议与错误映射移到入口",
	"A05": "通过目标模块的 Service 调用",
	"A06": "消除基础层反向依赖或模块环路",
	"A07": "按架构文档放置文件，目录扩展需要复审",
	"A08": "移除全局连接或直接 SQL，显式传入事务仓储",
	"A09": "核对生成来源和模型摘要，禁止手改生成物",
}

type findings map[string][]int

func (f findings) add(file, rule, detail string, line int) {
	k := file + " " + rule + " " + detail
	f[k] = append(f[k], line)
}

func scan(file, module string, b []byte, found findings) error {
	dir := path.Dir(file)
	from := classify(dir)
	if from.kind == "" || dir == "." && file != "main.go" && file != "architecture_test.go" {
		found.add(file, "A07", "layout", 1)
	}
	if strings.HasSuffix(file, "_test.go") {
		return nil
	}
	if dir == "internal/model" || dir == "internal/infrastructure/model" {
		found.add(file, "A09", fmt.Sprintf("%x", sha256.Sum256(b)), 1)
	}
	set := token.NewFileSet()
	tree, err := parser.ParseFile(set, file, b, 0)
	if err != nil {
		return err
	}
	cli := ""
	dao := ""
	for _, imp := range tree.Imports {
		dep, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			return err
		}
		if rest, ok := strings.CutPrefix(dep, module+"/"); ok {
			dep = "@/" + rest
		}
		if rest, ok := strings.CutPrefix(dep, strings.TrimSuffix(module, "/api_go")+"/proto/"); ok {
			dep = "proto/" + rest
		}
		line := set.Position(imp.Pos()).Line
		if rule := dependency(from, dep); rule != "" {
			found.add(file, rule, dep, line)
		}
		if dep == "@/internal/dao" && from.kind == "transport" {
			dao = "dao"
			if imp.Name != nil {
				dao = imp.Name.Name
			}
			if dao == "." {
				found.add(file, "A08", "dao-dot", line)
			}
		}
		if dep == "@/internal/cli" {
			cli = "cli"
			if imp.Name != nil {
				cli = imp.Name.Name
			}
			if cli == "." {
				found.add(file, "A08", "dot-import", line)
			}
		}
	}
	noQuery := map[token.Pos]bool{}
	ast.Inspect(tree, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok && len(call.Args) == 0 {
			noQuery[call.Fun.Pos()] = true
		}
		s, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		id, ok := s.X.(*ast.Ident)
		name := s.Sel.Name
		if ok && id.Name == dao {
			found.add(file, "A01", "dao."+name, set.Position(s.Pos()).Line)
		}
		if ok && id.Name == cli && from.kind != "assembly" && slices.Contains([]string{"CfDb", "RedisClient", "Begin", "Session"}, name) {
			found.add(file, "A08", "cli."+name, set.Position(s.Pos()).Line)
		}
		// 无参 Where() 不能是 GORM 的 Where(query, args...)。
		if ok && name == "Where" && noQuery[s.Pos()] {
			return true
		}
		if from.kind == "transport" && slices.Contains([]string{"Raw", "Exec", "Clauses", "Where", "Table", "Transaction", "Commit", "Rollback"}, name) {
			found.add(file, "A08", "."+name, set.Position(s.Pos()).Line)
		}
		return true
	})
	return nil
}

func collect(t *testing.T) findings {
	t.Helper()
	read := func(file string) []byte {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	fields := strings.Fields(string(read("go.mod")))
	if len(fields) < 2 || fields[0] != "module" || !strings.HasSuffix(fields[1], "/api_go") {
		t.Fatal("A07 无法识别 api_go 模块路径")
	}
	module := fields[1]
	f := findings{}
	err := filepath.WalkDir(".", func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		file = filepath.ToSlash(file)
		if d.IsDir() {
			if file == ".git" || file == ".idea" || file == ".vscode" || file == "vendor" || file == "bin" {
				return filepath.SkipDir
			}
			if !strings.Contains(file, "/") && !slices.Contains([]string{".", ".codex", ".agents", "assert", "command", "config", "docs", "checks", "idl", "internal", "scripts"}, file) {
				f.add(file, "A07", "directory", 1)
			}
			return nil
		}
		if !strings.HasSuffix(file, ".go") {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("A07 禁止 Go 源文件软链 %s", file)
		}
		return scan(file, module, read(file), f)
	})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// TestArchitecture 比较逐文件、逐依赖及调用计数。减少后必须同步删除旧额度。
func TestArchitecture(t *testing.T) {
	f := collect(t)
	b, err := os.ReadFile("checks/baseline.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		count, key, ok := strings.Cut(row, " ")
		n, err := strconv.Atoi(count)
		if !ok || err != nil || n <= 0 || strings.Contains(key, " A07 ") {
			t.Fatalf("A10 非法基线 %q", row)
		}
		if len(f[key]) < n {
			t.Errorf("A10 旧额度已失效，请复核并缩减 %s", row)
			continue
		}
		f[key] = f[key][n:]
	}
	for key, lines := range f {
		filename, rest, _ := strings.Cut(key, " ")
		rule, detail, _ := strings.Cut(rest, " ")
		for _, line := range lines {
			t.Errorf("%s:%d [%s] %s，%s", filename, line, rule, detail, advice[rule])
		}
	}
}

// TestArchitectureRules 在内存中构造正反例，防止构建标签、别名或模块改名绕过检查。
func TestArchitectureRules(t *testing.T) {
	for _, tc := range []struct{ dir, dep, rule string }{
		{"transport/rpc", "gorm.io/gorm", "A01"},
		{"transport/http", "@/internal/modules/rbac/service", ""},
		{"modules/rbac/service", "@/internal/modules/member/service", ""},
		{"modules/rbac/service", "@/internal/modules/rbac/repository", ""},
		{"modules/rbac/service", "net/http", "A02"},
		{"modules/rbac/service", "proto/gen/go/system/v1", "A02"},
		{"modules/rbac/domain", "net/url", "A03"},
		{"modules/rbac/domain", "time", ""},
		{"modules/rbac/domain", "io/ioutil", "A03"},
		{"modules/rbac/domain", "os/exec", "A03"},
		{"modules/rbac/repository", "connectrpc.com/connect", "A04"},
		{"modules/rbac/repository", "gorm.io/gorm", ""},
		{"modules/rbac/service", "@/internal/modules/member/repository", "A05"},
		{"shared/errors", "@/internal/modules/rbac/service", "A06"},
		{"shared/errors", "gorm.io/gorm", "A06"},
		{"shared/identity", "proto/gen/go/member/v1", "A06"},
	} {
		if got := dependency(classify("internal/"+tc.dir), tc.dep); got != tc.rule {
			t.Errorf("%s → %s 得到 %s，期望 %s", tc.dir, tc.dep, got, tc.rule)
		}
	}
	clean := findings{}
	if err := scan("internal/handler/filter.go", "sample/api_go", []byte("package handler\nfunc filter(f interface{ Where() }) { f.Where() }"), clean); err != nil || len(clean) != 0 {
		t.Fatalf("普通筛选器误报 %v %v", err, clean)
	}
	const module = "example.org/acme/api_go"
	for _, tc := range []struct{ file, body, rule string }{
		{"internal/helpers/x.go", "", "A07"},
		{"internal/handler/x.go", "import x \"example.org/acme/api_go/internal/cli\"\nvar _=x.CfDb", "A08"},
		{"internal/handler/x.go", "import d \"example.org/acme/api_go/internal/dao\"\nvar _=d.AdminRole", "A01 dao.AdminRole"},
		{"internal/model/x.gen.go", "", "A09"},
		{"internal/modules/auth/service/x.go", "import _ \"example.org/acme/proto/gen/go/common/v1\"", "A02"},
	} {
		f := findings{}
		if err := scan(tc.file, module, []byte("//go:build ignored\n\npackage sample\n"+tc.body), f); err != nil {
			t.Fatal(err)
		}
		hit := false
		for k := range f {
			hit = hit || strings.HasPrefix(k, tc.file+" "+tc.rule)
		}
		if !hit {
			t.Errorf("%s 未拦截 %s", tc.file, tc.rule)
		}
	}
}

// TestModulePrefix 短项目名不能截断标准库或第三方依赖。
func TestModulePrefix(t *testing.T) {
	const file = "internal/modules/auth/service/entry.go"
	for _, tc := range []struct{ mod, dep string }{{"net", "net/http"}, {"github.com", "github.com/redis/go-redis/v9"}} {
		f := findings{}
		if err := scan(file, tc.mod+"/api_go", []byte("package service\nimport _ "+strconv.Quote(tc.dep)), f); err != nil {
			t.Fatal(err)
		}
		if len(f[file+" A02 "+tc.dep]) != 1 {
			t.Errorf("%s 模块漏检 %s", tc.mod, tc.dep)
		}
	}
}
