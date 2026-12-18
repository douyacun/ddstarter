package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// bundle 记录项目镜像及部署文件的同一版本。运行密钥始终留在部署主机。
type bundle struct {
	Project    string
	Version    string
	Revision   string              // 无 Git 的本地演练允许为空。
	Images     map[string]string   // 服务名对应本机镜像 ID 或仓库摘要引用。
	BaseImages map[string][]string // Dockerfile 中固定摘要的基础镜像。
	Platforms  map[string][]string // 本地构建为实际架构，推送为已核实的 Linux 平台。
	Database   string              // 服务依赖的最低数据库版本，纯网站为空。
	Files      map[string]string   // 以发布目录为基准的相对路径及 SHA-256。
}

// configuredDir 允许发布机使用独立于检出目录的持久存储。
func configuredDir(key, fallback string) string {
	if s := os.Getenv(key); s != "" {
		return s
	}
	return fallback
}

// releasePath 分开保存本地与远端版本，禁止同名标签跨环境混用。
func releasePath(project, tag string, local bool) string {
	kind := "acr"
	if local {
		kind = "local"
	}
	return filepath.Join(configuredDir("DDSTARTER_RELEASE_DIR", "deploy/releases"), project, kind, tag)
}

// bundleFile 限制快照范围。禁止复制本机环境、历史发布目录和引擎数据。
func bundleFile(p string) bool {
	agent, _ := path.Match("agent_go/agents/*.yaml", p)
	skill, _ := path.Match("agent_go/skills/*/SKILL.md", p)
	legacy, _ := path.Match("agent/skills/*.md", p)
	return p == "agent_go/config/config.yaml" || agent || skill || p == "agent/config.yaml" || legacy ||
		strings.HasPrefix(p, "deploy/nginx/") && strings.HasSuffix(p, ".conf") ||
		strings.HasPrefix(p, "deploy/compose") && strings.HasSuffix(p, ".yml") && strings.Count(p, "/") == 1
}

// saveBundle 只打包已支持的编排文件和项目技能，临时目录与最终目录同盘以便原子发布。
func saveBundle(tmp, dest string, m bundle) error {
	m.Files = map[string]string{}
	files := strings.Fields(manifest)
	// 业务项目会增加自己的技能，不能只复制模板创建时已有的文件。
	for _, dir := range []string{"agent_go/config", "agent_go/agents", "agent_go/skills", "agent"} {
		err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			p := filepath.ToSlash(path)
			if d.Type()&os.ModeSymlink != 0 {
				return invalid("助手配置不允许符号链接 " + p)
			}
			if !d.IsDir() && bundleFile(p) && !slices.Contains(files, p) {
				files = append(files, p)
			}
			return nil
		})
		if err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	for _, p := range files {
		if !bundleFile(p) {
			continue
		}
		b, e := read(".", p)
		if os.IsNotExist(e) {
			continue
		}
		if e != nil {
			return e
		}
		path := filepath.Join(tmp, p)
		if e = os.MkdirAll(filepath.Dir(path), 0755); e != nil {
			return e
		}
		if e = exclusive(path, b); e != nil {
			return e
		}
		m.Files[p] = checksum(b)
	}
	if m.Files["deploy/compose.yml"] == "" {
		return invalid("缺少部署入口")
	}
	if e := exclusive(filepath.Join(tmp, "release.json"), encode(m)); e != nil {
		return e
	}
	if e := unused(dest); e != nil {
		return e
	}
	return os.Rename(tmp, dest)
}

// loadBundle 在每次切换前复核归属和配置摘要，不依赖上个工作目录的文件。
func loadBundle(dir, project, tag string, local bool) (bundle, error) {
	var m bundle
	data, e := read(dir, "release.json")
	if e != nil {
		return m, e
	}
	if json.Unmarshal(data, &m) != nil || m.Project != project || m.Version != tag || m.Files["deploy/compose.yml"] == "" || len(m.Images) == 0 {
		return m, invalid("发布清单身份不匹配")
	}
	// Agent 以整个目录挂载。清单以外的文件也会改变运行行为，必须拒绝。
	if err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		name, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		if !d.Type().IsRegular() || (name != "release.json" && m.Files[filepath.ToSlash(name)] == "") {
			return conflict("发布目录包含未登记文件 " + name)
		}
		return nil
	}); err != nil {
		return m, err
	}
	for p, hash := range m.Files {
		b, e := read(dir, p)
		if e != nil || !bundleFile(p) || checksum(b) != hash {
			return m, conflict("发布快照发生变化 " + p)
		}
	}
	for svc, ref := range m.Images {
		if !slices.Contains([]string{"api", "admin", "web", "agent"}, svc) {
			return m, invalid("未知镜像目标")
		}
		if local && imageHash.MatchString(ref) {
			continue
		}
		origin, sum, ok := strings.Cut(ref, "@")
		prefix, found := strings.CutSuffix(origin, "/"+project+"-"+svc)
		if local || !ok || !found || !registryName.MatchString(prefix) || !imageHash.MatchString(sum) {
			return m, invalid("镜像与项目或环境不匹配")
		}
	}
	return m, nil
}

