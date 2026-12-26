// ddstarter 在本地从固定清单创建可独立构建的项目。
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

const version = "0.1.1"
const declaration = "ddstarter.yaml"

// config 描述项目身份、模板版本、生成目标和 Git 布局。
type config struct {
	Schema   int `json:"schemaVersion"`
	Template struct {
		Version string `json:"version"`
		Digest  string `json:"digest,omitempty"`
	} `json:"template"`
	Project struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Module string `json:"module"`
	} `json:"project"`
	Deploy       string   `json:"deploy,omitempty"`
	Platforms    []string `json:"platforms,omitempty"`
	APIURL       string   `json:"apiUrl,omitempty"`
	Archive      string   `json:"archiveSHA256,omitempty"`
	UserAccounts bool     `json:"userAccounts,omitempty"`
	Targets      []string `json:"targets"`
	Git          string   `json:"git"`
}

// options 保存当前子命令的参数，预览和检查模式不得写入目标。
type options struct {
	skipDeps                                bool
	services, langfuse                      string
	platforms, apiURL, sha, release, output string
	check                                   bool
	against                                 string
	source                                  string
	offline                                 bool
	file, preset                            string
	name                                    string
	module                                  string
	targets                                 string
	git                                     string
	apply                                   string
	yes                                     bool
	dry                                     bool
	machine                                 bool
	noninteractive                          bool
	verbose                                 bool
}

// result 保存命令状态和相对路径，供终端与 JSON 输出共享。
type result struct {
	Project     *config     `json:"project,omitempty"`
	CLI         string      `json:"cliVersion,omitempty"`
	Preferences preferences `json:"preferences,omitempty"`
	Command     string      `json:"command"`
	Status      string      `json:"status"`
	Message     string      `json:"message"`
	Changes     []string    `json:"changes,omitempty"`
	Error       string      `json:"error,omitempty"`
	// 只提供未配置的变量名，便于自动化区分检查成功和数据库集成覆盖完整。
	MissingIntegration []string `json:"missingIntegration,omitempty"`
	// 仅供成功后的终端展示，不能放入 Message、Changes 或 JSON。
	initialPassword string
}

// failure 区分参数错误和写入冲突，供脚本依据退出码处理。
type failure struct {
	code int
	msg  string
}

// Error 返回可直接展示的命令失败原因。
func (e failure) Error() string { return e.msg }
func invalid(s string) error    { return failure{2, s} }
func conflict(s string) error   { return failure{3, s} }

// 配置只允许受支持的字段，禁止把未来版本的选项悄悄忽略。
func load(path string) (config, error) {
	var c config
	c.Git = "mono"
	f, e := os.Open(path)
	if e != nil {
		return c, e
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, 65537))
	if e != nil {
		return c, e
	}
	if len(b) > 65536 {
		return c, invalid("配置超过 64 KiB")
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if e = dec.Decode(&c); e != nil || dec.Decode(new(any)) != io.EOF {
		return c, invalid("配置格式无效或有未知字段，请使用 JSON 形式的 YAML")
	}
	if c.Schema != 1 || (c.Template.Version != "local" && releaseHashes[c.Template.Version] == "") {
		return c, invalid("仅支持 schemaVersion 1 及本地或匹配的发布模板")
	}
	return c, nil
}

// validate 核对配置版本、模块路径、目标组合和项目名，阻止无效配置进入写入流程。
func (c config) validate() error {
	var errs []string
	if c.Deploy != "" && c.Deploy != "docker" && c.Deploy != "none" {
		errs = append(errs, "--deploy 只支持 docker 或 none")
	}
	if c.Deploy == "docker" && !supportsDocker(c) {
		errs = append(errs, "容器部署需要服务端或网站目标")
	}
	if !validID(c.Project.ID) {
		errs = append(errs, idHint)
	}
	if (has(c, "api") || c.Project.Module != "") && !validModule(c.Project.Module) {
		errs = append(errs, moduleHint)
	}
	if !validName(c.Project.Name) {
		errs = append(errs, nameHint)
	}
	if err := validateTargets(c); err != nil {
		errs = append(errs, err.Error())
	}
	if c.Git != "none" && c.Git != "mono" && c.Git != "separate" {
		errs = append(errs, "Git 布局无效")
	}
	if len(errs) > 0 {
		return invalid(strings.Join(errs, "，"))
	}
	return nil
}

