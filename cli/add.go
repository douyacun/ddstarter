package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
)

// mergeObject 只合入新平台对应的树枝，原有 AppID、发行设置及业务页面保留。
func mergeObject(dst, old, next map[string]any) error {
	for k, v := range next {
		if reflect.DeepEqual(old[k], v) {
			continue
		}
		current, exists := dst[k]
		if before, ok := old[k].(map[string]any); ok {
			sub, ok := current.(map[string]any)
			after, valid := v.(map[string]any)
			if !ok || !valid {
				return conflict("配置类型已改变 " + k)
			}
			if err := mergeObject(sub, before, after); err != nil {
				return err
			}
		} else if exists && !reflect.DeepEqual(current, old[k]) && !reflect.DeepEqual(current, v) {
			return conflict("配置字段已被修改 " + k)
		} else {
			dst[k] = v
		}
	}
	return nil
}

// 增补按原声明重新计算旧模板，禁止混用两个版本。普通业务文件不参与回写。
func add(id string, o options, r *result) error {
	initial, e := read(".", declaration)
	if e != nil {
		return e
	}
	old, e := load(declaration)
	if e != nil {
		return e
	}
	if e = old.validate(); e != nil {
		return e
	}
	if id != "" && o.targets != "" {
		return invalid("请只指定一次目标")
	}
	if id == "" {
		id = o.targets
	}
	if id == "" && o.interactive() {
		return (choiceMenu{bufio.NewReader(os.Stdin), os.Stderr, true}).add(initial, old, o, r)
	}
	if id == "" {
		return invalid("请指定增补目标")
	}
	return planAdd(initial, old, id, o, r, nil)
}

// planAdd 共用原模板摘要、差异计算与冲突保护，交互确认针对本次即将提交的同一份计划。
func planAdd(initial []byte, old config, id string, o options, r *result, menu *choiceMenu) error {
	// 本地项目没有发行包摘要，不能偷偷切换为官方远程版本。
	if old.Archive == "" && o.source == "" {
		return invalid("本地项目增补请使用 --source 指定原模板目录")
	}
	cleanup, e := resolve(&o, &old)
	if e != nil {
		return e
	}
	defer cleanup()
	if old.Template.Digest == "" {
		return invalid("缺少原模板摘要")
	}
	base, e := prepare(o.source, &old)
	if e != nil {
		return e
	}
	next := old
	next.Template.Digest = ""
	extend := func(a []string, extra string) []string {
		out := slices.Clone(a)
		if extra != "" {
			for _, v := range strings.Split(extra, ",") {
				if !slices.Contains(out, v) {
					out = append(out, v)
				}
			}
		}
		return out
	}
	if slices.Contains(strings.Split(id, ","), "member") {
		return invalid("用户登录已随客户端提供，无需单独添加")
	}
	next.Targets = extend(old.Targets, id)
	if !hasUserClient(old) && hasUserClient(next) && !has(old, "member") {
		next.UserAccounts = true
	}
	next.Platforms = extend(old.Platforms, o.platforms)
	if o.module != "" {
		if old.Project.Module != "" && o.module != old.Project.Module {
			return conflict("不能改变模块路径")
		}
		next.Project.Module = o.module
	}
	if o.apiURL != "" {
		if old.APIURL != "" && old.APIURL != o.apiURL {
			return conflict("不能切换服务地址")
		}
		next.APIURL = o.apiURL
	}
	normalize(&next)
	if e = next.validate(); e != nil {
		return e
	}
	plan, e := prepare(o.source, &next)
	if e != nil {
		return e
	}
	before, after := files{}, files{}
	for _, p := range sortedNames(plan) {
		if bytes.Equal(plan[p], base[p]) {
			continue
		}
		if base[p] != nil {
			current, err := read(".", p)
			if err != nil {
				return err
			}
			if p == declaration && !bytes.Equal(current, initial) {
				return conflict("声明已变更")
			}
			if !bytes.Equal(current, base[p]) {
				if p == "README.md" || p == "AGENTS.md" || strings.HasSuffix(p, "/AGENTS.md") {
					continue
				}
				if strings.HasSuffix(p, ".json") {
					var dst, from, to map[string]any
					if json.Unmarshal(current, &dst) != nil || dst == nil || json.Unmarshal(base[p], &from) != nil || json.Unmarshal(plan[p], &to) != nil || mergeObject(dst, from, to) != nil {
						return conflict("配置冲突 " + p)
					}
					plan[p] = encode(dst)
				} else if p != "ddstarter.yaml" {
					return conflict("已有文件冲突 " + p)
				}
			}
			before[p] = current
		} else if err := unused(p); err != nil {
			return err
		}
		after[p] = plan[p]
	}
	r.Changes = sortedNames(after)
	r.Message = fmt.Sprintf("增补 %d 个文件", len(after))
	if o.dry {
		r.Status = "preview"
		return nil
	}
	if len(after) == 0 {
		return check(".", old)
	}
	if menu != nil {
		if err := menu.confirm(next, r.Changes, "增补"); err != nil {
			return err
		}
		current, err := read(".", declaration)
		if err != nil || !bytes.Equal(current, initial) {
			return conflict("确认期间项目声明已变化，请重新增补")
		}
	} else if !o.yes {
		return invalid("请预览后使用 --yes 执行增补")
	}
	return applyChanges(old, next, before, after)
}

