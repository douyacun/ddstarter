package handler

import (
	"context"
	"net/http"
	"os"
	"strconv"
	"time"

	"connectrpc.com/connect"
	pb "ddstarter/api_go/gen/agent/v1"
	rpc "ddstarter/api_go/gen/agent/v1/agentv1connect"
	common "ddstarter/api_go/gen/common/v1"
	system "ddstarter/api_go/gen/system/v1/systemv1connect"
	"ddstarter/api_go/internal/cli"
	"ddstarter/api_go/internal/dao"
	"ddstarter/api_go/internal/delegation"
	"ddstarter/api_go/internal/i18n"
	"ddstarter/api_go/internal/middleware"
)

// gateway 仅复用内网连接，不在客户端上缓存用户或会话。
type gateway struct{ client rpc.AgentServiceClient }

// memberChannel 只能由内部路由写入，浏览器不能用请求头选择主体类型。
type memberChannel struct{}

// RegisterAgent 延迟连接独立引擎，未启用或引擎停机不阻塞普通业务。
func RegisterAgent(mux *http.ServeMux) {
	if !middleware.AgentEnabled() {
		return
	}
	protocols := new(http.Protocols)
	protocols.SetUnencryptedHTTP2(true)
	protocols.SetHTTP2(true)
	client := &http.Client{Transport: &http.Transport{Protocols: protocols, ResponseHeaderTimeout: 125 * time.Second}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	g := gateway{rpc.NewAgentServiceClient(client, os.Getenv("DDSTARTER_AGENT_URL"), connect.WithGRPC())}
	path, h := rpc.NewAgentServiceHandler(g, connect.WithInterceptors(connect.UnaryInterceptorFunc(BaseResult)), connect.WithReadMaxBytes(128<<10))
	mux.Handle(path, h)
	if os.Getenv("DDSTARTER_MEMBER_ENABLED") == "1" && os.Getenv("DDSTARTER_MEMBER_AI") == "1" {
		mux.Handle("/api/member"+path, http.StripPrefix("/api/member", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "private, no-store")
			h.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), memberChannel{}, true)))
		})))
	}
	mux.HandleFunc("/internal/agent/mcp", businessCallback)
	mux.HandleFunc("/internal/agent/decision", businessCallback)
}

// assistantUser 每次按当前账号状态与有效角色复核入口权限。
func assistantUser(ctx context.Context, h http.Header) (string, error) {
	if ctx.Value(memberChannel{}) == true {
		a, _, err := dao.MemberActor(dao.MemberDB(ctx), h, false)
		if err != nil {
			return "", err
		}
		if a.Assistant != 1 {
			return "", forbidden()
		}
		return "member-" + strconv.FormatInt(a.ID, 10), nil
	}
	ctx, e := middleware.Identity(ctx, h.Get("Authorization"))
	if e != nil {
		return "", e
	}
	db := cli.CfDb.WithContext(ctx)
	ctx, e = middleware.Authorize(ctx, system.AccountServiceGetCurrentUserProcedure, db, false)
	if e != nil {
		return "", e
	}
	if !middleware.AllowAgent(ctx, db, false) {
		return "", forbidden()
	}
	return strconv.FormatInt(middleware.CtxUserId(ctx), 10), nil
}

// agentError 根据引擎契约映射公开错误，不解析提示文本或暴露内网连接详情。
func agentError(e error) error {
	if e == nil {
		return nil
	}
	status := connect.CodeOf(e)
	switch status {
	case connect.CodeInvalidArgument:
		return connect.NewError(status, i18n.AgentInvalid)
	case connect.CodePermissionDenied:
		return connect.NewError(status, i18n.AgentDenied)
	case connect.CodeFailedPrecondition:
		return connect.NewError(status, i18n.AgentConflict)
	case connect.CodeUnauthenticated:
		return connect.NewError(status, i18n.LoginRequired)
	default:
		return connect.NewError(connect.CodeUnavailable, i18n.AgentUnavailable)
	}
}

// checkAgentResult 在本地成功响应拦截器之前核验引擎结果，防止缺失字段被补成成功。
func checkAgentResult(msg any) error {
	result, ok := msg.(interface{ GetBaseResp() *common.BaseResp })
	if !ok || result.GetBaseResp() == nil {
		return connect.NewError(connect.CodeDataLoss, i18n.AgentResponse)
	}
	return nil
}

// relay 新建内部请求，仅转发契约内容和本次委托。
func relay[Q, R any](ctx context.Context, q *connect.Request[Q], call func(context.Context, *connect.Request[Q]) (*connect.Response[R], error)) (*connect.Response[R], error) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	actor, e := assistantUser(ctx, q.Header())
	if e != nil {
		return nil, e
	}
	req := connect.NewRequest(q.Msg)
	delegation.Sign(req.Header(), q.Spec().Procedure, actor, "", delegation.Body(q.Msg))
	res, e := call(ctx, req)
	if e != nil {
		return nil, agentError(e)
	}
	if e = checkAgentResult(res.Msg); e != nil {
		return nil, e
	}
	// 已生成的界面可能被重新打开。入口有效不代表仍能查看其业务结果。
	switch msg := any(res.Msg).(type) {
	case interface{ GetRun() *pb.Run }:
		e = authorizeHistory(ctx, q.Header(), msg.GetRun())
	case *pb.GetSessionResponse:
		e = authorizeHistory(ctx, q.Header(), msg.Runs...)
	}
	if e != nil {
		return nil, e
	}
	return connect.NewResponse(res.Msg), nil
}

