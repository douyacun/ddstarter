package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var errBack = errors.New("已返回上一步")
var presetNames = []string{"management", "ai", "site", "saas", "app", "tool", "all", "custom"}
var presetTargets = map[string]string{
	"management": "api,admin", "ai": "api,admin,agent", "site": "web", "saas": "api,admin,web",
	"app": "api,admin,mobile", "tool": "desktop", "all": strings.Join(targets, ","),
}

// presetPlatforms 全端预设包含三个平台，其余预设从微信小程序开始。
func presetPlatforms(preset string) string {
	if preset == "all" {
		return strings.Join(platforms, ",")
	}
	return "weixin"
}

// input 在当前字段原地纠错。文本框用冒号区分指令与合法的项目名。
func (m choiceMenu) input(label, def string, check func(string) error) (string, error) {
	for {
		fmt.Fprintf(m.out, "%s [%s] ", label, def)
		line, e := m.in.ReadString('\n')
		if e != nil {
			return def, invalid("已取消操作")
		}
		v := strings.TrimSpace(line)
		switch v {
		case ":back":
			return def, errBack
		case ":q":
			return def, invalid("已取消操作")
		case "":
			v = def
		}
		if check != nil {
			if err := check(v); err != nil {
				m.warn(err)
				continue
			}
		}
		return v, nil
	}
}

// nestedTemplate 只在当前目录不是维护仓时推荐子仓。工作区也可能有 AGENTS.md 和其他项目的 api_go。
func nestedTemplate(root string) bool {
	if _, err := os.Lstat(filepath.Join(root, "cli", "files.txt")); !os.IsNotExist(err) {
		return false
	}
	info, err := os.Lstat(filepath.Join(root, "ddstarter", "cli", "files.txt"))
	return err == nil && info.Mode().IsRegular()
}

// localRoot 显式路径错误时给出子仓位置，不静默切换来源。解压的模板可以不含 CLI。
func localRoot(root string) error {
	if nestedTemplate(root) {
		return invalid(fmt.Sprintf("请指定 DDStarter 模板根目录 %q，当前目录 %q 是其父目录（请核对 AGENTS.md 和 cli/files.txt）", filepath.Join(root, "ddstarter"), root))
	}
	info, err := os.Lstat(filepath.Join(root, "AGENTS.md"))
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("无法检查本地模板目录 %s：%w", root, err)
	}
	if err != nil || !info.Mode().IsRegular() {
		return invalid(fmt.Sprintf("本地模板目录 %q 缺少有效的 AGENTS.md，请指定 DDStarter 模板根目录，或选择官方模板 codeup", root))
	}
	return nil
}

func localDefault() string {
	if nestedTemplate(".") {
		return "./ddstarter"
	}
	return "."
}

// source 在切换模板类型时清除其他来源的版本和摘要，远程自建包必须绑定完整的校验值。
func (m choiceMenu) source(o *options, c config) error {
	raw := defaultSource(*o, c)
	current := "local"
	if raw == officialSource {
		current = "github"
	} else if strings.Contains(raw, "://") {
		current = "https"
	}
	choice, err := m.one("模板来源", []string{"github", "local", "https"}, current)
	if err != nil {
		return err
	}
	switch choice {
	case "github":
		o.source = officialSource
		if current != "github" {
			o.sha, o.release = "", ""
		}
	case "local":
		if current != "local" {
			raw = localDefault()
		}
		path, e := m.input("本地模板目录", raw, func(v string) error {
			if err := localRoot(v); err != nil {
				return err
			}
			if info, err := os.Stat(filepath.Join(v, "api_go", "go.mod")); err != nil || !info.Mode().IsRegular() {
				return invalid("请指定含 api_go/go.mod 的完整模板目录")
			}
			return nil
		})
		if e != nil {
			return e
		}
		o.source, o.release, o.sha = path, "", ""
	case "https":
		if current != "https" {
			raw = ""
		}
		url, e := m.input("模板 ZIP 地址", raw, func(v string) error {
			if !strings.HasPrefix(v, "https://") {
				return invalid("请填写 HTTPS 地址")
			}
			return validateOrigin(origin(v))
		})
		if e != nil {
			return e
		}
		digest := ""
		if url == raw {
			digest = o.sha
		}
		sum, e := m.input("SHA-256（模板 "+templateVersion+"）", digest, func(v string) error {
			if !regexp.MustCompile("^[a-f0-9]{64}$").MatchString(v) {
				return invalid("需要 64 位小写十六进制摘要")
			}
			return nil
		})
		if e != nil {
			return e
		}
		o.source, o.release, o.sha = url, templateVersion, sum
	}
	return nil
}

