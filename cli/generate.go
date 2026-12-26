package main

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"go/format"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"

	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

//go:embed files.txt
var manifest string

//go:embed project.md.tmpl
var startGuide string

// 固定发行包按原清单重建 ZIP，生成说明也参与项目摘要。开发模板删文件不能改变旧项目的补端输入。
//
//go:embed snapshots/1.2.1/files.txt
var legacyManifest string

//go:embed snapshots/1.2.1/project.md.tmpl
var legacyGuide string

//go:embed snapshots/1.4.1/files.txt
var publishedManifest string

//go:embed snapshots/1.4.1/project.md.tmpl
var publishedGuide string

//go:embed snapshots/1.4.2/files.txt
var layeredManifest string

//go:embed snapshots/1.4.2/project.md.tmpl
var layeredGuide string

//go:embed snapshots/1.5.0/files.txt
var configOnlyManifest string

//go:embed snapshots/1.5.0/project.md.tmpl
var configOnlyGuide string

//go:embed snapshots/1.5.1/files.txt
var hertzManifest string

//go:embed snapshots/1.5.1/project.md.tmpl
var hertzGuide string

//go:embed snapshots/2.0.0/files.txt
var rpcManifest string

//go:embed snapshots/2.0.0/project.md.tmpl
var rpcGuide string

//go:embed snapshots/2.1.0/files.txt
var startManifest string

//go:embed snapshots/2.1.0/project.md.tmpl
var startSnapshotGuide string

//go:embed snapshots/2.2.0/files.txt
var chatManifest string

//go:embed snapshots/2.2.0/project.md.tmpl
var chatGuide string

//go:embed snapshots/2.3.0/files.txt
var sharedProtoManifest string

//go:embed snapshots/2.3.0/project.md.tmpl
var sharedProtoGuide string

//go:embed snapshots/2.4.0/files.txt
var codeupLastManifest string

//go:embed snapshots/2.4.0/project.md.tmpl
var codeupLastGuide string

//go:embed snapshots/0.1.1/files.txt
var currentManifest string

//go:embed snapshots/0.1.1/project.md.tmpl
var currentGuide string

// templateInputs 仅对摘要匹配的正式归档选用发行清单，本地源码和开发包使用当前清单。
func templateInputs(sha string) (string, string) {
	if sha == legacySHA {
		return legacyManifest, legacyGuide
	}
	if sha == codeupLastSHA {
		return codeupLastManifest, codeupLastGuide
	}
	if sha == officialSHA {
		return currentManifest, currentGuide
	}
	if sha == sharedProtoSHA {
		return sharedProtoManifest, sharedProtoGuide
	}
	if sha == chatSHA {
		return chatManifest, chatGuide
	}
	if sha == startSHA {
		return startManifest, startSnapshotGuide
	}
	if sha == rpcSHA {
		return rpcManifest, rpcGuide
	}
	if sha == hertzSHA {
		return hertzManifest, hertzGuide
	}
	if sha == configOnlySHA {
		return configOnlyManifest, configOnlyGuide
	}
	if sha == layeredSHA {
		return layeredManifest, layeredGuide
	}
	if sha == previousSHA {
		return publishedManifest, publishedGuide
	}
	return manifest, startGuide
}

// files 以项目相对路径保存一次生成使用的文件快照。
type files map[string][]byte

func sortedNames(f files) []string { return slices.Sorted(maps.Keys(f)) }
func encode(v any) []byte          { b, _ := json.MarshalIndent(v, "", "  "); return append(b, '\n') }

