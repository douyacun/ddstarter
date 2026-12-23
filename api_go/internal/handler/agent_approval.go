package handler

import (
	"context"
	"encoding/json"
	"time"

	"connectrpc.com/connect"
	"ddstarter/api_go/config"
	agentpb "ddstarter/proto/gen/go/agent/v1"
	pb "ddstarter/proto/gen/go/system/v1"
	"ddstarter/api_go/internal/cli"
	"ddstarter/api_go/internal/dao"
	"ddstarter/api_go/internal/middleware"
	"ddstarter/api_go/internal/model"
)

// approvalProof 只在 API 侧短暂保留会话指纹及必要的 RSA 密文，禁止传给模型或写入审计。
type approvalProof struct {
	Session  string
	Password string
	Next     string
	before   json.RawMessage
}

func proofKey(f *model.AdminAgentConfirmation) string {
	return config.App.Redis.Key("agent:approval:" + f.Approval + ":" + f.Digest)
}

// verifyApproval 先核实当前登录人、草案归属和摘要。高风险操作复用登录验证码及失败限流。
func verifyApproval(ctx context.Context, q *connect.Request[agentpb.ConfirmRunRequest]) (err error) {
	if ctx.Value(memberChannel{}) == true {
		return forbidden()
	}
	if _, e := assistantUser(ctx, q.Header()); e != nil {
		return e
	}
	ctx, e := middleware.Identity(ctx, q.Header().Get("Authorization"))
	if e != nil {
		return e
	}
	actor := middleware.CtxUserId(ctx)
	f := &model.AdminAgentConfirmation{Actor: actor, RunID: q.Msg.RunId, Approval: q.Msg.ApprovalId, Digest: q.Msg.Digest}
	if dao.ReadDecision(cli.Session(ctx), f, false) != nil || dao.Fingerprint(f.Payload) != f.Digest {
		return forbidden()
	}
	if f.Committed == 1 {
		return nil
	}
	var change adminChange
	if json.Unmarshal(f.Payload, &change) != nil || time.Now().UnixMilli() >= f.Expires {
		return forbidden()
	}
	defer func() {
		if err != nil {
			_ = auditTool(ctx, f.RunID, change.Tool, "approval_denied", targetID(change.After))
		}
	}()
	if e := authorizeTool(ctx, q.Header(), change.Tool); e != nil {
		return e
	}
	proof := approvalProof{Session: middleware.SessionDigest(ctx)}
	if requiresVerification(change.Tool) {
		u, e := dao.AdminUser.GetByUserId(ctx, actor)
		if e != nil || u == nil {
			return forbidden()
		}
		ip, _ := ctx.Value(peerKey{}).(string)
		password := q.Header().Get("X-Approval-Password")
		a, e := middleware.Authenticate(ctx, &pb.LoginRequest{Username: u.Username, Password: password, CaptchaId: q.Header().Get("X-Approval-Captcha"), CaptchaCode: q.Header().Get("X-Approval-Code")}, ip)
		if e != nil {
			return connect.NewError(connect.CodeInvalidArgument, e)
		}
		if a.Id != actor {
			return forbidden()
		}
		if change.Tool == "draft_change_password" {
			proof.Password = password
		}
		switch change.Tool {
		case "draft_change_password", "draft_create_user", "draft_update_user", "draft_save_member":
			proof.Next = q.Header().Get("X-Approval-Next")
			if needsPassword(change) && proof.Next == "" {
				return bad()
			}
		}
	}
	raw, _ := json.Marshal(proof)
	ttl := time.Until(time.UnixMilli(f.Expires))
	if ttl <= 0 {
		return forbidden()
	}
	key := proofKey(f)
	created, e := cli.RedisClient.SetNX(ctx, key, raw, ttl).Result()
	if e != nil {
		return internalError()
	}
	if !created {
		// 网络重试仅允许原会话转发同一决议，不能覆盖首份凭证。
		var prior approvalProof
		data, e := cli.RedisClient.Get(ctx, key).Bytes()
		if e != nil || json.Unmarshal(data, &prior) != nil || prior.Session != proof.Session {
			return stale()
		}
		return nil
	}
	if e := auditTool(ctx, f.RunID, change.Tool, "approved", targetID(change.After)); e != nil {
		cli.RedisClient.Del(ctx, key)
		return e
	}
	return nil
}

func requiresVerification(name string) bool {
	switch name {
	case "draft_logout", "draft_update_current_user", "draft_save_dictionary":
		return false
	}
	return true
}

func needsPassword(change adminChange) bool {
	return change.Tool == "draft_change_password" || change.Tool == "draft_create_user" || change.Tool == "draft_save_member" && targetID(change.After) == 0
}

func targetID(raw json.RawMessage) int64 {
	var q struct {
		Id   int64
		Item struct{ Id int64 }
	}
	if json.Unmarshal(raw, &q) != nil {
		return 0
	}
	if q.Id != 0 {
		return q.Id
	}
	return q.Item.Id
}

// auditTool 只记录服务端注册的工具名、操作者、运行、目标与结果。
func auditTool(ctx context.Context, run, name, result string, id int64) error {
	if cli.Session(ctx).Create(&model.AdminAudit{Actor: middleware.CtxUserId(ctx), Operation: "mcp/" + name, Target: id, Result: result, RequestID: run}).Error != nil {
		return internalError()
	}
	return nil
}

// recordRejection 引擎确认拒绝后清除可能尚未送达的同一草案的审批凭证。
func recordRejection(ctx context.Context, q *connect.Request[agentpb.ConfirmRunRequest]) error {
	ctx, e := middleware.Identity(ctx, q.Header().Get("Authorization"))
	if e != nil {
		return e
	}
	f := &model.AdminAgentConfirmation{Actor: middleware.CtxUserId(ctx), RunID: q.Msg.RunId, Approval: q.Msg.ApprovalId, Digest: q.Msg.Digest}
	var c adminChange
	if dao.ReadDecision(cli.Session(ctx), f, false) != nil || json.Unmarshal(f.Payload, &c) != nil {
		return forbidden()
	}
	cli.RedisClient.Del(ctx, proofKey(f))
	return auditTool(ctx, f.RunID, c.Tool, "rejected", targetID(c.After))
}
