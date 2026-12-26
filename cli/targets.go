package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// 顺序也是生成声明和启动进程的稳定顺序，避免平台增补产生无关差异。
var targets = []string{"api", "admin", "web", "mobile", "desktop", "agent"}
var platforms = []string{"weixin", "android", "ios"}
var directories = map[string]string{"api": "api_go", "admin": "admin_react", "web": "web_nextjs", "mobile": "mobile_uniapp", "desktop": "desktop_tauri"}

func has(c config, t string) bool { return slices.Contains(c.Targets, t) }

// userLogin 由用户端自动启用登录，旧项目仍按原声明裁剪，避免升级后改变文件和授权边界。
func userLogin(c config) bool {
	if c.UserAccounts {
		return hasUserClient(c)
	}
	return has(c, "member")
}

func hasUserClient(c config) bool {
	return has(c, "web") || has(c, "mobile") || has(c, "desktop")
}

func targetOrder(c config) []string {
	if !c.UserAccounts {
		return []string{"api", "admin", "web", "mobile", "desktop", "member", "agent"}
	}
	return targets
}

// agentSource 依据所选快照决定交付方式，旧版只提供配置或客户端入口。
func agentSource(c config) bool {
	if !has(c, "agent") {
		return false
	}
	list, _ := templateInputs(c.Archive)
	return strings.Contains(list, "\nagent_go/go.mod\n")
}

func appDir(c config, t string) string {
	if t == "agent" && agentSource(c) {
		return "agent_go"
	}
	return directories[t]
}

func normalize(c *config) {
	for _, pair := range []struct{ list, order []string }{{c.Targets, targetOrder(*c)}, {c.Platforms, platforms}} {
		slices.SortFunc(pair.list, func(a, b string) int { return slices.Index(pair.order, a) - slices.Index(pair.order, b) })
	}
	c.APIURL = strings.TrimSuffix(c.APIURL, "/")
}

// 校验客户端组合。服务地址只表示无凭据的源，业务前缀由各端适配层附加。
func validateTargets(c config) error {
	for _, pair := range []struct{ list, order []string }{{c.Targets, targetOrder(c)}, {c.Platforms, platforms}} {
		for i, v := range pair.list {
			if !slices.Contains(pair.order, v) || slices.Contains(pair.list[:i], v) {
				return invalid("未知或重复的选择 " + v)
			}
		}
	}
	if len(c.Targets) == 0 || has(c, "mobile") != (len(c.Platforms) > 0) {
		return invalid("请指定目标，mobile 与 --platforms 必须同时指定")
	}
	if err := validateFeatures(c); err != nil {
		return err
	}
	if (userLogin(c) || has(c, "admin")) && !has(c, "api") && c.APIURL == "" {
		return invalid("请指定 api 或 --api-url")
	}
	if err := validateOrigin(c.APIURL); err != nil {
		return err
	}
	if has(c, "desktop") && !desktopName(c.Project.Name) {
		return invalid("桌面应用名包含无效字符")
	}
	return nil
}

