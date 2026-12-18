package app

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"connectrpc.com/connect"
	pb "ddstarter/agent_go/gen/agent/v1"
	rpc "ddstarter/agent_go/gen/agent/v1/agentv1connect"
	"ddstarter/agent_go/internal/a2ui"
	"ddstarter/agent_go/internal/contract"
	"ddstarter/agent_go/internal/delegation"
)

// TestSignature 核对委托内容、入口和项目边界。
func TestSignature(t *testing.T) {
	t.Setenv("DDSTARTER_AGENT_PROJECT", "first")
	t.Setenv("DDSTARTER_AGENT_KEY", rand.Text()+rand.Text())
	h := http.Header{}
	b := []byte("example")
	delegation.Sign(h, "read", "1", "a", b)
	if delegation.Verify(h, "read", b) != 1 || delegation.Verify(h, "write", b) != 0 || delegation.Verify(h, "read", nil) != 0 {
		t.Fatal("委托未绑定内容和方法")
	}
	t.Setenv("DDSTARTER_AGENT_PROJECT", "second")
	if delegation.Verify(h, "read", b) != 0 {
		t.Fatal("跨项目委托")
	}
	h.Set("X-Deadline", "1")
	if delegation.Verify(h, "read", b) != 0 {
		t.Fatal("过期委托")
	}
}

// testEngine 仅在显式初始化的测试库执行，文件单独存放，不连接真实模型。
func testEngine(t *testing.T, entry string) *Engine {
	t.Helper()
	dsn := os.Getenv("AGENT_TEST_DSN")
	if dsn == "" {
		t.Skip("需要 ddstarter_agent_test")
	}
	t.Setenv("AGENT_DSN", dsn)
	t.Setenv("AGENT_FILES", t.TempDir())
	t.Setenv("AGENT_CONFIG", "../../config/config.yaml")
	t.Setenv("DDSTARTER_AGENT_PROJECT", "demo")
	t.Setenv("DDSTARTER_AGENT_KEY", rand.Text()+rand.Text())
	t.Setenv("AGENT_API", "http://127.0.0.1:1")
	t.Setenv("DEEPSEEK_API_KEY", "offline")
	s, e := Open()
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { s.Files.Close(); s.DB.Close() })
	var db string
	if s.DB.QueryRow("SELECT DATABASE()").Scan(&db) != nil || db != "ddstarter_agent_test" {
		t.Fatal("仅允许独立测试库")
	}
	// 单入口项目仅运行选中受众的业务用例；独立树测试自行加载完整配置。
	if entry != "" && s.cfg.Find(entry) == nil {
		t.Skipf("当前项目未启用 %s 入口", entry)
	}
	return s
}