func moduleInput(v string) error {
	if !validModule(v) {
		return invalid(moduleHint)
	}
	return nil
}
func addressInput(v string) error {
	if v == "" {
		return invalid("不含 API 时，后台或用户端需要已有 API 地址")
	}
	return validateOrigin(v)
}

// create 只在确认后执行发布。返回时按当前选择跳过无关步骤，保留已经填写的有效值。
func (m choiceMenu) create(c config, o options, p preferences, r *result) error {
	fmt.Fprintln(m.out, "创建项目 · 菜单按 b 返回、q 取消，文本输入 :back 返回、:q 取消")
	explicitAPI := o.apiURL
	prefix := p["modulePrefix"]
	if prefix == "" {
		prefix = "example.com"
	}
	const (
		src = iota
		identity
		name
		apps
		module
		address
		platform
		git
		deploy
		review
	)
	enabled := func(i int) bool {
		switch i {
		case module:
			return has(c, "api")
		case address:
			return !has(c, "api") && (has(c, "admin") || userLogin(c))
		case platform:
			return has(c, "mobile")
		case deploy:
			return supportsDocker(c)
		}
		return true
	}
	for i := src; ; {
		var err error
		switch i {
		case src:
			err = m.source(&o, c)
		case identity:
			old := c.Project.ID
			c.Project.ID, err = m.input("项目 ID（小写字母开头，最长 63 位）", old, func(v string) error {
				if !validID(v) {
					return invalid(idHint)
				}
				return unused(v)
			})
			if err == nil && old != c.Project.ID {
				if c.Project.Name == old {
					c.Project.Name = c.Project.ID
				}
				if c.Project.Module == prefix+"/"+old {
					c.Project.Module = ""
				}
			}
		case name:
			if c.Project.Name == "" {
				c.Project.Name = c.Project.ID
			}
			c.Project.Name, err = m.input("显示名称", c.Project.Name, func(v string) error {
				if !validName(v) {
					return invalid(nameHint)
				}
				return nil
			})
		case apps:
			var selected []string
			selected, err = m.choose("应用和功能", targets, c.Targets, true)
			if err == nil {
				c.Targets = selected
				if problem := validateFeatures(c); problem != nil {
					m.warn(problem)
					continue
				}
				if has(c, "desktop") && !desktopName(c.Project.Name) {
					m.warn(invalid("名称不适合桌面应用，请修改"))
					i = name
					continue
				}
			}
		case module:
			if c.Project.Module == "" {
				c.Project.Module = prefix + "/" + c.Project.ID
			}
			c.Project.Module, err = m.input("Go 模块前缀（自动追加模块目录名）", c.Project.Module, moduleInput)
		case address:
			o.apiURL, err = m.input("已有 API 源地址", o.apiURL, addressInput)
		case platform:
			if o.platforms == "" {
				o.platforms = presetPlatforms(o.preset)
			}
			var ps []string
			ps, err = m.choose("移动平台", platforms, strings.Split(o.platforms, ","), true)
			if err == nil {
				o.platforms = strings.Join(ps, ",")
			}
		case git:
			var mode string
			mode, err = m.one("Git 布局", []string{"mono", "separate", "none"}, c.Git)
			if err == nil {
				c.Git = mode
			}
		case deploy:
			def := c.Deploy
			if def == "" {
				def = p["deploy"]
			}
			if def == "" {
				def = "docker"
			}
			var mode string
			mode, err = m.one("部署配置", []string{"docker", "none"}, def)
			if err == nil {
				c.Deploy = mode
			}
		case review:
			// 草稿可能保留来自上一次选择的值，不把已取消的端写入生成项目。
			plan, opts := c, o
			if !has(plan, "mobile") {
				opts.platforms = ""
			}
			if !has(plan, "api") && !agentSource(plan) {
				plan.Project.Module = ""
			}
			if !enabled(address) {
				opts.apiURL = explicitAPI
			}
			if !supportsDocker(plan) {
				plan.Deploy = ""
			}
			err = finishProject("create", plan, opts, r, m)
			if !errors.Is(err, errBack) {
				return err
			}
		}
		if errors.Is(err, errBack) {
			if i == src {
				m.warn(invalid("已经是第一步"))
				continue
			}
			i--
			for !enabled(i) {
				i--
			}
		} else if err != nil {
			return err
		} else {
			i++
			for !enabled(i) {
				i++
			}
		}
	}
}

