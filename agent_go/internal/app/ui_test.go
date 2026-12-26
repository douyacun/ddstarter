package app

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"connectrpc.com/connect"
	"ddstarter/agent_go/internal/a2ui"
	"ddstarter/agent_go/internal/contract"
	"ddstarter/agent_go/internal/delegation"
	"ddstarter/agent_go/internal/models"
	pb "ddstarter/proto/gen/go/agent/v1"
	rpc "ddstarter/proto/gen/go/agent/v1/agentv1connect"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

func uiCapability() *pb.UICapability {
	return &pb.UICapability{Version: "v0.9", CatalogId: a2ui.CatalogID}
}

// TestUICatalog 用前端共用的固定消息核对目录、降级和输入边界。
func TestUICatalog(t *testing.T) {
	if a2ui.SupportsUI("demo:1", nil) || a2ui.SupportsUI("demo:member-1", uiCapability()) || a2ui.SupportsUI("demo:1", &pb.UICapability{Version: "v0.9", CatalogId: "other"}) || a2ui.SupportsUI("demo:1", &pb.UICapability{Version: "v1.0", CatalogId: a2ui.CatalogID}) {
		t.Fatal("能力协商越界")
	}
	run := &pb.Run{RunId: "demo", Ui: uiCapability()}
	query, _ := json.Marshal(map[string]string{"result": `{"items":[{"name":"Demo","id":"42"}],"total":"1"}`})
	frames := a2ui.CardMessages(run, "list_users", query)
	if len(frames) != 3 || !bytes.Contains(frames[1].Payload, []byte("AdminQuery")) || bytes.Contains(frames[1].Payload, []byte("event")) || a2ui.CardMessages(run, "draft_create_user", query) != nil {
		t.Fatal("系统查询只能生成只读卡片")
	}
	good := a2ui.RoleView{ID: 88, Name: "示例", Menus: []int64{3}, Version: strings.Repeat("a", 64)}
	raw, _ := json.Marshal(good)
	draft, _ := json.Marshal(map[string]any{"before": []int{3}, "after": []int{8}, "approval": &pb.Approval{Id: "example", Digest: good.Version, ExpiresAt: time.Now().Add(time.Minute).UnixMilli()}})
	var lines []string
	for _, v := range append(a2ui.CardMessages(run, a2ui.ReadTool, raw), a2ui.CardMessages(run, a2ui.DraftTool, draft)...) {
		lines = append(lines, string(v.Payload))
	}
	want, err := os.ReadFile("testdata/a2ui-v0.9.jsonl")
	if err != nil || len(lines) != 6 || strings.Join(lines, "\n")+"\n" != string(want) {
		t.Fatal("协议样例与实际指令不一致", err)
	}
	for _, ids := range [][]int64{nil, {-1}, {1, 1}, {1 << 53}, make([]int64, 201)} {
		good.Menus = ids
		bad, _ := json.Marshal(good)
		if a2ui.CardMessages(run, a2ui.ReadTool, bad) != nil {
			t.Fatal("非法菜单仍生成界面")
		}
	}
	if a2ui.CardMessages(&pb.Run{}, a2ui.ReadTool, raw) != nil || a2ui.CardMessages(run, "unknown", raw) != nil || a2ui.CardMessages(run, a2ui.ReadTool, bytes.Repeat([]byte(" "), 33000)) != nil || a2ui.CardMessages(run, a2ui.DraftTool, raw) != nil {
		t.Fatal("非法输入未降级")
	}
}

// TestUIFlow 使用真实 ADK、MCP 传输、MySQL 和 Connect 流。模拟供应商只选择工具，展示数据必须来自签名工具结果。
func TestUIFlow(t *testing.T) {
	checkUIFlow(t, "")
}

// TestLiveUI 仅显式选择时发送合成角色示例，最多两次模型请求。工具和存储均留在测试环境。
func TestLiveUI(t *testing.T) {
	if os.Getenv("AGENT_LIVE_UI_TEST") != "1" {
		t.Skip("未开启 DeepSeek 合成界面验证")
	}
	if models.Key() == "" {
		t.Fatal("缺少模型凭据")
	}
	checkUIFlow(t, models.Key())
}