// TestRunLifecycle 在真实 MySQL 上并发创建，验证断线后重放、取消、重启和文件边界。
func TestRunLifecycle(t *testing.T) {
	s := testEngine(t, "assistant")
	ctx := t.Context()
	create := func() string {
		c, e := s.CreateSession(ctx, signed(&pb.CreateSessionRequest{Agent: "assistant", RequestId: rand.Text()}))
		if e != nil {
			t.Fatal(e)
		}
		return c.Msg.Item.SessionId
	}
	sid := create()
	f, e := s.UploadFile(ctx, signed(&pb.UploadFileRequest{SessionId: sid, Name: "测试.txt", Content: []byte("示例")}))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.DownloadFile(ctx, signed(&pb.DownloadFileRequest{SessionId: create(), FileId: f.Msg.File.Id})); e == nil {
		t.Fatal("跨会话下载")
	}
	q := signed(&pb.DownloadFileRequest{SessionId: sid, FileId: f.Msg.File.Id})
	delegation.Sign(q.Header(), "", "2", "", delegation.Body(q.Msg))
	if _, e = s.DownloadFile(ctx, q); e == nil {
		t.Fatal("跨用户下载")
	}
	if _, e = s.UploadFile(ctx, signed(&pb.UploadFileRequest{SessionId: sid, Name: "不可执行.sh", Content: []byte("示例")})); e == nil {
		t.Fatal("接受了非文本扩展名")
	}
	key := rand.Text()
	start := func(k, p string) (*connect.Response[pb.CreateRunResponse], error) {
		return s.CreateRun(ctx, signed(&pb.CreateRunRequest{RequestId: k, SessionId: sid, Prompt: p, FileIds: []string{f.Msg.File.Id}}))
	}
	ids := make(chan string, 6)
	for range 6 {
		go func() {
			r, e := start(key, "示例")
			if e != nil {
				ids <- ""
				return
			}
			ids <- r.Msg.Run.RunId
		}()
	}
	id := <-ids
	if id == "" {
		t.Fatal("创建失败")
	}
	for range 5 {
		if <-ids != id {
			t.Fatal("并发幂等键不一致")
		}
	}
	if _, e = start(key, "不同输入"); e == nil {
		t.Fatal("幂等键未绑定输入")
	}
	if _, e = start(rand.Text(), "并发"); e == nil {
		t.Fatal("同一会话重复运行")
	}
	// 先建立慢订阅者再断线，持久任务继续推进，重连只返回游标之后的事件。
	path, handler := rpc.NewAgentServiceHandler(s)
	mux := http.NewServeMux()
	mux.Handle(path, handler)
	srv := httptest.NewServer(mux)
	defer srv.Close()
	client := rpc.NewAgentServiceClient(srv.Client(), srv.URL)
	stream := func(pos int64) *connect.ServerStreamForClient[pb.StreamEventsResponse] {
		req := connect.NewRequest(&pb.StreamEventsRequest{RunId: id, AfterSequence: pos})
		delegation.Sign(req.Header(), rpc.AgentServiceStreamEventsProcedure, "1", "", delegation.Body(req.Msg))
		out, e := client.StreamEvents(ctx, req)
		if e != nil {
			t.Fatal(e)
		}
		return out
	}
	first := stream(0)
	if !first.Receive() || first.Msg().Event.Sequence != 1 {
		t.Fatal("首事件丢失")
	}
	first.Close()
	if _, e = s.change(ctx, "demo:1", id, "测试", func(r *pb.Run, _ string) (bool, error) { r.State = "running"; return true, nil }); e != nil {
		t.Fatal(e)
	}
	if e = s.recoverRuns(ctx); e != nil {
		t.Fatal(e)
	}
	sub := stream(1)
	defer sub.Close()
	if !sub.Receive() || sub.Msg().Event.GetDelta() != "测试" || !sub.Receive() || sub.Msg().Event.GetSnapshot().State != "interrupted" || sub.Receive() || sub.Err() != nil {
		t.Fatal("续订事件不一致")
	}
	r, e := start(rand.Text(), "取消")
	if e != nil {
		t.Fatal(e)
	}
	if res, e := s.CancelRun(ctx, signed(&pb.CancelRunRequest{RunId: r.Msg.Run.RunId})); e != nil || res.Msg.Run.State != "cancelled" {
		t.Fatal("未取消")
	}
}