// confirm 默认展示项目摘要，只有明确请求才展开文件清单，不在确认前写入业务项目。
func (m choiceMenu) confirm(c config, paths []string, action string) error {
	var apps, features []string
	for _, t := range c.Targets {
		if directories[t] != "" {
			apps = append(apps, t)
		} else {
			features = append(features, t)
		}
	}
	mode := "none"
	if supportsDocker(c) && c.Deploy != "none" {
		mode = "docker"
	}
	fmt.Fprintf(m.out, "\n%s项目  %s（%s）\n", action, c.Project.Name, c.Project.ID)
	if action == "创建" {
		fmt.Fprintln(m.out, "目录      ./"+c.Project.ID)
	}
	for _, line := range [][2]string{{"应用", strings.Join(apps, ", ")}, {"功能", strings.Join(features, ", ")}, {"平台", strings.Join(c.Platforms, ", ")}, {"模块", c.Project.Module}, {"服务", c.APIURL}} {
		if line[1] != "" {
			fmt.Fprintf(m.out, "%s      %s\n", line[0], line[1])
		}
	}
	fmt.Fprintf(m.out, "Git       %s\n部署      %s\n版本      CLI %s · 模板 %s\n变更      %d 个文件\n", c.Git, mode, version, c.Template.Version, len(paths))
	for {
		key, err := m.one("请选择操作", []string{"confirm", "edit", "files", "cancel"}, "confirm")
		if err != nil {
			return err
		}
		switch key {
		case "confirm":
			return nil
		case "edit":
			return errBack
		case "files":
			for _, path := range paths {
				fmt.Fprintln(m.out, path)
			}
		default:
			return invalid("已取消操作")
		}
	}
}

// nextSteps 只列出已选端实际能运行的命令，多平台开发时限定一个目标。
func nextSteps(c config, installed bool, services string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "已创建 %s，下一步\n  cd %s\n", c.Project.Name, c.Project.ID)
	if !installed && !(has(c, "api") && services == "later") {
		b.WriteString("  ddstarter setup --mode deps --yes\n")
	}
	if has(c, "api") && services == "later" {
		b.WriteString("  ddstarter setup\n")
	}
	if services == "manual" {
		b.WriteString("  # 填写 api_go/config/config.yml，运行 ddstarter setup --mode manual --skip-deps --yes 验证，确认空库后执行 ddstarter setup --init-db --skip-deps --yes\n")
	}
	b.WriteString("  ddstarter start")
	if len(c.Platforms) > 1 {
		b.WriteString(" --platforms " + c.Platforms[0])
	}
	return b.String()
}
