package handler

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	mcp "ddstarter/proto/gen/go/mcp/v1"
	pb "ddstarter/proto/gen/go/system/v1"
	rpc "ddstarter/proto/gen/go/system/v1/systemv1connect"
	"ddstarter/api_go/internal/cli"
	"ddstarter/api_go/internal/dao"
	"ddstarter/api_go/internal/delegation"
	"ddstarter/api_go/internal/middleware"
	"ddstarter/api_go/internal/model"
	"github.com/redis/go-redis/v9"
)

type object = map[string]any

// businessCallback 单独验证引擎签名，模型可调用的 MCP 方法不包含确认写入。
func businessCallback(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		w.WriteHeader(405)
		return
	}
	b, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 65536))
	run := r.Header.Get("X-Run")
	id := delegation.Verify(r.Header, r.URL.Path, b)
	if e != nil || id == 0 || run == "" {
		w.WriteHeader(403)
		return
	}
	ctx := middleware.DelegatedActor(r.Context(), id)
	if r.URL.Path == "/internal/agent/decision" {
		result := commitDecision(ctx, id, run, b)
		if result == "denied" {
			_ = auditTool(ctx, run, "decision", "denied", 0)
		}
		slog.InfoContext(ctx, "助手决议", "actor", id, "run", run, "result", result)
		if result == "" {
			w.WriteHeader(503)
			return
		}
		_, _ = io.WriteString(w, result)
		return
	}
	ctx, e = middleware.Authorize(ctx, rpc.AccountServiceGetCurrentUserProcedure, cli.CfDb.WithContext(ctx), false)
	if e != nil || !middleware.AllowAgent(ctx, cli.Session(ctx), false) {
		w.WriteHeader(403)
		return
	}
	var msg struct {
		ID     json.RawMessage
		Method string
		Params struct {
			Name            string
			Arguments       json.RawMessage
			ProtocolVersion string
		}
	}
	if json.Unmarshal(b, &msg) != nil {
		w.WriteHeader(400)
		return
	}
	res := object{"jsonrpc": "2.0", "id": msg.ID}
	switch msg.Method {
	case "initialize":
		res["result"] = object{"protocolVersion": msg.Params.ProtocolVersion, "capabilities": object{"tools": object{}}, "serverInfo": object{"name": "business", "version": "1.0.0"}}
	case "notifications/initialized":
		w.WriteHeader(202)
		return
	case "ping":
		res["result"] = object{}
	case "tools/list":
		res["result"] = object{"tools": businessTools.list(ctx)}
	case "tools/call":
		out, err := businessTools.call(ctx, run, msg.Params.Name, msg.Params.Arguments)
		if err != nil {
			res["result"] = object{"isError": true, "content": []object{{"type": "text", "text": "操作不可用，请核对授权和版本"}}}
		} else {
			text, _ := json.Marshal(out)
			res["result"] = object{"structuredContent": out, "content": []object{{"type": "text", "text": string(text)}}}
		}
	default:
		res["error"] = object{"code": -32601, "message": "方法不存在"}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(res)
}

// roleTools 只绑定角色工具的执行函数。契约新增方法时必须同步显式绑定。
func roleTools() []businessTool {
	methods := mcp.File_mcp_v1_role_tools_proto.Services().ByName("RoleToolsService").Methods()
	draft := toolHandler(methods.ByName("DraftRoleMenus"), draftRoleMenus)
	draft.apply = func(ctx context.Context, raw json.RawMessage, _ approvalProof) error {
		var req pb.UpdateRoleRequest
		if json.Unmarshal(raw, &req) != nil {
			return bad()
		}
		return applyRoleUpdate(ctx, cli.Session(ctx), &req)
	}
	tools := []businessTool{
		toolHandler(methods.ByName("ReadRole"), readRole),
		draft,
	}
	if len(tools) != methods.Len() {
		panic("角色工具契约与绑定数量不一致")
	}
	return tools
}

// roleSnapshot 从同一次详情读取中提取菜单和版本，避免混用不同时间点的数据。
func roleSnapshot(ctx context.Context, id int64) (*pb.Role, []int64, error) {
	if id < 1 {
		return nil, nil, bad()
	}
	res, e := actions.GetRole(ctx, &pb.GetRoleRequest{Id: id})
	if e != nil {
		return nil, nil, e
	}
	menus := make([]int64, 0, len(res.Item.Menus))
	for _, m := range res.Item.Menus {
		menus = append(menus, m.MenuId)
	}
	return res.Item, menus, nil
}

