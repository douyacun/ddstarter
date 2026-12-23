package handler

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"testing"
	"time"

	agentpb "ddstarter/proto/gen/go/agent/v1"
	mcp "ddstarter/proto/gen/go/mcp/v1"
	pb "ddstarter/proto/gen/go/system/v1"
	"ddstarter/api_go/internal/access"
	"ddstarter/api_go/internal/cli"
	"ddstarter/api_go/internal/dao"
	"ddstarter/api_go/internal/middleware"
	"ddstarter/api_go/internal/utils/sensitive"
	"google.golang.org/protobuf/proto"

	"github.com/dchest/captcha"
)

// TestAdminBindings 只有显式声明的系统方法才生成工具，写入必须走审批。
func TestAdminBindings(t *testing.T) {
	seen := map[string]int{}
	for _, tool := range adminTools() {
		p := tool.procedures[len(tool.procedures)-1]
		seen[p]++
		if (tool.apply == nil) != tool.readOnly {
			t.Fatal(tool.name)
		}
		if validToolJSON(tool.input, []byte(`{"id":1,"id":2}`)) || validToolJSON(tool.input, []byte(`{"password":"test"}`)) {
			t.Fatal("模型不应设置口令")
		}
	}
	for _, m := range access.System.Descriptors {
		p := "/" + string(m.Parent().FullName()) + "/" + string(m.Name())
		if (seen[p] == 1) != proto.HasExtension(m.Options(), mcp.E_Tool) || seen[p] > 1 || access.System.Methods[p].Public && seen[p] > 0 {
			t.Fatal(p)
		}
	}
}

