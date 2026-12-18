// Package adkruntime 按配置构建单次运行专用的 ADK 树。
package adkruntime

import (
	"ddstarter/agent_go/internal/agents"
	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/tool/agenttool"
)

// Build 将移交节点挂到当前会话，工具节点只向父助手返回结果。
// configure 为每个节点独立选择模型和注册能力，生命周期由本轮调用方管理。
func Build(d *agents.Definition, configure func(*agents.Definition) (llmagent.Config, error)) (agent.Agent, error) {
	cfg, err := configure(d)
	if err != nil {
		return nil, err
	}
	cfg.Name = d.Name
	cfg.Description = d.Description
	cfg.Instruction = d.Instruction
	for _, child := range d.SubAgents {
		a, e := Build(child, configure)
		if e != nil {
			return nil, e
		}
		if child.AsTool {
			cfg.Tools = append(cfg.Tools, agenttool.New(a, &agenttool.Config{}))
		} else {
			cfg.SubAgents = append(cfg.SubAgents, a)
		}
	}
	return llmagent.New(cfg)
}