// applyChanges 对受管文件逐个复核，保留原文件备份，最后写声明。失败仅撤销本次仍未被改动的文件。
func applyChanges(old, next config, before, after files) (err error) {
	tmp, e := os.MkdirTemp(".", ".ddstarter-add-")
	if e != nil {
		return e
	}
	var written, dirs, repos []string
	defer func() {
		keep := false
		if err != nil {
			for _, p := range repos {
				os.RemoveAll(p)
			}
			for _, p := range slices.Backward(written) {
				b, e := read(".", p)
				if e != nil || !bytes.Equal(b, after[p]) || os.Remove(p) != nil {
					keep = true
					continue
				}
				if before[p] != nil && os.Link(filepath.Join(tmp, p), p) != nil {
					keep = true
				}
			}
			for _, d := range slices.Backward(dirs) {
				os.Remove(d)
			}
		}
		if keep {
			err = fmt.Errorf("%w，发现并发改动，恢复副本位于 %s", err, tmp)
		} else {
			os.RemoveAll(tmp)
		}
	}()
	names := slices.DeleteFunc(sortedNames(after), func(p string) bool { return p == declaration })
	for _, p := range append(names, declaration) {
		// 全部项目文件与新仓初始化完成后，最后发布声明。
		if p == declaration {
			if next.Git == "separate" {
				existing := separateDirs(old)
				for _, d := range separateDirs(next) {
					if slices.Contains(existing, d) {
						continue
					}
					git := filepath.Join(d, ".git")
					if e = unused(git); e != nil {
						return e
					}
					if e = os.Mkdir(git, 0755); e != nil {
						return e
					}
					repos = append(repos, git)
					var paths []string
					for _, file := range names {
						if rel, ok := strings.CutPrefix(file, d+"/"); ok {
							paths = append(paths, rel)
						}
					}
					if len(paths) == 0 {
						return conflict("增补仓库缺少生成文件 " + d)
					}
					if e = newRepository(d, paths...); e != nil {
						return e
					}
				}
			}
		}
		parent := "."
		for _, part := range strings.Split(filepath.Dir(p), string(filepath.Separator)) {
			parent = filepath.Join(parent, part)
			st, e := os.Lstat(parent)
			if os.IsNotExist(e) {
				if e = os.Mkdir(parent, 0755); e != nil {
					return e
				}
				dirs = append(dirs, parent)
			} else if e != nil || !st.IsDir() {
				return conflict("目录冲突 " + parent)
			}
		}
		if before[p] == nil {
			if e = exclusive(p, after[p]); e != nil {
				return e
			}
		} else {
			backup := filepath.Join(tmp, p)
			if e = os.MkdirAll(filepath.Dir(backup), 0700); e != nil {
				return e
			}
			if e = exclusive(backup, before[p]); e != nil {
				return e
			}
			if e = exclusive(backup+".new", after[p]); e != nil {
				return e
			}
			b, err := read(".", p)
			if err != nil || !bytes.Equal(b, before[p]) {
				return conflict("文件已变更 " + p)
			}
			if e = os.Rename(backup+".new", p); e != nil {
				return e
			}
		}
		written = append(written, p)
	}
	return check(".", next)
}

