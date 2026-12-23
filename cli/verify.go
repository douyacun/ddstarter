package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
)

// verificationPlan 按已选应用生成串行检查计划。带源码的 Agent 使用独立 Go 模块。
func verificationPlan(c config, o options) ([]task, error) {
	selected, err := applications(c, o.targets)
	if err != nil {
		return nil, err
	}
	var jobs []task
	var protoTargets []string
	for _, t := range selected {
		dir := appDir(c, t)
		// 纯展示网站和离线端没有协议生成物，不能要求安装无关的生成器。
		// API 的生成计划已包含引擎，单独验证助手时才追加目标。
		checkAgent := t == "agent" && !slices.Contains(selected, "api")
		if checkAgent || t == "api" || t == "admin" || has(c, "member") && (t == "web" || t == "mobile") {
			protoTargets = append(protoTargets, t)
		}
		add := func(s string) { jobs = append(jobs, task{t, dir, strings.Fields(s)}) }
		switch t {
		case "api", "agent":
			add("go test -count=1 ./...")
			add("go vet ./...")
			add("go build ./...")
		case "admin":
			add("pnpm tsc")
			add("pnpm test --runInBand")
			add("pnpm build")
		case "web":
			add("pnpm build")
			add("pnpm check")
		case "mobile":
			add("pnpm check")
			builds, err := tasks("build", c, options{targets: t, platforms: o.platforms})
			if err != nil {
				return nil, err
			}
			jobs = append(jobs, builds...)
		case "desktop":
			add("pnpm build")
			jobs = append(jobs, task{t, dir + "/src-tauri", []string{"cargo", "test", "--locked"}})
		}
	}
	if o.platforms != "" && !slices.Contains(selected, "mobile") {
		return nil, invalid("--platforms 需要选择 mobile")
	}
	if len(protoTargets) == 0 && o.against != "" {
		return nil, invalid("--against 需要选择带协议的目标")
	}
	if len(protoTargets) > 0 {
		args := []string{"ddstarter", "gen", "proto"}
		if !sharedProto() {
			args = append(args, "--check")
		}
		args = append(args, "--targets", strings.Join(protoTargets, ","))
		if o.against != "" {
			args = append(args, "--against", o.against)
		}
		jobs = append([]task{{"proto", ".", args}}, jobs...)
	}
	return jobs, nil
}

// verify 复用 check、协议比对和构建进程管理。计划只给预览展示，正式运行仅记录已执行项。
// 子命令日志沿用标准错误，保证 stdout 可直接交给 JSON 消费者。
func verify(c config, o options, r *result) error {
	jobs, err := verificationPlan(c, o)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	r.Changes = []string{"项目结构检查通过"}

	for _, j := range jobs {
		label := j.dir + " · " + strings.Join(j.args, " ")
		if o.dry {
			r.Changes = append(r.Changes, label)
			continue
		}
		if j.label == "agent" && j.args[1] == "test" && os.Getenv("AGENT_TEST_DSN") == "" {
			r.MissingIntegration = append(r.MissingIntegration, "AGENT_TEST_DSN")
		}
		if j.label == "api" && j.args[1] == "test" {
			r.recordIntegration()
		}
		if j.label == "proto" {
			// 使用正在运行的 CLI，避免 PATH 中安装的旧版本改变协议检查范围。
			exe, e := os.Executable()
			if e != nil {
				return e
			}
			j.args[0] = exe
		}
		if err = supervise(ctx, []task{j}); err != nil {
			r.Changes = append(r.Changes, label+" · 失败")
			return fmt.Errorf("验证失败 %s %w", label, err)
		}
		r.Changes = append(r.Changes, label+" · 通过")
	}
	r.Message = "已执行的检查通过"
	if o.dry {
		r.Status = "preview"
		r.Message = "仅预览，未执行协议、测试和构建命令"
	}
	if len(r.MissingIntegration) > 0 {
		r.Message += "，集成验证不完整，未配置 " + strings.Join(r.MissingIntegration, "、")
	}
	return nil
}

// recordIntegration 在执行 API 测试前保存缺项，后续命令失败时仍能报告实际覆盖范围。
func (r *result) recordIntegration() {
	for _, key := range []string{"DDSTARTER_INIT_TEST_DSN", "DDSTARTER_TEST_REDIS_PORT", "PRIME_ROLE_TEST_DSN"} {
		if os.Getenv(key) == "" {
			r.MissingIntegration = append(r.MissingIntegration, key)
		}
	}
}
