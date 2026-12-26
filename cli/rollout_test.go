package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestContainerSelection 覆盖显式关闭、按端构建、生成项目隔离和执行前参数拒绝。
func TestContainerSelection(t *testing.T) {
	src := testRoot(t)
	for _, mode := range []string{"none", "docker"} {
		must(t, run([]string{"create", mode, "--targets", "web", "--api-url", "https://api.example.org", "--source", src, "--deploy", mode, "--skip-deps", "--yes", "--git", "none"}, &result{}))
		for _, f := range []string{"deploy/flow.yml", "deploy/scripts/flow.sh", "web_nextjs/Dockerfile", "web_nextjs/Dockerfile.dockerignore"} {
			_, err := os.Stat(filepath.Join(mode, f))
			if mode == "none" && !os.IsNotExist(err) || mode == "docker" && err != nil {
				t.Fatal(mode, f, err)
			}
		}
	}
	t.Chdir("docker")
	for _, args := range []string{"docker push --registry bad --version v1 --dry-run", "docker build --targets agent --dry-run", "docker build --targets web,web --dry-run", "deploy --version ../v1 --yes", "rollback --version v1", "infra down --env ../dev --yes"} {
		if run(strings.Fields(args), &result{}) == nil {
			t.Fatal(args)
		}
	}
	for _, target := range []string{"ssr", "static"} {
		if target == "static" {
			must(t, os.WriteFile("web_nextjs/project.json", []byte(`{"member":false}`), 0644))
		}
		var r result
		must(t, run(strings.Fields("docker push --registry registry.example.org/team --version v1 --dry-run"), &r))
		if len(r.Changes) != 1 || !strings.Contains(r.Changes[0], "--target "+target) || !strings.Contains(r.Changes[0], "linux/amd64,linux/arm64 --push") {
			t.Fatal(r)
		}
	}
}

// TestRegistryBundle 用临时 Docker 替身检查摘要回读和架构缺失，绝不向外发送测试镜像。
func TestRegistryBundle(t *testing.T) {
	src := testRoot(t)
	must(t, run([]string{"create", "site", "--targets", "web", "--api-url", "https://api.example.org", "--source", src, "--skip-deps", "--yes", "--git", "none"}, &result{}))
	t.Chdir("site")
	dir, err := os.Getwd()
	must(t, err)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("DDSTARTER_RELEASE_DIR", filepath.Join(dir, "releases"))
	hash := "sha256:" + strings.Repeat("1", 64)
	t.Setenv("HASH", hash)
	must(t, os.WriteFile("docker", []byte(`#!/bin/sh
set -eu
case "$2" in
 build)
   while [ "$1" != --metadata-file ]; do shift; done
   printf '{"containerimage.digest":"%s"}' "$HASH" > "$2";;
 imagetools)
   test "$5" = "registry.example.org/team/site-web@$HASH"
   echo "$INDEX";;
 *) exit 2;;
esac
`), 0755))
	push := func() error {
		return run(strings.Fields("docker push --registry registry.example.org/team --version v1 --yes"), &result{})
	}
	dest := releasePath("site", "v1", false)
	t.Setenv("INDEX", `{"manifests":[{"platform":{"os":"linux","architecture":"amd64"}}]}`)
	if push() == nil || unused(dest) != nil {
		t.Fatal("缺少 ARM64 仍发布")
	}
	t.Setenv("INDEX", `{"manifests":[{"platform":{"os":"linux","architecture":"amd64"}},{"platform":{"os":"linux","architecture":"arm64"}}]}`)
	must(t, os.WriteFile("deploy/.env", []byte("LOCAL_ONLY=1"), 0600))
	must(t, push())
	if push() == nil {
		t.Fatal("同版本不可覆盖")
	}
	load := func() error { _, err := loadBundle(dest, "site", "v1", false); return err }
	must(t, load())
	if unused(filepath.Join(dest, "deploy/.env")) != nil {
		t.Fatal("复制了本机配置")
	}
	extra := filepath.Join(dest, "deploy/extra")
	must(t, os.WriteFile(extra, nil, 0600))
	if load() == nil {
		t.Fatal("未登记文件")
	}
	must(t, os.Remove(extra))
	must(t, os.WriteFile(filepath.Join(dest, "deploy/compose.yml"), nil, 0600))
	if load() == nil {
		t.Fatal("未拒绝已变更的配置")
	}
}

// TestSwitchRelease 回退也需通过验收。切换中禁止并发写，上一版本不可用时禁止替换。
func TestSwitchRelease(t *testing.T) {
	state := t.TempDir()
	check := func(string) error { return nil }
	ok := func(string, bool) error { return nil }
	must(t, switchRelease(state, "old", check, ok, false))
	var calls []string
	fail := func(tag string, back bool) error {
		calls = append(calls, tag)
		if switchRelease(state, "busy", check, ok, false) == nil {
			t.Fatal("并发切换")
		}
		if back && tag == "old" {
			return nil
		}
		return errors.New("验收拒绝")
	}
	err := switchRelease(state, "new", check, fail, false)
	if err == nil || !strings.Contains(err.Error(), "已恢复") || strings.Join(calls, ",") != "new,old" {
		t.Fatal(calls, err)
	}
	err = switchRelease(state, "new", func(string) error { return os.ErrNotExist }, fail, false)
	if err == nil || len(calls) != 2 {
		t.Fatal("未保护上一个版本")
	}
	b, err := os.ReadFile(filepath.Join(state, "current"))
	must(t, err)
	if string(b) != "old\n" {
		t.Fatal("失败后指针改变")
	}
}

// TestAgentBundle 核验自定义子助手和技能可随部署快照恢复，排除凭据与引擎文件。
func TestAgentBundle(t *testing.T) {
	t.Chdir(t.TempDir())
	keep := []string{"deploy/compose.yml", "agent_go/config/config.yaml", "agent_go/agents/reviewer.yaml", "agent_go/skills/review/SKILL.md"}
	omit := []string{"agent_go/config/.env", "agent_go/agents/reviewer/secret.yaml", "agent_go/main.go"}
	for _, p := range append(keep, omit...) {
		must(t, os.MkdirAll(filepath.Dir(p), 0700))
		must(t, os.WriteFile(p, []byte("test"), 0600))
	}
	must(t, os.Mkdir("tmp", 0700))
	must(t, saveBundle("tmp", "release", bundle{}))
	for _, p := range keep {
		_, err := read("release", p)
		must(t, err)
	}
	for _, p := range omit {
		if _, err := read("release", p); !os.IsNotExist(err) {
			t.Fatalf("快照越界 %s", p)
		}
	}
}
