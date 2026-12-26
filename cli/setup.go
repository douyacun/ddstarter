package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

const localEnv = "deploy/.env"
const localAPI = "api_go/config/config.yml"

type setupOptions struct {
	mode                             string
	initialAdminPassword             string
	infra, initDB, skip, reconfigure bool
}

// describe 保留机器可读的声明，避免脚本解析终端文案。
func (r *result) describe(c config) {
	r.Project = &c
	r.CLI = version
	r.Message = projectInfo(c)
}

// projectInfo 仅展示声明中的非敏感元数据，无需读取运行配置或访问模板仓库。
func projectInfo(c config) string {
	deploy := c.Deploy
	if deploy == "" {
		deploy = "none"
		if supportsDocker(c) {
			deploy = "docker"
		}
	}
	msg := fmt.Sprintf("%s (%s) · CLI %s · schema %d\n模板 %s · %s\n目标 %s · Git %s · 部署 %s", c.Project.Name, c.Project.ID, version, c.Schema, c.Template.Version, c.Template.Digest, strings.Join(c.Targets, ","), c.Git, deploy)
	if c.Project.Module != "" {
		msg += "\nGo 模块 " + c.Project.Module
	}
	if len(c.Platforms) > 0 {
		msg += "\n移动平台 " + strings.Join(c.Platforms, ",")
	}
	return msg
}

// toolReport 限时探测版本。缺少本地工具只影响相应开发步骤，保留模板结构检查的退出语义。
func toolReport(apps []string, git, docker bool) string {
	var tools []string
	if git {
		tools = append(tools, "git")
	}
	if slices.Contains(apps, "api") || slices.Contains(apps, "agent") {
		tools = append(tools, "go")
	}
	if slices.ContainsFunc(apps, func(t string) bool { return t != "api" && directories[t] != "" }) {
		tools = append(tools, "node", "pnpm")
	}
	if slices.Contains(apps, "desktop") {
		tools = append(tools, "cargo", "rustc")
	}
	if docker {
		tools = append(tools, "docker compose")
	}
	var msg string
	for _, name := range tools {
		args := strings.Fields(name + " --version")
		if name == "go" || name == "docker compose" {
			args[len(args)-1] = "version"
		}
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		p := exec.CommandContext(ctx, args[0], args[1:]...)
		p.Env = append(os.Environ(), "COREPACK_ENABLE_NETWORK=0", "GOTOOLCHAIN=local")
		out, err := p.Output()
		cancel()
		if err != nil {
			msg += "\n构建工具未找到或版本检查失败 " + name
			continue
		}
		line, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
		msg += "\n已找到 " + name + " · " + line
	}
	return msg
}

// projectDoctor 从本地声明推导所需工具，私有配置只检查存在性，不读取内容。
func projectDoctor(o options, r *result) error {
	c, e := load(declaration)
	if e != nil {
		return e
	}
	if e = c.validate(); e != nil {
		return e
	}
	apps, e := applications(c, o.targets)
	if e != nil {
		return e
	}
	if e = check(".", c); e != nil {
		return e
	}
	docker := supportsDocker(c) && c.Deploy != "none"
	if o.platforms != "" {
		if !slices.Contains(apps, "mobile") {
			return invalid("--platforms 需要选择 mobile")
		}
		for _, platform := range strings.Split(o.platforms, ",") {
			if !slices.Contains(c.Platforms, platform) {
				return invalid("项目未启用移动平台 " + platform)
			}
		}
	}
	r.describe(c)
	r.Message += toolReport(apps, c.Git != "none", docker)
	for _, app := range apps {
		dir := appDir(c, app)
		if app == "agent" {
			r.Message += "\nAgent 需要 Go 1.26.10 或更高版本"
			continue
		}
		if app == "api" {
			r.Message += "\nAPI 需要 Go 1.24.2 或更高版本"
			if _, err := os.Stat(localAPI); os.IsNotExist(err) {
				if _, err = os.Stat("api_go/config.yml"); os.IsNotExist(err) {
					r.Message += "\n未找到 API 私有配置，请核对环境变量"
					if docker {
						r.Message += "或运行 ddstarter setup"
					}
				}
			}
			if docker {
				if _, err := os.Stat(localEnv); os.IsNotExist(err) {
					r.Message += "\n未找到 deploy/.env"
				}
			}
			continue
		}
		if info, err := os.Stat(dir + "/node_modules"); err != nil || !info.IsDir() {
			r.Message += "\n缺少依赖，运行 ddstarter setup --targets " + app + " --yes"
		}
	}
	return nil
}

