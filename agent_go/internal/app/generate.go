package app

import (
	"context"

	pb "ddstarter/agent_go/gen/agent/v1"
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
	prompt := r.Prompt
	for _, f := range r.Files {
		_, b, e := s.Read(ctx, u, r.SessionId, f.Id)
		if e != nil {
			return e
		}
		prompt += "\n附件数据：" + string(b)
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
	if e = adkruntime.Run(ctx, &s.cfg, s.Sessions, s.modelTransport, u, r, a, prompt, update); e != nil {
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
	if len(x.Text) <= 32768 {
		f, e := s.Upload(ctx, u, r.SessionId, "回复.txt", []byte(x.Text))
		if e != nil {
			return e
		}
		return update("", func(x *pb.Run) { x.Files = append(x.Files, f) })
	}
	return nil
}
