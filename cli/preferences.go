package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// preferences 仅存非敏感的开发默认值。和项目声明一样使用 JSON 形式的 YAML。
type preferences map[string]string

const configUsage = `ddstarter config list [--json]           查看已保存的个人偏好
ddstarter config set 键 值               修改一个选项
ddstarter config reset [键]              清除指定选项或全部个人偏好
  modulePrefix     Go 模块前缀，如 douyacun.com
  git              mono | separate | none
  deploy           docker | none
  templateSource   github 或本地模板绝对路径
  packageManager   pnpm（沿用模板锁文件）
文件 ~/.ddstarter/config.yaml。仅影响新项目，不保存密码和密钥。`

// checkPreference 拒绝未知键、凭据地址和不受模板支持的包管理器。
func checkPreference(key, value string) error {
	ok := false
	switch key {
	case "modulePrefix":
		ok = validModule(value + "/sample")
	case "git":
		ok = slices.Contains([]string{"mono", "separate", "none"}, value)
	case "deploy":
		ok = value == "docker" || value == "none"
	case "templateSource":
		ok = value == "github" || value == "codeup" || filepath.IsAbs(value) && !strings.ContainsAny(value, "\r\n\x00")
	case "packageManager":
		ok = value == "pnpm"
	}
	if !ok {
		return invalid("不支持的偏好或取值，请查看 ddstarter config --help")
	}
	return nil
}

// readPreferences 缺少文件时使用内置默认值。错误配置不回显内容，避免泄露误填的数据。
func readPreferences() (preferences, string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, "", err
	}
	path := filepath.Join(home, ".ddstarter", "config.yaml")
	p := preferences{}
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return p, path, nil
	}
	if err != nil {
		return nil, path, err
	}
	if !info.Mode().IsRegular() || info.Size() > 65536 {
		return nil, path, invalid("个人配置须为不超过 64 KiB 的普通文件")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, path, err
	}
	if json.Unmarshal(data, &p) != nil || p == nil {
		return nil, path, invalid("个人配置格式无效，请使用 JSON 形式的 YAML")
	}
	for k, v := range p {
		if err := checkPreference(k, v); err != nil {
			return nil, path, err
		}
	}
	return p, path, nil
}

// preferenceCommand 只更新用户配置，先写同目录私有临时文件，成功后原子替换。
func preferenceCommand(args []string, r *result) error {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		r.Message = configUsage
		return nil
	}
	args = slices.DeleteFunc(slices.Clone(args), func(s string) bool { return s == "--json" || s == "--json=true" })
	if len(args) == 0 {
		return invalid(configUsage)
	}
	p, path, err := readPreferences()
	if err != nil {
		return err
	}
	switch {
	case args[0] == "list" && len(args) == 1:
		if len(p) == 0 {
			r.Message = "未设置个人偏好，使用内置默认值"
		} else {
			r.Message = string(encode(p))
		}
		r.Preferences = p
		return nil
	case args[0] == "set" && len(args) == 3:
		if err = checkPreference(args[1], args[2]); err != nil {
			return err
		}
		p[args[1]] = args[2]
	case args[0] == "reset" && len(args) == 2:
		if _, ok := p[args[1]]; !ok {
			return invalid("该偏好尚未设置")
		}
		delete(p, args[1])
	case args[0] == "reset" && len(args) == 1:
		if err = os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		r.Message = "已恢复内置默认值"
		return nil
	default:
		return invalid(configUsage)
	}
	dir := filepath.Dir(path)
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".config-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(encode(p))
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err = os.Rename(tmp.Name(), path); err != nil {
		return err
	}
	r.Message = fmt.Sprintf("已更新个人配置 %s", path)
	return nil
}

// applyDefaults 个人偏好仅填充未指定的创建参数，不影响已有项目、模板检查或显式声明。
func (p preferences) applyDefaults(c *config, o *options) {
	if o.git == "" && p["git"] != "" {
		c.Git = p["git"]
	}
	if c.Deploy == "" && supportsDocker(*c) {
		c.Deploy = p["deploy"]
	}
	if o.source == "" && o.release == "" && o.sha == "" {
		o.source = p["templateSource"]
		if o.source == "github" || o.source == "codeup" {
			o.source = officialSource
		}
	}
	if c.Project.Module == "" && has(*c, "api") && c.Project.ID != "" && p["modulePrefix"] != "" {
		c.Project.Module = p["modulePrefix"] + "/" + c.Project.ID
	}
}