// readRole 只返回生成菜单变更草案所需的最少信息。
func readRole(ctx context.Context, _ string, in *mcp.ReadRoleRequest) (object, error) {
	r, menus, e := roleSnapshot(ctx, in.Id)
	if e != nil {
		return nil, e
	}
	return object{"id": in.Id, "name": r.Name, "menus": menus, "version": r.Version}, nil
}

// draftRoleMenus 仅冻结已授权的目标集合，其他字段一律从业务数据读取。
func draftRoleMenus(ctx context.Context, run string, in *mcp.DraftRoleMenusRequest) (object, error) {
	db := cli.Session(ctx)
	r, old, e := roleSnapshot(ctx, in.Id)
	if e != nil {
		return nil, e
	}
	if in.Version != r.Version {
		return nil, bad()
	}
	req := &pb.UpdateRoleRequest{Id: in.Id, Version: r.Version, Name: r.Name, Code: r.Code, Description: r.Description, Status: r.Status, Sequence: r.Sequence}
	seen := map[int64]bool{}
	for _, id := range in.Menus {
		seen[id] = true
		req.Menus = append(req.Menus, &pb.RoleMenu{RoleId: in.Id, MenuId: id})
	}
	// 不为等价集合创建确认或刷新角色版本。
	same := len(old) == len(in.Menus)
	for _, id := range old {
		same = same && seen[id]
	}
	if same {
		return object{"unchanged": true}, nil
	}
	if e = guardRole(ctx, db, in.Id, req.Menus); e != nil {
		return nil, e
	}
	after, _ := json.Marshal(req)
	payload, _ := json.Marshal(adminChange{Tool: "draft_role_menus", After: after})
	a, e := freezeApproval(ctx, run, payload, fmt.Sprintf("角色 %s（编号 %d）的菜单将从 %v 调整为 %v，影响 %d 个账号。", r.Name, in.Id, old, in.Menus, r.GetAccountCount()))
	if e != nil {
		return nil, e
	}
	return object{"before": old, "after": in.Menus, "approval": a}, nil
}

// commitDecision 先核对回执，再在同一个事务中复核授权、版本并提交。空结果表示未知，必须查询原回执。
func commitDecision(ctx context.Context, actor int64, run string, b []byte) string {
	var in struct {
		ID     string
		Digest string
	}
	if json.Unmarshal(b, &in) != nil {
		return "denied"
	}
	ctx, tx := cli.Begin(ctx)
	if tx.Error != nil {
		return ""
	}
	defer tx.Rollback()
	frozen := &model.AdminAgentConfirmation{RunID: run, Actor: actor, Approval: in.ID, Digest: in.Digest}
	if e := dao.ReadDecision(tx, frozen, true); e != nil {
		if errors.Is(e, sql.ErrNoRows) {
			return "denied"
		}
		return ""
	}
	if frozen.Committed == 1 {
		return "committed"
	}
	var change adminChange
	if time.Now().UnixMilli() >= frozen.Expires || dao.Fingerprint(frozen.Payload) != in.Digest || json.Unmarshal(frozen.Payload, &change) != nil {
		return "denied"
	}
	var proof approvalProof
	data, err := cli.RedisClient.Get(ctx, proofKey(frozen)).Bytes()
	if err != nil && !errors.Is(err, redis.Nil) {
		return ""
	}
	if err != nil || json.Unmarshal(data, &proof) != nil || proof.Session == "" {
		return "denied"
	}
	proof.before = change.Before
	ctx = middleware.ApprovalTransaction(ctx, proof.Session)
	for _, tool := range businessTools {
		if tool.name != change.Tool || tool.apply == nil {
			continue
		}
		for _, method := range tool.procedures {
			ctx, err = middleware.Authorize(ctx, method, tx, true)
			if err != nil {
				return "denied"
			}
		}
		if !middleware.AllowAgent(ctx, tx, true) || tool.apply(ctx, change.After, proof) != nil {
			return "denied"
		}
		if auditTool(ctx, run, tool.name, "committed", targetID(change.After)) != nil || dao.MarkDecision(tx, run) != nil || tx.Commit().Error != nil {
			return ""
		}
		cli.RedisClient.Del(ctx, proofKey(frozen))
		return "committed"
	}
	return "denied"
}
