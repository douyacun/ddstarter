package app

import (
	"context"
	"slices"

	pb "ddstarter/proto/gen/go/agent/v1"
	"ddstarter/agent_go/internal/adkruntime"
	"ddstarter/agent_go/internal/contract"
)

// generate 每次运行独立构造 ADK 和 MCP 客户端。仅在协商后投影受控的业务工具结果，模型文本不解释为 UI。
func (s *Engine) generate(ctx context.Context, u string, r *pb.Run) error {
	c, e := s.Conversation(ctx, u, r.SessionId)
	if e != nil {
		return e
	}
	a := s.cfg.Find(c.Agent)
	if !a.Visible(u) {
		return contract.Invalid
	}
	runtimeID, e := s.runtimeSession(ctx, u, a.Name, r)
	if e != nil {
		return e
	}
	prompt, e := s.withFiles(ctx, u, r)
	if e != nil {
		return e
	}
	update := func(delta string, fn func(*pb.Run), ui ...*pb.UIMessage) error {
		_, err := s.change(ctx, u, r.RunId, delta, func(x *pb.Run, _ string) (bool, error) {
			if x.State != "running" {
				return false, contract.Conflict
			}
			if fn != nil {
				fn(x)
			}
			return true, nil
		}, ui...)
		return err
	}
	if e = adkruntime.Run(ctx, &s.cfg, s.Sessions, s.modelTransport, u, runtimeID, r, a, prompt, update); e != nil {
		return e
	}
	x, _, e := s.Load(ctx, u, r.RunId, nil)
	if e != nil {
		return e
	}
	if x.State == "waiting" {
		return nil
	}
	if x.Text == "" {
		return contract.Busy
	}
	return nil
}

func (s *Engine) withFiles(ctx context.Context, u string, r *pb.Run) (string, error) {
	prompt := r.Prompt
	for _, f := range r.Files {
		_, b, e := s.Read(ctx, u, r.SessionId, f.Id)
		if e != nil {
			return "", e
		}
		prompt += "\n附件数据：" + string(b)
	}
	return prompt, nil
}

// 分支首次运行只继承分叉点之前的上下文。后续追问沿用对应 ADK 会话，不触碰其他版本。
func (s *Engine) runtimeSession(ctx context.Context, u, app string, r *pb.Run) (string, error) {
	tree, e := readTree(ctx, s.DB, u, r.SessionId)
	if e != nil {
		return "", e
	}
	n := tree.nodes[r.RunId]
	if n == nil {
		return "", contract.Denied
	}
	if n.runtime != n.id {
		return n.runtime, nil
	}
	var prefix []*pb.Run
	for p := n.parent; p != &tree.root && len(prefix) < s.cfg.Runtime.ContextTurns-1; p = p.parent {
		prior, _, e := s.Load(ctx, u, p.id, nil)
		if e != nil {
			return "", e
		}
		if prior.State != "completed" || prior.DirectAction || prior.Text == "" {
			continue
		}
		if len(prior.Files) > 0 {
			original, e := firstSnapshot(ctx, s.DB, p.id)
			if e != nil {
				return "", e
			}
			if original.State == "running" {
				continue
			}
			prior.Prompt, e = s.withFiles(ctx, u, original)
			if e != nil {
				return "", e
			}
		}
		prefix = append(prefix, prior)
	}
	slices.Reverse(prefix)
	if len(prefix) > 0 {
		if e = adkruntime.Seed(ctx, s.Sessions, app, u, n.runtime, prefix); e != nil {
			return "", e
		}
	}
	return n.runtime, nil
}