// localConfigs 只接受模板的简单赋值，避免执行用户的 shell 表达式。已有私有文件永不重写。
func localConfigs(c config, initDB bool) (files, error) {
	return dockerConfigs(c, initDB, map[string]string{})
}

func dockerConfigs(c config, initDB bool, values map[string]string) (files, error) {
	pending := files{}
	if _, e := read(".", "deploy/compose.dev.yml"); e != nil {
		return nil, e
	}
	data, e := read(".", localEnv)
	fresh := os.IsNotExist(e)
	if fresh {
		data, e = read(".", "deploy/.env.example")
	}
	if e != nil {
		return nil, e
	}
	lines := strings.Split(string(data), "\n")
	for i, line := range lines {
		k, v, ok := strings.Cut(line, "=")
		if !ok || strings.HasPrefix(line, "#") {
			continue
		}
		if _, dup := values[k]; dup {
			return nil, invalid("部署配置中存在重复键")
		}
		switch k {
		case "MYSQL_LOCAL_PORT", "REDIS_LOCAL_PORT":
			// 同时保留两个监听，避免本次探测重复分配。已有配置沿用原端口。
			if fresh {
				ln, err := localListener(v)
				if err != nil {
					return nil, err
				}
				defer ln.Close()
				v = strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)
				lines[i] = k + "=" + v
			}
		case "MYSQL_PASSWORD", "MYSQL_ROOT_PASSWORD", "REDIS_PASSWORD", "DDSTARTER_MIDDLEWARE_JWT_KEY", "DDSTARTER_AGENT_KEY", "AGENT_DB_PASSWORD", "AGENT_DB_ROOT_PASSWORD":
			if fresh && v == "" {
				v = rand.Text() + rand.Text()
				lines[i] = k + "=" + v
			}
		}
		values[k] = v
	}
	if fresh {
		pending[localEnv] = []byte(strings.Join(lines, "\n"))
	}
	if values["COMPOSE_PROJECT_NAME"] != c.Project.ID || values["MYSQL_DATABASE"] != c.Project.ID {
		return nil, conflict("本地 Compose 项目名和库名须与项目 ID 一致，请核对 deploy/.env")
	}
	for _, k := range []string{"MYSQL_LOCAL_PORT", "REDIS_LOCAL_PORT"} {
		port, err := strconv.ParseUint(values[k], 10, 16)
		if err != nil || port == 0 {
			return nil, invalid("无效本地端口 " + k)
		}
	}
	for _, k := range []string{"MYSQL_USER", "MYSQL_PASSWORD", "MYSQL_ROOT_PASSWORD", "REDIS_PASSWORD", "DDSTARTER_MIDDLEWARE_JWT_KEY"} {
		v := values[k]
		if v == "" || strings.Trim(v, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_-") != "" {
			return nil, invalid("本地自动配置仅支持非空字母数字、下划线和连字符，请检查 " + k)
		}
	}
	if len(values["DDSTARTER_MIDDLEWARE_JWT_KEY"]) < 32 {
		return nil, invalid("JWT 密钥不足 32 字节")
	}
	return renderAPI(c, pending, values, initDB)
}

