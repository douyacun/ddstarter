package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"
)

type task struct {
	label, dir string
	args       []string
}
type tagged string

func (t tagged) Write(p []byte) (int, error) {
	_, e := fmt.Fprintf(os.Stderr, "[%s] %s", t, p)
	return len(p), e
}

// tasks 开发时避免多个 App 编译器同时写同一路径。正式构建按平台串行保存产物。
func tasks(cmd string, c config, o options) ([]task, error) {
	start := cmd == "start"
	if start {
		cmd = "dev"
	}
	chosen := c.Targets
	ps := c.Platforms
	if o.targets != "" {
		chosen = strings.Split(o.targets, ",")
	}
	if o.platforms != "" {
		if !slices.Contains(chosen, "mobile") {
			return nil, invalid("未选择移动端")
		}
		ps = strings.Split(o.platforms, ",")
	}
	var jobs []task
	for i, t := range chosen {
		if !has(c, t) || slices.Contains(chosen[:i], t) {
			return nil, invalid("无效目标 " + t)
		}
		dir := appDir(c, t)
		put := func(label, s string) { jobs = append(jobs, task{label, dir, strings.Fields(s)}) }
		switch t {
		case "api":
			if cmd == "dev" {
				put(t, "go run . server")
			} else {
				put(t, "go build -o bin/server .")
			}
		case "agent":
			if dir == "" {
				continue
			}
			if cmd == "dev" {
				// start 联启本地 API 和助手，dev 保留显式指定方式。
				if o.targets != "" || start && has(c, "api") {
					put(t, "go run .")
				}
			} else {
				put(t, "go build -o agent_go .")
			}
		case "admin", "web":
			put(t, "pnpm "+cmd)
		case "desktop":
			s := "pnpm exec tauri " + cmd
			if cmd == "build" && runtime.GOOS == "darwin" {
				s += " --bundles app"
			}
			put(t, s)
		case "mobile":
			if cmd == "dev" && len(ps) > 1 {
				return nil, invalid("开发时请用 --platforms 指定一个平台")
			}
			for j, p := range ps {
				if !slices.Contains(c.Platforms, p) || slices.Contains(ps[:j], p) {
					return nil, invalid("未选择或重复的平台 " + p)
				}
				if cmd == "dev" {
					platform := "app-" + p
					if p == "weixin" {
						platform = "mp-weixin"
					}
					put(t+"/"+p, "pnpm exec uni -p "+platform)
				} else {
					put(t+"/"+p, "pnpm build:"+p)
				}
			}
		}
	}
	if len(jobs) == 0 {
		return nil, invalid("没有可执行的端")
	}
	return jobs, nil
}

// prepareLocalAPI 仅初始化新项目。已有配置与本地容器一致时只恢复容器，其余连接由用户管理。
func prepareLocalAPI(c config, o options, r *result) error {
	if externalConnections() {
		return nil
	}
	o.yes = true
	o.targets = "api"
	s := setupOptions{skip: true}
	if apiConfigured() {
		if _, err := os.Stat(localEnv); err != nil {
			return nil
		}
		if _, err := localConfigs(c, true); err != nil {
			return nil
		}
		s.infra = true
	} else {
		if os.Getenv("DDSTARTER_INFRA_DIR") != "" {
			s.mode = "shared"
		} else if _, err := exec.LookPath("docker"); err == nil && c.Deploy != "none" {
			s.mode = "docker"
		} else {
			return invalid("未配置 API 连接，请先运行 ddstarter setup --mode manual --skip-deps --yes 并填写数据库配置")
		}
	}
	if err := s.execute(c, o, r); err != nil {
		return err
	}
	if !o.dry && !o.machine {
		fmt.Fprintln(os.Stderr, r.Message)
	}
	return nil
}

