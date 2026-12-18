package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"connectrpc.com/connect"
	pb "ddstarter/agent_go/gen/agent/v1"
	"ddstarter/agent_go/internal/delegation"
	"google.golang.org/protobuf/proto"
)

// 首期只声明两种叶组件。由固定构造器产生指令，不接受模型提供的布局、URL 或可执行代码。
const catalogID = "urn:ddstarter:admin:roles:1"
const readTool = "read_role"
const draftTool = "draft_role_menus"

var versionHash = regexp.MustCompile("^[a-f0-9]{64}$")

const memberCatalog = "urn:ddstarter:member:text:1"

// supportsMemberUI 只允许签名会员协商本人的文本结果目录。
func supportsMemberUI(u string, c *pb.UICapability) bool {
	return strings.Contains(u, ":member-") && c.GetVersion() == "v0.9" && c.GetCatalogId() == memberCatalog
}

// supportsUI 后台业务卡和动作永远不匹配会员身份。
func supportsUI(u string, c *pb.UICapability) bool {
	return !strings.Contains(u, ":member-") && c.GetVersion() == "v0.9" && c.GetCatalogId() == catalogID
}

// roleView 只投影可展示字段。整数限制在 JS 精确范围，避免浏览器向错误对象提交。
type roleView struct {
	ID      int64   `json:"id"`
	Name    string  `json:"name"`
	Version string  `json:"version"`
	Menus   []int64 `json:"menus"`
}

func validMenus(ids []int64) bool {
	if len(ids) > 200 {
		return false
	}
	seen := map[int64]bool{}
	for _, id := range ids {
		if id <= 0 || id >= 1<<53 || seen[id] {
			return false
		}
		seen[id] = true
	}
	return true
}

func (v roleView) valid() bool {
	return v.ID > 0 && v.ID < 1<<53 && len(v.Name) <= 512 && versionHash.MatchString(v.Version) && v.Menus != nil && validMenus(v.Menus)
}

// cardMessages 只把经过类型投影的 MCP 结果编译为固定深度的目录组件。
// 每轮至多一份角色查询和一份审批预览，每份三条指令。整组通过后才能发布。
func cardMessages(r *pb.Run, name string, raw []byte) []*pb.UIMessage {
	if r.GetUi().GetCatalogId() != catalogID || len(raw) > 32<<10 {
		return nil
	}
	type obj = map[string]any
	surface := r.RunId + "-" + name
	root := obj{"id": "root", "value": obj{"path": "/result"}}
	fallback := "角色查询结果"
	var data any
	switch name {
	case readTool:
		var v roleView
		if json.Unmarshal(raw, &v) != nil || !v.valid() {
			return nil
		}
		data = v
		root["component"] = "RoleResult"
		root["refresh"] = obj{"event": obj{"name": readTool}}
		root["draft"] = obj{"event": obj{"name": draftTool, "context": obj{"menus": obj{"path": "/result/menus"}}}}
	case draftTool:
		var d struct {
			Approval      *pb.Approval
			Before, After []int64
		}
		if json.Unmarshal(raw, &d) != nil || d.Approval == nil || !keyPattern.MatchString(d.Approval.Id) || !versionHash.MatchString(d.Approval.Digest) || d.Approval.ExpiresAt <= time.Now().UnixMilli() || len(d.Approval.Summary) > 8192 || d.Before == nil || d.After == nil || !validMenus(d.Before) || !validMenus(d.After) {
			return nil
		}
		fallback = "菜单变更草案，请在原审批入口核对"
		root["component"] = "MenuDiff"
		data = obj{"before": d.Before, "after": d.After, "approvalId": d.Approval.Id}
	default:
		return nil
	}
	return surfaceFrames(surface, catalogID, name, fallback, root, data)
}