// TestOfflineADK 通过模拟供应商的流式响应验证真实 ADK、用量与产物，不发起外部请求。
func TestOfflineADK(t *testing.T) {
	s := testEngine(t, "assistant")
	s.cfg.Assistants[0].Tools = nil
	s.cfg.Runtime.MaxOutputTokens = 321
	s.cfg.Models["flash"] = "deepseek-example"
	c, e := s.CreateSession(t.Context(), signed(&pb.CreateSessionRequest{Agent: "assistant", RequestId: rand.Text()}))
	if e != nil {
		t.Fatal(e)
	}
	x, e := s.CreateRun(t.Context(), signed(&pb.CreateRunRequest{SessionId: c.Msg.Item.SessionId, RequestId: rand.Text(), Prompt: "合成数据"}))
	if e != nil {
		t.Fatal(e)
	}
	s.modelTransport = transport(func(req *http.Request) (*http.Response, error) {
		b, _ := io.ReadAll(req.Body)
		if !bytes.Contains(b, []byte(`"max_tokens":321`)) || !bytes.Contains(b, []byte(`"model":"deepseek-example"`)) || !bytes.Contains(b, []byte(`"thinking":{"type":"disabled"}`)) || req.Header.Get("X-Delegation") != "" {
			return nil, errors.New("模型请求配置错误")
		}
		const stream = `data: {"id":"test","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"role":"assistant","content":"示例"},"finish_reason":null}]}

data: {"id":"test","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"content":"回复"},"finish_reason":null}]}

data: {"id":"test","object":"chat.completion.chunk","choices":[{"index":0,"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":15,"completion_tokens":4,"total_tokens":19}}

data: [DONE]

`
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(stream)), Request: req}, nil
	})
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	done := make(chan struct{})
	go func() { defer close(done); s.work(ctx) }()
	defer func() { cancel(); <-done }()
	for ctx.Err() == nil {
		r, _, e := s.Load(ctx, "demo:1", x.Msg.Run.RunId, nil)
		if e != nil {
			t.Fatal(e)
		}
		if r.State == "completed" {
			if r.Text != "示例回复" || len(r.Usage) != 1 || r.Usage[0].GetInputTokens() != 15 || len(r.Files) != 1 {
				t.Fatal("消息或用量重复、产物丢失")
			}
			return
		}
		if r.State == "failed" {
			t.Fatal("离线生成失败")
		}
		time.Sleep(40 * time.Millisecond)
	}
	t.Fatal("模型调用超时")
}

// TestDecisionRecovery 模拟业务已提交而回执丢失。重启后只核对原决议，不能换成另一个操作。
func TestDecisionRecovery(t *testing.T) {
	s := testEngine(t, "assistant")
	ctx := t.Context()
	c, e := s.CreateSession(ctx, signed(&pb.CreateSessionRequest{Agent: "assistant", RequestId: rand.Text()}))
	if e != nil {
		t.Fatal(e)
	}
	x, e := s.CreateRun(ctx, signed(&pb.CreateRunRequest{SessionId: c.Msg.Item.SessionId, RequestId: rand.Text(), Prompt: "合成请求"}))
	if e != nil {
		t.Fatal(e)
	}
	id := x.Msg.Run.RunId
	a := &pb.Approval{Id: rand.Text(), Digest: contract.Digest([]byte("操作")), ExpiresAt: time.Now().Add(time.Minute).UnixMilli()}
	_, e = s.change(ctx, "demo:1", id, "", func(r *pb.Run, _ string) (bool, error) { r.State = "waiting"; r.Approval = a; return true, nil })
	if e != nil {
		t.Fatal(e)
	}
	yes := true
	req := &pb.ConfirmRunRequest{RunId: id, ApprovalId: a.Id, Approve: &yes, Digest: "错误摘要"}
	if _, e = s.ConfirmRun(ctx, signed(req)); e == nil {
		t.Fatal("未拒绝错误摘要")
	}
	req.Digest = a.Digest
	revision := s.cfg.Revision
	s.cfg.Revision = contract.Digest([]byte("技能已更新"))
	if _, err := s.ConfirmRun(ctx, signed(req)); err == nil {
		t.Fatal("配置已变化仍接受旧草案")
	}
	s.cfg.Revision = revision
	q := signed(req)
	delegation.Sign(q.Header(), "", "2", "", delegation.Body(req))
	if _, e = s.ConfirmRun(ctx, q); e == nil {
		t.Fatal("跨用户决议")
	}
	if _, e = s.ConfirmRun(ctx, signed(req)); e != nil {
		t.Fatal(e)
	}
	if _, e = s.CancelRun(ctx, signed(&pb.CancelRunRequest{RunId: id})); e == nil {
		t.Fatal("决议处理中不能撤销")
	}
	var count atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if r.Header.Get("X-Run") != id || delegation.Verify(r.Header, "/internal/agent/decision", b) != 1 || !bytes.Contains(b, []byte(a.Digest)) {
			w.WriteHeader(403)
			return
		}
		if count.Add(1) == 1 {
			w.WriteHeader(503)
			return
		}
		_, _ = io.WriteString(w, "committed")
	}))
	defer srv.Close()
	t.Setenv("AGENT_API", srv.URL)
	s.decide(ctx, "demo:1", id)
	if e = s.recoverRuns(ctx); e != nil {
		t.Fatal(e)
	}
	r, _, e := s.Load(ctx, "demo:1", id, nil)
	if e != nil || r.State != "deciding" {
		t.Fatal("回执未知时误报终态")
	}
	s.decide(ctx, "demo:1", id)
	s.decide(ctx, "demo:1", id)
	res, e := s.ConfirmRun(ctx, signed(req))
	if e != nil || res.Msg.Run.State != "completed" || count.Load() != 2 {
		t.Fatal("未正确恢复决议")
	}
}

