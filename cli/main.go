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

const version = "1.3.0"
const declaration = "ddstarter.yaml"
const usage = `ddstarter version | check | doctor [--source DIR] [--targets api,admin]
ddstarter create [ID] --module example.com/ID [--name 名称] [--targets api,admin]
  [--source DIR] [--config FILE] [--git mono|none|separate] [--deploy docker|none] [--yes] [--dry-run]
ddstarter add 目标 [--platforms weixin,android,ios] [--source DIR] [--yes]
ddstarter verify [--targets api,admin,web,mobile,desktop] [--platforms weixin] [--against 旧协议目录] [--dry-run]
ddstarter dev | build [--targets api,admin,web,mobile,desktop] [--platforms weixin]
ddstarter infra up|down [--env local] --yes
ddstarter docker build [--targets api,admin,web,agent] [--version TAG]
ddstarter docker push --registry HOST/NAMESPACE --version TAG [--targets api,admin,web,agent] --yes
ddstarter deploy|rollback --env ENV --version TAG --yes
ddstarter status [--env ENV]
ddstarter pack --source DIR --output FILE
创建或增补可用 --api-url URL。默认 Codeup 模板 1.2.1，--offline 仅使用缓存，--source DIR 使用本地模板。
自建模板站需 --source URL --sha256 SHA --template-version 1.2.1
ddstarter gen proto [--targets api,admin] [--check] [--against 旧协议目录] [--dry-run]
ddstarter gen model [--dry-run | --check | --apply 摘要]
通用选项 --json --non-interactive --verbose
项目在当前目录下按 ID 创建。`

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
	Deploy    string   `json:"deploy,omitempty"`
	Platforms []string `json:"platforms,omitempty"`
	APIURL    string   `json:"apiUrl,omitempty"`
	Archive   string   `json:"archiveSHA256,omitempty"`
	Targets   []string `json:"targets"`
	Git       string   `json:"git"`
}