// remaining 仅展示尚未安装的应用或平台，防止把重选当成卸载。
func remaining(all, installed []string) []string {
	return slices.DeleteFunc(slices.Clone(all), func(v string) bool { return slices.Contains(installed, v) })
}

// add 增补时固定原项目的来源、模块和服务地址，已安装的移动端还能继续选择剩余平台。
func (m choiceMenu) add(initial []byte, old config, o options, r *result) error {
	ps := remaining(platforms, old.Platforms)
	available := remaining(targets, old.Targets)
	if has(old, "mobile") && len(ps) > 0 {
		available = append(available, "mobile")
	}
	if len(available) == 0 {
		r.Message = "所有应用、功能和平台均已安装"
		return nil
	}
	fmt.Fprintln(m.out, "已安装（保留）", strings.Join(old.Targets, ", "), "· b 返回，q 取消")
	if len(old.Platforms) > 0 {
		fmt.Fprintln(m.out, "已有平台", strings.Join(old.Platforms, ", "), "· 选择 mobile 仅补平台")
	}
	if old.Archive == "" && o.source == "" {
		path, e := m.input("原模板目录", localDefault(), localRoot)
		if e != nil {
			return e
		}
		o.source = path
	}
	var picked []string
	for {
		selected, e := m.choose("选择增补项", available, picked, true)
		if e != nil {
			return e
		}
		picked = selected
		c := old
		c.Targets = append(slices.Clone(old.Targets), picked...)
		if !hasUserClient(old) && hasUserClient(c) && !has(old, "member") {
			c.UserAccounts = true
		}
		if err := validateFeatures(c); err != nil {
			m.warn(err)
			continue
		}
		if has(c, "api") && c.Project.Module == "" && o.module == "" {
			p, _, err := readPreferences()
			if err != nil {
				return err
			}
			prefix := p["modulePrefix"]
			if prefix == "" {
				prefix = "example.com"
			}
			o.module, e = m.input("Go 模块前缀", prefix+"/"+c.Project.ID, moduleInput)
		} else if !has(c, "api") && (has(c, "admin") || userLogin(c)) && c.APIURL == "" && o.apiURL == "" {
			o.apiURL, e = m.input("已有 API 源地址", "", addressInput)
		}
		if e == errBack {
			continue
		}
		if e != nil {
			return e
		}
		opts := o
		if !has(c, "api") && !agentSource(c) {
			opts.module = ""
		}
		if has(c, "api") || (!has(c, "admin") && !userLogin(c)) {
			opts.apiURL = ""
		}
		if slices.Contains(picked, "mobile") {
			defaults := ps[:1]
			if o.platforms != "" {
				defaults = strings.Split(o.platforms, ",")
			}
			chosen, err := m.choose("新增平台", ps, defaults, true)
			if err == errBack {
				continue
			}
			if err != nil {
				return err
			}
			opts.platforms = strings.Join(chosen, ",")
			o.platforms = opts.platforms
		} else {
			opts.platforms = ""
		}
		e = planAdd(initial, old, strings.Join(picked, ","), opts, r, &m)
		if e == errBack {
			continue
		}
		return e
	}
}