// environment 描述单个部署环境，主机验收脚本与运行配置不进入版本目录。
type environment struct {
	project string
	name    string
	file    string
	hook    string
	state   string
	local   bool
}

// runtimeEnv 使用绝对路径传递环境文件，避免切换工作目录后读取其他环境。
func runtimeEnv(project, name string) (environment, error) {
	root, e := filepath.Abs(configuredDir("DDSTARTER_ENV_DIR", "deploy"))
	if e != nil {
		return environment{}, e
	}
	f := name + ".env"
	if name == "local" {
		f = ".env"
	}
	state := filepath.Join(configuredDir("DDSTARTER_STATE_DIR", "deploy/state"), project, name)
	return environment{project, name, filepath.Join(root, f), filepath.Join(root, name+".check"), state, name == "local" || strings.HasPrefix(name, "local-")}, nil
}

// command 不允许当前终端的 Compose 选择、镜像变量覆盖指定发布。构建与运行阶段不互相传递登录数据。
func (env environment) command(dir string, m bundle, program string, args ...string) *exec.Cmd {
	p := exec.Command(program, args...)
	p.Dir = dir
	for _, kv := range os.Environ() {
		key, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(key, "COMPOSE_") || strings.HasSuffix(key, "_IMAGE") {
			continue
		}
		p.Env = append(p.Env, kv)
	}
	for service, image := range m.Images {
		p.Env = append(p.Env, strings.ToUpper(service)+"_IMAGE="+image)
	}
	return p
}

// layout 仅在内存解析服务和镜像，不输出 Compose 展开后的数据库密码等配置。
func (env environment) layout(dir string, m bundle) ([]string, error) {
	p := env.command(dir, m, "docker", "compose", "--env-file", env.file, "config", "--format", "json")
	b, e := p.Output()
	if e != nil {
		return nil, invalid("Compose 解析失败，请核对所选环境和必填变量")
	}
	var cfg struct {
		Name     string
		Services map[string]struct{ Image string }
	}
	if json.Unmarshal(b, &cfg) != nil || cfg.Name == "" || len(cfg.Services) == 0 {
		return nil, invalid("Compose 服务集合为空")
	}
	for k, v := range m.Images {
		if cfg.Services[k].Image != v {
			return nil, invalid("编排缺少对应镜像 " + k)
		}
	}
	var names []string
	for k, s := range cfg.Services {
		if m.Version != "" && env.local && m.Images[k] == "" && slices.Contains([]string{"api", "admin", "web"}, k) {
			return nil, invalid("本地版本缺少镜像 " + k)
		}
		if m.Version != "" && !env.local {
			if slices.Contains([]string{"mysql", "redis", "agent-db"}, k) {
				return nil, invalid("发布环境必须独立管理数据库和缓存")
			}
			_, hash, ok := strings.Cut(s.Image, "@")
			if !ok || !imageHash.MatchString(hash) {
				return nil, invalid("发布镜像未固定摘要 " + k)
			}
		}
		names = append(names, k)
	}
	slices.Sort(names)
	return names, nil
}

// run 直接执行 Compose 参数并将日志保留在标准错误，避免混入 JSON 结果。
func (env environment) run(dir string, m bundle, args ...string) error {
	p := env.command(dir, m, "docker", append([]string{"compose", "--env-file", env.file}, args...)...)
	p.Stdout = os.Stderr
	p.Stderr = os.Stderr
	return p.Run()
}