// 仅复制所选端需要的模板。会员按项目共享，后台助手不能自动打开用户端入口。
func include(c config, p string) bool {
	dir, rest, _ := strings.Cut(p, "/")
	if c.Deploy == "none" && (dir == "deploy" || dir == "infra_docker" || rest == "Makefile" || relDocker(rest)) {
		return false
	}
	member := userLogin(c)
	switch dir {
	case "infra_docker":
		service, _, _ := strings.Cut(rest, "/")
		switch service {
		case "mysql":
			return has(c, "api") || agentSource(c)
		case "redis":
			return has(c, "api")
		case "agent":
			return agentSource(c)
		case "api", "admin", "web":
			return has(c, service)
		}
		return has(c, "api") || has(c, "admin") || has(c, "web") || agentSource(c)
	case "go.work":
		return has(c, "api") || agentSource(c)
	case "pnpm-workspace.yaml":
		return has(c, "admin") || member && (has(c, "mobile") || has(c, "web"))
	case ".codex":
		return has(c, "api") || agentSource(c) || has(c, "admin") || has(c, "mobile")
	case ".github":
		if rest == "workflows/mobile-verify.yml" {
			return has(c, "mobile")
		}
		if rest == "workflows/admin-verify.yml" {
			return has(c, "admin")
		}
		if rest == "workflows/agent-verify.yml" {
			return agentSource(c)
		}
		return has(c, "api")
	case ".agents":
		if strings.HasPrefix(rest, "skills/mobile-development/") || strings.HasPrefix(rest, "skills/mobile-review/") {
			return has(c, "mobile")
		}
		if strings.HasPrefix(rest, "skills/admin-development/") || strings.HasPrefix(rest, "skills/admin-review/") {
			return has(c, "admin")
		}
		if strings.HasPrefix(rest, "skills/agent-development/") || strings.HasPrefix(rest, "skills/agent-review/") {
			return agentSource(c)
		}
		if strings.HasPrefix(rest, "skills/api-development/") || strings.HasPrefix(rest, "skills/api-review/") {
			return has(c, "api")
		}
		if strings.HasPrefix(rest, "skills/i18n/") {
			return has(c, "admin") || has(c, "api")
		}
		return strings.HasPrefix(rest, "skills/responsive-ui/") && (has(c, "admin") || has(c, "web"))
	case "AGENTS.md":
		return true
	case "api_go":
		return has(c, "api")
	case "deploy":
		switch rest {
		case "compose.api.yml", "nginx/api.conf", "compose.dev.yml", "compose.local-api.yml":
			return has(c, "api")
		case "compose.admin.yml", "nginx/admin.conf":
			return has(c, "admin")
		case "compose.web.yml", "nginx/web.conf":
			return has(c, "web")
		case "agent.compose.yml":
			return agentSource(c) || has(c, "api") && has(c, "agent")
		case "compose.agent.yml", "compose.agent-db.yml", "compose.local-agent.yml":
			return has(c, "api") && has(c, "agent")
		default:
			return has(c, "api") || has(c, "admin") || has(c, "web")
		}
	case "agent_go":
		if !agentSource(c) && !(has(c, "api") && has(c, "agent") && (rest == "AGENTS.md" || bundleFile(p))) {
			return false
		}
		if rest == "agents/admin.yaml" || rest == "skills/roles/SKILL.md" || rest == "skills/admin/SKILL.md" {
			return has(c, "admin")
		}
		if rest == "agents/member.yaml" || rest == "skills/member/SKILL.md" {
			return member
		}
		return true
	case "agent":
		if rest == "skills/member.md" && !member || rest == "skills/roles.md" && !has(c, "admin") {
			return false
		}
		return has(c, "api") && has(c, "agent")
	case "admin_react":
		if strings.HasPrefix(rest, "src/locales/") && (strings.HasSuffix(rest, "/chat.ts") || strings.HasSuffix(rest, "/cards.ts")) {
			return has(c, "admin") && has(c, "agent")
		}
		// 已发布模板按原清单复现。维护版未选助手时不交付工作台、渲染器和卡片测试。
		return has(c, "admin") && (c.Archive == legacySHA || has(c, "agent") || !strings.HasPrefix(rest, "src/pages/Assistant/"))
	case "web_nextjs":
		if rest == "components/MemberResult.tsx" || rest == "components/memberSurface.ts" {
			return has(c, "web") && member && has(c, "agent")
		}
		return has(c, "web") && (member || !(strings.HasPrefix(rest, "workspace/") || strings.HasPrefix(rest, "src/gen/") || rest == "lib/backend.ts" || rest == "components/desk.tsx"))
	case "mobile_uniapp":
		if !has(c, "mobile") {
			return false
		}
		if strings.HasPrefix(rest, "src/assistant/") {
			return member && has(c, "agent")
		}
		if strings.HasPrefix(rest, "src/account/") || strings.HasPrefix(rest, "src/gen/") || strings.HasPrefix(rest, "src/platform/") {
			return member
		}
		return true
	case "desktop_tauri":
		if rest == "src/MemberResult.tsx" || rest == "src/memberSurface.ts" {
			return has(c, "desktop") && member && has(c, "agent")
		}
		return has(c, "desktop") && (member || rest != "src/Member.tsx" && rest != "src-tauri/src/cloud.rs")
	case "proto":
		// 旧版系统协议没有引用 MCP 选项，按快照保持独立后台的原始文件集合。
		if rest == "mcp/v1/role_tools.proto" && has(c, "admin") && !has(c, "api") {
			list, _ := templateInputs(c.Archive)
			return strings.Contains(list, "\nproto/package.json\n")
		}
		if strings.HasPrefix(rest, "mcp/") {
			return has(c, "api")
		}
		site := member && has(c, "web")
		mobile := member && has(c, "mobile")
		switch rest {
		case "common/v1/base.proto", "agent/v1/agent.proto", "buf.yaml":
			return agentSource(c) || site || mobile || has(c, "api") || has(c, "admin")
		case "package.json", "pnpm-lock.yaml":
			return has(c, "admin") || site || mobile
		case "go.mod", "go.sum":
			return has(c, "api") || agentSource(c)
		case "buf.agent.yaml":
			return agentSource(c)
		case "buf.site.yaml":
			return site
		case "buf.web.yaml":
			return has(c, "admin")
		case "buf.gen.yaml":
			return has(c, "api")
		}
		if has(c, "api") {
			return true
		}
		if strings.HasPrefix(rest, "member/") {
			return site || mobile
		}
		if strings.HasPrefix(rest, "common/") || strings.HasPrefix(rest, "system/") {
			return has(c, "admin")
		}
		return has(c, "admin") || site || mobile
	}
	return false
}

