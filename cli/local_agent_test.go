package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestLocalAgentStart 使用独立替身检查已有连接、重复启动、密钥隔离和缺少模型时的引导。
func TestLocalAgentStart(t *testing.T) {
	src := testRoot(t)
	clearSetupEnv(t)
	for _, k := range []string{"AGENT_DSN", "AGENT_API", "DDSTARTER_AGENT_KEY", "DEEPSEEK_API_KEY", "deepseek_api_key", "DDSTARTER_SERVER_ADDR"} {
		t.Setenv(k, "")
	}
	must(t, run([]string{"create", "pilot", "--targets", "api,admin", "--module", "example.org/pilot", "--source", src, "--git", "none", "--yes", "--skip-deps"}, &result{}))
	t.Chdir("pilot")
	bin := t.TempDir()
	must(t, os.WriteFile(filepath.Join(bin, "docker"), []byte("#!/bin/sh\nexit 1\n"), 0700))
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
	t.Setenv("LANGFUSE_BASE_URL", "http://localhost:3000")
	t.Setenv("LANGFUSE_PUBLIC_KEY", "trace-test-public")
	t.Setenv("LANGFUSE_SECRET_KEY", "trace-test-secret")
	t.Setenv("deepseek_api_key", "model-test-secret")
	plan := preview("start")
	for _, s := range []string{"api · go run . server", "admin · pnpm dev", "agent · go run ."} {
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
	if _, err = startAgent(c, true, &result{}, startPorts{"agent": "10002"}); err != nil {
		t.Fatal(err)
	}
	must(t, privateFile(localEnv, []byte("AGENT_DSN=container-only\n")))
	if _, err := startAgent(c, false, &result{}, startPorts{"agent": "10002"}); err == nil {
		t.Fatal("不能使用容器内地址作为本地连接")
	}
	must(t, privateFile(".env.agent", []byte("DDSTARTER_AGENT_KEY="+strings.Repeat("a", 32)+"\nAGENT_DSN=test-dsn\n")))
	first, err := startAgent(c, false, &result{}, startPorts{"agent": "10002"})
	must(t, err)
	second, err := startAgent(c, false, &result{}, startPorts{"agent": "10002"})
	must(t, err)
	if !slices.Contains(first.engine, "LANGFUSE_SECRET_KEY=trace-test-secret") || strings.Contains(strings.Join(append(localProcessEnv(), first.api...), " ")+plan, "trace-test-secret") {
		t.Fatal("追踪凭据未隔离")
	}
	if first.api[1] != second.api[1] || first.engine[3] != second.engine[3] || strings.TrimPrefix(first.api[2], "DDSTARTER_AGENT_URL=http://") != strings.TrimPrefix(first.engine[5], "AGENT_LISTEN=") {
		t.Fatal("重复启动更改了凭据")
	}
	st, err := os.Stat(".env.agent")
	must(t, err)
	if st.Mode().Perm() != 0600 || !slices.Contains(first.engine, "DEEPSEEK_API_KEY=model-test-secret") || strings.Contains(strings.Join(first.api, " "), "model-test-secret") {
		t.Fatal("模型凭据未隔离")
	}
	if !slices.Contains(first.engine, "AGENT_DSN=test-dsn") {
		t.Fatal("未复用助手配置")
	}
	t.Setenv("deepseek_api_key", "")
	guide, err := startAgent(c, true, &result{}, startPorts{"agent": "10002"})
	must(t, err)
	if !slices.Equal(guide.api, []string{"DDSTARTER_AGENT_SETUP=1"}) || len(guide.engine) > 0 {
		t.Fatal("配置引导不应授予助手使用权限")
	}
	t.Setenv("DEEPSEEK_API_KEY", "model-test-secret")
	t.Setenv("AGENT_DSN", "external-test-dsn")
	t.Setenv("PATH", t.TempDir())
	external, err := startAgent(c, false, &result{}, startPorts{"agent": "10002"})
	must(t, err)
	if !slices.Contains(external.engine, "AGENT_DSN=external-test-dsn") {
		t.Fatal("未保留外部助手库连接")
	}
}

func TestSetupLangfuse(t *testing.T) {
	src := testRoot(t)
	t.Setenv("LANGFUSE_BASE_URL", "http://localhost:3000")
	t.Setenv("LANGFUSE_PUBLIC_KEY", "test-public")
	t.Setenv("LANGFUSE_SECRET_KEY", "test-secret")
	t.Setenv(captureFlag, "")
	must(t, run([]string{"create", "traceapp", "--targets", "api,admin,agent", "--module", "example.org/traceapp", "--source", src, "--git", "none", "--yes", "--skip-deps", "--langfuse", "off"}, &result{}))
	t.Chdir("traceapp")
	env, err := localTraceEnv()
	must(t, err)
	if len(env) != 0 {
		t.Fatal("关闭后不应继承终端设置")
	}
	must(t, os.Remove(traceFile))
	var r result
	must(t, run([]string{"setup", "--langfuse", "env", "--dry-run"}, &r))
	if _, err = os.Stat(traceFile); !os.IsNotExist(err) || strings.Contains(strings.Join(r.Changes, " ")+r.Message, "test-secret") {
		t.Fatal("预览写入文件或泄露密钥")
	}
	must(t, run([]string{"setup", "--langfuse", "env", "--yes"}, &result{}))
	info, err := os.Stat(traceFile)
	must(t, err)
	if info.Mode().Perm()&0077 != 0 {
		t.Fatal("配置文件权限过宽")
	}
	t.Setenv("LANGFUSE_SECRET_KEY", "other")
	if run([]string{"setup", "--langfuse", "off", "--yes"}, &result{}) == nil {
		t.Fatal("重复配置不应覆盖")
	}
	env, err = localTraceEnv()
	must(t, err)
	if !slices.Contains(env, captureFlag+"=true") || !slices.Contains(env, "LANGFUSE_SECRET_KEY=test-secret") {
		t.Fatal("未使用项目密钥")
	}
	must(t, os.WriteFile(traceFile, []byte("LANGFUSE_BASE_URL=http://localhost:3000\n"), 0600))
	if _, err = localTraceEnv(); err == nil {
		t.Fatal("项目缺项不能混入终端密钥")
	}
}

func TestTraceCaptureDefaults(t *testing.T) {
	for _, tc := range []struct{ url, flag, want string }{
		{"http://localhost:3000", "", "true"}, {"http://127.0.0.1:3000", "false", "false"},
		{"https://collector.example.org", "", "false"}, {"https://collector.example.org", "true", "true"},
	} {
		got, err := traceCapture(tc.url, tc.flag)
		if err != nil || got != tc.want {
			t.Fatalf("%s: %s", tc.url, got)
		}
	}
	if _, err := traceCapture("http://localhost", "oops"); err == nil {
		t.Fatal("无效开关")
	}
}