// apply 复用单机发布脚本。环境探测脚本由目标主机预置，仓库不能替换人工审核后的验收条件。
func (env environment) apply(tag string, rollback bool) error {
	root := releasePath(env.project, tag, env.local)
	m, e := loadBundle(root, env.project, tag, env.local)
	if e != nil {
		return e
	}
	dir := filepath.Join(root, "deploy")
	if _, e = env.layout(dir, m); e != nil {
		return e
	}
	script, e := filepath.Abs("deploy/scripts/release.sh")
	if e != nil {
		return e
	}
	action := "deploy"
	if rollback {
		action = "rollback"
	}
	if env.local {
		action = "local"
	}
	for _, op := range []string{action, "check"} {
		p := env.command(dir, m, "sh", script, op, env.file)
		p.Env = append(p.Env, "DDSTARTER_BUNDLE=1")
		p.Stdout = os.Stderr
		p.Stderr = os.Stderr
		if e = p.Run(); e != nil {
			return fmt.Errorf("%s 阶段失败 %w", op, e)
		}
	}
	if _, e = os.Stat(env.hook); env.local && os.IsNotExist(e) {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	probe := exec.CommandContext(ctx, "sh", env.hook, tag, env.name)
	probe.WaitDelay = 3 * time.Second
	if probe.Run() != nil {
		return errors.New("环境验收未通过 " + env.name)
	}
	return nil
}

// switchRelease 以环境锁串行切换。验收通过才提交版本指针，失败回退也必须通过同一检查。
func switchRelease(state, tag string, preflight func(string) error, apply func(string, bool) error, rollback bool) error {
	if e := os.MkdirAll(state, 0700); e != nil {
		return e
	}
	lock := filepath.Join(state, "lock")
	if os.Mkdir(lock, 0700) != nil {
		return conflict("环境正在发布或存在待核实的中断 " + lock)
	}
	defer os.Remove(lock)
	file := filepath.Join(state, "current")
	b, e := os.ReadFile(file)
	if e != nil && !os.IsNotExist(e) {
		return e
	}
	old := strings.TrimSpace(string(b))
	if e == nil && !releaseName.MatchString(old) {
		return invalid("上一版本无效")
	}
	// 上次成功版本已被清理或损坏时，不能在失去恢复能力的情况下替换现有容器。
	if old != "" && old != tag {
		if err := preflight(old); err != nil {
			return fmt.Errorf("上一版本不可用于回退 %w", err)
		}
	}
	tmp := filepath.Join(lock, "next")
	defer os.Remove(tmp)
	if e = exclusive(tmp, []byte(tag+"\n")); e != nil {
		return e
	}
	e = apply(tag, rollback)
	if e == nil {
		e = os.Rename(tmp, file)
	}
	if e == nil {
		return nil
	}
	if old == "" || old == tag {
		return fmt.Errorf("没有其他已验收版本可回退，需核对运行状态 %w", e)
	}
	if back := apply(old, true); back != nil {
		return fmt.Errorf("发布失败 %w，回退 %s 也失败 %v", e, old, back)
	}
	return fmt.Errorf("发布失败，已恢复并复验 %s %w", old, e)
}

// operate 从目标环境恢复版本信息，预览只检查配置，版本切换通过环境锁完成。
func operate(c config, o containerOptions, r *result) error {
	env, e := runtimeEnv(c.Project.ID, o.env)
	if e != nil {
		return e
	}
	dir := "deploy"
	var m bundle
	if o.cmd == "status" {
		b, err := os.ReadFile(filepath.Join(env.state, "current"))
		if err == nil {
			o.tag = strings.TrimSpace(string(b))
			if !releaseName.MatchString(o.tag) {
				return invalid("版本记录损坏")
			}
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	if o.tag != "" {
		root := releasePath(c.Project.ID, o.tag, env.local)
		m, e = loadBundle(root, c.Project.ID, o.tag, env.local)
		if e != nil {
			return e
		}
		if want := os.Getenv("DDSTARTER_EXPECT_REVISION"); o.cmd == "deploy" && want != "" && want != m.Revision {
			return invalid("发布清单与流水线提交不一致")
		}
		dir = filepath.Join(root, "deploy")
	}
	names, e := env.layout(dir, m)
	if e != nil {
		return e
	}
	r.Message = strings.TrimSpace(o.cmd + " " + o.env + " " + o.tag)
	if strings.HasPrefix(o.cmd, "infra ") {
		if !env.local {
			return invalid("infra 只管理本地数据服务")
		}
		data := []string{}
		for _, n := range names {
			if slices.Contains([]string{"mysql", "redis", "agent-db"}, n) {
				data = append(data, n)
			}
		}
		if len(data) == 0 {
			return invalid("当前环境没有本地数据服务")
		}
		r.Changes = data
		if o.dry {
			return nil
		}
		args := []string{"up", "-d", "--wait", "--wait-timeout", "120"}
		if o.cmd == "infra down" {
			args = []string{"stop"}
		}
		return env.run(dir, m, append(args, data...)...)
	}
	if info, err := os.Stat(env.hook); o.cmd != "status" && !env.local && (err != nil || !info.Mode().IsRegular()) {
		return invalid("缺少目标环境验收脚本 " + env.hook)
	}
	r.Changes = names
	if o.dry {
		return nil
	}
	if o.cmd == "status" {
		p := env.command(dir, m, "docker", "compose", "--env-file", env.file, "ps", "--all", "--format", "{{.Service}} {{.State}} {{.Health}} {{.Image}}")
		b, err := p.Output()
		if err != nil {
			return err
		}
		r.Changes = strings.Split(strings.TrimSpace(string(b)), "\n")
		if len(b) == 0 {
			r.Message += " · 无运行容器"
		} else {
			r.Message += "\n" + strings.TrimSpace(string(b))
		}
		return nil
	}
	preflight := func(old string) error {
		root := releasePath(env.project, old, env.local)
		previous, err := loadBundle(root, env.project, old, env.local)
		if err != nil {
			return err
		}
		_, err = env.layout(filepath.Join(root, "deploy"), previous)
		return err
	}
	return switchRelease(env.state, o.tag, preflight, env.apply, o.cmd == "rollback")
}