// memberFrames 只投影终态快照的统计。正文独立展示为纯文本，模型无法指定组件、动作或文件路径。
func memberFrames(r *pb.Run) []*pb.UIMessage {
	if r.State != "completed" || r.Text == "" {
		return nil
	}
	root := map[string]any{"id": "root", "component": "TextResult", "value": map[string]string{"path": "/result"}}
	data := map[string]int{"characters": utf8.RuneCountInString(r.Text), "lines": 1 + strings.Count(r.Text, "\n")}
	return surfaceFrames(r.RunId+"-member_text", memberCatalog, "member_text", "文本整理结果", root, data)
}

// surfaceFrames 两套目录共用固定的创建、绑定、赋值顺序。三帧必须一起发布。
func surfaceFrames(surface, catalogID, name, fallback string, root map[string]any, data any) []*pb.UIMessage {
	type obj = map[string]any
	cmds := []obj{
		{"createSurface": obj{"surfaceId": surface, "catalogId": catalogID}},
		{"updateComponents": obj{"surfaceId": surface, "components": []obj{root}}},
		{"updateDataModel": obj{"surfaceId": surface, "path": "/result", "value": data}},
	}
	var out []*pb.UIMessage
	for _, cmd := range cmds {
		cmd["version"] = "v0.9"
		b, e := json.Marshal(cmd)
		if e != nil || len(b) > 16<<10 {
			return nil
		}
		out = append(out, &pb.UIMessage{Payload: b, Fallback: fallback, ToolName: name})
	}
	return out
}

// sourceRole 只接受已完成的本人查询卡。版本来自持久事件，客户端无权选择目标或覆盖版本。
func (s *engine) sourceRole(ctx context.Context, u string, m *pb.SubmitUIActionRequest) (*pb.Run, roleView, error) {
	var v roleView
	r, rev, e := s.load(ctx, u, m.RunId, nil)
	if e != nil {
		return nil, v, e
	}
	a := m.Action
	if !supportsUI(u, r.Ui) || rev != s.revision || r.State != "completed" || m.Revision < 3 || m.Revision > r.Sequence || a.SurfaceId != r.RunId+"-"+readTool || a.SourceComponentId != "root" {
		return nil, v, conflict
	}
	var b []byte
	ev := new(pb.RunEvent)
	if s.db.QueryRowContext(ctx, "SELECT payload FROM run_events WHERE rid=? AND seq=?", r.RunId, m.Revision).Scan(&b) != nil || proto.Unmarshal(b, ev) != nil || ev.RunId != r.RunId || ev.Sequence != m.Revision || ev.GetUi().GetToolName() != readTool {
		return nil, v, conflict
	}
	var envelope struct {
		Version         string
		UpdateDataModel struct {
			SurfaceID, Path string
			Value           roleView
		}
	}
	if json.Unmarshal(ev.GetUi().GetPayload(), &envelope) != nil || envelope.Version != "v0.9" || envelope.UpdateDataModel.SurfaceID != a.SurfaceId || envelope.UpdateDataModel.Path != "/result" || !envelope.UpdateDataModel.Value.valid() {
		return nil, v, conflict
	}
	return r, envelope.UpdateDataModel.Value, nil
}

