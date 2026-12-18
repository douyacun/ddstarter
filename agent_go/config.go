package main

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

	"gopkg.in/yaml.v3"
)

// config 为单个项目启动时解析的快照。模型地址和凭据不接受 YAML 覆盖。
type config struct {
	Version    int
	Models     map[string]string
	Runtime    budgets
	Skills     map[string]string
	Assistants []assistant
}

// budgets 的超时单位为秒，调用次数按任务累计，输出上限按单次模型请求计算。
type budgets struct {
	Workers         int
	TimeoutSeconds  int `yaml:"timeout_seconds"`
	MaxLLMCalls     int `yaml:"max_llm_calls"`
	MaxOutputTokens int `yaml:"max_output_tokens"`
	ContextTurns    int `yaml:"context_turns"`
}

// assistant 按声明顺序组合只读技能。工具名称是允许集合，业务授权仍由 API 决定。
type assistant struct {
	Audience    string // 缺省为后台，会员助手不能声明管理工具
	Name        string
	Description string
	Model       string // 项目内的模型别名
	Skill       string // 仅版本 1 使用单个文件名
	Skills      []string
	Tools       []string
	instruction string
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
		return "", invalid
	}
	f, err := root.Open(path)
	if err != nil {
		return "", invalid
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 16385))
	if err != nil || len(b) > 16384 || !utf8.Valid(b) || len(bytes.TrimSpace(b)) == 0 {
		return "", invalid
	}
	return string(b), nil
}

// configure 先校验完整快照再替换配置。原始配置与有序技能内容都参与任务版本，旧版沿用原摘要算法。
func (s *engine) configure(file string) error {
	b, err := os.ReadFile(file)
	if err != nil {
		return errors.New("无法读取 AGENT_CONFIG 指定的文件")
	}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	cfg := config{Runtime: budgets{Workers: 3, TimeoutSeconds: 120, MaxLLMCalls: 5, MaxOutputTokens: 2048, ContextTurns: 6}}
	if dec.Decode(&cfg) != nil || dec.Decode(new(any)) != io.EOF || (cfg.Version != 1 && cfg.Version != 2) || len(cfg.Assistants) == 0 {
		return errors.New("请检查 YAML 字段、单文档格式、version 和 assistants")
	}
	if !cfg.Runtime.valid() {
		return errors.New("runtime 超出范围，请核对 workers、timeout_seconds、max_llm_calls、max_output_tokens 和 context_turns")
	}
	for name, model := range cfg.Models {
		if !keyPattern.MatchString(name) || !modelID.MatchString(model) {
			return errors.New("models 的别名或模型标识无效")
		}
	}
	root, err := os.OpenRoot(filepath.Join(filepath.Dir(file), "skills"))
	if err != nil {
		return errors.New("无法打开配置同级的 skills 目录")
	}
	defer root.Close()
	texts := map[string]string{}
	if cfg.Version == 1 && len(cfg.Skills) > 0 {
		return errors.New("命名技能需要 version 2")
	}
	for name, path := range cfg.Skills {
		if !keyPattern.MatchString(name) || filepath.Base(path) != path {
			return errors.New("skills 需指定有效别名与同目录 Markdown 文件名")
		}
		text, err := readSkill(root, path)
		if err != nil {
			return errors.New("请检查 skills 文件是否可读、非空、为 UTF-8 Markdown 且不超过 16 KiB")
		}
		texts[name] = text
	}
	rev := digest(b)
	for i := range cfg.Assistants {
		a := &cfg.Assistants[i]
		if len(a.Name) > 64 || !keyPattern.MatchString(a.Name) || cfg.find(a.Name) != a || cfg.Models[a.Model] == "" {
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
			a.instruction, err = readSkill(root, a.Skill)
			if err != nil {
				return fmt.Errorf("第 %d 个助手的 skill 文件不可用", i+1)
			}
			rev = digest([]byte(rev + digest([]byte(a.instruction))))
		} else {
			if a.Skill != "" || len(a.Skills) == 0 {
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
				rev = digest([]byte(rev + digest([]byte(texts[name]))))
			}
			a.instruction = strings.Join(parts, "\n\n")
			if len(a.instruction) > 16384 {
				return fmt.Errorf("第 %d 个助手的配置无效，组合后的技能超过 16 KiB", i+1)
			}
		}
	}
	s.cfg, s.revision = cfg, rev
	return nil
}
