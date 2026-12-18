package handler

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	pb "ddstarter/api_go/gen/system/v1"
	rpc "ddstarter/api_go/gen/system/v1/systemv1connect"
	"ddstarter/api_go/internal/cli"
	"ddstarter/api_go/internal/dao"
	"ddstarter/api_go/internal/delegation"
	"ddstarter/api_go/internal/middleware"
	"ddstarter/api_go/internal/model"
	"google.golang.org/protobuf/proto"
)

type object = map[string]any

// readRoleInput 只允许模型指定角色编号。
type readRoleInput struct {
	ID int64 `json:"id"`
}

// roleDraftInput 冻结原版本和完整目标菜单列表，缺少列表与清空菜单语义不同。
type roleDraftInput struct {
	ID      int64   `json:"id"`
	Version string  `json:"version"`
	Menus   []int64 `json:"menus"`
}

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

// roleTools 声明角色查询和变更草案。编辑必须同时拥有查询和修改权限。
func roleTools() []businessTool {
	id := object{"type": "integer", "minimum": 1}
	return []businessTool{
		{name: "read_role", description: "读取角色名称、菜单编号和版本",
			schema:     object{"type": "object", "additionalProperties": false, "properties": object{"id": id}, "required": []string{"id"}},
			procedures: []string{rpc.RoleServiceGetRoleProcedure}, handle: toolHandler(readRole)},
		{name: "draft_role_menus", description: "冻结角色的新完整菜单列表，等待用户确认后才生效",
			schema:     object{"type": "object", "additionalProperties": false, "properties": object{"id": id, "version": object{"type": "string"}, "menus": object{"type": "array", "items": id, "maxItems": 200, "uniqueItems": true}}, "required": []string{"id", "version", "menus"}},
			procedures: []string{rpc.RoleServiceGetRoleProcedure, rpc.RoleServiceUpdateRoleProcedure}, handle: toolHandler(draftRoleMenus)},
	}
}

// roleSnapshot 从同一次详情读取中提取菜单和版本，避免混用不同时间点的数据。
func roleSnapshot(ctx context.Context, id int64) (*pb.Role, []int64, error) {
	if id < 1 {
		return nil, nil, bad()
	}
	res, e := doGetRole(ctx, &pb.GetRoleRequest{Id: id})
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
func readRole(ctx context.Context, _ string, in readRoleInput) (object, error) {
	r, menus, e := roleSnapshot(ctx, in.ID)
	if e != nil {
		return nil, e
	}
	return object{"id": in.ID, "name": r.Name, "menus": menus, "version": r.Version}, nil
}

// draftRoleMenus 仅冻结已授权的目标集合，其他字段一律从业务数据读取。
func draftRoleMenus(ctx context.Context, run string, in roleDraftInput) (object, error) {
	db := cli.Session(ctx)
	r, old, e := roleSnapshot(ctx, in.ID)
	if e != nil {
		return nil, e
	}
	if in.Version != r.Version || in.Menus == nil || len(in.Menus) > 200 {
		return nil, bad()
	}
	req := &pb.UpdateRoleRequest{Id: in.ID, Version: r.Version, Name: r.Name, Code: r.Code, Description: r.Description, Status: r.Status, Sequence: r.Sequence}
	seen := map[int64]bool{}
	for _, id := range in.Menus {
		if id < 1 || seen[id] {
			return nil, bad()
		}
		seen[id] = true
		req.Menus = append(req.Menus, &pb.RoleMenu{RoleId: in.ID, MenuId: id})
	}
	// 不为等价集合创建确认或刷新角色版本。
	same := len(old) == len(in.Menus)
	for _, id := range old {
		same = same && seen[id]
	}
	if same {
		return object{"unchanged": true}, nil
	}
	if e = guardRole(ctx, db, in.ID, req.Menus); e != nil {
		return nil, e
	}
	payload := delegation.Body(req)
	sum := fmt.Sprintf("%x", sha256.Sum256(payload))
	uid := middleware.CtxUserId(ctx)
	frozen := &model.AdminAgentConfirmation{RunID: run, Actor: uid, Approval: rand.Text(), Digest: sum, Payload: payload, Expires: time.Now().Add(5 * time.Minute).UnixMilli()}
	if dao.FreezeDecision(db, frozen) != nil {
		return nil, internalError()
	}
	return object{"before": old, "after": in.Menus, "approval": object{"id": frozen.Approval, "digest": sum, "expires_at": frozen.Expires, "summary": fmt.Sprintf("角色 %s（编号 %d）的菜单将从 %v 调整为 %v，影响 %d 个账号。", r.Name, in.ID, old, in.Menus, r.GetAccountCount())}}, nil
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
	if e := dao.LockDecision(tx, frozen); e != nil {
		if errors.Is(e, sql.ErrNoRows) {
			return "denied"
		}
		return ""
	}
	if frozen.Committed == 1 {
		return "committed"
	}
	req := new(pb.UpdateRoleRequest)
	if time.Now().UnixMilli() >= frozen.Expires || fmt.Sprintf("%x", sha256.Sum256(frozen.Payload)) != in.Digest || proto.Unmarshal(frozen.Payload, req) != nil {
		return "denied"
	}

	for _, method := range []string{rpc.RoleServiceGetRoleProcedure, rpc.RoleServiceUpdateRoleProcedure} {
		var e error
		ctx, e = middleware.Authorize(ctx, method, tx, true)
		if e != nil {
			return "denied"
		}
	}
	if !middleware.AllowAgent(ctx, tx, true) || applyRoleUpdate(ctx, tx, req) != nil {
		return "denied"
	}
	if dao.MarkDecision(tx, run) != nil {
		return ""
	}
	if e := commitBindings(ctx, tx); e != nil {
		return ""
	}
	return "committed"
}