// renderClient 只渲染明确管理的配置字段，品牌名始终以 JSON 字符串编码。
func renderClient(path string, b []byte, c config) ([]byte, error) {
	dir, rel, _ := strings.Cut(path, "/")
	member := userLogin(c)
	if !member && rel == "Dockerfile" && dir == "web_nextjs" {
		// 纯静态站无协议、工作区和生成器依赖。
		var lines []string
		for _, line := range strings.Split(string(b), "\n") {
			if strings.HasSuffix(line, " AS buf") || strings.Contains(line, "go install github.com/bufbuild/buf/") || strings.HasPrefix(line, "COPY --from=buf ") || strings.HasPrefix(line, "COPY pnpm-workspace.yaml ") || strings.HasPrefix(line, "COPY proto/") || strings.Contains(line, " buf generate proto ") {
				continue
			}
			lines = append(lines, line)
		}
		return []byte(strings.Join(lines, "\n")), nil
	}
	if !member && rel == "pnpm-lock.yaml" {
		return bytes.ReplaceAll(b, []byte("      '@ddstarter/proto':\n        specifier: workspace:*\n        version: link:../proto\n"), nil), nil
	}
	// 无助手时不引入运行目录与组件，增补时由模板冲突检测保护用户改动。
	if c.Archive != legacySHA && !has(c, "agent") && (path == "web_nextjs/components/desk.tsx" || path == "desktop_tauri/src/Member.tsx") {
		head, rest, ok := strings.Cut(string(b), "{/* member-surface */}")
		_, tail, end := strings.Cut(rest, "{/* /member-surface */}")
		if !ok || !end {
			return nil, invalid("会员工作台标记缺失 " + path)
		}
		head = strings.NewReplacer("import MemberResult from './MemberResult';\n", "", "import { capability } from './memberSurface';\n", "", "ui: capability,\n", "").Replace(head)
		return []byte(head + tail), nil
	}
	if rel == "src-tauri/Cargo.toml" && member {
		return []byte(strings.Replace(string(b), "[features]", "[features]\ndefault = [\"cloud\"]", 1)), nil
	}
	if rel != "project.json" && rel != "src/project.json" && rel != "src/pages.json" && rel != "src/manifest.json" && rel != "src-tauri/tauri.conf.json" && rel != "package.json" {
		return b, nil
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil || m == nil {
		return nil, invalid("模板格式错误 " + path)
	}
	name, id := c.Project.Name, c.Project.ID
	switch rel {
	case "package.json":
		if !member {
			if deps, ok := m["dependencies"].(map[string]any); ok {
				delete(deps, "@ddstarter/proto")
			}
		}
		m["name"] = id + "-" + strings.Split(dir, "_")[0]
	case "project.json", "src/project.json":
		m["name"] = name
		m["member"] = member
		m["agent"] = member && has(c, "agent")
		if member {
			m["api"] = c.APIURL
			if c.APIURL == "" {
				m["api"] = "http://127.0.0.1:8080"
			}
		}
		if dir == "mobile_uniapp" {
			m["id"] = id
			m["platforms"] = c.Platforms
		}
	case "src/manifest.json":
		m["name"] = name
		if !slices.Contains(c.Platforms, "weixin") {
			delete(m, "mp-weixin")
		}
		if !slices.Contains(c.Platforms, "android") && !slices.Contains(c.Platforms, "ios") {
			delete(m, "app-plus")
		} else {
			app, _ := m["app-plus"].(map[string]any)
			d, _ := app["distribute"].(map[string]any)
			if d == nil {
				return nil, invalid("缺少 App 配置")
			}
			for _, p := range []string{"android", "ios"} {
				if !slices.Contains(c.Platforms, p) {
					delete(d, p)
				}
			}
		}
	case "src/pages.json":
		rows, _ := m["pages"].([]any)
		sub, _ := m["subPackages"].([]any)
		if len(rows) == 0 || len(sub) != 2 {
			return nil, invalid("页面清单无效")
		}
		row, _ := rows[0].(map[string]any)
		style, _ := row["style"].(map[string]any)
		if style == nil {
			return nil, invalid("缺少首页标题")
		}
		style["navigationBarTitleText"] = name
		if !member {
			delete(m, "subPackages")
		} else if !has(c, "agent") {
			m["subPackages"] = sub[:1]
		}
	case "src-tauri/tauri.conf.json":
		m["productName"] = name
		m["identifier"] = "com.ddstarter." + id
		app, _ := m["app"].(map[string]any)
		windows, _ := app["windows"].([]any)
		if len(windows) == 0 {
			return nil, invalid("缺少窗口配置")
		}
		win, _ := windows[0].(map[string]any)
		if win == nil {
			return nil, invalid("窗口配置无效")
		}
		win["title"] = name
	}
	return encode(m), nil
}

// initGit 固定新仓的首分支，隔离父仓的工作树、对象库和暂存区。
func initGit(root string) error {
	return projectGit(root, "init", "-q", "-b", "master")
}

func projectGit(root string, args ...string) error {
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	for _, kv := range os.Environ() {
		key, _, _ := strings.Cut(kv, "=")
		switch key {
		case "GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_PREFIX":
			continue
		}
		cmd.Env = append(cmd.Env, kv)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("Git %s 失败，请检查 Git 配置及 user.name、user.email: %w", args[0], err)
	}
	return nil
}

// newRepository 创建时只处理临时项目。增补时只提交本次生成的文件，避免带入已有业务文件。
func newRepository(root string, paths ...string) error {
	if err := initGit(root); err != nil {
		return err
	}
	if len(paths) == 0 {
		paths = []string{"."}
	}
	if err := projectGit(root, append([]string{"add", "--"}, paths...)...); err != nil {
		return err
	}
	if err := projectGit(root, "commit", "-q", "-m", "项目初始化"); err != nil {
		return err
	}
	// 只在新仓写入固定入口，不执行模板提供的脚本，不覆盖用户 Git 模板。
	if _, err := os.Stat(filepath.Join(root, ".codex", "gate.py")); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	hook := filepath.Join(root, ".git", "hooks", "pre-commit")
	if err := os.MkdirAll(filepath.Dir(hook), 0755); err != nil {
		return err
	}
	file, err := os.OpenFile(hook, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0755)
	if err != nil {
		return fmt.Errorf("保留已有钩子，请手工串联门禁: %w", err)
	}
	if _, err = file.WriteString("#!/bin/sh\nset -eu\nexec python3 .codex/gate.py staged\n"); err != nil {
		file.Close()
		return err
	}
	return file.Close()
}

// separateDirs 根据实际交付清单建仓，跳过根目录文件和本地 Skills。
func separateDirs(c config) []string {
	var dirs []string
	for _, p := range selected(c) {
		d, _, ok := strings.Cut(p, "/")
		if ok && d != ".agents" && d != ".codex" && d != ".github" && !slices.Contains(dirs, d) {
			dirs = append(dirs, d)
		}
	}
	return dirs
}

func repositories(root string, c config) error {
	switch c.Git {
	case "mono":
		return newRepository(root)
	case "separate":
		for _, d := range separateDirs(c) {
			if err := newRepository(filepath.Join(root, d)); err != nil {
				return err
			}
		}
	}
	return nil
}

// validateOrigin 对下载与业务服务采用一致的传输约束，本机联调支持 HTTP。
func validateOrigin(raw string) error {
	if raw != "" {
		u, e := url.Parse(raw)
		if e != nil || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery || u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost")) {
			return invalid("服务地址须为 HTTPS 源或本机 HTTP 源")
		}
	}
	return nil
}