// renderAPI 共享服务和独立容器使用相同的配置模板和覆盖检查。
func renderAPI(c config, pending files, values map[string]string, initDB bool) (files, error) {
	// 兼容旧版备用路径，不能用新建的优先路径遮蔽用户原有设置。
	existing, err := read(".", localAPI)
	if os.IsNotExist(err) {
		existing, err = read(".", "api_go/config.yml")
	}
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	if err == nil && !initDB {
		return pending, nil
	}
	sample, e := read(".", "api_go/config/config.example.yml")
	if e != nil {
		return nil, e
	}
	text := string(sample)
	// 联动建库必须指向项目专属的本机端口，不能把用户改过的样例当作可信连接。
	if !strings.Contains(text, "mysql:\n  host: 127.0.0.1\n") || !strings.Contains(text, "  db_name: "+strconv.Quote(c.Project.ID)+"\n") || strings.Count(text, "  db_name:") != 1 || strings.Count(text, "  host:") != 1 {
		return nil, conflict("请核对 API 示例中的本机地址与库名")
	}
	for _, pair := range [][2]string{
		{"  db_name: " + strconv.Quote(c.Project.ID) + "\n", "  db_name: " + strconv.Quote(values["MYSQL_DATABASE"]) + "\n"},
		{"  port: 3306\n", "  port: " + values["MYSQL_LOCAL_PORT"] + "\n"},
		{"  user: root\n  password: \"\"", "  user: " + strconv.Quote(values["MYSQL_USER"]) + "\n  password: " + strconv.Quote(values["MYSQL_PASSWORD"])},
		{"  port: 6379\n  password: \"\"", "  port: " + values["REDIS_LOCAL_PORT"] + "\n  password: " + strconv.Quote(values["REDIS_PASSWORD"])},
		{"    key: \"\"", "    key: " + strconv.Quote(values["DDSTARTER_MIDDLEWARE_JWT_KEY"])},
	} {
		if strings.Count(text, pair[0]) != 1 {
			return nil, conflict("API 示例配置已变化，请手动配置")
		}
		text = strings.Replace(text, pair[0], pair[1], 1)
	}
	if err == nil {
		if string(existing) != text {
			return nil, conflict("已有 API 配置与本地服务不一致，请核对连接后单独执行 --init-db")
		}
	} else {
		pending[localAPI] = []byte(text)
	}
	return pending, nil
}

// privateFile 以私有权限独占创建，避免预览后其他进程创建的配置被覆盖。
func privateFile(path string, data []byte) error {
	f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return e
	}
	_, e = f.Write(data)
	closeErr := f.Close()
	if e == nil {
		e = closeErr
	}
	if e != nil {
		os.Remove(path)
	}
	return e
}

// dependencyJobs 创建和补装依赖共用同一套锁文件策略。
func dependencyJobs(c config, apps []string) []task {
	var jobs []task

	for _, t := range apps {
		dir := appDir(c, t)
		if t == "api" || t == "agent" {
			jobs = append(jobs, task{t, dir, strings.Fields("go mod download")}, task{t, dir, strings.Fields("go mod verify")})
			continue
		}
		jobs = append(jobs, task{t, dir, strings.Fields("pnpm install --frozen-lockfile")})
		if t == "desktop" {
			// 仅恢复开发机目标，避免本机初始化额外下载其他平台的原生依赖。
			jobs = append(jobs, task{t, dir + "/src-tauri", strings.Fields("cargo fetch --locked --target host-tuple")})
		}
	}
	return jobs
}

