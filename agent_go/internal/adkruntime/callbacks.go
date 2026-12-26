package adkruntime

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"ddstarter/agent_go/internal/a2ui"
	"ddstarter/agent_go/internal/agents"
	"ddstarter/agent_go/internal/config"
	"ddstarter/agent_go/internal/contract"
	"ddstarter/agent_go/internal/mcps"
	"ddstarter/agent_go/internal/models"
	"ddstarter/agent_go/internal/observability"
	pb "ddstarter/proto/gen/go/agent/v1"
	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/genai"
)

// withBeijingTime 仅复制本轮最近的用户文本，避免修改历史、附件和工具回执。
func withBeijingTime(history []*genai.Content, now time.Time) []*genai.Content {
	for i := len(history) - 1; i >= 0; i-- {
		c := history[i]
		if c.Role == "user" && len(c.Parts) == 1 && c.Parts[0].Text != "" {
			out := slices.Clone(history)
			stamp := now.Format("\n\n系统时间：2006-01-02 15:04:05\n时区：Asia/Shanghai (UTC-07:00)")
			out[i] = genai.NewContentFromText(c.Parts[0].Text+stamp, genai.RoleUser)
			return out
		}
	}
	return history
}

// stripIdentity 只移除 ADK 按节点名称和描述生成的独立段落，保留业务指令和移交说明。
func stripIdentity(req *model.LLMRequest, a *agents.Definition) {
	if req.Config == nil || req.Config.SystemInstruction == nil {
		return
	}
	identity := fmt.Sprintf("You are an agent. Your internal name is %q.", a.Name)
	if a.Description != "" {
		identity += fmt.Sprintf(" The description about you is %q.", a.Description)
	}
	for _, part := range req.Config.SystemInstruction.Parts {
		if part == nil {
			continue
		}
		// ADK 在原文后追加两个换行，Skill 自身的换行必须原样保留。
		marker := "\n\n" + identity
		if i := strings.LastIndex(part.Text, marker); i >= 0 {
			tail := part.Text[i+len(marker):]
			if tail == "" || strings.HasPrefix(tail, "\n\n") {
				part.Text = part.Text[:i] + tail
				return
			}
		}
		if part.Text == identity || strings.HasPrefix(part.Text, identity+"\n\n") {
			part.Text = strings.TrimPrefix(part.Text[len(identity):], "\n\n")
			return
		}
	}
}

