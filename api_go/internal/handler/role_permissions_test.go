package handler

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"ddstarter/api_go/config"
	"ddstarter/api_go/internal/cli"
	"ddstarter/api_go/internal/dao"
	"ddstarter/api_go/internal/delegation"
	"ddstarter/api_go/internal/middleware"
	"ddstarter/api_go/internal/model"
	agentpb "ddstarter/proto/gen/go/agent/v1"
	mcp "ddstarter/proto/gen/go/mcp/v1"
	pb "ddstarter/proto/gen/go/system/v1"

	"connectrpc.com/connect"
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
	exec("INSERT INTO admin_menu_resource(menu_id,path,permission) VALUES(3,'/system.v1.RoleService/ListRoles','system.role.list'),(8,'/system.v1.RoleService/ListRoles','system.role.list'),(8,'/system.v1.RoleService/UpdateRole','system.role.update')")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ctx, tx := cli.Begin(context.Background())
	must(dao.AdminRole.Update(ctx, &pb.UpdateRoleRequest{Id: 7, Name: "rollback"}))
	must(tx.Rollback().Error)
	oldApp := config.App
	t.Cleanup(func() { config.App = oldApp })
	config.App = &config.Config{}
	config.App.Middleware.Jwt.Key = rand.Text() + rand.Text()

	exec("INSERT INTO admin_user(id,username,status,is_admin) VALUES (99,'operator',1,1)")
	t.Run("Members", func(t *testing.T) { checkMembers(t, exec) })
	t.Run("AgentConfirmation", func(t *testing.T) { checkAgentTools(t, exec) })
	token, _, err := middleware.IssueSession(t.Context(), &middleware.AdminUser{Id: 99}, "127.0.0.1")
	must(err)
	svc := System{}
	read := func() *pb.UpdateRoleRequest {
		t.Helper()
		res, err := svc.GetRole(t.Context(), authorized(&pb.GetRoleRequest{Id: 7}, token))
		must(err)
		role := res.Msg.Item
		if role.Version == "" || role.Name != "" || role.GetAccountCount() != 2 {
			t.Fatal("版本、回滚或账号统计异常")
		}
		return &pb.UpdateRoleRequest{Id: role.Id, Code: role.Code, Status: role.Status, Version: role.Version, Menus: role.Menus}
	}
	tree, err := svc.ListMenus(t.Context(), authorized(&pb.ListMenusRequest{ForRole: true}, token))
	must(err)
	items := tree.Msg.Items
	if len(items) != 2 || !items[0].GetHasWrite() || items[1].HasWrite == nil || items[1].GetHasWrite() {
		t.Fatal("资源分类异常")
	}
	update := func(q *pb.UpdateRoleRequest) error {
		_, err := svc.UpdateRole(t.Context(), authorized(q, token))
		return err
	}
	create := func(code string) error {
		_, err := svc.CreateRole(t.Context(), authorized(&pb.CreateRoleRequest{Code: code, Status: 1, Menus: []*pb.RoleMenu{{MenuId: 3}}}, token))
		return err
	}
	editMenu := func(q *pb.UpdateMenuRequest) error {
		_, err := svc.UpdateMenu(t.Context(), authorized(q, token))
		return err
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
	role.Menus = []*pb.RoleMenu{{MenuId: 3}, {MenuId: 8}}
	must(update(role))
	check(2, true)
	role.Menus = role.Menus[:1]
	if connect.CodeOf(update(role)) != connect.CodeAborted {
		t.Fatal("过期版本应被拒绝")
	}
	check(2, true)
	role.Version = read().Version
	must(update(role))
	check(1, false)
	role = read()
	role.Status = 0
	must(update(role))
	check(0, false)
	role = read()
	role.Status = 1
	must(update(role))
	check(1, false)

	role.Code = "copy"
	role.Version = ""
	must(create(role.Code))
	for _, path := range []string{"/api/v1/roles", "/system.v1.AccountService/Login", "/system.v1.RoleService/Unknown"} {
		if connect.CodeOf(editMenu(&pb.UpdateMenuRequest{Id: 3, Resources: []*pb.MenuResource{{Path: path}}})) != connect.CodeInvalidArgument {
			t.Fatalf("不应绑定 %s", path)
		}
	}
	menu := &pb.UpdateMenuRequest{Id: 3, Status: 0, Resources: []*pb.MenuResource{{Path: "/system.v1.RoleService/ListRoles"}}}
	must(editMenu(menu))
	check(0, false)
	menu.Status = 1
	must(editMenu(menu))
	check(1, false)
	menu.Resources = nil
	must(editMenu(menu))
	if ok, err := middleware.Allowed(db, 42, "system.role.list", false); err != nil || ok {
		t.Fatal("资源删除未生效")
	}

	// 同一个版本并发修改角色编码，只允许一个请求提交。
	base := read()
	results := make(chan error, 2)
	for _, code := range []string{"first", "second"} {
		q := &pb.UpdateRoleRequest{Id: base.Id, Code: code, Version: base.Version, Status: base.Status, Menus: base.Menus}
		go func() { results <- update(q) }()
	}
	checkRace := func(want connect.Code) {
		a, b := <-results, <-results
		if a != nil {
			a, b = b, a
		}
		if a != nil || connect.CodeOf(b) != want {
			t.Fatalf("并发写入结果 %v %v", a, b)
		}
	}
	checkRace(connect.CodeAborted)

	// 提交后重试相同编码，数据库只保留一个有效角色。
	role.Code = "retry"
	must(create(role.Code))
	var conflict *connect.Error
	if !errors.As(create(role.Code), &conflict) || conflict.Meta().Get("X-Error-Code") != "ROLE_CODE_EXISTS" {
		t.Fatal("重复编码应返回明确冲突")
	}
	var count int64
	must(db.Model(&model.AdminRole{}).Where("code=?", "retry").Count(&count).Error)
	if count != 1 {
		t.Fatalf("重复创建 %d", count)
	}
	exec("UPDATE admin_role SET status=-1 WHERE code='retry'")
	must(create(role.Code))

	// 即使同时发起两次创建，数据库也只允许一条未删除的同编码记录。
	role.Code = "parallel"
	for range 2 {
		go func() { results <- create(role.Code) }()
	}
	checkRace(connect.CodeAlreadyExists)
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
		done := make(chan error, 1)
		go func() {
			if method == "DELETE" {
				_, err := svc.DeleteMenu(t.Context(), authorized(&pb.DeleteMenuRequest{Id: 8}, token))
				done <- err
				return
			}
			done <- editMenu(&pb.UpdateMenuRequest{Id: 8, Status: 1, Resources: []*pb.MenuResource{{Path: "/system.v1.RoleService/GetRole"}}})
		}()
		select {
		case <-reached:
		case <-time.After(5 * time.Second):
			t.Fatal("未到达菜单写入")
		}
		must(tx.Commit().Error)
		result := <-done
		must(db.Callback().Update().Remove(hook))
		must(result)
		allowed, err := middleware.Allowed(db, 42, "system.role.read", false)
		must(err)
		if allowed != (method == "PUT") {
			t.Fatalf("%s 后新增绑定授权异常", method)
		}

	}
}