func checkUIFlow(t *testing.T, key string) {
	s := testEngine(t, "assistant")
	s.cfg.Runtime.MaxLLMCalls = 2
	s.cfg.Runtime.MaxOutputTokens = 256
	// 使用真实配置拼接的完整指令，包含最后一个 Skill 文件的末尾换行。
	expected := s.cfg.Find("assistant").Instruction
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	var calls, reads, drafts atomic.Int32
	s.modelTransport = transport(func(req *http.Request) (*http.Response, error) {
		var request struct {
			Messages []struct {
				Role    string
				Content json.RawMessage
			}
		}
		var system []string
		if err := json.NewDecoder(req.Body).Decode(&request); err != nil {
			return nil, err
		}
		for _, m := range request.Messages {
			if m.Role == "system" {
				var text string
				if err := json.Unmarshal(m.Content, &text); err != nil {
					return nil, err
				}
				system = append(system, text)
			}
		}
		if len(system) != 1 || system[0] != expected {
			t.Error("实际模型请求的系统提示词与助手及技能原文不一致")
		}
		delta := `{"content":"角色已查询","role":"assistant"}`
		reason := "stop"
		if calls.Add(1) == 1 {
			delta = `{"role":"assistant","tool_calls":[{"index":0,"id":"role","type":"function","function":{"name":"read_role","arguments":"{\"id\":88}"}}]}`
			reason = "tool_calls"
		}
		stream := `data: {"id":"demo","object":"chat.completion.chunk","choices":[{"index":0,"delta":` + delta + `,"finish_reason":null}]}

data: {"id":"demo","object":"chat.completion.chunk","choices":[{"index":0,"delta":{},"finish_reason":"` + reason + `"}],"usage":{"prompt_tokens":8,"completion_tokens":2,"total_tokens":10}}

data: [DONE]

`
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(stream)), Request: req}, nil
	})
	if key != "" {
		t.Setenv("DEEPSEEK_API_KEY", key)
		s.modelTransport = transport(func(req *http.Request) (*http.Response, error) {
			if calls.Add(1) > 2 {
				return nil, contract.Invalid
			}
			return http.DefaultTransport.RoundTrip(req)
		})
	}
	type obj = map[string]any
	hash := strings.Repeat("b", 64)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var m struct {
			ID     json.RawMessage
			Method string
			Params struct {
				Name, ProtocolVersion string
				Arguments             struct {
					ID      int
					Version string
					Menus   []int
				}
			}
		}
		b, _ := io.ReadAll(r.Body)
		if delegation.Verify(r.Header, r.URL.Path, b) != 1 || json.Unmarshal(b, &m) != nil || r.URL.Path != "/internal/agent/mcp" {
			w.WriteHeader(403)
			return
		}
		var out obj
		w.Header().Set("Content-Type", "application/json")
		switch m.Method {
		case "server/discover":
			_ = json.NewEncoder(w).Encode(obj{"jsonrpc": "2.0", "id": m.ID, "error": obj{"code": -32601, "message": "unknown"}})
			return
		case "initialize":
			out = obj{"protocolVersion": m.Params.ProtocolVersion, "capabilities": obj{"tools": obj{}}, "serverInfo": obj{"name": "demo", "version": "1"}}
		case "tools/list":
			out = obj{"tools": []obj{{"name": a2ui.ReadTool, "description": "查询角色", "inputSchema": obj{"type": "object", "properties": obj{"id": obj{"type": "integer"}}}}}}
		case "tools/call":
			if m.Params.Arguments.ID != 88 {
				t.Error("角色引用错误")
				w.WriteHeader(400)
				return
			}
			var data obj
			switch m.Params.Name {
			case a2ui.ReadTool:
				reads.Add(1)
				data = obj{"id": 88, "name": "示例", "menus": []int{3}, "version": hash, "private": "omit-me"}
			case a2ui.DraftTool:
				if m.Params.Arguments.Version != hash || len(m.Params.Arguments.Menus) != 1 || m.Params.Arguments.Menus[0] != 8 {
					t.Error("草案版本或目标错误")
				}
				drafts.Add(1)
				data = obj{"before": []int{3}, "after": []int{8}, "approval": obj{"id": "ref", "digest": hash, "expires_at": time.Now().Add(time.Minute).UnixMilli(), "summary": "合成草案"}}
			default:
				t.Error("执行了未注册动作")
				w.WriteHeader(400)
				return
			}
			out = obj{"structuredContent": data, "content": []obj{{"type": "text", "text": "ok"}}}
		default:
			w.WriteHeader(202)
			return
		}
		_ = json.NewEncoder(w).Encode(obj{"jsonrpc": "2.0", "id": m.ID, "result": out})
	}))
	defer srv.Close()
	t.Setenv("AGENT_API", srv.URL)
	session, e := s.CreateSession(ctx, signed(&pb.CreateSessionRequest{Agent: "assistant", RequestId: rand.Text()}))
	if e != nil {
		t.Fatal(e)
	}
	start, e := s.CreateRun(ctx, signed(&pb.CreateRunRequest{SessionId: session.Msg.Item.SessionId, RequestId: rand.Text(), Prompt: "请查询编号 88 的合成角色，仅返回名称", Ui: uiCapability()}))
	if e != nil {
		t.Fatal(e)
	}
	id := start.Msg.Run.RunId
	run, e := s.change(ctx, "demo:1", id, "", func(x *pb.Run, _ string) (bool, error) { x.State = "running"; return true, nil })
	if e != nil {
		t.Fatal(e)
	}
	if e = s.generate(ctx, "demo:1", run); e != nil {
		t.Fatalf("生成失败 %T，调用次数 %d", e, calls.Load())
	}
	run, e = s.change(ctx, "demo:1", id, "", func(x *pb.Run, _ string) (bool, error) { x.State = "completed"; return true, nil })
	if e != nil {
		t.Fatal(e)
	}
	// 断线后从同一游标独立读取两种传输，逐条核对字节、序号和事件归属。
	_, h := rpc.NewAgentServiceHandler(s)
	streamServer := httptest.NewServer(h)
	defer streamServer.Close()
	client := rpc.NewAgentServiceClient(streamServer.Client(), streamServer.URL)
	req := connect.NewRequest(&pb.StreamEventsRequest{RunId: id, AfterSequence: 1})
	delegation.Sign(req.Header(), rpc.AgentServiceStreamEventsProcedure, "1", "", delegation.Body(req.Msg))
	stream, e := client.StreamEvents(ctx, req)
	if e != nil {
		t.Fatal(e)
	}
	defer stream.Close()
	pos := int64(1)
	var rev int64
	count := 0
	for pos < run.Sequence {
		page, e := s.ListEvents(ctx, signed(&pb.ListEventsRequest{RunId: id, AfterSequence: pos}))
		if e != nil || len(page.Msg.Events) == 0 {
			t.Fatal("补发失败", e)
		}
		for _, v := range page.Msg.Events {
			pos++
			if !stream.Receive() || !proto.Equal(v, stream.Msg().Event) || v.Sequence != pos {
				t.Fatal("事件不连续", stream.Err())
			}
			if ui := v.GetUi(); ui != nil {
				count++
				rev = pos
				if bytes.Contains(ui.Payload, []byte("omit-me")) {
					t.Fatal("原始结果泄漏")
				}
			}
		}
	}
	if count != 3 || stream.Receive() || stream.Err() != nil {
		t.Fatal("界面事件数量错误", count, stream.Err())
	}
	action := &pb.SubmitUIActionRequest{RunId: id, Revision: rev, RequestId: rand.Text(), Action: &pb.UIAction{Name: a2ui.ReadTool, SurfaceId: id + "-" + a2ui.ReadTool, SourceComponentId: "root", Timestamp: time.Now().Format(time.RFC3339)}}
	submit := func(m *pb.SubmitUIActionRequest) (*pb.Run, error) {
		res, err := s.SubmitUIAction(ctx, signed(m))
		if err != nil {
			return nil, err
		}
		return res.Msg.Run, nil
	}
	for _, mutate := range []func(*pb.SubmitUIActionRequest){
		func(x *pb.SubmitUIActionRequest) { x.Revision-- }, func(x *pb.SubmitUIActionRequest) { x.Action.SurfaceId = "other" }, func(x *pb.SubmitUIActionRequest) { x.Action.Name = "confirm" }, func(x *pb.SubmitUIActionRequest) { x.Action.SourceComponentId = "other" }, func(x *pb.SubmitUIActionRequest) {
			x.Action.Name = a2ui.DraftTool
			x.Action.Context = &pb.UIContext{Menus: []int64{3, 3}}
		},
	} {
		bad := proto.Clone(action).(*pb.SubmitUIActionRequest)
		mutate(bad)
		if _, err := submit(bad); err == nil {
			t.Fatal("非法交互通过")
		}
	}
	other := signed(action)
	delegation.Sign(other.Header(), "", "2", "", delegation.Body(action))
	if _, err := s.SubmitUIAction(ctx, other); err == nil {
		t.Fatal("跨用户操作")
	}
	if _, err := s.SubmitUIAction(ctx, asMember(action)); err == nil {
		t.Fatal("会员操作")
	}
	if refreshed, e := submit(action); e != nil || refreshed.State != "completed" {
		t.Fatal("重查失败", e)
	}
	action.Action.Name = a2ui.DraftTool
	action.Action.Context = &pb.UIContext{Menus: []int64{8}}
	if _, err := submit(action); err == nil {
		t.Fatal("幂等键异参")
	}
	action.RequestId = rand.Text()
	results := make(chan *pb.Run, 4)
	for range 4 {
		go func() { x, _ := submit(action); results <- x }()
	}
	result, e := submit(action)
	if e != nil {
		t.Fatal(e)
	}
	for range 4 {
		if x := <-results; x.GetRunId() != result.RunId {
			t.Fatal("并发请求未复用")
		}
	}
	result, e = submit(action)
	if e != nil || result.State != "waiting" || result.Approval.GetId() != "ref" || reads.Load() != 2 || drafts.Load() != 1 || calls.Load() != 2 {
		t.Fatal("动作重复执行或跳过确认", e)
	}
	page, e := s.ListEvents(ctx, signed(&pb.ListEventsRequest{RunId: result.RunId}))
	if e != nil || len(page.Msg.Events) != 5 || page.Msg.Events[3].GetUi().GetToolName() != a2ui.DraftTool {
		t.Fatal("缺少草案事件", e)
	}

	// 卡片不能替代确认。拒绝后重复提交原动作也只能得到已有终态。
	no := false
	decision, e := s.ConfirmRun(ctx, signed(&pb.ConfirmRunRequest{RunId: result.RunId, ApprovalId: "ref", Digest: hash, Approve: &no}))
	if e != nil || decision.Msg.Run.State != "rejected" {
		t.Fatal("拒绝草案失败", e)
	}
	if retry, e := submit(action); e != nil || retry.State != "rejected" || drafts.Load() != 1 {
		t.Fatal("已拒绝的交互被重放")
	}
}

