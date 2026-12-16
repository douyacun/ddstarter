package main

import (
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
	if id == "" {
		return invalid("请指定增补目标")
	}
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
	next.Targets = extend(old.Targets, id)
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
				if p == "README.md" || p == "AGENTS.md" {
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
	if !o.yes {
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
				for _, t := range next.Targets {
					if d := directories[t]; d != "" && !has(old, t) {
						git := filepath.Join(d, ".git")
						if e = unused(git); e != nil {
							return e
						}
						if e = os.Mkdir(git, 0755); e != nil {
							return e
						}
						repos = append(repos, git)
						if e = initGit(d); e != nil {
							return e
						}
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
