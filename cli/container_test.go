package main

import (
	"os"
	"strings"
	"testing"
)

// TestContainerTemplates 检查分端镜像与编排的集合一致，移动和桌面项目不会获得服务端部署文件。
func TestContainerTemplates(t *testing.T) {
	root := testRoot(t)
	for _, tc := range []struct {
		targets          string
		required, absent []string
	}{
		{"desktop", nil, []string{"deploy/.env.example", "api_go/Dockerfile"}},
		{"web", []string{"web_nextjs/Dockerfile", "deploy/nginx/web.conf"}, []string{"deploy/compose.api.yml", "deploy/compose.dev.yml", "deploy/compose.agent.yml"}},
		{"api,admin", []string{"deploy/compose.local-api.yml", "admin_react/nginx.conf", "api_go/internal/health.go"}, []string{"deploy/compose.agent.yml", "agent_go/Dockerfile", "deploy/nginx/web.conf"}},
		{"api,web,agent", []string{"agent_go/Dockerfile", "deploy/compose.agent-db.yml", "deploy/compose.agent.yml", "deploy/scripts/release.sh"}, []string{"deploy/compose.admin.yml"}},
	} {
		c := config{UserAccounts: true, Targets: strings.Split(tc.targets, ",")}
		c.Project.ID = "alpha"
		c.Project.Name = "示例"
		c.Project.Module = "example.org/alpha"
		plan, err := prepare(root, &c)
		must(t, err)
		for _, p := range tc.required {
			if plan[p] == nil {
				t.Fatal(tc.targets, p)
			}
		}
		for _, p := range tc.absent {
			if plan[p] != nil {
				t.Fatal(tc.targets, p)
			}
		}
		if tc.targets == "desktop" {
			continue
		}
		env := string(plan["deploy/.env.example"])
		if strings.Contains(env, "LANGFUSE_TRACE_CAPTURE_INPUT=false") != has(c, "agent") || strings.Contains(env, "LANGFUSE_SECRET_KEY=") != has(c, "agent") || strings.Contains(env, "DDSTARTER_AGENT_A2UI=1") != has(c, "agent") {
			t.Fatal("助手默认配置未按目标分发")
		}
		if !strings.Contains(env, "COMPOSE_PROJECT_NAME=alpha\n") || strings.Contains(env, "DEEPSEEK_API_KEY=") != has(c, "agent") || strings.Contains(env, "DDSTARTER_MEMBER_ENABLED=1") != has(c, "api") || strings.Contains(env, "DDSTARTER_MEMBER_AI=1") != (has(c, "api") && hasUserClient(c) && has(c, "agent")) {
			t.Fatal("端配置未按声明隔离", tc.targets)
		}
		_, tail, found := strings.Cut(env, "COMPOSE_FILE=")
		if !found {
			t.Fatal("缺少编排清单")
		}
		names, _, _ := strings.Cut(tail, "\n")
		for _, f := range strings.Split(names, ":") {
			if plan["deploy/"+f] == nil {
				t.Fatal("引用了未选择的编排片段", f)
			}
		}
	}
}

// TestAddPreservesEnvironment 补端更新示例文件，不能改变本机生效的配置。
func TestAddPreservesEnvironment(t *testing.T) {
	root := testRoot(t)
	must(t, run([]string{"create", "alpha", "--targets", "api", "--module", "example.org/alpha", "--source", root, "--skip-deps", "--yes", "--git", "none"}, &result{}))
	t.Chdir("alpha")
	must(t, os.WriteFile("deploy/.env", []byte("LOCAL_ONLY=1"), 0600))
	must(t, run([]string{"add", "web", "--source", root, "--yes"}, &result{}))
	b, e := os.ReadFile("deploy/.env")
	must(t, e)
	if string(b) != "LOCAL_ONLY=1" {
		t.Fatal("覆盖本机配置")
	}
}
