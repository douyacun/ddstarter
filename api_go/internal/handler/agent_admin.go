package handler

import (
	"context"
	"crypto/rand"
	"encoding/json"

	"time"

	mcp "ddstarter/proto/gen/go/mcp/v1"
	pb "ddstarter/proto/gen/go/system/v1"
	"ddstarter/api_go/internal/access"
	"ddstarter/api_go/internal/cli"
	"ddstarter/api_go/internal/dao"
	"ddstarter/api_go/internal/middleware"
	"ddstarter/api_go/internal/model"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// adminChange 只持久化通过工具契约校验的参数。审批窗口展示的内容与提交摘要来自同一份数据。
type adminChange struct {
	Tool   string          `json:"tool"`
	Before json.RawMessage `json:"before,omitempty"`
	After  json.RawMessage `json:"after"`
}

// bindAdmin 注册时校验方法、权限和副作用一致，写方法只由审批事务调用。
func bindAdmin(m protoreflect.MethodDescriptor) businessTool {
	meta := proto.GetExtension(m.Options(), mcp.E_Tool).(*mcp.Tool)
	procedure := "/" + string(m.Parent().FullName()) + "/" + string(m.Name())
	op, exists := access.System.Methods[procedure]
	if !exists || op.Public {
		panic("禁止公开方法接入 MCP " + procedure)
	}
	newRequest, fn := adminMethod(m)
	read := op.ReadOnly
	var output proto.Message = &mcp.PendingChange{}
	if read {
		output = &mcp.QueryResult{}
	}
	t := businessTool{name: meta.Name, description: meta.Description, procedures: append(append([]string{}, meta.Procedures...), procedure), input: toolSchema(m.Input()), output: toolSchema(output.ProtoReflect().Descriptor()), readOnly: read}
	decode := func(raw json.RawMessage) (proto.Message, error) {
		q := newRequest()
		if !validToolJSON(t.input, raw) || json.Unmarshal(raw, q) != nil {
			return nil, bad()
		}
		return q, nil
	}
	t.handle = func(ctx context.Context, run string, raw json.RawMessage) (object, error) {
		q, e := decode(raw)
		if e != nil {
			return nil, e
		}
		if read {
			out, e := fn(ctx, q)
			if e != nil {
				return nil, e
			}
			data, e := adminView(out)
			if e != nil {
				return nil, e
			}
			return object{"result": string(data)}, nil
		}
		before, e := adminSnapshot(ctx, q, false)
		if e != nil {
			return nil, e
		}
		payload, e := json.Marshal(adminChange{Tool: t.name, Before: before, After: raw})
		if e != nil || len(payload) > 8192 {
			return nil, bad()
		}
		a, e := freezeApproval(ctx, run, payload, string(payload))
		if e != nil {
			return nil, e
		}
		return object{"approval": a}, nil
	}
	if !read {
		t.apply = func(ctx context.Context, raw json.RawMessage, proof approvalProof) error {
			q, e := decode(raw)
			if e != nil {
				return e
			}
			before, e := adminSnapshot(ctx, q, true)
			if e != nil || string(before) != string(proof.before) {
				return stale()
			}
			switch v := q.(type) {
			case *pb.CreateUserRequest:
				v.Password = proof.Next
			case *pb.UpdateUserRequest:
				v.Password = proof.Next
			case *pb.SaveMemberRequest:
				v.Password = proof.Next
			case *pb.ChangePasswordRequest:
				v.OldPassword = proof.Password
				v.NewPassword = proof.Next
			}
			_, e = fn(ctx, q)
			return e
		}
	}
	return t
}

// adminView 保留零值和空集合用于完整编辑，排除凭据、IP、追踪信息及未审核的新字段。
func adminView(msg proto.Message) (json.RawMessage, error) {
	data, e := (protojson.MarshalOptions{UseProtoNames: true, EmitDefaultValues: true}).Marshal(msg)
	var v object
	if e != nil || json.Unmarshal(data, &v) != nil {
		return nil, internalError()
	}
	filterAdmin(v, msg.ProtoReflect().Descriptor())
	return json.Marshal(v)
}

// filterAdmin 按消息和字段授权，同名字段不会继承其他业务的输出权限。
func filterAdmin(v object, desc protoreflect.MessageDescriptor) {
	for k, value := range v {
		f := desc.Fields().ByName(protoreflect.Name(k))
		if f == nil || f.IsMap() || proto.GetExtension(f.Options(), mcp.E_Output) != true {
			delete(v, k)
			continue
		}
		if f.Message() == nil {
			continue
		}
		if f.IsList() {
			for _, x := range value.([]any) {
				filterAdmin(x.(object), f.Message())
			}
		} else {
			filterAdmin(value.(object), f.Message())
		}
	}
}

// adminSnapshot 无版本的替换或删除需先获取可见详情，提交时锁住目标并逐字段比对。
// 会员及字典的版本、配置修订号由原业务方法在写事务中校验。
func adminSnapshot(ctx context.Context, q any, lock bool) (json.RawMessage, error) {
	var out proto.Message
	var e error
	var id int64
	if target, ok := q.(interface{ GetId() int64 }); ok {
		id = target.GetId()
	}
	if lock {
		var sql string
		switch q.(type) {
		case *pb.UpdateUserRequest, *pb.DeleteUserRequest:
			sql = "SELECT id FROM admin_user WHERE id=? FOR UPDATE"
		case *pb.UpdateMenuRequest, *pb.DeleteMenuRequest:
			sql = "SELECT id FROM admin_menu WHERE id=? FOR UPDATE"
		case *pb.UpdateRoleRequest, *pb.DeleteRoleRequest:
			sql = "SELECT id FROM admin_role WHERE id=? FOR UPDATE"
		case *pb.UpdateCurrentUserRequest:
			id = middleware.CtxUserId(ctx)
			sql = "SELECT id FROM admin_user WHERE id=? FOR UPDATE"
		}
		if sql != "" && cli.Session(ctx).Raw(sql, id).Row().Scan(&id) != nil {
			return nil, stale()
		}
	}
	switch v := q.(type) {
	case *pb.RevokeSessionRequest:
		var item pb.OnlineSession
		if sessionQuery(ctx).Where("t.id=?", id).Select("t.id,u.username,t.expires_at").Scan(&item).Error != nil || item.Id != id {
			return nil, forbidden()
		}
		out = &item
	case *pb.SaveMemberRequest, *pb.DeleteMemberRequest:
		var version string
		if save, ok := v.(*pb.SaveMemberRequest); ok {
			id, version = save.Item.Id, save.Item.Version
			if id == 0 && version == "" {
				return nil, nil
			}
		} else {
			version = v.(*pb.DeleteMemberRequest).Version
		}
		var item pb.ManagedMember
		if cli.Session(ctx).Raw("SELECT id,account,name,status AS enabled,assistant FROM member_account WHERE id=? AND status>=0", id).Scan(&item).Error != nil || item.Id <= 0 || version != memberVersion(&item) {
			return nil, stale()
		}
		out = &item
	case *pb.SaveSettingRequest, *pb.SaveDictionaryRequest:
		var item *pb.OptionItem
		if setting, ok := v.(*pb.SaveSettingRequest); ok {
			item = setting.Item
			if item.Category != "system" || setting.Remove || item.Id <= 0 || item.Code != "title" && item.Code != "notice" {
				return nil, bad()
			}
		} else {
			dict := v.(*pb.SaveDictionaryRequest)
			item = dict.Item
			if item.Category == "system" {
				return nil, bad()
			}
			if item.Id == 0 && !dict.Remove {
				return nil, nil
			}
		}
		var old pb.OptionItem
		if cli.Session(ctx).Raw("SELECT id,category,code,label,content,enabled,revision FROM admin_option WHERE id=? AND category=? AND code=? AND revision=?", item.Id, item.Category, item.Code, item.Revision).Scan(&old).Error != nil || old.Id <= 0 {
			return nil, stale()
		}
		out = &old
	case *pb.UpdateUserRequest, *pb.DeleteUserRequest:
		out, e = actions.GetUser(ctx, &pb.GetUserRequest{Id: id})
	case *pb.UpdateMenuRequest, *pb.DeleteMenuRequest:
		out, e = actions.GetMenu(ctx, &pb.GetMenuRequest{Id: id})
	case *pb.UpdateRoleRequest, *pb.DeleteRoleRequest:
		out, e = actions.GetRole(ctx, &pb.GetRoleRequest{Id: id})
	case *pb.UpdateCurrentUserRequest:
		current, err := actions.GetCurrentUser(ctx, &pb.GetCurrentUserRequest{})
		if err != nil {
			return nil, err
		}
		out = current.Item
	default:
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	return adminView(out)
}

// freezeApproval 同一运行只允许一个摘要，重试返回原审批引用。
func freezeApproval(ctx context.Context, run string, payload []byte, summary string) (object, error) {
	frozen := &model.AdminAgentConfirmation{RunID: run, Actor: middleware.CtxUserId(ctx), Approval: rand.Text(), Digest: dao.Fingerprint(payload), Payload: payload, Expires: time.Now().Add(5 * time.Minute).UnixMilli()}
	if dao.FreezeDecision(cli.Session(ctx), frozen) != nil {
		return nil, internalError()
	}
	return object{"id": frozen.Approval, "digest": frozen.Digest, "expires_at": frozen.Expires, "summary": summary}, nil
}