// interactive 判断当前命令能否读取终端输入。
func (o options) interactive() bool {
	info, e := os.Stdin.Stat()
	return e == nil && info.Mode()&os.ModeCharDevice != 0 && !o.machine && !o.noninteractive && !o.yes
}

const idHint = "项目 ID 须以小写字母开头，只允许小写字母、数字和连字符，最长 63 位"
const moduleHint = "请指定有效的 --module，例如 example.com/mall"
const nameHint = "项目名称须在 256 字节以内，不能为空或包含控制字符"

// 向导和脚本共用字段约束，避免在最后确认时才发现输入错误。
func validID(v string) bool {
	return regexp.MustCompile("^[a-z][a-z0-9-]{0,62}$").MatchString(v) && filepath.IsLocal(v)
}
func validName(v string) bool {
	return strings.TrimSpace(v) != "" && len(v) <= 256 && strings.IndexFunc(v, unicode.IsControl) < 0
}
func validModule(v string) bool {
	return regexp.MustCompile("^[a-zA-Z0-9_][-a-zA-Z0-9_.]*(/[a-zA-Z0-9_][-a-zA-Z0-9_.]*)*$").MatchString(v) && !strings.Contains(v+".", "..") && !strings.Contains(v, "./") && v != "ddstarter"
}
func supportsDocker(c config) bool {
	return agentSource(c) || has(c, "api") || has(c, "admin") || has(c, "web")
}

