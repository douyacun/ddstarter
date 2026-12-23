package main

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// snapshot 在执行插件前记录输入与生成目录。拒绝链接，不能沿项目中的重定向写入外部目录。
func snapshot(root string, dirs []string) (files, error) {
	f := files{}
	for _, dir := range dirs {
		base := filepath.Join(root, dir)
		if _, err := os.Lstat(base); os.IsNotExist(err) {
			continue
		}
		err := filepath.WalkDir(base, func(path string, d fs.DirEntry, e error) error {
			if e != nil {
				return e
			}
			if d.IsDir() && d.Name() == "node_modules" {
				return fs.SkipDir
			}
			if d.IsDir() {
				return nil
			}
			p, e := filepath.Rel(root, path)
			if e != nil {
				return e
			}
			p = filepath.ToSlash(p)
			f[p], e = read(root, p)
			return e
		})
		if err != nil {
			return nil, err
		}
	}
	return f, nil
}

// protoGen 按目标隔离生成。仅替换带生成器标记的文件，已有手写文件及无关目标不动。
func protoGen(o options, r *result) error {
	if _, err := os.Stat("proto/buf.yaml"); err != nil {
		return invalid("请在包含 proto 的项目根目录运行")
	}
	shared := sharedProto()
	available := map[string]bool{}
	agentMarker := "agent_go/buf.gen.yaml"
	if shared {
		agentMarker = "agent_go/go.mod"
	}
	for name, path := range map[string]string{"agent": agentMarker, "api": "api_go/go.mod", "admin": "admin_react/package.json", "web": "web_nextjs/package.json", "mobile": "mobile_uniapp/package.json"} {
		_, e := os.Stat(path)
		available[name] = e == nil
		if name == "mobile" || name == "web" {
			if c, err := load(declaration); err == nil && !has(c, "member") {
				available[name] = false
			}
		}
	}
	if o.targets == "" {
		var names []string
		for _, t := range []string{"api", "admin", "web", "mobile", "agent"} {
			if available[t] {
				names = append(names, t)
			}
		}
		o.targets = strings.Join(names, ",")
	}
	dirs := []string{}
	templates := []string{}
	selected := strings.Split(o.targets, ",")
	engineTemplate := "agent_go/buf.gen.yaml"
	mobileDir := "mobile_uniapp/src/gen"
	if shared {
		engineTemplate = "proto/buf.agent.yaml"
		mobileDir = "proto/gen/mobile"
	}
	for _, t := range selected {
		if !available[t] {
			return invalid("当前项目不包含目标 " + t)
		}
		if shared {
			continue
		}
		switch t {
		case "agent":
			// 与 API 同时选择时只生成一次。
			continue
		case "api":
			dirs = append(dirs, "api_go/gen")
			templates = append(templates, "proto/buf.gen.yaml")
		case "web":
			dirs = append(dirs, "web_nextjs/src/gen")
			templates = append(templates, "proto/buf.site.yaml")
		case "mobile":
			dirs = append(dirs, mobileDir)
		case "admin":
			dirs = append(dirs, "admin_react/src/gen")
			templates = append(templates, "proto/buf.web.yaml")
		default:
			return invalid("仅支持 api、admin、web、mobile、agent")
		}
	}
	// 维护仓和完整源码项目均可单独重建引擎协议，旧版配置项目无此目标。
	if shared {
		// 共享目录按语言重建。选中任一消费者时保留同语言其他端需要的协议。
		if slices.Contains(selected, "api") || slices.Contains(selected, "agent") {
			dirs = append(dirs, "proto/gen/go")
			if available["api"] {
				templates = append(templates, "proto/buf.gen.yaml")
			} else {
				templates = append(templates, engineTemplate)
			}
		}
		if slices.Contains(selected, "admin") || slices.Contains(selected, "web") {
			dirs = append(dirs, "proto/gen/ts")
			if available["admin"] {
				templates = append(templates, "proto/buf.web.yaml")
			}
			if available["web"] {
				templates = append(templates, "proto/buf.site.yaml")
			}
		}
		if slices.Contains(selected, "mobile") {
			dirs = append(dirs, mobileDir)
		}
	} else if available["agent"] && (slices.Contains(dirs, "api_go/gen") || slices.Contains(selected, "agent")) {
		dirs = append(dirs, "agent_go/gen")
		templates = append(templates, engineTemplate)
	}
	if o.dry {
		r.Status = "preview"
		r.Changes = dirs
		r.Message = "预览协议生成目录"
		return nil
	}
	inputs := []string{"proto"}
	if !shared {
		inputs = append(inputs, dirs...)
		if slices.Contains(templates, engineTemplate) {
			inputs = append(inputs, engineTemplate)
		}
	}
	before, e := snapshot(".", inputs)
	if e != nil {
		return e
	}
	stage, e := os.MkdirTemp(".", ".ddstarter-proto-*")
	if e != nil {
		return e
	}
	defer os.RemoveAll(stage)
	exe, e := os.Executable()
	if e != nil {
		return e
	}
	tools := filepath.Dir(exe)
	web, e := filepath.Abs("admin_react/node_modules/.bin")
	if e != nil {
		return e
	}
	site, _ := filepath.Abs("web_nextjs/node_modules/.bin")
	buf, e := exec.LookPath("buf")
	if e != nil {
		buf = filepath.Join(tools, "buf")
	}
	path := strings.Join([]string{tools, web, site, os.Getenv("PATH")}, string(os.PathListSeparator))
	if shared {
		// 固定生成器版本。优先使用随 CLI 安装或项目锁定的工具。
		buf, path, e = protoTools(path, slices.Contains(dirs, "proto/gen/go"), slices.Contains(dirs, "proto/gen/ts"))
		if e != nil {
			return e
		}
	}
	runBuf := func(args ...string) error {
		cmd := exec.Command(buf, args...)
		cmd.Env = append(os.Environ(), "PATH="+path)
		cmd.Stderr = os.Stderr
		cmd.Stdout = os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("buf %s 失败 %w", args[0], err)
		}
		return nil
	}
	if e = runBuf("lint", "proto"); e != nil {
		return e
	}
	if o.against != "" {
		if e = runBuf("breaking", "proto", "--against", o.against); e != nil {
			return e
		}
	}
	for _, template := range templates {
		args := []string{"generate", "proto", "--template", template, "--output", stage}
		if template == "proto/buf.site.yaml" {
			args = append(args, "--path", "proto/agent", "--path", "proto/member")
		}
		if template == "proto/buf.web.yaml" {
			args = append(args, "--path", "proto/agent", "--path", "proto/system", "--path", "proto/common")
		}
		if template == engineTemplate {
			args = append(args, "--path", "proto/agent")
		}
		// 会员站点及引擎只生成公共消息，避免引入后台权限描述符。旧模板没有该文件。
		if (template == "proto/buf.site.yaml" || template == engineTemplate) && before["proto/common/v1/base.proto"] != nil {
			args = append(args, "--path", "proto/common/v1/base.proto")
		}
		if e = runBuf(args...); e != nil {
			return e
		}
	}
	if slices.Contains(dirs, mobileDir) {
		if e = runBuf("build", "proto", "--as-file-descriptor-set", "-o", filepath.Join(stage, "schema.json")); e != nil {
			return e
		}
		if e = mobileTypes(stage, mobileDir); e != nil {
			return e
		}
	}
	after, e := snapshot(stage, dirs)
	if e != nil {
		return e
	}
	outputs := sortedNames(after)
	for _, dir := range dirs {
		if !slices.ContainsFunc(outputs, func(name string) bool { return strings.HasPrefix(name, dir+"/") }) {
			return invalid("未生成协议代码 " + dir)
		}
	}
	for _, p := range sortedNames(before) {
		b := before[p]
		if !slices.ContainsFunc(dirs, func(dir string) bool { return strings.HasPrefix(p, dir+"/") }) {
			continue
		}
		if _, found := after[p]; !found && generated(b) {
			if !shared {
				return conflict("请核对并移除旧生成物 " + p)
			}
			r.Changes = append(r.Changes, p)
		}
	}
	for _, p := range outputs {
		if bytes.Equal(before[p], after[p]) {
			continue
		}
		if existing, ok := before[p]; ok && !generated(existing) {
			return conflict("保留手写文件 " + p)
		}
		if !generated(after[p]) {
			return conflict("无法识别生成文件 " + p)
		}
		r.Changes = append(r.Changes, p)
	}
	now, e := snapshot(".", inputs)
	if e != nil {
		return e
	}
	if digest(now) != digest(before) {
		return conflict("生成期间输入或输出发生变化")
	}
	if len(r.Changes) == 0 {
		r.Message = "协议生成物一致"
		return nil
	}
	if o.check {
		return conflict("协议生成物有差异 " + strings.Join(r.Changes, ", "))
	}
	if e = publishGenerated(stage, before, after, r.Changes); e != nil {
		return e
	}
	r.Message = "协议代码已更新"
	return nil
}

// generated 仅识别已知协议生成器的文件头，避免覆盖手写实现。
func generated(b []byte) bool {
	return bytes.HasPrefix(b, []byte("// @generated by protoc-gen-mobile ")) || bytes.HasPrefix(b, []byte("// Code generated by protoc-gen-")) || bytes.HasPrefix(b, []byte("// @generated by protoc-gen-es"))
}
