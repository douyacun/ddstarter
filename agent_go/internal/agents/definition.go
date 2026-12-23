// Package agents 加载业务助手定义，入口与内部节点共用一套声明和校验。
package agents

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// Definition 是入口和子助手共用的运行时定义。指令由加载器合并，移交方式由父节点决定。
type Definition struct {
	Name        string
	Audience    string
	Description string
	Model       string
	Skills      []string
	Tools       []string
	Instruction string        `yaml:"-"`
	AsTool      bool          `yaml:"-"`
	SubAgents   []*Definition `yaml:"-"`
}

// Visible 在列举、创建与执行时复核受众，旧配置缺省为后台。
func (a *Definition) Visible(owner string) bool {
	return a != nil && (a.Audience == "member") == strings.Contains(owner, ":member-")
}

var identifier = regexp.MustCompile("^[a-z][a-z0-9]*(_[a-z0-9]+)*$")

// AllowsTool 只有后台主入口可选自动发现。会员及子助手在加载阶段拒绝通配符。
func (a *Definition) AllowsTool(name string) bool {
	return a.Audience == "admin" && len(a.Tools) == 1 && a.Tools[0] == "*" || slices.Contains(a.Tools, name)
}

// Load 按入口顺序构造森林，任一重复引用、跨受众移交或非法能力都拒绝整个快照。
func Load(dir string, entries []string, models map[string]string) ([]*Definition, []byte, error) {
	hash := sha256.New()
	read := func(path string, limit int64) ([]byte, error) {
		base, rel, _ := strings.Cut(path, "/")
		root, e := os.OpenRoot(filepath.Join(dir, base))
		if e != nil {
			return nil, e
		}
		defer root.Close()
		f, e := root.Open(rel)
		if e != nil {
			return nil, e
		}
		defer f.Close()
		b, e := io.ReadAll(io.LimitReader(f, limit+1))
		if e != nil || int64(len(b)) > limit || !utf8.Valid(b) || len(bytes.TrimSpace(b)) == 0 {
			return nil, fmt.Errorf("%s 必须为非空 UTF-8 且不超过 %d 字节", path, limit)
		}
		fmt.Fprintf(hash, "%s:%x\n", path, sha256.Sum256(b))
		return b, nil
	}
	names, files := map[string]bool{}, map[string]bool{}
	var load func(string, string) (*Definition, error)
	load = func(key, audience string) (*Definition, error) {
		if !identifier.MatchString(key) || files[key] {
			return nil, fmt.Errorf("助手文件名非法、重复或循环引用 %q", key)
		}
		files[key] = true
		path := "agents/" + key + ".yaml"
		b, e := read(path, 65536)
		if e != nil {
			return nil, e
		}
		var file struct {
			Definition  `yaml:",inline"`
			Instruction string
			Children    []struct {
				File   string
				AsTool bool `yaml:"as_tool"`
			} `yaml:"sub_agents"`
		}
		d := &file.Definition
		dec := yaml.NewDecoder(bytes.NewReader(b))
		dec.KnownFields(true)
		if dec.Decode(&file) != nil || dec.Decode(new(any)) != io.EOF || !identifier.MatchString(d.Name) || len(d.Name) > 64 || names[d.Name] || d.Name == "user" || d.Name == "transfer_to_agent" || models[d.Model] == "" || strings.TrimSpace(d.Description) == "" {
			return nil, fmt.Errorf("%s 字段、名称、描述或模型无效，名称须全局唯一", path)
		}
		names[d.Name] = true
		if (d.Audience != "admin" && d.Audience != "member") || (audience != "" && d.Audience != audience) {
			return nil, fmt.Errorf("%s 受众无效或与父节点不一致", key)
		}
		if d.Audience == "member" && len(d.Tools) > 0 {
			return nil, fmt.Errorf("%s 会员助手不能配置工具", key)
		}
		used := map[string]bool{"transfer_to_agent": true}
		for _, t := range d.Tools {
			if t == "*" && audience == "" && d.Audience == "admin" && len(d.Tools) == 1 {
				continue
			}
			if !identifier.MatchString(t) || used[t] {
				return nil, fmt.Errorf("%s 工具名非法或重复", key)
			}
			used[t] = true
		}
		if strings.TrimSpace(file.Instruction) == "" || len(file.Instruction) > 16384 || !utf8.ValidString(file.Instruction) {
			return nil, fmt.Errorf("%s 指令必须为非空 UTF-8 且不超过 16 KiB", key)
		}
		d.Instruction = file.Instruction
		seen := map[string]bool{}
		for _, skill := range d.Skills {
			if seen[skill] || !identifier.MatchString(skill) || d.Audience == "member" && skill != "common" && skill != "member" && !strings.HasPrefix(skill, "member_") {
				return nil, fmt.Errorf("%s 技能重复、非法或超出受众范围", key)
			}
			seen[skill] = true
			text, e := read("skills/"+skill+"/SKILL.md", 16384)
			if e != nil {
				return nil, e
			}
			d.Instruction += "\n\n" + string(text)
			if len(d.Instruction) > 16384 {
				return nil, fmt.Errorf("%s 指令与技能合计超过 16 KiB", key)
			}
		}
		for _, ref := range file.Children {
			child, e := load(ref.File, d.Audience)
			if e != nil {
				return nil, e
			}
			if ref.AsTool && used[child.Name] {
				return nil, fmt.Errorf("%s 子助手与工具重名", key)
			}
			child.AsTool = ref.AsTool
			d.SubAgents = append(d.SubAgents, child)
		}
		return d, nil
	}
	var roots []*Definition
	for _, key := range entries {
		d, e := load(key, "")
		if e != nil {
			return nil, nil, e
		}
		roots = append(roots, d)
	}
	return roots, hash.Sum(nil), nil
}