// run 分派本地检查、项目创建和生成命令，结果写入 r，错误由 main 统一处理。
func run(args []string, r *result) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		if len(args) > 1 && commandHelp[args[1]] != "" {
			r.Command = args[1]
			r.Message = commandHelp[args[1]]
			return nil
		}
		if len(args) > 1 && args[1] == "config" {
			r.Message = configUsage
			return nil
		}
		if len(args) > 1 && args[1] == "create" {
			r.Command = "create"
			r.Message = createUsage
			return nil
		}
		r.Message = usage
		return nil
	}
	cmd := args[0]
	args = args[1:]
	if (cmd == "gen" || cmd == "docker" || cmd == "infra") && len(args) > 0 {
		cmd += " " + args[0]
		args = args[1:]
	}
	r.Command = cmd
	if commandHelp[cmd] != "" && (slices.Contains(args, "--help") || slices.Contains(args, "-h")) {
		r.Message = commandHelp[cmd]
		return nil
	}
	switch cmd {
	case "self":
		return selfCommand(args, r)
	case "completion":
		return completion(args, r)
	case "config":
		return preferenceCommand(args, r)
	case "docker build", "docker push", "infra up", "infra down", "status", "deploy", "rollback":
		return containerCommand(cmd, args, r)
	}
	id := ""
	if (cmd == "add" || cmd == "create") && len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		id = args[0]
		args = args[1:]
	}
	var o options
	var deployment string
	var setup setupOptions
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.BoolVar(&o.machine, "json", false, "")
	fs.BoolVar(&o.verbose, "verbose", false, "")
	fs.BoolVar(&o.noninteractive, "non-interactive", false, "")
	if cmd == "reset-password" {
		fs.BoolVar(&o.yes, "yes", false, "")
		fs.BoolVar(&o.dry, "dry-run", false, "")
	}
	if cmd == "create" || cmd == "setup" {
		fs.StringVar(&o.langfuse, "langfuse", "", "")
	}
	if cmd == "setup" {
		fs.StringVar(&o.targets, "targets", "", "")
		fs.BoolVar(&o.yes, "yes", false, "")
		fs.BoolVar(&o.dry, "dry-run", false, "")
		fs.BoolVar(&setup.reconfigure, "reconfigure", false, "")
		fs.StringVar(&setup.mode, "mode", "", "")
		fs.BoolVar(&setup.infra, "infra", false, "")
		fs.BoolVar(&setup.initDB, "init-db", false, "")
		fs.BoolVar(&setup.skip, "skip-deps", false, "")
	}
	if cmd == "pack" {
		fs.StringVar(&o.source, "source", ".", "")
		fs.StringVar(&o.output, "output", "", "")
	}
	if cmd == "verify" || cmd == "build" || cmd == "dev" || cmd == "start" || cmd == "add" || cmd == "create" || cmd == "doctor" {
		fs.StringVar(&o.targets, "targets", "", "")
		fs.StringVar(&o.platforms, "platforms", "", "")
	}
	if cmd == "add" || cmd == "create" || cmd == "doctor" {
		fs.StringVar(&o.sha, "sha256", "", "")
		fs.StringVar(&o.release, "template-version", "", "")
		fs.StringVar(&o.apiURL, "api-url", "", "")
		fs.StringVar(&o.module, "module", "", "")
		fs.BoolVar(&o.yes, "yes", false, "")
		fs.StringVar(&o.source, "source", "", "")
		fs.BoolVar(&o.offline, "offline", false, "")
	}
	if cmd == "create" || cmd == "doctor" {
		fs.StringVar(&o.git, "git", "", "")
		fs.StringVar(&deployment, "deploy", "", "")
	}
	if cmd == "create" {
		fs.StringVar(&o.services, "services", "", "")
		fs.BoolVar(&o.skipDeps, "skip-deps", false, "")
		fs.StringVar(&o.preset, "preset", "", "")
		fs.StringVar(&o.file, "config", "", "")
		fs.StringVar(&o.name, "name", "", "")
	}
	if cmd == "gen model" {
		fs.StringVar(&o.apply, "apply", "", "")
	}
	if cmd == "gen proto" || cmd == "gen model" {
		fs.BoolVar(&o.check, "check", false, "")
	}
	if cmd == "gen proto" || cmd == "verify" {
		fs.StringVar(&o.against, "against", "", "")
	}
	if cmd == "gen proto" {
		fs.StringVar(&o.targets, "targets", "", "")
	}
	if cmd == "verify" || cmd == "add" || cmd == "dev" || cmd == "start" || cmd == "build" || cmd == "create" || cmd == "gen proto" || cmd == "gen model" {
		fs.BoolVar(&o.dry, "dry-run", false, "")
	}
	if e := fs.Parse(args); e == flag.ErrHelp {
		r.Message = usage
		if cmd == "create" {
			r.Message = createUsage
		}
		return nil
	} else if e != nil {
		return invalid(e.Error())
	}
	if fs.NArg() != 0 {
		if cmd == "create" {
			return invalid("项目 ID 必须放在选项前，且只能提供一个。请运行 ddstarter help create")
		}
		return invalid(usage)
	}
	if o.verbose && o.source != "" && !strings.Contains(o.source, "://") {
		fmt.Fprintln(os.Stderr, "执行", cmd, "模板来源", o.source)
	}
	switch cmd {
	case "pack":
		return pack(o, r)
	case "add":
		return add(id, o, r)
	case "dev", "start", "build":
		return processes(cmd, o, r)
	case "version":
		r.Message = "ddstarter " + version + " · schema 1"
		if _, e := os.Stat(declaration); e == nil {
			c, e := load(declaration)
			if e != nil {
				return e
			}
			r.Message += " · " + c.Template.Version + " " + c.Template.Digest
		}
		return nil
	case "gen proto":
		return protoGen(o, r)
	case "info", "reset-password", "setup", "verify", "check", "gen model":
		c, e := load(declaration)
		if e != nil {
			return e
		}
		if e = c.validate(); e != nil {
			return e
		}
		if cmd == "info" {
			r.describe(c)
			return nil
		}
		if e = check(".", c); e != nil {
			return e
		}
		if cmd == "reset-password" {
			return resetPassword(c, o, r)
		}
		if cmd == "setup" {
			return setup.execute(c, o, r)
		}
		if cmd == "verify" {
			return verify(c, o, r)
		}
		if cmd == "gen model" {
			if !has(c, "api") {
				return invalid("模型生成需要 api 目标")
			}
			return models(o, r)
		}
		if e = checkGoImports(".", c); e != nil {
			return e
		}
		r.Message = "项目检查通过 " + c.Project.ID
		return nil
	case "create", "doctor":
		if cmd == "doctor" && o.source == "" && o.release == "" && o.sha == "" && o.file == "" {
			if _, err := os.Lstat(declaration); !os.IsNotExist(err) {
				return projectDoctor(o, r)
			}
		}
	default:
		return invalid(usage)
	}
	c := config{Schema: 1, Git: "mono", Targets: []string{"api", "admin"}}
	c.Template.Version = "local"
	if o.file != "" {
		var e error
		c, e = load(o.file)
		if e != nil {
			return e
		}
	}
	c.UserAccounts = true
	if id != "" {
		c.Project.ID = id
	}
	if o.name != "" {
		c.Project.Name = o.name
	}
	if o.module != "" {
		c.Project.Module = o.module
	}
	if o.preset != "" {
		if !slices.Contains(presetNames, o.preset) || o.file != "" || o.targets != "" {
			return invalid("预设无效，或与 --config、--targets 同时指定")
		}
		if o.preset != "custom" {
			c.Targets = strings.Split(presetTargets[o.preset], ",")
		}
	}
	if o.targets != "" {
		c.Targets = strings.Split(o.targets, ",")
	}
	if deployment != "" {
		c.Deploy = deployment
	}
	if o.git != "" {
		c.Git = o.git
	}
	var p preferences
	if cmd == "doctor" {
		c.Project.ID = "probe"
		c.Project.Module = "example.com/probe"
	} else if o.file == "" {
		var err error
		p, _, err = readPreferences()
		if err != nil {
			return err
		}
		p.applyDefaults(&c, &o)
	}
	if o.preset != "" && has(c, "mobile") && o.platforms == "" {
		o.platforms = presetPlatforms(o.preset)
	}
	menu := choiceMenu{bufio.NewReader(os.Stdin), os.Stderr, true}
	// 仅提供 ID 时仍允许多选应用和功能。已给出完整选项的命令直接进入摘要，脚本绝不进入菜单。
	namedWizard := !o.dry && o.targets == "" && o.preset == "" && o.module == ""
	if cmd == "create" && o.interactive() && o.file == "" && (id == "" || namedWizard || (!o.dry && has(c, "api") && c.Project.Module == "")) {
		return menu.create(c, o, p, r)
	}
	err := finishProject(cmd, c, o, r, menu)
	if errors.Is(err, errBack) {
		return menu.create(c, o, p, r)
	}
	return err
}

