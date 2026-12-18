package handler

import (
	"context"
	"crypto/rand"
	agentpb "ddstarter/api_go/gen/agent/v1"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"ddstarter/api_go/config"
	mcp "ddstarter/api_go/gen/mcp/v1"
	pb "ddstarter/api_go/gen/system/v1"
	"ddstarter/api_go/internal/cli"
	"ddstarter/api_go/internal/dao"
	"ddstarter/api_go/internal/delegation"
	"ddstarter/api_go/internal/middleware"
	"ddstarter/api_go/internal/model"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func TestRoleVersion(t *testing.T) {
	r := &model.AdminRole{ID: 7, Status: 1}
	menus := dao.AdminRoleMenuList{{MenuID: 1}, {MenuID: 3}}
	v := roleVersion(r, menus)
	menus[0], menus[1] = menus[1], menus[0]
	if v != roleVersion(r, menus) || v == roleVersion(r, menus[:1]) {
		t.Fatal("版本应关注绑定集合，忽略顺序")
	}
	r.Status = 0
	if v == roleVersion(r, menus) {
		t.Fatal("状态变化应改变角色版本")
	}
}

func TestRolePermissionsMySQL(t *testing.T) {
	dsn := os.Getenv("PRIME_ROLE_TEST_DSN")
	if dsn == "" {
		t.Skip("需要独立空库 prime_role_test")
	}
	db, err := gorm.Open(mysql.Open(dsn))
	if err != nil {
		t.Fatal(err)
	}
	var name string
	if err := db.Raw("SELECT DATABASE()").Scan(&name).Error; err != nil || name != "prime_role_test" {
		t.Fatal("仅限 prime_role_test")
	}
	oldDB := cli.CfDb
	t.Cleanup(func() { cli.CfDb = oldDB })
	cli.CfDb = db
	exec := func(sql string, args ...any) {
		t.Helper()
		if e := db.Exec(sql, args...).Error; e != nil {
			t.Fatal(e)
		}
	}
	ddl, err := os.ReadFile("../../scripts/init.sql")
	if err != nil {
		t.Fatal(err)
	}

	tables, err := db.Migrator().GetTables()
	if err != nil || len(tables) != 0 {
		t.Fatal("仅可使用独立空库")
	}
	for _, stmt := range regexp.MustCompile("(?ms)^CREATE TABLE .*?;").FindAllString(string(ddl), -1) {
		exec(stmt)
	}
	exec("INSERT INTO admin_role(id,status) VALUES(7,1)")
	exec("INSERT INTO admin_user(id,username,status) VALUES(41,'deleted',-1),(42,'enabled',1),(43,'disabled',0)")
	exec("INSERT INTO admin_user_role(user_id,role_id) VALUES(41,7),(42,7),(43,7)")
	exec("INSERT INTO admin_menu(id,code,name,description,sequence,type,path,properties,status) VALUES (3,'a','A','',1,'page','/a','',1),(8,'b','B','',2,'page','/b','',1)")
	exec("INSERT INTO admin_menu_resource(menu_id,path,method,permission) VALUES(3,'/api/v1/roles','GET','system.role.list'),(8,'/api/v1/roles','GET','system.role.list'),(8,'/api/v1/roles/:id','PUT','system.role.update')")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ctx, tx := cli.Begin(context.Background())
	must(dao.AdminRole.Update(ctx, &pb.UpdateRoleRequest{Id: 7, Name: "rollback"}))
	must(tx.Rollback().Error)
	h := server.New()
	// 使用真实签名身份走兼容适配器，避免绕过服务级鉴权。
	oldApp, oldJWT := config.App, middleware.AuthMiddleware
	t.Cleanup(func() { config.App = oldApp; middleware.AuthMiddleware = oldJWT })
	config.App = &config.Config{}
	config.App.Middleware.Jwt.Key = rand.Text() + rand.Text()
	middleware.NewJwtMiddleware()
	exec("INSERT INTO admin_user(id,username,status,is_admin) VALUES (99,'operator',1,1)")
	t.Run("Members", func(t *testing.T) { checkMembers(t, exec) })
	t.Run("AgentConfirmation", func(t *testing.T) { checkAgentTools(t, exec) })
	token, _, err := middleware.IssueSession(t.Context(), &middleware.AdminUser{Id: 99}, "127.0.0.1")
	must(err)
	group := h.Group("", func(ctx context.Context, c *app.RequestContext) {
		c.Request.Header.Set("Authorization", "Bearer "+token)
		c.Next(ctx)
	})
	RegisterREST(group)
	read := func() legacyRole {
		t.Helper()
		detail := ut.PerformRequest(h.Engine, "GET", "/roles/7", nil)
		var result struct {
			Data legacyRole `json:"data"`
		}
		if err := json.Unmarshal(detail.Body.Bytes(), &result); err != nil || result.Data.Version == "" {
			t.Fatalf("角色版本缺失 %s", detail.Body.String())
		}
		if result.Data.Name != "" || result.Data.AccountCount == nil || *result.Data.AccountCount != 2 {
			t.Fatal("回滚或账号统计异常")
		}
		return result.Data
	}
	var tree struct{ Data []*pb.Menu }
	must(json.Unmarshal(ut.PerformRequest(h.Engine, "GET", "/menus?for_role=1", nil).Body.Bytes(), &tree))
	if len(tree.Data) != 2 || tree.Data[0].HasWrite == nil || !*tree.Data[0].HasWrite || tree.Data[1].HasWrite == nil || *tree.Data[1].HasWrite {
		t.Fatal("资源分类异常")
	}
	send := func(method, path string, input any, want int) string {
		t.Helper()
		body, err := json.Marshal(input)
		must(err)
		res := ut.PerformRequest(h.Engine, method, path, &ut.Body{Body: strings.NewReader(string(body)), Len: len(body)}, ut.Header{Key: "Content-Type", Value: "application/json"})
		if res.Code != want || want == 200 && !strings.Contains(res.Body.String(), `"success":true`) {
			t.Fatalf("%s %d %s", path, res.Code, res.Body.String())
		}
		return res.Body.String()
	}
	check := func(n int, write bool) {
		t.Helper()
		list, err := dao.AdminMenu.EnabledForUser(context.Background(), 42)
		must(err)
		if len(list) != n {
			t.Fatalf("菜单数 %d，预期 %d", len(list), n)
		}
		for _, item := range []struct {
			code string
			want bool
		}{{"system.role.list", n > 0}, {"system.role.update", write}} {
			ok, err := middleware.Allowed(db, 42, item.code, false)
			must(err)
			if ok != item.want {
				t.Fatalf("%s 权限应为 %v", item.code, item.want)
			}
		}
	}
	role := read()
	role.Menus = []*legacyMenu{{MenuID: 3}, {MenuID: 8}}
	send("PUT", "/roles/7", role, 200)
	check(2, true)
	role.Menus = role.Menus[:1]
	send("PUT", "/roles/7", role, 409)
	check(2, true)
	role.Version = read().Version
	send("PUT", "/roles/7", role, 200)
	check(1, false)
	role = read()
	role.Status = 0
	send("PUT", "/roles/7", role, 200)
	check(0, false)
	role = read()
	role.Status = 1
	send("PUT", "/roles/7", role, 200)
	check(1, false)
	role.ID = 0
	role.Code = "copy"
	role.Version = ""
	send("POST", "/roles", role, 200)
	menu := &pb.Menu{Id: 3, Status: 0, Resources: []*pb.MenuResource{{Path: "/api/v1/roles", Method: "GET"}}}
	send("PUT", "/menus/3", menu, 200)
	check(0, false)
	menu.Status = 1
	send("PUT", "/menus/3", menu, 200)
	check(1, false)
	menu.Resources = nil
	send("PUT", "/menus/3", menu, 200)
	if ok, err := middleware.Allowed(db, 42, "system.role.list", false); err != nil || ok {
		t.Fatal("资源删除未生效")
	}

	// 同一个版本并发修改角色编码，只允许一个请求提交。
	base := read()
	results := make(chan int, 2)
	for _, code := range []string{"first", "second"} {
		base.Code = code
		body, err := json.Marshal(base)
		must(err)
		go func() {
			res := ut.PerformRequest(h.Engine, "PUT", "/roles/7", &ut.Body{Body: strings.NewReader(string(body)), Len: len(body)}, ut.Header{Key: "Content-Type", Value: "application/json"})
			results <- res.Code
		}()
	}
	a, b := <-results, <-results
	if !(a == 200 && b == 409 || a == 409 && b == 200) {
		t.Fatalf("并发更新响应 %d %d", a, b)
	}

	// 提交后重试相同编码，数据库只保留一个有效角色。
	role.Code = "retry"
	send("POST", "/roles", role, 200)
	if !strings.Contains(send("POST", "/roles", role, 409), "ROLE_CODE_EXISTS") {
		t.Fatal("重复编码应返回明确冲突")
	}
	var count int64
	must(db.Model(&model.AdminRole{}).Where("code=?", "retry").Count(&count).Error)
	if count != 1 {
		t.Fatalf("重复创建 %d", count)
	}
	exec("UPDATE admin_role SET status=-1 WHERE code='retry'")
	send("POST", "/roles", role, 200)

	// 即使同时发起两次创建，数据库也只允许一条未删除的同编码记录。
	role.Code = "parallel"
	payload, err := json.Marshal(role)
	must(err)
	for range 2 {
		go func() {
			res := ut.PerformRequest(h.Engine, "POST", "/roles", &ut.Body{Body: strings.NewReader(string(payload)), Len: len(payload)}, ut.Header{Key: "Content-Type", Value: "application/json"})
			results <- res.Code
		}()
	}
	a, b = <-results, <-results
	if !(a == 200 && b == 409 || a == 409 && b == 200) {
		t.Fatalf("并发创建响应 %d %d", a, b)
	}
	must(db.Model(&model.AdminRole{}).Where("code=?", role.Code).Count(&count).Error)
	if count != 1 {
		t.Fatalf("并发创建记录数 %d", count)
	}

	// 先持有绑定事务的菜单共享锁。确认请求已到达 UPDATE，再提交新绑定。
	// 使用新绑定的账号核对提交后可见的菜单权限。
	for _, method := range []string{"PUT", "DELETE"} {
		id := int64(101)
		if method == "DELETE" {
			id = 102
		}
		tx := db.Begin()
		must(tx.Error)
		defer tx.Rollback()
		must(lockRoleMenus(tx, []*pb.RoleMenu{{MenuId: 8}}))
		must(tx.Exec("INSERT INTO admin_role(id,code,status) VALUES(?,?,1)", id, method).Error)
		must(tx.Exec("INSERT INTO admin_role_menu(role_id,menu_id) VALUES(?,8)", id).Error)
		must(tx.Exec("INSERT INTO admin_user_role(user_id,role_id) VALUES(42,?)", id).Error)
		reached := make(chan struct{}, 1)
		hook := "test:menu_" + method
		must(db.Callback().Update().Before("gorm:update").Register(hook, func(q *gorm.DB) {
			if q.Statement.Table == "admin_menu" {
				reached <- struct{}{}
			}
		}))
		body, err := json.Marshal(&pb.Menu{Id: 8, Status: 1, Resources: []*pb.MenuResource{{Method: "GET", Path: "/api/v1/roles/:id"}}})
		must(err)
		done := make(chan string, 1)
		go func() {
			res := ut.PerformRequest(h.Engine, method, "/menus/8", &ut.Body{Body: strings.NewReader(string(body)), Len: len(body)}, ut.Header{Key: "Content-Type", Value: "application/json"})
			done <- res.Body.String()
		}()
		select {
		case <-reached:
		case <-time.After(5 * time.Second):
			t.Fatal("未到达菜单写入")
		}
		must(tx.Commit().Error)
		result := <-done
		must(db.Callback().Update().Remove(hook))
		if !strings.Contains(result, `"success":true`) {
			t.Fatal(result)
		}
		allowed, err := middleware.Allowed(db, 42, "system.role.read", false)
		must(err)
		if allowed != (method == "PUT") {
			t.Fatalf("%s 后新增绑定授权异常", method)
		}

	}
}

// 兼容性用例锁定旧客户端的字符串菜单 ID 及版本字段。
type legacyMenu struct {
	MenuID int64 `json:"menu_id,string"`
}
type legacyRole struct {
	ID           int64         `json:"id"`
	Name         string        `json:"name"`
	Code         string        `json:"code"`
	Version      string        `json:"version"`
	Status       int32         `json:"status"`
	AccountCount *int64        `json:"account_count"`
	Menus        []*legacyMenu `json:"menus"`
}

func TestMenuTree(t *testing.T) {
	items := tree([]*pb.Menu{{Id: 3, ParentId: 2}, {Id: 2, ParentId: 1}, {Id: 1, Sequence: 5}, {Id: 4, ParentId: 9}})
	if len(items) != 2 || items[0].Children[0].Children[0].Id != 3 || items[1].Id != 4 {
		t.Fatal("层级、排序或孤立菜单处理错误")
	}
}

// TestLegacyWriteConflict 确认包装错误仍保留业务语义，未知异常不能向兼容客户端暴露原文。
func TestLegacyWriteConflict(t *testing.T) {
	for _, tc := range []struct {
		err    error
		status int
		body   string
	}{
		{fmt.Errorf("创建账号: %w", usernameExists.rpc()), 409, `{"success":false,"errorCode":409,"errorName":"USER_USERNAME_EXISTS","errorMessage":"登录名已被占用，请更换登录名"}`},
		{roleCodeExists.rpc(), 409, `{"success":false,"errorCode":409,"errorName":"ROLE_CODE_EXISTS","errorMessage":"角色编码已存在，请核对角色列表或更换编码"}`},
		{roleChanged.rpc(), 409, `{"success":false,"errorCode":409,"errorName":"ROLE_VERSION_CONFLICT","errorMessage":"角色已变更或失效，请重新加载后再编辑"}`},
		{errors.New("不可公开的内部错误"), 200, `{"success":false,"errorCode":500,"errorMessage":"服务出错了","data":null,"total":0}`},
	} {
		c := app.NewContext(0)
		legacyError(c, tc.err)
		var got, want map[string]any
		if json.Unmarshal(c.Response.Body(), &got) != nil || json.Unmarshal([]byte(tc.body), &want) != nil || c.Response.StatusCode() != tc.status || !reflect.DeepEqual(got, want) {
			t.Fatalf("兼容响应异常 %d %s", c.Response.StatusCode(), c.Response.Body())
		}
	}
}

// checkAgentTools 使用独立目标角色验证撤权、过期、版本竞争和提交后重放。
func checkAgentTools(t *testing.T, exec func(string, ...any)) {
	t.Setenv("DDSTARTER_AGENT_PROJECT", "test")
	t.Setenv("DDSTARTER_AGENT_URL", "http://127.0.0.1:1")
	t.Setenv("DDSTARTER_AGENT_KEY", rand.Text()+rand.Text())
	exec("INSERT INTO admin_role(id,status,code) VALUES(88,1,'example')")
	ordinary := middleware.DelegatedActor(t.Context(), 42)
	if middleware.AllowAgent(ordinary, cli.CfDb, false) {
		t.Fatal("未授权入口")
	}
	exec("INSERT INTO admin_agent_role(role_id) VALUES(7)")
	if !middleware.AllowAgent(ordinary, cli.CfDb, false) {
		t.Fatal("入口角色授权无效")
	}
	// 普通账号仅有查询权限。列举后撤掉菜单，执行时必须重新查库。
	exec("INSERT INTO admin_menu_resource(menu_id,path,method,permission) VALUES (3,'/api/v1/roles/:id','GET','system.role.read')")
	exec("INSERT INTO admin_role_menu(role_id,menu_id) VALUES (7,3)")
	if list := businessTools.list(ordinary); len(list) != 1 || list[0]["name"] != "read_role" || list[0]["outputSchema"] == nil || list[0]["annotations"].(object)["readOnlyHint"] != true || list[0]["procedures"] != nil {
		t.Fatal("工具权限未按交集过滤", list)
	}
	// 对同一条持久化卡片校验入口开关、会员边界、工具权限及撤权后的历史补发。
	token, _, err := middleware.IssueSession(t.Context(), &middleware.AdminUser{Id: 42}, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	h := http.Header{"Authorization": []string{"Bearer " + token}}
	ui := func() *agentpb.RunEvent {
		return &agentpb.RunEvent{Sequence: 7, Payload: &agentpb.RunEvent_Ui{Ui: &agentpb.UIMessage{ToolName: "read_role"}}}
	}
	t.Setenv("DDSTARTER_AGENT_A2UI", "0")
	event := ui()
	if authorizeUIEvent(t.Context(), h, event) != nil || event.GetUi() != nil || event.Sequence != 7 {
		t.Fatal("关闭后仍显示界面或丢失游标")
	}
	t.Setenv("DDSTARTER_AGENT_A2UI", "1")
	if authorizeUIEvent(t.Context(), h, ui()) != nil || authorizeUI(t.Context(), h, "draft_role_menus") == nil || authorizeUI(context.WithValue(t.Context(), memberChannel{}, true), h, "read_role") == nil {
		t.Fatal("界面权限未绑定实际工具或入口")
	}
	// 经真实 MCP 入口验证签名、参数分发与撤权，不能仅依赖进程内的工具列表。
	call := func() *httptest.ResponseRecorder {
		t.Helper()
		const body = `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"read_role","arguments":{"id":88}}}`
		req := httptest.NewRequest("POST", "/internal/agent/mcp", strings.NewReader(body))
		delegation.Sign(req.Header, req.URL.Path, "42", rand.Text(), []byte(body))
		w := httptest.NewRecorder()
		businessCallback(w, req)
		return w
	}
	if w := call(); w.Code != 200 || !strings.Contains(w.Body.String(), `"structuredContent":{"id":88`) {
		t.Fatal("查询角色工具未返回结构化结果", w.Body)
	}
	exec("DELETE FROM admin_role_menu WHERE role_id=7 AND menu_id=3")
	snapshot := &agentpb.Run{Ui: &agentpb.UICapability{Version: "v0.9"}, Tools: []*agentpb.ToolStatus{{Name: "read_role"}}}
	if authorizeHistory(t.Context(), h, snapshot) == nil {
		t.Fatal("撤权后仍可读取界面运行摘要")
	}
	if authorizeUIEvent(t.Context(), h, ui()) == nil {
		t.Fatal("撤权后仍可重放卡片")
	}
	if w := call(); w.Code != 200 || !strings.Contains(w.Body.String(), `"isError":true`) {
		t.Fatal("撤权后仍可调用工具")
	}
	exec("DELETE FROM admin_menu_resource WHERE permission='system.role.read'")
	exec("DELETE FROM admin_agent_role WHERE role_id=7")
	if middleware.AllowAgent(ordinary, cli.CfDb, false) || call().Code != 403 {
		t.Fatal("入口撤权未生效")
	}
	ctx := middleware.DelegatedActor(t.Context(), 99)
	if len(businessTools.list(ctx)) != 2 {
		t.Fatal("管理员未看到读写工具")
	}
	if len(businessTools.list(middleware.DelegatedActor(t.Context(), 43))) != 0 {
		t.Fatal("停用账号仍可列举工具")
	}
	for _, input := range []string{`{"id":88,"actor":99}`, `{"id":88,"menus":[]}`, `{"id":0}`, `null`} {
		if _, e := businessTools.call(ctx, rand.Text(), "read_role", json.RawMessage(input)); e == nil {
			t.Fatal("非法参数仍可调用", input)
		}
	}
	if _, e := businessTools.call(ctx, rand.Text(), "not_registered", json.RawMessage(`{}`)); e == nil {
		t.Fatal("未注册工具被调用")
	}
	draft := func() (string, []byte) {
		t.Helper()
		run := rand.Text()
		r, e := businessTools.call(ctx, run, "read_role", json.RawMessage(`{"id":88}`))
		if e != nil {
			t.Fatal(e)
		}
		args, _ := json.Marshal(&mcp.DraftRoleMenusRequest{Id: 88, Version: r["version"].(string), Menus: []int64{3}})
		d, e := businessTools.call(ctx, run, "draft_role_menus", args)
		if e != nil {
			t.Fatal(e)
		}
		data, _ := json.Marshal(d["approval"])
		return run, data
	}
	run, b := draft()
	exec("UPDATE admin_user SET status=0 WHERE id=99")
	if _, e := businessTools.call(ctx, run, "read_role", json.RawMessage(`{"id":88}`)); e == nil || commitDecision(ctx, 99, run, b) != "denied" {
		t.Fatal("撤权未阻止调用")
	}
	exec("UPDATE admin_user SET status=1 WHERE id=99")
	run, b = draft()
	exec("UPDATE admin_agent_confirmation SET expires=0 WHERE run_id=?", run)
	if commitDecision(ctx, 99, run, b) != "denied" {
		t.Fatal("过期仍可执行")
	}
	run, b = draft()
	exec("UPDATE admin_role SET name='人工修改' WHERE id=88")
	if commitDecision(ctx, 99, run, b) != "denied" {
		t.Fatal("未识别版本冲突")
	}
	run, b = draft()
	if commitDecision(ctx, 42, run, b) != "denied" {
		t.Fatal("跨用户确认")
	}
	if commitDecision(ctx, 99, run, b) != "committed" {
		t.Fatal("提交失败")
	}
	exec("UPDATE admin_role SET name='再次人工修改' WHERE id=88")
	if commitDecision(ctx, 99, run, b) != "committed" {
		t.Fatal("重连未复用回执")
	}
	var name string
	if cli.CfDb.Raw("SELECT name FROM admin_role WHERE id=88").Scan(&name).Error != nil || name != "再次人工修改" {
		t.Fatal("重复执行覆盖新版本")
	}
	exec("DELETE FROM admin_role_menu WHERE role_id=88")
	exec("DELETE FROM admin_role WHERE id=88")
}

// TestToolRegistration 禁止重复绑定同名工具。
func TestToolRegistration(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("重复工具注册没有被拒绝")
		}
	}()
	registerTools(roleTools(), roleTools())
}

