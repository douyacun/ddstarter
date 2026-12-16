package handler

import (
	"context"
	"errors"
	"net/http"
	"os"
	"strconv"
	"time"

	"connectrpc.com/connect"
	pb "ddstarter/api_go/gen/agent/v1"
	rpc "ddstarter/api_go/gen/agent/v1/agentv1connect"
	system "ddstarter/api_go/gen/system/v1/systemv1connect"
	"ddstarter/api_go/internal/cli"
	"ddstarter/api_go/internal/dao"
	"ddstarter/api_go/internal/delegation"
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
	path, h := rpc.NewAgentServiceHandler(g, connect.WithReadMaxBytes(128<<10))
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

// agentError 只放行业务错误，不向浏览器返回内网地址和连接详情。
func agentError(e error) error {
	if e == nil {
		return nil
	}
	switch connect.CodeOf(e) {
	case connect.CodeInvalidArgument, connect.CodePermissionDenied, connect.CodeFailedPrecondition, connect.CodeUnauthenticated:
		return e
	}
	return connect.NewError(connect.CodeUnavailable, errors.New("助手暂时不可用"))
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
	return connect.NewResponse(res.Msg), nil
}

// StreamEvents 订阅到期后由客户端续订；流内重新核验账号，撤权后不再转发内容。
func (g gateway) StreamEvents(ctx context.Context, q *connect.Request[pb.StreamEventsRequest], out *connect.ServerStream[pb.StreamEventsResponse]) error {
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
		if e = out.Send(stream.Msg()); e != nil {
			return e
		}
	}
	return agentError(stream.Err())
}

// ListAgents 经统一授权列出已授权助手。
func (g gateway) ListAgents(ctx context.Context, q *connect.Request[pb.ListAgentsRequest]) (*connect.Response[pb.ListAgentsResponse], error) {
	return relay(ctx, q, g.client.ListAgents)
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
	return relay(ctx, q, g.client.ListEvents)
}