// SubmitUIAction 沿用会话提交锁和请求键，仅首次取得运行的调用者执行一次工具。
// 直接请求已注册的确定性工具，不让模型重新解释角色、菜单或确认意图。
func (s *engine) SubmitUIAction(ctx context.Context, q *connect.Request[pb.SubmitUIActionRequest]) (*connect.Response[pb.SubmitUIActionResponse], error) {
	u, e := owner(q)
	if e != nil {
		return nil, e
	}
	m := q.Msg
	a := m.Action
	if a == nil || !keyPattern.MatchString(m.RequestId) || !keyPattern.MatchString(m.RunId) || len(a.Timestamp) > 40 {
		return nil, invalid
	}
	if _, e = time.Parse(time.RFC3339Nano, a.Timestamp); e != nil {
		return nil, invalid
	}
	switch a.Name {
	case readTool:
		if a.Context != nil {
			return nil, invalid
		}
	case draftTool:
		if a.Context == nil || !validMenus(a.Context.Menus) {
			return nil, invalid
		}
	default:
		return nil, invalid
	}
	source, v, e := s.sourceRole(ctx, u, m)
	if e != nil {
		return nil, e
	}
	c, e := s.conversation(ctx, u, source.SessionId)
	if e != nil {
		return nil, e
	}
	assistant := s.cfg.find(c.Agent)
	if !assistant.visible(u) || !slices.Contains(assistant.Tools, a.Name) {
		return nil, denied
	}
	args := map[string]any{"id": v.ID}
	prompt := "重新查询角色"
	if a.Name == draftTool {
		prompt = "生成角色菜单变更草案"
		args["version"] = v.Version
		args["menus"] = append([]int64{}, a.Context.Menus...)
	}
	req := &pb.CreateRunRequest{SessionId: source.SessionId, RequestId: m.RequestId, Prompt: prompt, Ui: source.Ui}
	fresh := false
	res, e := s.createRun(ctx, u, req, "action:"+string(delegation.Body(m)), &fresh)
	if e != nil {
		return nil, e
	}
	r := res.Msg.Run
	if fresh {
		raw, err := callUI(ctx, u, r.RunId, a.Name, args)
		// 调用者断开也必须收尾，未知结果只允许查看原运行，不重放草案。
		end, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		messages := cardMessages(r, a.Name, raw)
		var out struct {
			Approval  *pb.Approval
			Unchanged bool
		}
		if json.Unmarshal(raw, &out) != nil {
			err = busy
		}
		runID := r.RunId
		r, e = s.change(end, u, runID, "", func(x *pb.Run, _ string) (bool, error) {
			if x.State != "running" {
				return false, nil
			}
			status := &pb.ToolStatus{Id: x.RunId, Name: a.Name, State: "completed"}
			x.Tools = append(x.Tools, status)
			switch {
			case err != nil || len(messages) == 0 && !(a.Name == draftTool && out.Unchanged):
				status.State = "failed"
				x.State = "failed"
				x.Reason = "操作未完成，请核对权限、角色版本和原任务"
			case a.Name == readTool:
				x.State = "completed"
				x.Text = "角色已重新查询"
			case len(messages) == 0:
				x.State = "completed"
				x.Text = "菜单未发生变化"
			default:
				x.State = "waiting"
				x.Approval = out.Approval
				x.Text = "请核对菜单变更草案"
			}
			return true, nil
		}, messages...)
		if e != nil {
			logLostResult(end, s, u, runID)
			return nil, e
		}
	}
	return connect.NewResponse(&pb.SubmitUIActionResponse{Run: r}), nil
}

// callUI 使用与 ADK 相同的项目签名和内部 MCP 入口。禁止重定向、重试和透传外部请求头。
func callUI(ctx context.Context, u, id, name string, args map[string]any) ([]byte, error) {
	type obj = map[string]any
	b, e := json.Marshal(obj{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": obj{"name": name, "arguments": args}})
	if e != nil {
		return nil, e
	}
	req, e := http.NewRequestWithContext(ctx, "POST", os.Getenv("AGENT_API")+"/internal/agent/mcp", bytes.NewReader(b))
	if e != nil {
		return nil, e
	}
	req.Header.Set("Content-Type", "application/json")
	client := privateClient()
	client.Timeout = 8 * time.Second
	client.Transport = adapt(http.DefaultTransport, u, id, 0)
	resp, e := client.Do(req)
	if e != nil {
		return nil, e
	}
	defer resp.Body.Close()
	var msg struct {
		ID     int
		Result struct {
			IsError           bool
			StructuredContent json.RawMessage
		}
	}
	body, e := io.ReadAll(io.LimitReader(resp.Body, 65537))
	if e != nil || len(body) > 65536 || resp.StatusCode != 200 || json.Unmarshal(body, &msg) != nil || msg.ID != 1 || msg.Result.IsError {
		return nil, busy
	}
	return msg.Result.StructuredContent, nil
}
