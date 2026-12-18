// Package config 校验清单、兼容旧版配置并构造项目快照。
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"ddstarter/agent_go/internal/agents"
	"ddstarter/agent_go/internal/contract"
	"gopkg.in/yaml.v3"
)

// Config 为单个项目启动时解析的快照。模型地址和凭据不接受 YAML 覆盖。
type Config struct {
	Revision   string `yaml:"-"`
	Version    int
	Models     map[string]string
	Runtime    budgets
	Assistants []*agents.Definition `yaml:"-"`
}

// budgets 的超时单位为秒，调用次数按任务累计，输出上限按单次模型请求计算。
type budgets struct {
	Workers         int
	TimeoutSeconds  int `yaml:"timeout_seconds"`
	MaxLLMCalls     int `yaml:"max_llm_calls"`
	MaxOutputTokens int `yaml:"max_output_tokens"`
	ContextTurns    int `yaml:"context_turns"`
}

var modelID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]*$`)
var toolID = regexp.MustCompile(`^[a-z][a-z0-9]*(_[a-z0-9]+)*$`)

// valid 限制单实例并发与每轮资源占用，避免零值被 ADK 解释为不限制。
func (b budgets) valid() bool {
	return b.Workers >= 1 && b.Workers <= 32 &&
		b.TimeoutSeconds >= 1 && b.TimeoutSeconds <= 600 &&
		b.MaxLLMCalls >= 1 && b.MaxLLMCalls <= 32 &&
		b.MaxOutputTokens >= 1 && b.MaxOutputTokens <= 8192 &&
		b.ContextTurns >= 1 && b.ContextTurns <= 64
}

// readSkill 限制读取量并拒绝逃逸技能根目录的链接。仅处理文本，不执行技能中的命令。
func readSkill(root *os.Root, path string) (string, error) {
	if filepath.Ext(path) != ".md" {
		return "", contract.Invalid
	}
	f, err := root.Open(path)
	if err != nil {
		return "", contract.Invalid
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 16385))
	if err != nil || len(b) > 16384 || !utf8.Valid(b) || len(bytes.TrimSpace(b)) == 0 {
		return "", contract.Invalid
	}
	return string(b), nil
}

// Load 先校验完整快照再替换配置。原始配置与有序技能内容都参与任务版本，旧版沿用原摘要算法。
func (s *Config) Load(file string) error {
	b, err := os.ReadFile(file)
	if err != nil {
		return errors.New("无法读取 AGENT_CONFIG 指定的文件")
	}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	// v1/v2 的 skill 与 skills 只在读取旧清单时使用，运行时统一保留 Definition。
	var fileConfig struct {
		Config     Config `yaml:",inline"`
		Skills     map[string]string
		Entries    []string
		Assistants []struct {
			agents.Definition `yaml:",inline"`
			Skill             string
		}
	}
	fileConfig.Config = Config{Runtime: budgets{Workers: 3, TimeoutSeconds: 120, MaxLLMCalls: 5, MaxOutputTokens: 2048, ContextTurns: 6}}
	cfg := &fileConfig.Config
	if dec.Decode(&fileConfig) != nil || dec.Decode(new(any)) != io.EOF || cfg.Version < 1 || cfg.Version > 3 || cfg.Version != 3 && (len(fileConfig.Assistants) == 0 || len(fileConfig.Entries) > 0) {
		return errors.New("请检查 YAML 字段、单文档格式、version、entries 和 assistants")
	}
	if !cfg.Runtime.valid() {
		return errors.New("runtime 超出范围，请核对 workers、timeout_seconds、max_llm_calls、max_output_tokens 和 context_turns")
	}
	for name, model := range cfg.Models {
		if !contract.KeyPattern.MatchString(name) || !modelID.MatchString(model) {
			return errors.New("models 的别名或模型标识无效")
		}
	}
	if cfg.Version == 3 {
		if len(fileConfig.Entries) == 0 || len(fileConfig.Assistants) > 0 || len(fileConfig.Skills) > 0 {
			return errors.New("版本 3 只允许通过 entries 引用独立助手")
		}
		roots, sum, e := agents.Load(filepath.Dir(filepath.Dir(file)), fileConfig.Entries, cfg.Models)
		if e != nil {
			return e
		}
		cfg.Assistants = roots
		cfg.Revision = contract.Digest(append(b, sum...))
		*s = *cfg
		return nil
	}
	root, err := os.OpenRoot(filepath.Join(filepath.Dir(file), "skills"))
	if err != nil {
		return errors.New("无法打开配置同级的 skills 目录")
	}
	defer root.Close()
	texts := map[string]string{}
	if cfg.Version == 1 && len(fileConfig.Skills) > 0 {
		return errors.New("命名技能需要 version 2")
	}
	for name, path := range fileConfig.Skills {
		if !contract.KeyPattern.MatchString(name) || filepath.Base(path) != path {
			return errors.New("skills 需指定有效别名与同目录 Markdown 文件名")
		}
		text, err := readSkill(root, path)
		if err != nil {
			return errors.New("请检查 skills 文件是否可读、非空、为 UTF-8 Markdown 且不超过 16 KiB")
		}
		texts[name] = text
	}
	rev := contract.Digest(b)
	for i := range fileConfig.Assistants {
		a := &fileConfig.Assistants[i].Definition
		cfg.Assistants = append(cfg.Assistants, a)
		if len(a.Name) > 64 || !contract.KeyPattern.MatchString(a.Name) || cfg.Find(a.Name) != a || cfg.Models[a.Model] == "" {
			return fmt.Errorf("第 %d 个助手的配置无效，名称重复、无效或模型别名未注册", i+1)
		}
		if a.Audience != "" && a.Audience != "member" || a.Audience == "member" && len(a.Tools) > 0 {
			return fmt.Errorf("第 %d 个助手的配置无效，受众无效或会员配置了业务工具", i+1)
		}
		tools := map[string]bool{}
		for _, name := range a.Tools {
			if tools[name] || !toolID.MatchString(name) {
				return fmt.Errorf("第 %d 个助手的配置无效，工具名格式错误或重复", i+1)
			}
			tools[name] = true
		}
		if cfg.Version == 1 {
			if len(a.Skills) > 0 {
				return fmt.Errorf("第 %d 个助手的配置无效，版本 1 仅支持 skill 单文件", i+1)
			}
			a.Instruction, err = readSkill(root, fileConfig.Assistants[i].Skill)
			if err != nil {
				return fmt.Errorf("第 %d 个助手的 skill 文件不可用", i+1)
			}
			rev = contract.Digest([]byte(rev + contract.Digest([]byte(a.Instruction))))
		} else {
			if fileConfig.Assistants[i].Skill != "" || len(a.Skills) == 0 {
				return fmt.Errorf("第 %d 个助手的配置无效，版本 2 请使用非空 skills 列表", i+1)
			}
			seen := map[string]bool{}
			var parts []string
			for _, name := range a.Skills {
				if seen[name] || texts[name] == "" {
					return fmt.Errorf("第 %d 个助手的配置无效，技能未注册或重复引用", i+1)
				}
				seen[name] = true
				parts = append(parts, texts[name])
				// 分别绑定每个技能，避免拼接分隔符掩盖跨文件内容变化。
				rev = contract.Digest([]byte(rev + contract.Digest([]byte(texts[name]))))
			}
			a.Instruction = strings.Join(parts, "\n\n")
			if len(a.Instruction) > 16384 {
				return fmt.Errorf("第 %d 个助手的配置无效，组合后的技能超过 16 KiB", i+1)
			}
		}
	}
	cfg.Revision = rev
	*s = *cfg
	return nil
}

// Find 按固定名称定位助手，已移除的助手不再执行。
func (c *Config) Find(name string) *agents.Definition {
	for i := range c.Assistants {
		if c.Assistants[i].Name == name {
			return c.Assistants[i]
		}
	}
	return nil
}