// StreamEvents 订阅到期后由客户端续订；流内重新核验账号，撤权后不再转发内容。
func (g gateway) StreamEvents(ctx context.Context, q *connect.Request[pb.StreamEventsRequest], out *connect.ServerStream[pb.StreamEventsResponse]) (err error) {
	// 服务端流不经过一元拦截器，复用同一错误出口。
	defer func() { err = rpcError(err, q.Header().Get("Accept-Language")) }()
	ctx, cancel := context.WithTimeout(ctx, 130*time.Second)
	defer cancel()
	actor, e := assistantUser(ctx, q.Header())
	if e != nil {
		return e
	}
	req := connect.NewRequest(q.Msg)
	delegation.Sign(req.Header(), q.Spec().Procedure, actor, "", delegation.Body(q.Msg))
	stream, e := g.client.StreamEvents(ctx, req)
	if e != nil {
		return agentError(e)
	}
	defer stream.Close()
	for stream.Receive() {
		if _, e = assistantUser(ctx, q.Header()); e != nil {
			return e
		}
		if e = authorizeUIEvent(ctx, q.Header(), stream.Msg().Event); e != nil {
			return e
		}
		if e = checkAgentResult(stream.Msg()); e != nil {
			return e
		}
		if e = out.Send(stream.Msg()); e != nil {
			return e
		}
	}
	return agentError(stream.Err())
}

// ListAgents 经统一授权列出已授权助手。
func (g gateway) ListAgents(ctx context.Context, q *connect.Request[pb.ListAgentsRequest]) (*connect.Response[pb.ListAgentsResponse], error) {
	res, err := relay(ctx, q, g.client.ListAgents)
	if err != nil {
		return nil, err
	}
	// 快捷操作与实际工具复用权限检查，未获授权的入口不展示。
	for _, a := range res.Msg.Items {
		allowed := a.SkillActions[:0]
		for _, name := range a.SkillActions {
			if authorizeRoleTool(ctx, q.Header(), name) == nil {
				allowed = append(allowed, name)
			}
		}
		a.SkillActions = allowed
	}
	return res, nil
}

// CreateSession 经统一授权按请求键创建本人会话。
func (g gateway) CreateSession(ctx context.Context, q *connect.Request[pb.CreateSessionRequest]) (*connect.Response[pb.CreateSessionResponse], error) {
	return relay(ctx, q, g.client.CreateSession)
}

// ListSessions 经统一授权分页读取本人会话。
func (g gateway) ListSessions(ctx context.Context, q *connect.Request[pb.ListSessionsRequest]) (*connect.Response[pb.ListSessionsResponse], error) {
	return relay(ctx, q, g.client.ListSessions)
}

// GetSession 经统一授权读取本人会话的运行历史。
func (g gateway) GetSession(ctx context.Context, q *connect.Request[pb.GetSessionRequest]) (*connect.Response[pb.GetSessionResponse], error) {
	return relay(ctx, q, g.client.GetSession)
}

// CreateRun 经统一授权提交一轮对话，重复请求复用原任务，参数变化返回冲突。
func (g gateway) CreateRun(ctx context.Context, q *connect.Request[pb.CreateRunRequest]) (*connect.Response[pb.CreateRunResponse], error) {
	if !uiEnabled(ctx) && !(memberUIEnabled(ctx) && q.Msg.Ui.GetVersion() == "v0.9" && q.Msg.Ui.GetCatalogId() == memberTextCatalog) {
		q.Msg.Ui = nil
	}
	return relay(ctx, q, g.client.CreateRun)
}

// GetRun 经统一授权按归属读取运行快照。
func (g gateway) GetRun(ctx context.Context, q *connect.Request[pb.GetRunRequest]) (*connect.Response[pb.GetRunResponse], error) {
	return relay(ctx, q, g.client.GetRun)
}

// CancelRun 经统一授权请求停止执行，已提交的业务动作不会回滚。
func (g gateway) CancelRun(ctx context.Context, q *connect.Request[pb.CancelRunRequest]) (*connect.Response[pb.CancelRunResponse], error) {
	return relay(ctx, q, g.client.CancelRun)
}

// ConfirmRun 经统一授权对原确认引用提交决议，服务端核对版本与权限后生效。
func (g gateway) ConfirmRun(ctx context.Context, q *connect.Request[pb.ConfirmRunRequest]) (*connect.Response[pb.ConfirmRunResponse], error) {
	return relay(ctx, q, g.client.ConfirmRun)
}

// UploadFile 经统一授权在本人会话下保存文本附件。
func (g gateway) UploadFile(ctx context.Context, q *connect.Request[pb.UploadFileRequest]) (*connect.Response[pb.UploadFileResponse], error) {
	return relay(ctx, q, g.client.UploadFile)
}

