package app

import (
	"context"
	"encoding/json"
	"time"

	"connectrpc.com/connect"
	"ddstarter/agent_go/internal/a2ui"
	"ddstarter/agent_go/internal/contract"
	"ddstarter/agent_go/internal/mcps"
	"ddstarter/agent_go/internal/observability"
	pb "ddstarter/proto/gen/go/agent/v1"
	"google.golang.org/protobuf/proto"
)

// sourceRole 只接受已完成的本人查询卡。版本来自持久事件，客户端无权选择目标或覆盖版本。
func (s *Engine) sourceRole(ctx context.Context, u string, m *pb.SubmitUIActionRequest) (*pb.Run, a2ui.RoleView, error) {
	var v a2ui.RoleView
	r, rev, e := s.Load(ctx, u, m.RunId, nil)
	if e != nil {
		return nil, v, e
	}
	a := m.Action
	if !a2ui.SupportsUI(u, r.Ui) || rev != s.cfg.Revision || r.State != "completed" || m.Revision < 3 || m.Revision > r.Sequence || a.SurfaceId != r.RunId+"-"+a2ui.ReadTool || a.SourceComponentId != "root" {
		return nil, v, contract.Conflict
	}
	var b []byte
	ev := new(pb.RunEvent)
	if s.DB.QueryRowContext(ctx, "SELECT payload FROM run_events WHERE rid=? AND seq=?", r.RunId, m.Revision).Scan(&b) != nil || proto.Unmarshal(b, ev) != nil || ev.RunId != r.RunId || ev.Sequence != m.Revision || ev.GetUi().GetToolName() != a2ui.ReadTool {
		return nil, v, contract.Conflict
	}
	var envelope struct {
		Version         string
		UpdateDataModel struct {
			SurfaceID, Path string
			Value           a2ui.RoleView
		}
	}
	if json.Unmarshal(ev.GetUi().GetPayload(), &envelope) != nil || envelope.Version != "v0.9" || envelope.UpdateDataModel.SurfaceID != a.SurfaceId || envelope.UpdateDataModel.Path != "/result" || !envelope.UpdateDataModel.Value.Valid() {
		return nil, v, contract.Conflict
	}
	return r, envelope.UpdateDataModel.Value, nil
}

// SubmitUIAction 沿用会话提交锁和请求键，仅首次取得运行的调用者执行一次工具。
// 直接请求已注册的确定性工具，不让模型重新解释角色、菜单或确认意图。
func (s *Engine) SubmitUIAction(ctx context.Context, q *connect.Request[pb.SubmitUIActionRequest]) (*connect.Response[pb.SubmitUIActionResponse], error) {
	u, e := owner(q)
	if e != nil {
		return nil, e
	}
	m := q.Msg
	a := m.Action
	if a == nil || !contract.KeyPattern.MatchString(m.RequestId) || !contract.KeyPattern.MatchString(m.RunId) || len(a.Timestamp) > 40 {
		return nil, contract.Invalid
	}
	if _, e = time.Parse(time.RFC3339Nano, a.Timestamp); e != nil {
		return nil, contract.Invalid
	}
	switch a.Name {
	case a2ui.ReadTool:
		if a.Context != nil {
			return nil, contract.Invalid
		}
	case a2ui.DraftTool:
		if a.Context == nil || !a2ui.ValidMenus(a.Context.Menus) {
			return nil, contract.Invalid
		}
	default:
		return nil, contract.Invalid
	}
	source, v, e := s.sourceRole(ctx, u, m)
	if e != nil {
		return nil, e
	}
	c, e := s.Conversation(ctx, u, source.SessionId)
	if e != nil {
		return nil, e
	}
	assistant := s.cfg.Find(c.Agent)
	if !assistant.Visible(u) || !assistant.AllowsTool(a.Name) {
		return nil, contract.Denied
	}
	args := map[string]any{"id": v.ID}
	prompt := "重新查询角色"
	if a.Name == a2ui.DraftTool {
		prompt = "生成角色菜单变更草案"
		args["version"] = v.Version
		args["menus"] = append([]int64{}, a.Context.Menus...)
	}
	req := &pb.CreateRunRequest{SessionId: source.SessionId, RequestId: m.RequestId, Prompt: prompt, Ui: source.Ui, ParentRunId: m.ParentRunId}
	fresh := false
	res, e := s.createRun(ctx, u, req, "action:"+businessInput(m), source.RunId, &fresh)
	if e != nil {
		return nil, e
	}
	r := res.Msg.Run
	if fresh {
		ctx, finish := s.tracing.Run(ctx, "ui_action", u, s.cfg.Revision, r)
		observability.Metadata(ctx, "agent", c.Agent)
		observability.Metadata(ctx, "source_run_id", source.RunId)
		raw, err := mcps.CallUI(ctx, u, r.RunId, a.Name, args)
		// 调用者断开也必须收尾，未知结果只允许查看原运行，不重放草案。
		end, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		messages, result := a2ui.ProjectCard(r, a.Name, raw)
		var out struct {
			Approval  *pb.Approval
			Unchanged bool
		}
		if json.Unmarshal(raw, &out) != nil {
			err = contract.Busy
		}
		runID := r.RunId
		r, e = s.change(end, u, runID, "", func(x *pb.Run, _ string) (bool, error) {
			if x.State != "running" {
				return false, nil
			}
			status := &pb.ToolStatus{Id: x.RunId, Name: a.Name, State: "completed"}
			x.Tools = append(x.Tools, status)
			switch {
			case err != nil || len(messages) == 0 && !(a.Name == a2ui.DraftTool && out.Unchanged):
				status.State = "failed"
				x.State = "failed"
				x.Reason = "操作未完成，请核对权限、角色版本和原任务"
			case a.Name == a2ui.ReadTool:
				x.State = "completed"
				x.Text = "角色已重新查询"
			case len(messages) == 0:
				x.State = "completed"
				x.Text = "菜单未发生变化"
				result = map[string]bool{"unchanged": true}
			default:
				x.State = "waiting"
				x.Approval = out.Approval
				x.Text = "请核对菜单变更草案"
			}
			return true, nil
		}, messages...)
		observability.CaptureUIAction(ctx, a.Name, args, result, r, e)
		finish(r, e)
		if e != nil {
			logLostResult(end, s, u, runID)
			return nil, e
		}
	}
	return connect.NewResponse(&pb.SubmitUIActionResponse{Run: r}), nil
}