// TestUIExamples 用生成的 ProtoJSON 解码真实前端请求，确保样例中的字段和整数表示与契约一致。
func TestUIExamples(t *testing.T) {
	var examples struct {
		Capabilities []struct {
			Request  json.RawMessage
			Expected string
		}
		Submit       json.RawMessage
		InvalidMenus [][]int64
	}
	b, e := os.ReadFile("testdata/a2ui-v0.9-cases.json")
	if e != nil || json.Unmarshal(b, &examples) != nil || len(examples.Capabilities) != 3 {
		t.Fatal("样例缺失")
	}
	for _, c := range examples.Capabilities {
		var req pb.CreateRunRequest
		if protojson.Unmarshal(c.Request, &req) != nil || a2ui.SupportsUI("demo:1", req.Ui) != (c.Expected == "ui") {
			t.Fatal("协商结果不符")
		}
	}
	var action pb.SubmitUIActionRequest
	if protojson.Unmarshal(examples.Submit, &action) != nil || action.GetAction().GetName() != a2ui.DraftTool || action.Revision != 5 || len(action.Action.GetContext().GetMenus()) != 1 {
		t.Fatal("交互契约不符")
	}
	for _, ids := range examples.InvalidMenus {
		if a2ui.ValidMenus(ids) {
			t.Fatal("接受非法菜单")
		}
	}
}