// execute 先完成计划和工具检查，确认后才安装依赖、配置服务和初始化空库。
func (s setupOptions) execute(c config, o options, r *result) error {
	if o.langfuse != "" && (s.reconfigure || s.mode == "deps" || s.infra || s.initDB || (o.targets != "" && !slices.Contains(strings.Split(o.targets, ","), "agent"))) {
		return invalid("--langfuse 请单独使用，或配合包含 agent 的 shared、docker、manual 模式")
	}
	if s.reconfigure {
		return s.switchServices(c, o, r)
	}
	apps, e := applications(c, o.targets)
	if e != nil {
		return e
	}
	onlyTrace := o.langfuse != "" && s.mode == ""
	if !onlyTrace {
		if e = s.selectMode(c, o, slices.Contains(apps, "api")); e != nil {
			return e
		}
	} else if !o.dry && !o.yes && !o.interactive() {
		return invalid("请先 --dry-run 预览或传 --yes 执行")
	}
	prompt := o.interactive() && !o.dry && s.mode != "" && s.mode != "deps" && slices.Contains(apps, "agent")
	trace, e := planLangfuse(c, o.langfuse, choiceMenu{bufio.NewReader(os.Stdin), os.Stderr, true}, prompt, false)
	if e != nil {
		return e
	}
	if trace != nil {
		r.Changes = append(r.Changes, "创建 "+traceFile+" · 仅供本地 Agent 使用")
	}
	if onlyTrace {
		s.skip = true
	}
	var apiState, agentState sharedState
	if s.mode == "shared" && slices.Contains(apps, "api") {
		data, err := read(".", localAPI)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		apiState, e = inspectShared(sharedName(c), false, data)
		if e != nil {
			return e
		}
		if s.initDB && apiState == sharedReady {
			return conflict("目标数据库非空，已停止初始化")
		}
		s.initDB = apiState != sharedReady
		r.Changes = append(r.Changes, "业务库 "+sharedName(c)+" · "+string(apiState))
	}
	password := os.Getenv("DDSTARTER_ADMIN_PASSWORD")
	if password == "" {
		password = s.initialAdminPassword
	}
	generate := s.initDB && password == ""
	if s.initDB && !o.dry && (len(password) > 72 || !generate && strings.TrimSpace(password) == "") {
		return invalid("管理员密码不能为空白，最多 72 字节")
	}
	if generate {
		if os.Getenv("DDSTARTER_ENV") == "prod" {
			return invalid("生产环境请显式设置 DDSTARTER_ADMIN_PASSWORD")
		}
		if _, err := os.Lstat(adminFile); !os.IsNotExist(err) {
			return conflict("已有 .env.admin，请核对后通过 DDSTARTER_ADMIN_PASSWORD 指定口令")
		}
		r.Changes = append(r.Changes, "创建 "+adminFile+"（admin 初始密码）")
	}
	var jobs []task
	if !s.skip {
		jobs = dependencyJobs(c, apps)
	}
	pending := files{}
	configureShared := apiState != "" && !apiConfigured()
	if configureShared {
		if !s.initDB {
			r.Changes = append(r.Changes, "复用已有共享库，校验后台表并恢复连接，保留原管理员密码")
		}
		if _, err := renderAPI(c, files{}, map[string]string{"MYSQL_DATABASE": sharedName(c)}, true); err != nil {
			return err
		}
		r.Changes = append(r.Changes, "使用 "+infraRoot()+" · "+sharedName(c)+" · 创建 "+localAPI)
	}
	manualCheck := s.mode == "manual" && apiConfigured()
	if manualCheck {
		r.Changes = append(r.Changes, "使用 API 配置验证 MySQL 和 Redis 连接")
	}
	if s.mode == "manual" && !apiConfigured() {
		sample, err := read(".", "api_go/config/config.example.yml")
		if err != nil {
			return err
		}
		pending[localAPI] = sample
		r.Changes = append(r.Changes, "创建 "+localAPI+"，请填写 MySQL 和 Redis 连接")
	}
	if s.infra {
		if c.Deploy == "none" || os.Getenv("DDSTARTER_ENV_DIR") != "" {
			return invalid("--infra 仅支持项目内的 Docker 本地配置")
		}
		pending, e = localConfigs(c, s.initDB)
		if e != nil {
			return e
		}
		for _, path := range []string{localEnv, localAPI} {
			verb := "保留 "
			if pending[path] != nil {
				verb = "创建 "
			}
			r.Changes = append(r.Changes, verb+path)
		}
		jobs = append(jobs, task{"infra", "deploy", strings.Fields("docker compose --env-file .env -f compose.dev.yml up -d --no-recreate --wait --wait-timeout 120 mysql redis")})
	}
	initJob := task{"init", "api_go", strings.Fields("go run -mod=readonly . init_db")}
	if s.initDB {
		jobs = append(jobs, initJob)
	}
	for _, j := range jobs {
		r.Changes = append(r.Changes, j.dir+" · "+strings.Join(j.args, " "))
		if !o.dry {
			if _, e = exec.LookPath(j.args[0]); e != nil {
				return invalid("缺少工具 " + j.args[0])
			}
		}
	}
	withAgent := (s.mode == "docker" || s.mode == "shared" || s.infra && s.initDB) && agentSource(c) && slices.Contains(apps, "agent")
	if (!s.skip || s.initDB) && sharedProto() && len(protocolTargets(c, apps)) > 0 {
		r.Changes = append(r.Changes, "生成所选端的协议代码")
	}
	withAgent = withAgent && os.Getenv("AGENT_DSN") == ""
	if withAgent {
		if data, err := read(".", ".env.agent"); err == nil && s.mode == "shared" && bytes.Contains(data, []byte("AGENT_DSN=")) {
			agentState, e = inspectShared(sharedName(c)+"_agent", true, data)
			if e != nil {
				return e
			}
		} else if err == nil {
			// 保留已绑定的库，包括老版本独立容器，不能因重复 setup 切换助手历史。
			withAgent = false
			if !bytes.Contains(data, []byte("AGENT_DSN=")) {
				r.Changes = append(r.Changes, "保留已有 .env.agent 配置")
			}
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	if withAgent {
		if s.mode == "docker" && c.Project.ID == "assistant" {
			return invalid("业务库与助手库同名，请设置 AGENT_DSN")
		}
		if s.mode == "shared" && len(sharedName(c)) > 26 {
			return invalid("共享助手库需要项目标识不超过 26 位或指定 AGENT_DSN")
		}
		r.Changes = append(r.Changes, "助手与 API 共用 MySQL 实例，独立库和账号")
		if s.mode == "shared" {
			if agentState == "" {
				agentState, e = inspectShared(sharedName(c)+"_agent", true, nil)
				if e != nil {
					return e
				}
			}
			r.Changes = append(r.Changes, "助手库 "+sharedName(c)+"_agent · "+string(agentState))
		}
	}
	if o.dry {
		r.Status = "preview"
		r.Message = "仅预览，不安装依赖、不启动服务、不写库"
		return nil
	}
	if !o.yes {
		if e = confirmSetup(r.Changes); e != nil {
			return e
		}
	}
	for _, j := range jobs {
		if j.label == "init" {
			continue
		}
		if j.label == "infra" && pending[localEnv] != nil {
			if e = privateFile(localEnv, pending[localEnv]); e != nil {
				return e
			}
		}
		if e = runSetup(".", j, s.infra, ""); e != nil {
			return e
		}
	}
	if !s.skip || s.initDB {
		generateFor := apps
		if s.skip {
			generateFor = []string{"api"}
		}
		if e = ensureProto(".", protocolTargets(c, generateFor), false); e != nil {
			return e
		}
	}
	if apiState != "" && (configureShared || s.initDB) {
		pending, e = sharedConfigs(c, apiState)
		if e != nil {
			return e
		}
	}
	if b := pending[localAPI]; b != nil {
		if e = privateFile(localAPI, b); e != nil {
			return e
		}
	}
	r.Message = "初始化完成 · " + c.Project.ID
	if s.mode == "manual" && pending[localAPI] != nil {
		r.Message = "请填写 " + localAPI + "，运行 ddstarter setup --mode manual --skip-deps --yes 验证连接，确认空库再用 --init-db"
	}
	if manualCheck {
		if err := checkConnections(c); err != nil {
			return err
		}
		r.Message += " · MySQL 和 Redis 连接正常"
	}
	if s.initDB {
		if generate {
			password = rand.Text()
			if e = privateFile(adminFile, []byte("DDSTARTER_ADMIN_PASSWORD="+password+"\n")); e != nil {
				return e
			}
		}
		if e = runSetup(".", initJob, s.infra || s.mode == "shared", password); e != nil {
			if generate {
				os.Remove(adminFile)
			}
			return e
		}
	}
	if generate {
		r.initialPassword = password
		r.Message += "\n管理员 admin 初始密码已保存到 " + adminFile
	}
	if trace != nil {
		if e = privateFile(traceFile, trace); e != nil {
			return e
		}
		r.Message += " · Langfuse " + traceFile
	}
	if withAgent && !s.initDB && s.mode == "docker" {
		// 已创建的独立助手容器继续使用原来的卷。
		cmd := exec.Command("docker", "ps", "-aq", "--filter", "label=com.docker.compose.project="+c.Project.ID, "--filter", "label=com.docker.compose.service=agent-db")
		out, err := cmd.Output()
		if err != nil {
			return err
		}
		if len(bytes.TrimSpace(out)) > 0 {
			return nil
		}
	}
	if withAgent {
		if err := setupAgentDB(c, agentState); err != nil {
			return err
		}
	}

	return nil
}

// runSetup 仅向初始化子进程提供管理员口令。本地联动时隔离外部连接变量，避免误写其他数据库。
func runSetup(root string, j task, local bool, password string) error {
	p := exec.Command(j.args[0], j.args[1:]...)
	p.Dir = filepath.Join(root, j.dir)
	for _, kv := range os.Environ() {
		key, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(key, "LANGFUSE_") || key == "AGENT_DSN" || strings.HasPrefix(key, "AGENT_DB_") || key == "DDSTARTER_ADMIN_PASSWORD" || strings.EqualFold(key, "DEEPSEEK_API_KEY") || j.label != "init" && strings.HasPrefix(key, "DDSTARTER_") {
			continue
		}
		if local && (strings.HasPrefix(key, "DDSTARTER_MYSQL_") || strings.HasPrefix(key, "DDSTARTER_REDIS_") || strings.HasPrefix(key, "MYSQL_") || strings.HasPrefix(key, "REDIS_") || strings.HasPrefix(key, "COMPOSE_")) {
			continue
		}
		p.Env = append(p.Env, kv)
	}
	if j.dir == "api_go" || j.dir == "agent_go" {
		// go mod download 可能回填校验和，使用独立副本，避免修改项目锁。
		tmp, e := os.MkdirTemp("", "ddstarter-mod-*")
		if e != nil {
			return e
		}
		defer os.RemoveAll(tmp)
		mod := filepath.Join(tmp, "go.mod")
		for _, name := range []string{"go.mod", "go.sum"} {
			b, e := read(root, j.dir+"/"+name)
			if e != nil {
				return e
			}
			if e = os.WriteFile(filepath.Join(tmp, name), b, 0600); e != nil {
				return e
			}
		}
		p.Env = append(p.Env, "GOWORK=off", "GOFLAGS=")
		// 直接传递独立参数，兼容临时目录路径中包含空格。
		p.Args = slices.Insert(p.Args, 3, "-modfile="+mod)
	}
	if j.label == "init" {
		p.Env = append(p.Env, "DDSTARTER_ADMIN_PASSWORD="+password)
		out, err := p.CombinedOutput()
		if err != nil {
			if bytes.Contains(out, []byte("目标数据库非空")) {
				return conflict("目标数据库非空，已停止初始化")
			}
			return fmt.Errorf("init_db 失败，未清库。核对连接和已有表，确认空库后执行 ddstarter setup --init-db --skip-deps --yes")
		}
		return nil
	}
	p.Stdout = os.Stderr
	p.Stderr = os.Stderr
	if e := p.Run(); e != nil {
		return fmt.Errorf("%s 执行 %s 失败 %w", j.dir, j.args[0], e)
	}
	return nil
}

// localListener 仅在默认端口被占用时让系统选择可用回环端口。
func localListener(port string) (net.Listener, error) {
	n, err := strconv.ParseUint(port, 10, 16)
	if err != nil || n == 0 {
		return nil, invalid("本机端口无效")
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:"+port)
	if err != nil {
		return net.Listen("tcp4", "127.0.0.1:0")
	}
	return ln, nil
}