// TestProviderFailure 真实 ADK 经过错误响应时只记录安全提示，拒绝把供应商返回内容写到公开快照。
func TestProviderFailure(t *testing.T) {
	s := testEngine(t, "assistant")
	s.cfg.Assistants[0].Tools = nil
	s.modelTransport = transport(func(req *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 401, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"error":{"message":"provider-private-example"}}`)), Request: req}, nil
	})
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	c, e := s.CreateSession(ctx, signed(&pb.CreateSessionRequest{Agent: "assistant", RequestId: rand.Text()}))
	if e != nil {
		t.Fatal(e)
	}
	x, e := s.CreateRun(ctx, signed(&pb.CreateRunRequest{SessionId: c.Msg.Item.SessionId, RequestId: rand.Text(), Prompt: "示例"}))
	if e != nil {
		t.Fatal(e)
	}
	done := make(chan struct{})
	go func() { defer close(done); s.work(ctx) }()
	defer func() { cancel(); <-done }()
	for ctx.Err() == nil {
		r, _, e := s.Load(ctx, "demo:1", x.Msg.Run.RunId, nil)
		if e != nil {
			t.Fatal(e)
		}
		if r.State == "failed" {
			if r.Reason == "" || strings.Contains(r.String(), "provider-private-example") {
				t.Fatal("未正确脱敏")
			}
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("错误响应未结束任务")
}

// asMember 用与后台相同数字的会员身份模拟网关委托，验证两类资源不可互访。
func asMember[T any](v *T) *connect.Request[T] {
	q := connect.NewRequest(v)
	delegation.Sign(q.Header(), "", "member-1", "", delegation.Body(v))
	return q
}

// TestMemberIsolation 校验会员助手与管理助手的入口和会话隔离。
func TestMemberIsolation(t *testing.T) {
	s := testEngine(t, "member")
	ctx := t.Context()
	agents, e := s.ListAgents(ctx, asMember(&pb.ListAgentsRequest{}))
	if e != nil || len(agents.Msg.Items) != 1 || agents.Msg.Items[0].Name != "member" {
		t.Fatal("会员助手范围错误", e)
	}
	if _, e = s.CreateSession(ctx, asMember(&pb.CreateSessionRequest{Agent: "assistant", RequestId: rand.Text()})); e == nil {
		t.Fatal("会员进入管理端助手")
	}
	c, e := s.CreateSession(ctx, asMember(&pb.CreateSessionRequest{Agent: "member", RequestId: rand.Text()}))
	if e != nil {
		t.Fatal(e)
	}
	id := c.Msg.Item.SessionId
	if _, e = s.GetSession(ctx, signed(&pb.GetSessionRequest{SessionId: id})); e == nil {
		t.Fatal("管理员读取会员会话")
	}
	f, e := s.UploadFile(ctx, asMember(&pb.UploadFileRequest{SessionId: id, Name: "测试.txt", Content: []byte("合成测试内容")}))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.DownloadFile(ctx, signed(&pb.DownloadFileRequest{SessionId: id, FileId: f.Msg.File.Id})); e == nil {
		t.Fatal("管理员读取会员文件")
	}
	r, e := s.CreateRun(ctx, asMember(&pb.CreateRunRequest{SessionId: id, RequestId: rand.Text(), Prompt: "合成测试内容"}))
	if e != nil {
		t.Fatal(e)
	}
	rid := r.Msg.Run.RunId
	events, e := s.ListEvents(ctx, asMember(&pb.ListEventsRequest{RunId: rid}))
	if e != nil || len(events.Msg.Events) != 1 || events.Msg.Events[0].Sequence != 1 {
		t.Fatal("首事件丢失", e)
	}
	if _, e = s.ListEvents(ctx, signed(&pb.ListEventsRequest{RunId: rid})); e == nil {
		t.Fatal("跨身份补发事件")
	}
	if _, e = s.ListEvents(ctx, asMember(&pb.ListEventsRequest{RunId: rid, AfterSequence: 2})); e == nil {
		t.Fatal("接受超前游标")
	}
	if _, e = s.CancelRun(ctx, asMember(&pb.CancelRunRequest{RunId: rid})); e != nil {
		t.Fatal(e)
	}
	events, e = s.ListEvents(ctx, asMember(&pb.ListEventsRequest{RunId: rid, AfterSequence: 1}))
	if e != nil || len(events.Msg.Events) != 1 || events.Msg.Events[0].Sequence != 2 {
		t.Fatal("续订游标未生效", e)
	}
}

// TestMemberTextSurface 核对独立目录、终态补发、来源绑定与会员动作隔离。
func TestMemberTextSurface(t *testing.T) {
	s := testEngine(t, "member")
	ctx := t.Context()
	cap := &pb.UICapability{Version: "v0.9", CatalogId: a2ui.MemberCatalog}
	if a2ui.SupportsMemberUI("demo:1", cap) || a2ui.SupportsUI("demo:member-1", cap) || a2ui.SupportsMemberUI("demo:member-1", uiCapability()) {
		t.Fatal("目录串用")
	}
	c, e := s.CreateSession(ctx, asMember(&pb.CreateSessionRequest{Agent: "member", RequestId: rand.Text()}))
	if e != nil {
		t.Fatal(e)
	}
	r, e := s.CreateRun(ctx, asMember(&pb.CreateRunRequest{SessionId: c.Msg.Item.SessionId, RequestId: rand.Text(), Prompt: "整理", Ui: cap}))
	if e != nil {
		t.Fatal(e)
	}
	id := r.Msg.Run.RunId
	for _, state := range []string{"running", "completed"} {
		_, e = s.change(ctx, "demo:member-1", id, "", func(x *pb.Run, _ string) (bool, error) { x.State = state; x.Text = "甲😊\n乙"; return true, nil })
		if e != nil {
			t.Fatal(e)
		}
	}
	page, e := s.ListEvents(ctx, asMember(&pb.ListEventsRequest{RunId: id, AfterSequence: 2}))
	if e != nil || len(page.Msg.Events) != 4 {
		t.Fatal("终态补发缺失", e)
	}
	for i, ev := range page.Msg.Events[:3] {
		if ev.Sequence != int64(i+3) || ev.GetUi().GetToolName() != "member_text" || bytes.Contains(ev.GetUi().Payload, []byte("甲")) {
			t.Fatal("会员投影错误")
		}
	}
	if !bytes.Contains(page.Msg.Events[2].GetUi().Payload, []byte(`"characters":4,"lines":2`)) || page.Msg.Events[3].GetSnapshot().GetState() != "completed" {
		t.Fatal("文本统计或终态错误")
	}
	if _, e = s.SubmitUIAction(ctx, asMember(&pb.SubmitUIActionRequest{RunId: id, Revision: 5, RequestId: rand.Text(), Action: &pb.UIAction{Name: a2ui.ReadTool, SurfaceId: id + "-member_text", SourceComponentId: "root", Timestamp: time.Now().UTC().Format(time.RFC3339)}})); e == nil {
		t.Fatal("会员越权执行后台动作")
	}
}
