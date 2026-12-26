package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// TestIndependentDeploy 验证独立分仓、补端和关闭 Docker 时的交付边界。
func TestIndependentDeploy(t *testing.T) {
	root := testRoot(t)
	for _, mode := range []string{"docker", "none"} {
		dir := "sample-" + mode
		must(t, run([]string{"create", dir, "--source", root, "--module", "example.org/app", "--git", "separate", "--targets", "api", "--deploy", mode, "--skip-deps", "--yes"}, &result{}))
		t.Chdir(dir)
		if mode == "none" {
			for _, p := range []string{"infra_docker", "api_go/Makefile"} {
				if _, err := os.Stat(p); !os.IsNotExist(err) {
					t.Fatal(p)
				}
			}
			continue
		}
		for _, p := range []string{"infra_docker/.git", "infra_docker/api/docker-compose.yml", "infra_docker/mysql/docker-compose.yml", "infra_docker/redis/docker-compose.yml"} {
			_, err := os.Stat(p)
			must(t, err)
		}
		if _, err := os.Stat("infra_docker/agent"); !os.IsNotExist(err) {
			t.Fatal("多余助手配置")
		}
		const env = "DEPLOY_HOST=offline\nDEPLOY_DIR=/opt/example\nDEPLOY_PLATFORM=linux/arm64\n"
		must(t, os.WriteFile("infra_docker/.env", []byte(env), 0600))
		must(t, run([]string{"add", "admin,agent", "--source", root, "--yes"}, &result{}))
		b, err := os.ReadFile("infra_docker/.env")
		must(t, err)
		if string(b) != env {
			t.Fatal("增补覆盖服务器配置")
		}
		for _, svc := range []string{"api", "admin", "agent"} {
			b, err = os.ReadFile("infra_docker/" + svc + "/docker-compose.yml")
			must(t, err)
			if !strings.Contains(string(b), "sample-docker-network") || strings.Contains(string(b), "@PROJECT@") {
				t.Fatal(svc)
			}
			app := directories[svc]
			if svc == "agent" {
				app = "agent_go"
			}
			if _, err := exec.LookPath("make"); err == nil {
				out, err := exec.Command("make", "-C", app, "preview").CombinedOutput()
				if err != nil || !strings.Contains(string(out), "offline:/opt/example/"+svc+" (linux/arm64)") {
					t.Fatalf("%s %v", out, err)
				}
			}
		}
		t.Chdir("..")
	}
}
