package i18n

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"strings"
	"testing"
	"unicode"
)

// TestCatalog 检查已声明错误码的双语覆盖，避免两种语言同时遗漏同一个错误。
func TestCatalog(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "codes.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[Code]bool{}
	ast.Inspect(file, func(node ast.Node) bool {
		value, ok := node.(*ast.ValueSpec)
		if !ok {
			return true
		}
		for _, expr := range value.Values {
			raw, err := strconv.Unquote(expr.(*ast.BasicLit).Value)
			if err != nil {
				t.Fatal(err)
			}
			code := Code(raw)
			if seen[code] || strings.TrimSpace(chinese[code]) == "" || strings.TrimSpace(english[code]) == "" || strings.ContainsFunc(english[code], func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
				t.Errorf("错误码重复、缺少翻译或英文残留中文 %s", raw)
			}
			seen[code] = true
		}
		return false
	})
	if len(seen) != len(chinese) || len(seen) != len(english) {
		t.Fatal("语言包与错误码清单不一致")
	}
}

// TestLanguage 覆盖权重、地区、缺省、未知及被禁用的语言。
func TestLanguage(t *testing.T) {
	for header, want := range map[string]string{"": "请重新登录", "fr": "请重新登录", "en;q=0": "请重新登录", "en;q=0.2,zh-TW;q=0.9": "请重新登录", "fr, en-GB;q=0.8": "Please sign in again.", "en-US": "Please sign in again."} {
		if got := LoginRequired.Text(header); got != want {
			t.Errorf("%q: %s", header, got)
		}
	}
}