// digest 对排序后的路径与内容计算摘要，避免映射迭代顺序影响结果。
func digest(f files) string {
	h := sha256.New()
	for _, name := range sortedNames(f) {
		fmt.Fprintf(h, "%s\x00%x\n", name, sha256.Sum256(f[name]))
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

// 清单是随 CLI 发布的固定输入。每层路径都拒绝符号链接，避免误带外部文件。
func read(root, path string) ([]byte, error) {
	if !fs.ValidPath(path) || strings.Contains(path, "\\") {
		return nil, invalid("无效路径 " + path)
	}
	current := root
	for _, part := range strings.Split(path, "/") {
		current = filepath.Join(current, part)
		info, e := os.Lstat(current)
		if e != nil {
			return nil, e
		}
		if info.Mode()&os.ModeSymlink != 0 || (!info.IsDir() && !info.Mode().IsRegular()) {
			return nil, invalid("不支持链接或特殊文件 " + path)
		}
	}
	return os.ReadFile(current)
}

// selected 从固定清单选择项目所需的端，纯 API 不依赖前端生成插件。
func selected(c config) []string {
	var out []string
	list, _ := templateInputs(c.Archive)
	for _, p := range strings.Fields(list) {
		if include(c, p) {
			out = append(out, p)
		}
	}
	return out
}

// 只编辑 AST 标记的导入字面量，从后向前替换以保持前面节点的偏移不变。
func imports(path string, b []byte, module string) ([]byte, error) {
	old := "ddstarter/api_go"
	if strings.HasPrefix(path, "agent_go/") {
		old = "ddstarter/agent_go"
	}
	set := token.NewFileSet()
	file, e := parser.ParseFile(set, path, b, parser.ImportsOnly)
	if e != nil {
		return nil, e
	}
	for _, imp := range slices.Backward(file.Imports) {
		v, e := strconv.Unquote(imp.Path.Value)
		if e != nil {
			return nil, e
		}
		from, to := old, module
		if strings.HasPrefix(v, "ddstarter/proto/gen/go/") {
			from, to = "ddstarter", filepath.ToSlash(filepath.Dir(module))
		}
		if v == from || strings.HasPrefix(v, from+"/") {
			start, end := set.PositionFor(imp.Path.Pos(), false).Offset, set.PositionFor(imp.Path.End(), false).Offset
			b = bytes.Join([][]byte{b[:start], []byte(strconv.Quote(to + v[len(from):])), b[end:]}, nil)
		}
	}
	return b, nil
}

// render 仅替换受管理字段和模块引用，模板结构不符时终止生成。
func render(path string, b []byte, c config) ([]byte, error) {
	if strings.HasSuffix(path, "/AGENTS.md") {
		return moduleGuide(b, c), nil
	}
	id, module := c.Project.ID, c.Project.Module+"/api_go"
	if strings.HasPrefix(path, "infra_docker/") {
		flag := func(enabled bool) string {
			if enabled {
				return "1"
			}
			return "0"
		}
		origin := "http://api:8080"
		if !has(c, "api") {
			origin = c.APIURL
		}
		return []byte(strings.NewReplacer("@PROJECT@", id, "@API_ORIGIN@", origin,
			"@MEMBER@", flag(c.UserAccounts || userLogin(c)), "@MEMBER_AI@", flag(userLogin(c))).Replace(string(b))), nil
	}
	if strings.HasPrefix(path, "agent_go/") {
		module = c.Project.Module + "/agent_go"
	}
	replace := func(from, to string) error {
		if bytes.Count(b, []byte(from)) != 1 {
			return fmt.Errorf("%s 模板字段不匹配 %s", path, from)
		}
		b = bytes.Replace(b, []byte(from), []byte(to), 1)
		return nil
	}
	if strings.HasPrefix(path, "web_nextjs/") || strings.HasPrefix(path, "mobile_uniapp/") || strings.HasPrefix(path, "desktop_tauri/") {
		return renderClient(path, b, c)
	}
	if strings.HasSuffix(path, "/go.mod") || strings.HasPrefix(path, "proto/buf.") {
		b = bytes.ReplaceAll(b, []byte("ddstarter/proto"), []byte(c.Project.Module+"/proto"))
	}
	switch path {
	case "go.work":
		version := "1.24.2"
		use := ""
		if agentSource(c) {
			version = "1.26.10"
			use += "\t./agent_go\n"
		}
		if has(c, "api") {
			use += "\t./api_go\n"
		}
		return []byte("go " + version + "\n\nuse (\n" + use + "\t./proto\n)\n"), nil
	case "deploy/agent.compose.yml":
		if agentSource(c) {
			if err := replace("image: ddstarter-agent:local", "image: "+id+"-agent:local"); err != nil {
				return nil, err
			}
		}
	case "deploy/.env.example":
		return environmentExample(string(b), c)
	case "agent_go/config/config.yaml":
		for _, entry := range []string{"admin", "member"} {
			if entry == "admin" && !has(c, "admin") || entry == "member" && !userLogin(c) {
				if err := replace("  - "+entry+"\n", ""); err != nil {
					return nil, err
				}
			}
		}
	case "agent/config.yaml":
		// 单入口项目只带其技能，配置段顺序变化时停止，防止业务助手错误加载。
		head, body, ok := strings.Cut(string(b), "  - name: assistant")
		admin, member, found := strings.Cut(body, "  # 独立的会员入口")
		if !ok || !found {
			return nil, invalid("助手配置结构变化")
		}
		// 旧版没有技能目录，删去未选择入口的命名引用时保留其单文件配置。
		if !has(c, "admin") {
			head = strings.Replace(head, "  roles: roles.md\n", "", 1)
		}
		if !userLogin(c) {
			head = strings.Replace(head, "  member: member.md\n", "", 1)
		}
		if has(c, "admin") {
			head += "  - name: assistant" + admin
		}
		if userLogin(c) {
			head += "  # 独立的会员入口" + member
		}
		b = []byte(head)
	case "admin_react/src/locales/en-US.ts", "admin_react/src/locales/zh-CN.ts":
		// 只裁剪带助手语言包的模板，保留旧归档原有入口。
		if !has(c, "agent") && bytes.Contains(b, []byte("...chat,")) {
			lang := strings.TrimSuffix(filepath.Base(path), ".ts")
			for _, group := range []string{"chat", "cards"} {
				for _, line := range []string{"import " + group + " from './" + lang + "/" + group + "';\n", "  ..." + group + ",\n"} {
					if err := replace(line, ""); err != nil {
						return nil, err
					}
				}
			}
		}
	case "admin_react/src/app.tsx":
		// 旧版布局没有助手引用。未选助手时同步裁剪导入和布局调用。
		if !has(c, "agent") && bytes.Contains(b, []byte("useAssistantLayout")) {
			for _, line := range []string{
				"import { useAssistantLayout } from './pages/Assistant/Navigation';\n",
				"    ...useAssistantLayout(initialState?.currentUser),\n",
			} {
				if err := replace(line, ""); err != nil {
					return nil, err
				}
			}
		}
	case "admin_react/config/routes.ts":
		// 增补 Agent 时由 planAdd 核对原始路由，遇到业务修改先报告冲突。
		if c.Archive != legacySHA && !has(c, "agent") {
			// 按路由识别助手，图标可随模板版本变化。
			route := regexp.MustCompile(`(?m)^  \{\n    path: '/assistant', name: 'assistant', access: 'showAssistant', icon: '[^'\n]+', component: '\./Assistant',\n  },\n`)
			if len(route.FindAll(b, 2)) != 1 {
				return nil, invalid("助手路由缺失或重复 " + path)
			}
			b = route.ReplaceAll(b, nil)
			// 未选助手时即使外部 API 授予了对话权限，首页也只能进入工作台。
			if bytes.Contains(b, []byte("./Assistant/Home")) {
				if err := replace("    layout: false,\n    hideInMenu: true,\n    component: './Assistant/Home',", "    redirect: '/welcome',"); err != nil {
					return nil, err
				}
			}
		}
	case "admin_react/config/proxy.ts":
		if c.APIURL != "" {
			v, _ := json.Marshal(c.APIURL)
			b = bytes.ReplaceAll(b, []byte("'http://127.0.0.1:8080'"), v)
		}
	case "AGENTS.md":
		return projectGuide(b, c)
	case "agent_go/buf.gen.yaml":
		b = bytes.ReplaceAll(b, []byte("=ddstarter/agent_go/gen/"), []byte("="+module+"/gen/"))
	case "agent_go/go.mod":
		if err := replace("module ddstarter/agent_go\n", "module "+module+"\n"); err != nil {
			return nil, err
		}
	case "agent_go/architecture_test.go":
		if err := replace(`const project = "ddstarter"`, "const project = "+strconv.Quote(c.Project.Module)); err != nil {
			return nil, err
		}
	case "proto/buf.gen.yaml":
		b = bytes.ReplaceAll(b, []byte("=ddstarter/api_go/gen/"), []byte("="+module+"/gen/"))
	case "api_go/go.mod":
		if e := replace("module ddstarter/api_go\n", "module "+module+"\n"); e != nil {
			return nil, e
		}
	case "api_go/config/config.example.yml":
		for _, key := range []string{"db_name", "prefix"} {
			if e := replace("  "+key+": ddstarter\n", "  "+key+": "+strconv.Quote(id)+"\n"); e != nil {
				return nil, e
			}
		}
	case "admin_react/config/defaultSettings.ts":
		name, _ := json.Marshal(c.Project.Name)
		if e := replace("title: 'DDStarter'", "title: "+string(name)); e != nil {
			return nil, e
		}
	case "admin_react/package.json", "admin_react/src/manifest.json":
		var obj map[string]any
		if e := json.Unmarshal(b, &obj); e != nil {
			return nil, e
		}
		if path == "admin_react/package.json" {
			obj["name"] = id + "-admin"
			obj["description"] = c.Project.Name
			delete(obj, "repository")
			// 子项目不拥有仓库根目录，不能自动修改外层 Git hooks。
			scripts, ok := obj["scripts"].(map[string]any)
			if !ok {
				return nil, invalid("后台 package.json 缺少 scripts")
			}
			delete(scripts, "prepare")
		} else {
			obj["name"] = c.Project.Name
			obj["short_name"] = c.Project.Name
		}
		b = encode(obj)
	default:
		if strings.HasSuffix(path, ".go") {
			out, err := imports(path, b, module)
			// 变更模块名会改变导入排序，与 Go 插件的 gofmt 输出保持一致。
			if err == nil && (strings.HasPrefix(path, "api_go/gen/") || strings.HasPrefix(path, "agent_go/")) {
				return format.Source(out)
			}
			return out, err
		}
	}
	return b, nil
}

// 预览与发布使用同一份内存快照，源文件在用户确认期间变化也不会混入产物。
func prepare(root string, c *config) (files, error) {
	if agentSource(*c) && c.Project.Module == "" {
		c.Project.Module = "example.com/" + c.Project.ID
	}
	f := files{}
	seen := map[string]bool{}
	for _, p := range selected(*c) {
		key := strings.ToLower(p)
		if seen[key] {
			return nil, conflict("重复路径 " + p)
		}
		seen[key] = true
		b, e := read(root, p)
		if e != nil {
			return nil, e
		}
		f[p] = b
	}
	_, guideTemplate := templateInputs(c.Archive)
	f["README.md"] = []byte(guideTemplate)
	sum := digest(f)
	if c.Template.Digest != "" && c.Template.Digest != sum {
		return nil, invalid("模板摘要不匹配")
	}
	c.Template.Digest = sum
	for p, b := range f {
		v, e := render(p, b, *c)
		if e != nil {
			return nil, e
		}
		f[p] = v
	}
	f[declaration] = encode(c)
	list, _ := templateInputs(c.Archive)
	if c.Git == "separate" {
		if f["proto/buf.yaml"] != nil && strings.Contains(list, "\nproto/package.json\n") {
			f["proto/.gitignore"] = []byte("/gen/\n/node_modules/\n")
		}
	} else {
		f[".gitignore"] = []byte(".DS_Store\n.idea/\n.env*\n!.env.example\n")
		if strings.Contains(list, "\nproto/package.json\n") {
			f[".gitignore"] = append(f[".gitignore"], []byte("/proto/gen/\n/proto/node_modules/\n/node_modules/\n/go.work.sum\n")...)
		}
	}
	// 旧发行包保留原快照，运行说明跟随当前 CLI。
	if c.Archive == codeupLastSHA {
		guideTemplate = startGuide
	}
	guide := strings.ReplaceAll(guideTemplate, "{{ID}}", c.Project.ID)
	if !has(*c, "agent") || c.Deploy == "none" {
		guide, _, _ = strings.Cut(guide, "可选助手默认关闭")
	}
	admin := ""
	if has(*c, "admin") {
		admin = "\n另开终端进入 admin_react，使用 Node 24 和 pnpm 10 执行 pnpm install --frozen-lockfile 及 pnpm dev。默认代理 http://127.0.0.1:8080，多实例分别设置 PORT 和 DDSTARTER_API_URL。生产环境将 /api/ 反向代理至后端，并保留 /api 前缀。\n"
	}
	if c.APIURL != "" {
		admin = strings.ReplaceAll(admin, "http://127.0.0.1:8080", c.APIURL)
	}
	guide = strings.ReplaceAll(guide, "{{ADMIN}}", admin)
	if !has(*c, "api") {
		guide = "# " + c.Project.ID + "\n" + admin
	}
	for _, t := range c.Targets {
		if dir := appDir(*c, t); dir != "" {
			if t != "api" && t != "admin" && t != "agent" {
				guide += "\n进入 " + dir + " 执行 pnpm install --frozen-lockfile，随后在项目根目录运行 ddstarter build --targets " + t + "。\n"
			}
		}
	}
	if agentSource(*c) {
		if f["agent_go/internal/config/langfuse.go"] != nil {
			guide += "\n助手按北京时间理解日期。可选 Langfuse 运行追踪默认关闭，使用 ddstarter setup --langfuse manual 创建私有 .env.langfuse，配置 LANGFUSE_BASE_URL、LANGFUSE_PUBLIC_KEY 和 LANGFUSE_SECRET_KEY 后重启助手。本机回环地址默认记录系统提示词、对话及工具输入输出。设置 LANGFUSE_TRACE_CAPTURE_INPUT=false 仅导出运行元数据，远程和容器默认不采集正文。\n"
			if has(*c, "api") && has(*c, "admin") {
				guide += "后台使用侧栏布局，工作台默认开启。设置 DDSTARTER_AGENT_A2UI=0 并重启 API 可关闭。\n"
			}
		}
		if has(*c, "api") {
			guide += "\n本地开发在终端导出 DEEPSEEK_API_KEY 后执行 ddstarter start，API 和助手自动联启。未提供模型密钥时跳过助手进程。"
			if c.Deploy != "none" {
				guide += "本地 setup 自动模式使用同一 MySQL 实例，助手独立库和账号。"
			} else {
				guide += "共享模式自动配置助手库，手动模式请先导入 agent_go/scripts/init.sql 并设置 AGENT_DSN。"
			}
			guide += "请勿提交 .env.agent、deploy/.env 或模型密钥。\n"
		}
		guide += "\n助手源码在 agent_go，使用 Go 1.26.10 或更高版本。按 [助手说明](agent_go/AGENTS.md) 配置后执行 ddstarter dev --targets agent。独立验证和构建使用 ddstarter verify --targets agent 与 ddstarter build --targets agent。\n"
		if c.Deploy != "none" {
			guide += "\n配置独立环境后执行 docker compose -f deploy/agent.compose.yml up -d --build。独立编排与整套部署二选一。\n"
		}
	}
	if has(*c, "agent") && has(*c, "admin") && f["admin_react/src/pages/Assistant/Navigation.tsx"] != nil {
		guide += "\n后台助手在 /assistant，业务菜单下方可新建、搜索、重命名和删除对话。悬停提问可编辑并重新发送，普通回复可重新生成。用左右箭头切换版本，后续消息跟随当前分支。工具和审批不会随切换重放。\n"
	}
	if c.UserAccounts && has(*c, "api") {
		guide += "\n通过 ddstarter start 启动时默认开启用户账号。用户侧助手仍需单独授权账号。\n"
	} else if userLogin(*c) && has(*c, "api") {
		guide += "\n服务端设置 DDSTARTER_MEMBER_ENABLED=1 开启会员。会员助手另需 DDSTARTER_MEMBER_AI=1、配置独立引擎并授权账号。会员文本工作台另设 DDSTARTER_MEMBER_A2UI=1。\n"
	}
	if f["infra_docker/init.sh"] != nil {
		guide += "\n## 独立服务部署\n\n进入 infra_docker 执行 `bash init.sh server`（server 为 SSH 别名），再到各应用目录执行 `make preview` 和 `make deploy`。详见 [独立部署](infra_docker/README.md)。以下旧版整套编排与独立部署二选一。\n"
	}
	if f["deploy/.env.example"] != nil {
		guide += "\n容器部署请复制 deploy/.env.example 为 deploy/.env，独立设置密码、项目名与域名。进入 deploy 目录执行 docker compose config -q 校验。新库要先显式初始化。项目根目录可执行 ddstarter docker build --version v1 和 ddstarter deploy --env local --version v1 --dry-run。云效模板 deploy/flow.yml 在替换占位符和配置审批前不可启用。\n"
	}
	reading := "的业务示例与验证流程"
	if bytes.Contains(f["AGENTS.md"], []byte(layeredMarker)) {
		reading = "及对应模块的开发约定与验证流程"
	}
	guide += "\n开发前阅读 [AGENTS.md](AGENTS.md) " + reading + "。用 ddstarter verify --dry-run 核对本项目检查项。\n"
	if f["proto/buf.yaml"] != nil && (f["proto/go.mod"] != nil || f["proto/package.json"] != nil) {
		guide += "\n首次检出在根目录执行 ddstarter setup --mode deps --yes。只维护 proto 源文件与配置，协议变更运行 ddstarter gen proto，禁止提交 proto/gen。\n"
	}
	if c.Git == "separate" {
		guide += "\n分仓模式下根目录仅作本地工作区。请单独备份根目录项目声明、工作区配置、指南和 .agents，恢复时按原目录检出各仓库。\n"
	}
	if c.Git == "separate" && f[".codex/gate.py"] != nil {
		distributeLocalGates(f)
	}
	f["README.md"] = []byte(guide)
	return f, nil
}

// unused 验证目标路径不存在，避免覆盖已有项目。
func unused(dir string) error {
	if _, e := os.Lstat(dir); os.IsNotExist(e) {
		return nil
	} else if e != nil {
		return e
	}
	return conflict("目标已存在 " + dir)
}

// publish 在同级临时目录写入并校验完整项目，成功后才移动到目标目录。
func publish(c config, f files) error {
	tmp, e := os.MkdirTemp(".", ".ddstarter-*")
	if e != nil {
		return e
	}
	defer os.RemoveAll(tmp)
	for p, b := range f {
		path := filepath.Join(tmp, p)
		if e = os.MkdirAll(filepath.Dir(path), 0755); e != nil {
			return e
		}
		if e = os.WriteFile(path, b, 0644); e != nil {
			return e
		}
	}
	if e = checkGenerated(tmp, c); e != nil {
		return e
	}
	if e = repositories(tmp, c); e != nil {
		return e
	}
	if e = unused(c.Project.ID); e != nil {
		return e
	}
	return os.Rename(tmp, c.Project.ID)
}

// checkGenerated 仅在创建时按模板清单验收文件和 Go 导入，成功后才发布项目目录。
func checkGenerated(root string, c config) error {
	for _, p := range selected(c) {
		if _, err := read(root, p); err != nil {
			return err
		}
	}
	if err := check(root, c); err != nil {
		return err
	}
	return checkGoImports(root, c)
}

// checkGoImports 仅在创建和显式 check 时扫描当前模块，改名或新增的 Go 文件也要检查。
func checkGoImports(root string, c config) error {
	for _, target := range c.Targets {
		dir := appDir(c, target)
		if dir != "api_go" && dir != "agent_go" {
			continue
		}
		err := fs.WalkDir(os.DirFS(root), dir, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				if strings.HasPrefix(entry.Name(), ".") || entry.Name() == "vendor" || entry.Name() == "swagger-ui" {
					return fs.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") {
				return nil
			}
			data, err := read(root, path)
			if err != nil {
				return err
			}
			next, err := imports(path, data, c.Project.Module+"/"+dir)
			if err != nil {
				return err
			}
			if !bytes.Equal(data, next) {
				return invalid("残留模板导入 " + path)
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// check 只检查已有项目的结构和受管配置，业务源码及资源可独立于模板演进。
func check(root string, c config) error {
	if _, err := hex.DecodeString(c.Template.Digest); err != nil || len(c.Template.Digest) != 64 {
		return invalid("缺少模板摘要")
	}
	var required []string
	for _, target := range c.Targets {
		switch dir := appDir(c, target); dir {
		case "api_go", "agent_go":
			required = append(required, dir+"/go.mod")
		case "admin_react":
			required = append(required, dir+"/package.json")
		case "web_nextjs":
			required = append(required, dir+"/package.json", dir+"/project.json")
		case "mobile_uniapp":
			required = append(required, dir+"/package.json", dir+"/src/project.json")
		case "desktop_tauri":
			required = append(required, dir+"/package.json", dir+"/project.json", dir+"/src-tauri/Cargo.toml")
		}
	}
	for _, p := range required {
		b, e := read(root, p)
		if e != nil {
			return e
		}
		switch p {
		case "api_go/go.mod", "agent_go/go.mod":
			if !bytes.HasPrefix(b, []byte("module "+c.Project.Module+"/"+filepath.Dir(p)+"\n")) {
				return invalid("模块路径不匹配")
			}
		case "mobile_uniapp/src/project.json", "desktop_tauri/project.json", "web_nextjs/project.json":
			var client struct {
				Name          string
				Member, Agent bool
				Platforms     []string
			}
			if json.Unmarshal(b, &client) != nil || client.Name != c.Project.Name || client.Member != userLogin(c) || client.Agent != (userLogin(c) && has(c, "agent")) || strings.HasPrefix(p, "mobile_uniapp/") && !slices.Equal(client.Platforms, c.Platforms) {
				return invalid("端配置与声明不匹配 " + p)
			}
		case "admin_react/package.json":
			var pkg struct{ Name string }
			if json.Unmarshal(b, &pkg) != nil || pkg.Name != c.Project.ID+"-admin" {
				return invalid("后台包名不匹配")
			}
		}
	}
	// 已发布的配置版仍按原边界校验。
	if !agentSource(c) {
		if entries, err := os.ReadDir(filepath.Join(root, "agent_go")); err == nil {
			for _, d := range entries {
				allowed := d.IsDir() && slices.Contains([]string{"config", "agents", "skills"}, d.Name()) || d.Type().IsRegular() && d.Name() == "AGENTS.md"
				if !allowed || !has(c, "api") || !has(c, "agent") {
					return invalid("生成项目仅允许 agent_go 下的 config、agents、skills 和 AGENTS.md")
				}
			}
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	forbidden := []string{"cli", "admin_react/public/CNAME"}
	for _, t := range targets {
		d := appDir(c, t)
		if d == "" {
			continue
		}
		if !has(c, t) {
			forbidden = append(forbidden, d)
		} else if c.Git != "separate" {
			forbidden = append(forbidden, d+"/.git")
		}
	}
	for _, p := range forbidden {
		if _, e := os.Lstat(filepath.Join(root, p)); !os.IsNotExist(e) {
			return invalid("意外路径 " + p)
		}
	}
	return nil
}

// distributeLocalGates 分仓只复制本端需要的本地规则。协议仓负责联合验证。
func distributeLocalGates(f files) {
	names := sortedNames(f)
	for d, kind := range map[string]string{"api_go": "api", "admin_react": "admin", "mobile_uniapp": "mobile", "agent_go": "agent", "proto": "proto"} {
		if f[d+"/checks/pre-commit"] == nil && !(d == "proto" && f["proto/buf.yaml"] != nil) {
			continue
		}
		for _, p := range names {
			skill := strings.TrimPrefix(p, ".agents/skills/")
			if strings.HasPrefix(p, ".codex/") || skill != p && (strings.HasPrefix(skill, kind+"-") || kind == "admin" && strings.HasPrefix(skill, "responsive-ui/") || (kind == "admin" || kind == "api") && strings.HasPrefix(skill, "i18n/")) {
				f[d+"/"+p] = f[p]
			}
		}
		if d == "proto" {
			f["proto/AGENTS.md"] = []byte("协议改动先读 .codex/README.md。在联合工作区生成并验证全部消费端，逐端检查权限和兼容性。禁止提交生成产物。\n")
			continue
		}
		for _, p := range []string{d + "/AGENTS.md", d + "/docs/architecture.md"} {
			f[p] = bytes.ReplaceAll(f[p], []byte("../.agents/"), []byte(".agents/"))
			f[p] = bytes.ReplaceAll(f[p], []byte("../.codex/"), []byte(".codex/"))
		}
	}
}