// TestMemberCatalogGate 会员展示开关不影响后台，撤销时保留补发游标。
func TestMemberCatalogGate(t *testing.T) {
	ctx := context.WithValue(t.Context(), memberChannel{}, true)
	t.Setenv("DDSTARTER_AGENT_A2UI", "1")
	t.Setenv("DDSTARTER_MEMBER_A2UI", "1")
	event := func(name string) *agentpb.RunEvent {
		return &agentpb.RunEvent{Sequence: 5, Payload: &agentpb.RunEvent_Ui{Ui: &agentpb.UIMessage{ToolName: name}}}
	}
	good, bad := event("member_text"), event("read_role")
	if authorizeUIEvent(ctx, nil, good) != nil || good.GetUi() == nil || authorizeUIEvent(ctx, nil, bad) != nil || bad.GetUi() != nil || authorizeUI(ctx, nil, "read_role") == nil {
		t.Fatal("会员目录权限错误")
	}
	r := &agentpb.Run{Ui: &agentpb.UICapability{Version: "v0.9", CatalogId: memberTextCatalog}}
	if authorizeHistory(ctx, nil, r) != nil || r.Ui == nil {
		t.Fatal("无法恢复本人卡片")
	}
	t.Setenv("DDSTARTER_MEMBER_A2UI", "0")
	if authorizeUIEvent(ctx, nil, good) != nil || good.GetUi() != nil || good.Sequence != 5 || authorizeHistory(ctx, nil, r) != nil || r.Ui != nil {
		t.Fatal("关闭未退回文本")
	}
}