// DownloadFile 经统一授权读取本会话已授权的文件。
func (g gateway) DownloadFile(ctx context.Context, q *connect.Request[pb.DownloadFileRequest]) (*connect.Response[pb.DownloadFileResponse], error) {
	return relay(ctx, q, g.client.DownloadFile)
}

// ListEvents 每页重新验证主体，移动端无需持有长期流连接。
func (g gateway) ListEvents(ctx context.Context, q *connect.Request[pb.ListEventsRequest]) (*connect.Response[pb.ListEventsResponse], error) {
	res, e := relay(ctx, q, g.client.ListEvents)
	if e != nil {
		return nil, e
	}
	for _, event := range res.Msg.Events {
		if e = authorizeUIEvent(ctx, q.Header(), event); e != nil {
			return nil, e
		}
	}
	return res, nil
}

const memberTextCatalog = "urn:ddstarter:member:text:1"

// memberUIEnabled 会员展示独立启用，不能通过此开关获得任何后台工具权限。
func memberUIEnabled(ctx context.Context) bool {
	return ctx.Value(memberChannel{}) == true && os.Getenv("DDSTARTER_MEMBER_A2UI") == "1"
}

// uiEnabled 仅允许管理端启用角色卡与业务动作。
func uiEnabled(ctx context.Context) bool {
	return ctx.Value(memberChannel{}) != true && os.Getenv("DDSTARTER_AGENT_A2UI") == "1"
}

// authorizeUIEvent 补发与直播使用同一判定，关闭后保留原序号，禁止重放旧卡片。
func authorizeUIEvent(ctx context.Context, h http.Header, event *pb.RunEvent) error {
	if event.GetUi() == nil {
		return authorizeHistory(ctx, h, event.GetSnapshot())
	}
	// 外层已按会员身份鉴权。只允许无动作的文本投影，未知来源降级为空增量。
	if memberUIEnabled(ctx) && event.GetUi().GetToolName() == "member_text" {
		return nil
	}
	if !uiEnabled(ctx) {
		event.Payload = &pb.RunEvent_Delta{Delta: ""}
		return nil
	}
	return authorizeUI(ctx, h, event.GetUi().GetToolName())
}

// authorizeUI 以当前身份核对工具注册表。交互入口无法绕过后台业务权限。
func authorizeUI(ctx context.Context, h http.Header, name string) error {
	if !uiEnabled(ctx) {
		return forbidden()
	}
	return authorizeRoleTool(ctx, h, name)
}

// authorizeHistory 角色草案要求读写两项权限，普通查询只需读。单页复用一次最严格的检查。
// 关闭 UI 后仍核对已发出的卡片所属运行，防止从历史快照读到已撤权的业务摘要。
func authorizeHistory(ctx context.Context, h http.Header, runs ...*pb.Run) error {
	name := ""
	for _, run := range runs {
		if run.GetUi() == nil {
			continue
		}
		if ctx.Value(memberChannel{}) == true {
			if run.Ui.CatalogId != memberTextCatalog || run.Ui.Version != "v0.9" || len(run.Tools) > 0 || run.Approval != nil {
				return forbidden()
			}
			if !memberUIEnabled(ctx) {
				run.Ui = nil
			}
			continue
		}
		for _, tool := range run.Tools {
			if tool.Name == "draft_role_menus" {
				return authorizeRoleTool(ctx, h, tool.Name)
			}
			if tool.Name == "read_role" {
				name = tool.Name
			}
		}
	}
	if name == "" {
		return nil
	}
	return authorizeRoleTool(ctx, h, name)
}

// authorizeRoleTool 使用本次请求的后台身份，避免会员账号与同编号管理员混用。
func authorizeRoleTool(ctx context.Context, h http.Header, name string) error {
	if ctx.Value(memberChannel{}) == true {
		return forbidden()
	}
	ctx, e := middleware.Identity(ctx, h.Get("Authorization"))
	if e != nil {
		return e
	}
	for _, tool := range businessTools {
		if tool.name == name && (name == "read_role" || name == "draft_role_menus") {
			_, e = tool.authorize(ctx)
			return e
		}
	}
	return forbidden()
}

// SubmitUIAction 只转发受限交互。实际调用工具仍需重新校验委托，写入仍须 ConfirmRun。
func (g gateway) SubmitUIAction(ctx context.Context, q *connect.Request[pb.SubmitUIActionRequest]) (*connect.Response[pb.SubmitUIActionResponse], error) {
	if e := authorizeUI(ctx, q.Header(), q.Msg.GetAction().GetName()); e != nil {
		return nil, e
	}
	return relay(ctx, q, g.client.SubmitUIAction)
}

// UpdateSession 转发本人会话的重命名和软删除。
func (g gateway) UpdateSession(ctx context.Context, q *connect.Request[pb.UpdateSessionRequest]) (*connect.Response[pb.UpdateSessionResponse], error) {
	return relay(ctx, q, g.client.UpdateSession)
}