// options 保存当前子命令的参数，预览和检查模式不得写入目标。
type options struct {
	platforms, apiURL, sha, release, output string
	check                                   bool
	against                                 string
	source                                  string
	offline                                 bool
	file                                    string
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
	Command string   `json:"command"`
	Status  string   `json:"status"`
	Message string   `json:"message"`
	Changes []string `json:"changes,omitempty"`
	Error   string   `json:"error,omitempty"`
	// 只提供未配置的变量名，便于自动化区分检查成功和数据库集成覆盖完整。
	MissingIntegration []string `json:"missingIntegration,omitempty"`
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
	if c.Schema != 1 || (c.Template.Version != "local" && c.Template.Version != templateVersion) {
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
	if c.Deploy == "docker" && !has(c, "api") && !has(c, "web") && !has(c, "admin") {
		errs = append(errs, "容器部署需要服务端或网站目标")
	}
	if !regexp.MustCompile("^[a-z][a-z0-9-]{0,62}$").MatchString(c.Project.ID) || !filepath.IsLocal(c.Project.ID) {
		errs = append(errs, "项目 ID 须以小写字母开头，只允许小写字母、数字和连字符，最长 63 位")
	}
	if (has(c, "api") || c.Project.Module != "") && (!regexp.MustCompile("^[a-zA-Z0-9_][-a-zA-Z0-9_.]*(/[a-zA-Z0-9_][-a-zA-Z0-9_.]*)*$").MatchString(c.Project.Module) || strings.Contains(c.Project.Module+".", "..") || strings.Contains(c.Project.Module, "./") || c.Project.Module == "ddstarter") {
		errs = append(errs, "请指定有效的 --module，例如 example.com/mall")
	}
	if strings.TrimSpace(c.Project.Name) == "" || len(c.Project.Name) > 256 || strings.IndexFunc(c.Project.Name, unicode.IsControl) >= 0 {
		errs = append(errs, "项目名称须在 256 字节以内，不能为空或包含控制字符")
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

// ask 读取一行交互输入，空输入使用给定默认值。
func ask(in *bufio.Reader, label, def string) string {
	fmt.Fprintf(os.Stderr, "%s [%s] ", label, def)
	s, _ := in.ReadString('\n')
	if s = strings.TrimSpace(s); s == "" {
		return def
	}
	return s
}

// run 分派本地检查、项目创建和生成命令，结果写入 r，错误由 main 统一处理。
func run(args []string, r *result) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" {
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
	switch cmd {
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
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.BoolVar(&o.machine, "json", false, "")
	fs.BoolVar(&o.verbose, "verbose", false, "")
	fs.BoolVar(&o.noninteractive, "non-interactive", false, "")
	if cmd == "pack" {
		fs.StringVar(&o.source, "source", ".", "")
		fs.StringVar(&o.output, "output", "", "")
	}
	if cmd == "verify" || cmd == "build" || cmd == "dev" || cmd == "add" || cmd == "create" || cmd == "doctor" {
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
	if cmd == "verify" || cmd == "add" || cmd == "dev" || cmd == "build" || cmd == "create" || cmd == "gen proto" || cmd == "gen model" {
		fs.BoolVar(&o.dry, "dry-run", false, "")
	}
	if e := fs.Parse(args); e == flag.ErrHelp {
		r.Message = usage
		return nil
	} else if e != nil {
		return invalid(e.Error())
	}
	if fs.NArg() != 0 {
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
	case "dev", "build":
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
	case "verify", "check", "gen model":
		c, e := load(declaration)
		if e != nil {
			return e
		}
		if e = c.validate(); e != nil {
			return e
		}
		if e = check(".", c); e != nil {
			return e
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
		r.Message = "项目检查通过 " + c.Project.ID
		return nil
	case "create", "doctor":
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
	if id != "" {
		c.Project.ID = id
	}
	if o.name != "" {
		c.Project.Name = o.name
	}
	if o.module != "" {
		c.Project.Module = o.module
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
	in := bufio.NewReader(os.Stdin)
	if cmd == "doctor" {
		c.Project.ID = "probe"
		c.Project.Module = "example.com/probe"
	} else if o.interactive() && o.file == "" && id == "" {
		o.source = ask(in, "模板来源", defaultSource(o, c))
		c.Project.ID = ask(in, "项目 ID", "")
		c.Project.Name = ask(in, "显示名称", c.Project.ID)
		c.Project.Module = ask(in, "模块前缀", "example.com/"+c.Project.ID)
		c.Targets = strings.Split(ask(in, "目标", strings.Join(c.Targets, ",")), ",")
		c.Git = ask(in, "Git 布局", c.Git)
	}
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
		var tools []string
		if has(c, "api") {
			tools = append(tools, "go")
		}
		if has(c, "admin") || has(c, "web") || has(c, "mobile") || has(c, "desktop") {
			tools = append(tools, "node", "pnpm")
		}
		if has(c, "desktop") {
			tools = append(tools, "cargo", "rustc")
		}
		for _, tool := range tools {
			if _, err := exec.LookPath(tool); err != nil {
				r.Message += "\n构建工具未找到 " + tool
			} else {
				r.Message += "\n已找到 " + tool
			}
		}
		return nil
	}
	if e = unused(c.Project.ID); e != nil {
		return e
	}
	r.Changes = sortedNames(plan)
	r.Message = fmt.Sprintf("%s · %s · %s · Git %s · %d 个文件 · %s", c.Project.ID, c.Project.Module, strings.Join(c.Targets, ","), c.Git, len(plan), c.Template.Digest)
	if o.dry {
		r.Status = "preview"
		return nil
	}
	if !o.yes {
		if !o.interactive() {
			return invalid("非交互创建请传 --yes 或 --dry-run")
		}
		for _, path := range r.Changes {
			fmt.Fprintln(os.Stderr, path)
		}
		if ask(in, r.Message+"\n确认创建？输入 y", "n") != "y" {
			return invalid("已取消")
		}
	}
	if e = publish(c, plan); e != nil {
		return e
	}
	r.Message += "\n已创建，请查看 " + c.Project.ID + "/README.md。"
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
		if r.Status == "preview" || slices.Contains(args, "--verbose") || r.Command == "gen model" || r.Command == "verify" {
			for _, p := range r.Changes {
				fmt.Println(p)
			}
		}
		fmt.Println(r.Message)
	}
	os.Exit(code)
}