// TestRoleToolContract 从实际注册结果验证公开约束，测试无需数据库或模型。
func TestRoleToolContract(t *testing.T) {
	tools := roleTools()
	read, draft := tools[0], tools[1]
	if read.name != "read_role" || !read.readOnly || draft.name != "draft_role_menus" || draft.readOnly || len(draft.procedures) != 2 {
		t.Fatal("工具身份、只读标记或授权要求变化")
	}
	if !reflect.DeepEqual(draft.input["required"], []string{"id", "version", "menus"}) || draft.input["additionalProperties"] != false {
		t.Fatal("输入必填项或未知字段规则丢失")
	}
	menus := draft.input["properties"].(object)["menus"].(object)
	if menus["type"] != "array" || menus["uniqueItems"] != true || menus["maxItems"] != uint32(200) || menus["items"].(object)["minimum"] != int64(1) {
		t.Fatal("菜单约束丢失")
	}
	method := mcp.File_mcp_v1_role_tools_proto.Services().ByName("RoleToolsService").Methods().ByName("DraftRoleMenus")
	calls := 0
	tool := toolHandler(method, func(_ context.Context, run string, in *mcp.DraftRoleMenusRequest) (object, error) {
		calls++
		if in.Menus == nil || in.Id != 9007199254740993 || run != "run" {
			t.Fatal("空数组、编号精度或委托信息丢失")
		}
		return object{"unchanged": true}, nil
	})
	ids := make([]int64, 201)
	for i := range ids {
		ids[i] = int64(i + 1)
	}
	oversized, err := json.Marshal(&mcp.DraftRoleMenusRequest{Id: 1, Version: "v", Menus: ids})
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{
		string(oversized),
		`null`,
		`{"id":1,"version":"v"}`,
		`{"id":1,"version":"v","menus":null}`,
		`{"id":1,"version":"v","menus":[1,1]}`,
		`{"id":1,"version":"v","menus":[0]}`,
		`{"id":1,"version":"v","menus":[null]}`,
		`{"id":1,"version":"v","menus":[],"actor":1}`,
		`{"id":"1","version":"v","menus":[]}`,
	} {
		if _, err := tool.handle(t.Context(), "run", json.RawMessage(raw)); err == nil {
			t.Fatal("接受非法参数", raw)
		}
	}
	if _, err := tool.handle(t.Context(), "run", json.RawMessage(`{"id":9007199254740993,"version":"v","menus":[]}`)); err != nil || calls != 1 {
		t.Fatal("合法空列表未单次执行", err)
	}
	if validToolJSON(draft.output, []byte(`{"approval":{"id":"a"}}`)) || validToolJSON(read.output, []byte(`{"id":1,"name":"","version":"","menus":[],"secret":"x"}`)) {
		t.Fatal("输出字段未按契约校验")
	}
}