// environmentExample 仅生成所选端的配置段。真实 .env 始终由部署环境提供，增补也不改写它。
func environmentExample(source string, c config) ([]byte, error) {
	var out []string
	enabled := true
	for _, line := range strings.Split(source, "\n") {
		if strings.HasPrefix(line, "# [") {
			section := strings.TrimSuffix(strings.TrimPrefix(line, "# ["), "]")
			enabled = has(c, section) && (section != "agent" || has(c, "api"))
		}
		if !enabled {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if ok {
			switch key {
			case "COMPOSE_FILE":
				var parts []string
				for _, file := range strings.Split(value, ":") {
					if include(c, "deploy/"+file) {
						parts = append(parts, file)
					}
				}
				value = strings.Join(parts, ":")
			case "COMPOSE_PROJECT_NAME", "MYSQL_DATABASE":
				value = c.Project.ID
			case "AGENT_IMAGE":
				if agentSource(c) {
					value = c.Project.ID + "-agent:local"
				}
			case "WEB_IMAGE", "API_IMAGE", "ADMIN_IMAGE":
				value = strings.Replace(value, "ddstarter-", c.Project.ID+"-", 1)
			case "DDSTARTER_MEMBER_ENABLED":
				if c.UserAccounts || userLogin(c) {
					value = "1"
				}
			case "DDSTARTER_MEMBER_AI":
				if userLogin(c) {
					value = "1"
				}
			case "ADMIN_API_ORIGIN", "MEMBER_API_URL":
				if key == "MEMBER_API_URL" && !userLogin(c) {
					continue
				}
				if !has(c, "api") && c.APIURL != "" {
					// 外部源会进入 Nginx 模板，只接受域名和端口，避免表达式或换行改变部署配置。
					if strings.ContainsAny(c.APIURL, "$;{}\"'\\# \t\n") {
						return nil, invalid("容器外部地址包含非法字符")
					}
					value = c.APIURL
				}
			}
			line = key + "=" + value
		}
		out = append(out, line)
	}
	return []byte(strings.TrimSpace(strings.Join(out, "\n")) + "\n"), nil
}

// relDocker 列出端内只用于容器化的文件，禁用部署时仍保留原生编译入口。
func relDocker(p string) bool {
	return p == "Dockerfile" || p == ".dockerignore" || p == "Dockerfile.dockerignore" || p == "nginx.conf"
}

// validateFeatures 在向导选择阶段与非交互创建中使用同一套功能依赖规则。
func validateFeatures(c config) error {

	if has(c, "agent") && !userLogin(c) && !has(c, "admin") {
		return invalid("助手需要后台、网站、移动端或桌面端")
	}
	return nil
}

// desktopName 拒绝不能用作桌面文件名的显示名称。
func desktopName(name string) bool {
	return !(strings.ContainsAny(name, "/\\:*?\"<>|") || strings.Trim(name, ". ") == "")
}

// applications 解析项目内的应用子集，功能开关不能独立安装。
func applications(c config, raw string) ([]string, error) {
	var apps []string
	if raw == "" {
		for _, t := range c.Targets {
			if appDir(c, t) != "" {
				apps = append(apps, t)
			}
		}
	} else {
		for _, t := range strings.Split(raw, ",") {
			if appDir(c, t) == "" || !has(c, t) || slices.Contains(apps, t) {
				return nil, invalid("未选择、重复或非应用目标 " + t)
			}
			apps = append(apps, t)
		}
	}
	return apps, nil
}