func processes(cmd string, o options, r *result) error {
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
	start := cmd == "start"
	if start && o.platforms == "" && len(c.Platforms) > 1 && (o.targets == "" || slices.Contains(strings.Split(o.targets, ","), "mobile")) {
		o.platforms = c.Platforms[0]
	}
	jobs, e := tasks(cmd, c, o)
	if e != nil {
		return e
	}
	if !o.dry {
		apps, err := applications(c, o.targets)
		if err != nil {
			return err
		}
		if err = ensureProto(".", protocolTargets(c, apps), true); err != nil {
			return err
		}
	}
	if start && slices.ContainsFunc(jobs, func(j task) bool { return j.label == "api" }) {
		if e = prepareLocalAPI(c, o, r); e != nil {
			return e
		}
	}
	var agent *localAgent
	if start && has(c, "api") && slices.ContainsFunc(jobs, func(j task) bool { return j.label == "agent" }) {
		env, err := prepareAgent(c, o.dry, r)
		if err != nil {
			return err
		}
		agent = &env
		if env.engine == nil {
			jobs = slices.DeleteFunc(jobs, func(j task) bool { return j.label == "agent" })
			if len(jobs) == 0 {
				return invalid("请先设置 DEEPSEEK_API_KEY")
			}
			if !o.dry && !o.machine {
				fmt.Fprintln(os.Stderr, r.Changes[len(r.Changes)-1])
			}
		}
	}
	for _, j := range jobs {
		r.Changes = append(r.Changes, j.label+" · "+strings.Join(j.args, " "))
	}
	if o.dry {
		r.Status = "preview"
		return nil
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if cmd == "dev" || start {
		err := superviseWithAgent(ctx, jobs, agent)
		if ctx.Err() != nil {
			r.Message = "已停止本次开发进程"
			return nil
		}
		return err
	}
	for i, j := range jobs {
		if e = supervise(ctx, []task{j}); e != nil {
			r.Changes[i] += " · 失败"
			return e
		}
		r.Changes[i] += " · 编译通过"
		if j.label == "desktop" {
			r.Changes[i] += "，本机打包通过"
		}
		if !o.machine {
			fmt.Println(r.Changes[i])
		}
	}
	r.Message = "构建完成，未执行发行签名或发布"
	return nil
}

// supervise 任一端退出或收到中断时只回收本次命令组。等待子进程收尾并限制管道等待时间。
func supervise(ctx context.Context, jobs []task) error {
	return superviseWithAgent(ctx, jobs, nil)
}

func superviseWithAgent(ctx context.Context, jobs []task, agent *localAgent) error {
	done := make(chan error, len(jobs))
	var started []*exec.Cmd
	defer func() {
		for _, p := range started {
			terminate(p, false)
		}
		timer := time.NewTimer(2 * time.Second)
		defer timer.Stop()
		for range started {
			select {
			case <-done:
			case <-timer.C:
				for _, p := range started {
					terminate(p, true)
				}
				<-done
			}
		}
	}()
	for _, j := range jobs {
		p := exec.Command(j.args[0], j.args[1:]...)
		p.Dir = j.dir
		if agent != nil || j.args[0] == "pnpm" {
			p.Env = localProcessEnv()
		}
		if agent != nil {
			switch j.label {
			case "api":
				p.Env = append(p.Env, agent.api...)
			case "agent":
				p.Env = append(p.Env, agent.engine...)
			}
		}
		if j.label == "api" && j.args[1] == "run" {
			if err := injectSharedRedis(p); err != nil {
				return err
			}
		}
		if j.label == "agent" && j.args[1] == "run" {
			if p.Env == nil {
				p.Env = os.Environ()
			}
			if os.Getenv("AGENT_CONFIG") == "" {
				p.Env = append(p.Env, "AGENT_CONFIG=config/config.yaml")
			}
			if os.Getenv("AGENT_FILES") == "" {
				p.Env = append(p.Env, "AGENT_FILES=files")
			}
		}
		p.Stderr = tagged(j.label)
		p.Stdout = p.Stderr
		p.WaitDelay = time.Second
		configureGroup(p)
		if e := p.Start(); e != nil {
			return fmt.Errorf("%s 启动失败 %w", j.label, e)
		}
		started = append(started, p)
		go func() {
			err := p.Wait()
			if err != nil {
				err = fmt.Errorf("%s 执行失败 %w", j.label, err)
			}
			done <- err
		}()
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case e := <-done:
		done <- nil
		return e
	}
}