// TestUIOutOfOrder 模拟存储中的序号与事件正文不一致，两个读取入口均须中止，不能越过缺口。
func TestUIOutOfOrder(t *testing.T) {
	s := testEngine(t, "assistant")
	ctx := t.Context()
	session, e := s.CreateSession(ctx, signed(&pb.CreateSessionRequest{Agent: "assistant", RequestId: rand.Text()}))
	if e != nil {
		t.Fatal(e)
	}
	created, e := s.CreateRun(ctx, signed(&pb.CreateRunRequest{SessionId: session.Msg.Item.SessionId, RequestId: rand.Text(), Prompt: "顺序样例", Ui: uiCapability()}))
	if e != nil {
		t.Fatal(e)
	}
	id := created.Msg.Run.RunId
	if _, e = s.CancelRun(ctx, signed(&pb.CancelRunRequest{RunId: id})); e != nil {
		t.Fatal(e)
	}
	b, _ := proto.Marshal(&pb.RunEvent{RunId: id, Sequence: 3})
	if _, e = s.DB.ExecContext(ctx, "UPDATE run_events SET payload=? WHERE rid=? AND seq=2", b, id); e != nil {
		t.Fatal(e)
	}
	if _, e = s.ListEvents(ctx, signed(&pb.ListEventsRequest{RunId: id, AfterSequence: 1})); e == nil {
		t.Fatal("分页跳过缺口")
	}
	_, h := rpc.NewAgentServiceHandler(s)
	srv := httptest.NewServer(h)
	defer srv.Close()
	q := connect.NewRequest(&pb.StreamEventsRequest{RunId: id, AfterSequence: 1})
	delegation.Sign(q.Header(), rpc.AgentServiceStreamEventsProcedure, "1", "", delegation.Body(q.Msg))
	stream, e := rpc.NewAgentServiceClient(srv.Client(), srv.URL).StreamEvents(ctx, q)
	if e != nil {
		t.Fatal(e)
	}
	defer stream.Close()
	if stream.Receive() || connect.CodeOf(stream.Err()) != connect.CodeUnavailable {
		t.Fatal("流式跳过缺口", stream.Err())
	}
}

// TestMemberCatalog 会员目录与三个客户端共用固定样例，空结果或非成功终态不生成卡片。
func TestMemberCatalog(t *testing.T) {
	r := &pb.Run{RunId: "demo", State: "completed", Text: "甲😊\n乙"}
	var frames []string
	for _, m := range a2ui.MemberFrames(r) {
		frames = append(frames, string(m.Payload))
	}
	expected, e := os.ReadFile("testdata/member-text-v0.9.jsonl")
	if e != nil || strings.Join(frames, "\n")+"\n" != string(expected) {
		t.Fatal("会员目录与端侧样例不一致", e)
	}
	r.State = "cancelled"
	if a2ui.MemberFrames(r) != nil {
		t.Fatal("取消后不可发布卡片")
	}
	r.State = "completed"
	r.Text = ""
	if a2ui.MemberFrames(r) != nil {
		t.Fatal("空正文不可发布卡片")
	}
}
