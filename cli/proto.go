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
	available := map[string]bool{}
	for name, path := range map[string]string{"api": "api_go/go.mod", "admin": "admin_react/package.json", "web": "web_nextjs/package.json", "mobile": "mobile_uniapp/package.json"} {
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
		for _, t := range []string{"api", "admin", "web", "mobile"} {
			if available[t] {
				names = append(names, t)
			}
		}
		o.targets = strings.Join(names, ",")
	}
	dirs := []string{}
	templates := []string{}
	for _, t := range strings.Split(o.targets, ",") {
		if !available[t] {
			return invalid("当前项目不包含目标 " + t)
		}
		switch t {
		case "api":
			dirs = append(dirs, "api_go/gen")
			templates = append(templates, "proto/buf.gen.yaml")
		case "web":
			dirs = append(dirs, "web_nextjs/src/gen")
			templates = append(templates, "proto/buf.site.yaml")
		case "mobile":
			dirs = append(dirs, "mobile_uniapp/src/gen")
		case "admin":

			dirs = append(dirs, "admin_react/src/gen")
			templates = append(templates, "proto/buf.web.yaml")
		default:
			return invalid("仅支持 api、admin、web、mobile")
		}
	}
	// 仅统一维护仓库包含引擎。业务项目始终只生成自己的客户端。
	const engineTemplate = "agent_go/buf.gen.yaml"
	if _, err := os.Stat(engineTemplate); err == nil && slices.Contains(dirs, "api_go/gen") {
		dirs = append(dirs, "agent_go/gen")
		templates = append(templates, engineTemplate)
	}
	if o.dry {
		r.Status = "preview"
		r.Changes = dirs
		r.Message = "预览协议生成目录"
		return nil
	}
	inputs := append(slices.Clone(dirs), "proto")
	if slices.Contains(templates, engineTemplate) {
		inputs = append(inputs, engineTemplate)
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
	runBuf := func(args ...string) error {
		cmd := exec.Command(buf, args...)
		cmd.Env = append(os.Environ(), "PATH="+strings.Join([]string{tools, web, site, os.Getenv("PATH")}, string(os.PathListSeparator)))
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
		if e = runBuf(args...); e != nil {
			return e
		}
	}
	if slices.Contains(dirs, "mobile_uniapp/src/gen") {
		if e = runBuf("build", "proto", "--as-file-descriptor-set", "-o", filepath.Join(stage, "schema.json")); e != nil {
			return e
		}
		if e = mobileTypes(stage); e != nil {
			return e
		}
	}
	after, e := snapshot(stage, dirs)
	if e != nil {
		return e
	}
	if len(after) == 0 {
		return invalid("未生成协议代码")
	}
	for p, b := range before {
		if strings.HasPrefix(p, "proto/") {
			continue
		}
		if _, found := after[p]; !found && generated(b) {
			return conflict("请核对并移除旧生成物 " + p)
		}
	}
	for _, p := range sortedNames(after) {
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
	// 对新增文件使用独占创建。已有文件复用模型更新的摘要复核和回滚。
	changed := files{}
	created := []string{}
	complete := false
	defer func() {
		if !complete {
			for _, p := range created {
				if b, e := read(".", p); e == nil && bytes.Equal(b, after[p]) {
					os.Remove(p)
				}
			}
		}
	}()
	for _, p := range r.Changes {
		if _, ok := before[p]; ok {
			changed[p] = after[p]
			continue
		}
		if e = os.MkdirAll(filepath.Dir(p), 0755); e != nil {
			return e
		}
		if e = os.Link(filepath.Join(stage, p), p); e != nil {
			return e
		}
		created = append(created, p)
	}
	if e = applyGenerated(stage, before, changed); e != nil {
		return e
	}
	complete = true
	r.Message = "协议代码已更新"
	return nil
}

// generated 仅识别已知协议生成器的文件头，避免覆盖手写实现。
func generated(b []byte) bool {
	return bytes.HasPrefix(b, []byte("// @generated by protoc-gen-mobile ")) || bytes.HasPrefix(b, []byte("// Code generated by protoc-gen-")) || bytes.HasPrefix(b, []byte("// @generated by protoc-gen-es"))
}