// buildTree 为每个节点装配独立模型和工具，整轮共享预算、审批状态与事件写入。
// register 在构建期间登记客户端，后续节点装配失败也由调用方关闭已创建的连接。
func buildTree(cfgProject *config.Config, ctx context.Context, u string, r *pb.Run, root *agents.Definition, client *http.Client, update Update, register func(io.Closer)) (agent.Agent, error) {
	zone, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		return nil, err
	}
	now := time.Now().In(zone)
	var mu sync.Mutex
	var approval *pb.Approval
	toolStarts := map[string]time.Time{}
	displayed := map[string]bool{}
	var call int

	return Build(root, func(a *agents.Definition) (llmagent.Config, error) {
		name := cfgProject.Models[a.Model]
		llm, e := models.New(ctx, name, client)
		if e != nil {
			return llmagent.Config{}, e
		}

		cfg := llmagent.Config{Model: llm}
		var started time.Time
		var sequence int
		cfg.BeforeModelCallbacks = []llmagent.BeforeModelCallback{func(_ agent.Context, req *model.LLMRequest) (*model.LLMResponse, error) {
			mu.Lock()
			defer mu.Unlock()
			if approval != nil || call >= cfgProject.Runtime.MaxLLMCalls {
				return nil, contract.Conflict
			}
			stripIdentity(req, a)
			req.Contents = withBeijingTime(compact(req.Contents, cfgProject.Runtime.ContextTurns), now)
			started = time.Now()
			call++
			sequence = call
			return nil, nil
		}}
		// 工具型子助手的事件不一定出现在外层流中，在每个节点的回调记录实际模型。
		cfg.AfterModelCallbacks = []llmagent.AfterModelCallback{func(_ agent.Context, ev *model.LLMResponse, err error) (*model.LLMResponse, error) {
			if err != nil || ev == nil {
				return nil, err
			}
			mu.Lock()
			defer mu.Unlock()
			// 只在模型的最终事件记录一次用量。供应商未上报时保留调用编号，计数字段留空。
			if meta := ev.UsageMetadata; !ev.Partial && sequence > 0 && (meta != nil || ev.Content != nil && ev.Content.Role == "model") {
				v := &pb.Usage{Id: fmt.Sprintf("%s-%d", r.RunId, sequence), Model: name, ElapsedMs: time.Since(started).Milliseconds()}
				if meta != nil && meta.PromptTokenCount > 0 {
					v.InputTokens = &meta.PromptTokenCount
				}
				if meta != nil && meta.CandidatesTokenCount > 0 {
					v.OutputTokens = &meta.CandidatesTokenCount
				}
				sequence = 0
				if e := update("", func(x *pb.Run) { x.Usage = append(x.Usage, v) }); e != nil {
					return nil, e
				}
			}
			return nil, nil
		}}
		// 仅信任本次签名会话发现的工具。禁止子助手以同名结果伪造审批。
		var discovered sync.Map
		trusted := func(t tool.Tool) bool { _, ok := discovered.Load(t.Name()); return ok }
		if len(a.Tools) > 0 {
			set, closer, err := mcps.Tools(u, r.RunId, func(_ agent.ReadonlyContext, t tool.Tool) bool {
				name := t.Name()
				if name == "transfer_to_agent" || !a.AllowsTool(name) {
					return false
				}
				for _, child := range a.SubAgents {
					if child.Name == name {
						return false
					}
				}
				discovered.Store(name, true)
				return true
			})
			if err != nil {
				return llmagent.Config{}, err
			}
			register(closer)
			cfg.Toolsets = []tool.Toolset{set}
			toolIDs := map[string]string{}
			cfg.BeforeToolCallbacks = []llmagent.BeforeToolCallback{func(ac agent.Context, t tool.Tool, _ map[string]any) (map[string]any, error) {
				// 仅信任当前节点注册的业务工具，子助手返回值不能生成审批和卡片。
				if !trusted(t) {
					return nil, nil
				}
				mu.Lock()
				defer mu.Unlock()
				if approval != nil {
					return nil, contract.Conflict
				}
				id := rand.Text()
				toolStarts[id] = time.Now()
				toolIDs[ac.FunctionCallID()] = id
				return nil, update("", func(x *pb.Run) {
					x.Tools = append(x.Tools, &pb.ToolStatus{Id: id, Name: t.Name(), State: "running"})
				})
			}}
			cfg.AfterToolCallbacks = []llmagent.AfterToolCallback{func(ac agent.Context, t tool.Tool, _, result map[string]any, err error) (map[string]any, error) {
				// 仅信任当前节点注册的业务工具，子助手返回值不能生成审批和卡片。
				if !trusted(t) {
					return nil, nil
				}
				mu.Lock()
				defer mu.Unlock()
				var output struct{ Approval *pb.Approval }
				b, _ := json.Marshal(result["output"])
				_ = json.Unmarshal(b, &output)
				if err == nil && output.Approval != nil && output.Approval.Id != "" && output.Approval.Digest != "" {
					approval = output.Approval
				}
				// 每类工具只首次发布完整卡片，永不接受模型自填的指令或工具参数作为展示证据。
				var messages []*pb.UIMessage
				if err == nil && !displayed[t.Name()] {
					messages = a2ui.CardMessages(r, t.Name(), b)
					displayed[t.Name()] = len(messages) > 0
				}
				return nil, update("", func(x *pb.Run) {
					for _, v := range x.Tools {
						if v.Id == toolIDs[ac.FunctionCallID()] && v.State == "running" {
							v.State = "completed"
							if err != nil {
								v.State = "failed"
							}
							v.ElapsedMs = time.Since(toolStarts[v.Id]).Milliseconds()
							break
						}
					}
					if approval != nil {
						x.Approval = approval
						x.State = "waiting"
					}
				}, messages...)
			}}
		}
		cfg.AfterToolCallbacks = append([]llmagent.AfterToolCallback{observability.CaptureTool}, cfg.AfterToolCallbacks...)
		return cfg, nil
	})
}