// finishProject 使用草稿副本生成计划，返回编辑后不会复用旧摘要、解压目录或文件清单。
func finishProject(cmd string, c config, o options, r *result, menu choiceMenu) error {
	if c.Project.Name == "" {
		c.Project.Name = c.Project.ID
	}
	if o.platforms != "" {
		c.Platforms = strings.Split(o.platforms, ",")
	}
	if o.apiURL != "" {
		c.APIURL = o.apiURL
	}
	normalize(&c)
	if e := c.validate(); e != nil {
		return e
	}
	if cmd == "create" && o.interactive() {
		menu.progress("1/3  校验模板与项目配置")
	}
	cleanup, err := resolve(&o, &c)
	if err != nil {
		return err
	}
	defer cleanup()
	if c.Git != "none" {
		if _, e := exec.LookPath("git"); e != nil {
			return e
		}
	}
	plan, e := prepare(o.source, &c)
	if e != nil {
		return e
	}
	if cmd == "doctor" {
		dir, err := os.Stat(".")
		if err != nil {
			return err
		}
		if dir.Mode().Perm()&0222 == 0 {
			return invalid("当前输出目录只读")
		}
		r.Message = fmt.Sprintf("模板检查通过 %s，%d 个文件，Git 模式 %s", c.Template.Version, len(plan), c.Git)
		r.Message += toolReport(c.Targets, c.Git != "none", supportsDocker(c) && c.Deploy != "none")
		return nil
	}
	if e = unused(c.Project.ID); e != nil {
		return e
	}
	r.Changes = sortedNames(plan)
	r.Message = fmt.Sprintf("%s · %s · %s · Git %s · %d 个文件 · %s", c.Project.ID, c.Project.Module, strings.Join(c.Targets, ","), c.Git, len(plan), c.Template.Digest)
	install := !o.skipDeps && !o.offline
	if o.services != "" && !has(c, "api") {
		return invalid("--services 需要 API")
	}
	if has(c, "api") && o.services == "" && o.interactive() && !o.dry {
		choices := []string{"setup-manual", "setup-later"}
		_, dockerErr := exec.LookPath("docker")
		if install && dockerErr == nil && c.Deploy != "none" {
			choices = append([]string{"setup-docker"}, choices...)
		}
		// 创建时项目尚未落盘，共享目录位于当前父目录下。
		root := os.Getenv("DDSTARTER_INFRA_DIR")
		if root == "" {
			root = "infra_docker"
		}
		if install && dockerErr == nil && sharedAt(c, root) {
			choices = append([]string{"setup-shared"}, choices...)
		}
		choice, err := menu.one("本地 MySQL 和 Redis（仅本机，自动模式将初始化空库）", choices, choices[0])
		if err != nil {
			return err
		}
		o.services = strings.TrimPrefix(choice, "setup-")
	}
	trace, err := planLangfuse(c, o.langfuse, menu, o.services != "" && o.services != "later" && o.interactive() && !o.dry, true)
	if err != nil {
		return err
	}
	if trace != nil {
		r.Message += " · Langfuse " + traceFile
	}
	if o.services == "" {
		o.services = "later"
	}
	switch o.services {
	case "docker":
		if c.Deploy == "none" {
			return invalid("Docker 服务需要 --deploy docker")
		}
	case "manual", "shared", "later":
	default:
		return invalid("--services 支持 shared、docker、manual、later")
	}
	if has(c, "api") {
		r.Message += " · 本地服务 " + o.services
	}
	if (o.offline || o.skipDeps) && (o.services == "shared" || o.services == "docker") {
		return invalid("离线或跳过依赖时请稍后运行 ddstarter setup")
	}
	if c.Git != "none" {
		r.Message += " · master 首次提交「项目初始化」"
	}
	if install {
		r.Message += " · 安装依赖"
	}
	if o.dry {
		r.Status = "preview"
		return nil
	}
	if !o.yes {
		if !o.interactive() {
			return invalid("非交互创建请传 --yes 或 --dry-run")
		}
		menu.progress("2/3  " + r.Message)
		if err := menu.confirm(c, r.Changes, "创建"); err != nil {
			return err
		}
		menu.progress("3/3  写入项目并检查")
	}
	if e = publish(c, plan); e != nil {
		return e
	}
	if install {
		apps, err := applications(c, "")
		if err != nil {
			return err
		}
		for _, j := range dependencyJobs(c, apps) {
			if err = runSetup(c.Project.ID, j, false, ""); err != nil {
				return fmt.Errorf("项目已创建，依赖安装失败。请进入 %s 执行 ddstarter setup --mode deps --yes 重试: %w", c.Project.ID, err)
			}
		}
		if err = ensureProto(c.Project.ID, protocolTargets(c, apps), false); err != nil {
			return fmt.Errorf("项目已创建，请进入 %s 执行 ddstarter gen proto 重试: %w", c.Project.ID, err)
		}
	}
	if o.services != "later" {
		// 复用项目根目录的 setup 流程，不把连接参数放入项目声明或 Git。
		cwd, err := os.Getwd()
		if err != nil {
			return err
		}
		if err = os.Chdir(c.Project.ID); err != nil {
			return err
		}
		var details result
		err = (setupOptions{mode: o.services, skip: true}).execute(c, options{yes: true}, &details)
		if back := os.Chdir(cwd); back != nil {
			return back
		}
		if err != nil {
			return fmt.Errorf("项目已创建，进入 %s 后用 ddstarter setup 核对配置：%w", c.Project.ID, err)
		}
		r.initialPassword = details.initialPassword
		r.Message += "\n" + details.Message
		r.Changes = append(r.Changes, details.Changes...)
	}
	if trace != nil {
		if err := privateFile(filepath.Join(c.Project.ID, traceFile), trace); err != nil {
			return err
		}
	}
	if o.interactive() {
		menu.success("项目创建完成")
	}
	r.Message += "\n" + nextSteps(c, install, o.services)
	return nil
}
func main() {
	args := os.Args[1:]
	r := result{Status: "ok"}
	code := 0
	if e := run(args, &r); e != nil {
		code = 1
		var f failure
		if errors.As(e, &f) {
			code = f.code
		}
		r.Status = "error"
		r.Error = e.Error()
	}
	if slices.Contains(args, "--json") || slices.Contains(args, "--json=true") {
		json.NewEncoder(os.Stdout).Encode(r)
	} else if code != 0 {
		fmt.Fprintln(os.Stderr, r.Error)
	} else {
		if r.Status == "preview" || slices.Contains(args, "--verbose") || r.Command == "gen model" || r.Command == "verify" || r.Command == "setup" {
			for _, p := range r.Changes {
				fmt.Println(p)
			}
		}
		fmt.Println(r.Message)
		r.showInitialPassword()
	}
	os.Exit(code)
}

func (r result) showInitialPassword() {
	if r.initialPassword != "" {
		// 用实际输出描述符判断终端，重定向和管道只提示凭据文件位置。
		tty := exec.Command("stty", "-g")
		tty.Stdin = os.Stdout
		if tty.Run() == nil {
			fmt.Printf("\n后台账号：admin\n初始密码：%s\n请登录后修改密码。\n", r.initialPassword)
		}
	}
}