func checkAdminTools(t *testing.T, ctx context.Context, token string) {
	for _, tool := range adminTools() {
		if !tool.readOnly || !validToolJSON(tool.input, []byte("{}")) {
			continue
		}
		if _, e := businessTools.call(ctx, rand.Text(), tool.name, []byte("{}")); e != nil {
			t.Fatal(tool.name, e)
		}
	}
	// 只在隔离库使用合成账号，走实际 RSA、验证码、限流和审批。
	password := rand.Text()
	hash, e := sensitive.IPasswordImpl.Encrypt(password)
	if e != nil {
		t.Fatal(e)
	}
	db := cli.CfDb
	if db.Exec("UPDATE admin_user SET password=? WHERE id=99", hash).Error != nil {
		t.Fatal("准备审批账号失败")
	}
	defer db.Exec("UPDATE admin_user SET password='' WHERE id=99")
	store := captcha.NewMemoryStore(100, time.Minute)
	captcha.SetCustomStore(store)
	defer captcha.SetCustomStore(captcha.NewMemoryStore(captcha.CollectNum, captcha.Expiration))
	block, _ := pem.Decode([]byte(sensitive.PublicKey()))
	key, e := x509.ParsePKIXPublicKey(block.Bytes)
	if e != nil {
		t.Fatal(e)
	}
	seal := func(value string) string {
		b, e := rsa.EncryptOAEP(sha256.New(), rand.Reader, key.(*rsa.PublicKey), []byte(value), nil)
		if e != nil {
			t.Fatal(e)
		}
		return base64.StdEncoding.EncodeToString(b)
	}
	runTool := func(name string, args object) object {
		t.Helper()
		run := rand.Text()
		raw, _ := json.Marshal(args)
		out, e := businessTools.call(ctx, run, name, raw)
		if e != nil {
			t.Fatal(name, "调用失败", e)
		}
		if out["result"] != nil {
			var result object
			if json.Unmarshal([]byte(out["result"].(string)), &result) != nil {
				t.Fatal(name, "查询结果无效")
			}
			return result
		}
		a := out["approval"].(object)
		b, _ := json.Marshal(a)
		if commitDecision(ctx, 99, run, b) != "denied" {
			t.Fatal(name, "未审批即写入")
		}
		yes := true
		q := authorized(&agentpb.ConfirmRunRequest{RunId: run, ApprovalId: a["id"].(string), Digest: a["digest"].(string), Approve: &yes}, token)
		if requiresVerification(name) {
			if verifyApproval(ctx, q) == nil {
				t.Fatal(name, "绕过二次验证")
			}
			id := rand.Text()
			store.Set(id, []byte{1, 2, 3, 4})
			q.Header().Set("X-Approval-Captcha", id)
			q.Header().Set("X-Approval-Code", "1234")
			q.Header().Set("X-Approval-Password", seal(password))
			if name == "draft_create_user" || name == "draft_save_member" || name == "draft_change_password" {
				q.Header().Set("X-Approval-Next", seal(rand.Text()))
			}
		}
		if e := verifyApproval(ctx, q); e != nil {
			t.Fatal(name, "验证失败", e)
		}
		for range 2 {
			if commitDecision(ctx, 99, run, b) != "committed" {
				t.Fatal(name, "提交或回放失败")
			}
		}
		var n int64
		if db.Raw("SELECT COUNT(*) FROM admin_audit WHERE operation=? AND result='committed' AND request_id=?", "mcp/"+name, run).Scan(&n).Error != nil || n != 1 {
			t.Fatal(name, "写入审计异常", n)
		}
		return nil
	}
	idOf := func(sql string) int64 {
		var id int64
		if e := db.Raw(sql).Scan(&id).Error; e != nil || id == 0 {
			t.Fatal("未写入", sql, e)
		}
		return id
	}
	m := object{"name": "Demo", "code": "demo", "description": "", "sequence": 1, "status": 1, "type": "page", "parent_id": 0, "path": "/demo", "parent_path": "", "resources": []object{{"path": "/system.v1.UserService/ListUsers"}}}
	runTool("draft_create_menu", m)
	mid := idOf("SELECT id FROM admin_menu WHERE code='demo'")
	runTool("get_menu", object{"id": mid})
	m["name"] = "updated"
	m["id"] = mid
	runTool("draft_update_menu", m)
	role := object{"code": "demo", "name": "Sales", "description": "", "sequence": 1, "status": 1, "menus": []object{{"menu_id": mid}}}
	runTool("draft_create_role", role)
	rid := idOf("SELECT id FROM admin_role WHERE code='demo'")
	role["id"] = rid
	role["version"] = runTool("get_role", object{"id": rid})["item"].(object)["version"]
	role["name"] = "Updated"
	runTool("draft_update_role", role)
	u := object{"username": "mcpdemo", "name": "Demo", "email": "", "phone": "", "remark": "", "status": 1, "roles": []object{{"role_id": rid}}}
	runTool("draft_create_user", u)
	uid := idOf("SELECT id FROM admin_user WHERE username='mcpdemo'")
	runTool("get_user", object{"id": uid})
	u["name"] = "Updated"
	u["id"] = uid
	runTool("draft_update_user", u)
	runTool("draft_delete_user", object{"id": uid})
	runTool("draft_delete_role", object{"id": rid})
	runTool("draft_delete_menu", object{"id": mid})
	runTool("draft_update_current_user", object{"name": "Test", "email": "", "phone": "", "remark": ""})
	runTool("draft_save_member", object{"item": object{"id": 0, "name": "Test", "account": "mcpdemo", "enabled": true, "assistant": false, "version": ""}})
	member := &pb.ManagedMember{Id: idOf("SELECT id FROM member_account WHERE account='mcpdemo'"), Name: "Test", Account: "mcpdemo", Enabled: true}
	runTool("draft_delete_member", object{"id": member.Id, "version": memberVersion(member)})
	opt := object{"category": "demo", "code": "status", "enabled": true, "revision": 0, "label": "Status", "content": "OK", "id": 0}
	runTool("draft_save_dictionary", object{"item": opt, "remove": false})
	opt["id"] = idOf("SELECT id FROM admin_option WHERE category='demo'")
	opt["revision"] = 1
	runTool("draft_save_dictionary", object{"item": opt, "remove": true})
	if e := db.Exec("INSERT INTO admin_option(category,code,label,content,enabled) VALUES('system','title','Title','Demo',1)").Error; e != nil {
		t.Fatal(e)
	}
	opt["id"] = idOf("SELECT id FROM admin_option WHERE category='system' AND code='title'")
	opt["category"] = "system"
	opt["code"] = "title"
	runTool("draft_save_setting", object{"item": opt, "remove": false})
	extra, _, e := middleware.IssueSession(ctx, &middleware.AdminUser{Id: 42}, "127.0.0.1")
	if e != nil {
		t.Fatal(e)
	}
	var sid int64
	if db.Raw("SELECT id FROM admin_session WHERE digest=?", dao.Fingerprint([]byte(extra))).Scan(&sid).Error != nil {
		t.Fatal("会话创建失败")
	}
	runTool("draft_revoke_session", object{"id": sid})
	runTool("draft_change_password", object{})
	runTool("draft_logout", object{})
}

// TestSystemProjection 同名字段分别受各自消息的规则约束，不能把普通 RPC 的额外字段带入工具。
func TestSystemProjection(t *testing.T) {
	input := toolSchema((&pb.UpdateUserRequest{}).ProtoReflect().Descriptor())["properties"].(object)
	if input["password"] != nil || input["base_param"] != nil || input["roles"] == nil {
		t.Fatal("账号参数边界错误")
	}
	role := input["roles"].(object)["items"].(object)["properties"].(object)
	if len(role) != 1 || role["role_id"] == nil {
		t.Fatal("嵌套绑定不应包含操作者或名称")
	}
	out, e := adminView(&pb.ListSessionsResponse{Items: []*pb.OnlineSession{{Id: 7, Ip: "hidden", Username: "demo", Current: true}}, Total: 1})
	var result struct{ Items []object }
	if e != nil || json.Unmarshal(out, &result) != nil || len(result.Items) != 1 || result.Items[0]["username"] != "demo" || result.Items[0]["ip"] != nil || result.Items[0]["current"] != nil {
		t.Fatal("会话输出越界")
	}
}