// authorized 使用真实签名会话调用系统方法，覆盖服务级鉴权。
func authorized[T any](msg *T, token string) *connect.Request[T] {
	req := connect.NewRequest(msg)
	req.Header().Set("Authorization", "Bearer "+token)
	return req
}

func TestMenuTree(t *testing.T) {
	items := tree([]*pb.Menu{{Id: 3, ParentId: 2}, {Id: 2, ParentId: 1}, {Id: 1, Sequence: 5}, {Id: 4, ParentId: 9}})
	if len(items) != 2 || items[0].Children[0].Children[0].Id != 3 || items[1].Id != 4 {
		t.Fatal("层级、排序或孤立菜单处理错误")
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
	exec("INSERT INTO admin_menu_resource(menu_id,path,permission) VALUES (3,'/system.v1.RoleService/GetRole','system.role.read')")
	exec("INSERT INTO admin_role_menu(role_id,menu_id) VALUES (7,3)")
	if list := businessTools.list(ordinary); len(list) == 0 || list[0]["name"] != "read_role" || list[0]["outputSchema"] == nil || list[0]["annotations"].(object)["readOnlyHint"] != true || list[0]["procedures"] != nil {
		t.Fatal("工具权限未按交集过滤", list)
	}
	for _, item := range businessTools.list(ordinary) {
		switch item["name"] {
		case "draft_role_menus", "draft_update_role", "list_users", "draft_delete_user":
			t.Fatal("列出了未授权工具", item["name"])
		}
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
	t.Setenv("DDSTARTER_AGENT_A2UI", "")
	if !uiEnabled(t.Context()) || uiEnabled(context.WithValue(t.Context(), memberChannel{}, true)) {
		t.Fatal("仅后台默认开启工作台")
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
	if len(businessTools.list(ctx)) != len(businessTools) {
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
	port := os.Getenv("DDSTARTER_TEST_REDIS_PORT")
	if port == "" {
		t.Fatal("请提供隔离 Redis 端口 DDSTARTER_TEST_REDIS_PORT")
	}
	old := cli.RedisClient
	cli.RedisClient = cli.NewRedisClient(config.Redis{Addr: "127.0.0.1", Port: port})
	t.Cleanup(func() { cli.RedisClient.Close(); cli.RedisClient = old })
	adminToken, _, err := middleware.IssueSession(t.Context(), &middleware.AdminUser{Id: 99}, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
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
		if commitDecision(ctx, 99, run, data) != "denied" {
			t.Fatal("缺少审批凭证仍能执行")
		}
		a := d["approval"].(object)
		raw, _ := json.Marshal(approvalProof{Session: dao.Fingerprint([]byte(adminToken))})
		if e := cli.RedisClient.Set(ctx, proofKey(&model.AdminAgentConfirmation{Approval: a["id"].(string), Digest: a["digest"].(string)}), raw, time.Minute).Err(); e != nil {
			t.Fatal(e)
		}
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
	checkAdminTools(t, ctx, adminToken)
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
