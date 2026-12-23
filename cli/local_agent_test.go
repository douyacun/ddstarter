package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestLocalAgentStart 使用独立替身检查首次建表、重复启动、密钥隔离和缺少模型时的引导。
func TestLocalAgentStart(t *testing.T) {
	src := testRoot(t)
	clearSetupEnv(t)
	for _, k := range []string{"AGENT_DSN", "AGENT_API", "DDSTARTER_AGENT_KEY", "DEEPSEEK_API_KEY", "deepseek_api_key", "DDSTARTER_SERVER_ADDR"} {
		t.Setenv(k, "")
	}
	must(t, run([]string{"create", "pilot", "--targets", "api,admin", "--module", "example.org/pilot", "--source", src, "--git", "none", "--yes", "--skip-deps"}, &result{}))
	t.Chdir("pilot")
	bin := t.TempDir()
	must(t, os.WriteFile(filepath.Join(bin, "docker"), []byte(`#!/bin/sh
test -z "$DEEPSEEK_API_KEY$deepseek_api_key$DDSTARTER_AGENT_KEY" || exit 1
case "$*" in
 *" exec "*)
  IFS= read -r first || :
  case "$first" in
   "SHOW TABLES;") if test -f created; then echo sessions; fi ;;
   SELECT*) test -f created ;;
   *) test ! -f created && echo ok > created ;;
  esac ;;
esac
`), 0700))
	t.Setenv("PATH", bin)
	preview := func(args ...string) string {
		t.Helper()
		var r result
		must(t, run(append(args, "--dry-run"), &r))
		return strings.Join(r.Changes, "\n")
	}
	if strings.Contains(preview("start"), "agent") {
		t.Fatal("未选择助手时不应启动助手")
	}
	must(t, run([]string{"add", "agent", "--source", src, "--yes"}, &result{}))
	if plan := preview("start"); !strings.Contains(plan, "缺少 DEEPSEEK_API_KEY") || strings.Contains(plan, "agent · go run") {
		t.Fatal(plan)
	}
	t.Setenv("LANGFUSE_SECRET_KEY", "trace-test-secret")
	t.Setenv("deepseek_api_key", "model-test-secret")
	plan := preview("start")
	for _, s := range []string{"api · go run . server", "admin · pnpm dev", "agent · go run .", "agent-db"} {
		if !strings.Contains(plan, s) {
			t.Fatal(plan)
		}
	}
	if strings.Contains(plan, "model-test-secret") || strings.Contains(preview("dev"), "agent") || strings.Contains(preview("start", "--targets", "admin"), "agent") {
		t.Fatal("预览泄露密钥或启动未选服务")
	}
	if _, err := os.Stat(".env.agent"); !os.IsNotExist(err) {
		t.Fatal("预览写入了密钥")
	}
	c, err := load(declaration)
	must(t, err)
	first, err := prepareAgent(c, false, &result{})
	must(t, err)
	second, err := prepareAgent(c, false, &result{})
	must(t, err)
	if !slices.Contains(first.engine, "LANGFUSE_SECRET_KEY=trace-test-secret") || strings.Contains(strings.Join(append(localProcessEnv(), first.api...), " ")+plan, "trace-test-secret") {
		t.Fatal("追踪凭据未隔离")
	}
	if !slices.Equal(first.api, second.api) || !slices.Equal(first.engine, second.engine) {
		t.Fatal("重复启动更改了凭据")
	}
	st, err := os.Stat(".env.agent")
	must(t, err)
	if st.Mode().Perm() != 0600 || !slices.Contains(first.engine, "DEEPSEEK_API_KEY=model-test-secret") || strings.Contains(strings.Join(first.api, " "), "model-test-secret") {
		t.Fatal("模型凭据未隔离")
	}
	if _, err = os.Stat("deploy/created"); err != nil {
		t.Fatal("未初始化空库")
	}
	t.Setenv("deepseek_api_key", "")
	guide, err := prepareAgent(c, true, &result{})
	must(t, err)
	if !slices.Equal(guide.api, []string{"DDSTARTER_AGENT_SETUP=1"}) || len(guide.engine) > 0 {
		t.Fatal("配置引导不应授予助手使用权限")
	}
	t.Setenv("DEEPSEEK_API_KEY", "model-test-secret")
	t.Setenv("AGENT_DSN", "external-test-dsn")
	t.Setenv("PATH", t.TempDir())
	external, err := prepareAgent(c, false, &result{})
	must(t, err)
	if !slices.Contains(external.engine, "AGENT_DSN=external-test-dsn") {
		t.Fatal("未保留外部助手库连接")
	}
}
