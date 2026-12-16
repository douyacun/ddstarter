package handler

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"ddstarter/api_go/config"
	pb "ddstarter/api_go/gen/system/v1"
	"ddstarter/api_go/internal/cli"
	"ddstarter/api_go/internal/dao"
	"ddstarter/api_go/internal/middleware"
	"ddstarter/api_go/internal/model"

	"github.com/casbin/casbin/v2"
	casbinmodel "github.com/casbin/casbin/v2/model"
	"github.com/casbin/casbin/v2/persist"
	gormadapter "github.com/casbin/gorm-adapter/v3"
	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

type unavailablePolicyStore struct{ persist.Adapter }

func (unavailablePolicyStore) LoadPolicy(casbinmodel.Model) error {
	return errors.New("模拟策略加载失败")
}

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
	oldDB, old := cli.CfDb, middleware.Enforcer
	t.Cleanup(func() { cli.CfDb = oldDB; middleware.Enforcer = old })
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
	exec("INSERT INTO admin_menu_resource(menu_id,path,method) VALUES(3,'/shared','GET'),(8,'/shared','GET'),(8,'/edit','PUT')")
	adapter, err := gormadapter.NewAdapterByDB(db)
	if err != nil {
		t.Fatal(err)
	}
	middleware.Enforcer, err = casbin.NewSyncedEnforcer("../../config/rbac_model.conf", adapter)
	if err != nil {
		t.Fatal(err)
	}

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
	config.App = &config.Config{Authorization: "rbac"}
	config.App.Middleware.Jwt.Key = rand.Text() + rand.Text()
	middleware.NewJwtMiddleware()
	exec("INSERT INTO admin_user(id,username,status,is_admin) VALUES (99,'operator',1,1)")
	t.Run("Members", func(t *testing.T) { checkMembers(t, exec) })
	t.Run("AgentConfirmation", func(t *testing.T) { checkAgentTools(t, exec) })
	token, _, err := middleware.AuthMiddleware.TokenGenerator(&middleware.AdminUser{Id: 99})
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
			path, method string
			want         bool
		}{{"/shared", "GET", n > 0}, {"/edit", "PUT", write}} {
			ok, err := middleware.Enforcer.Enforce("7", item.path, item.method)
			must(err)
			if ok != item.want {
				t.Fatalf("%s 策略应为 %v", item.path, item.want)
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
	menu := &pb.Menu{Id: 3, Status: 0, Resources: []*pb.MenuResource{{Path: "/shared", Method: "GET"}}}
	send("PUT", "/menus/3", menu, 200)
	check(0, false)
	menu.Status = 1
	send("PUT", "/menus/3", menu, 200)
	check(1, false)
	menu.Resources = nil
	send("PUT", "/menus/3", menu, 200)
	if ok, err := middleware.Enforcer.Enforce("7", "/shared", "GET"); err != nil || ok {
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

	// 提交成功后模拟刷新失败。响应必须表明已落库，重复编码不能创建第二条。
	middleware.Enforcer.SetAdapter(unavailablePolicyStore{adapter})
	role.Code = "retry"
	response := send("POST", "/roles", role, 200)
	middleware.Enforcer.SetAdapter(adapter)
	if !strings.Contains(response, `"policy_refresh_pending":true`) {
		t.Fatal(response)
	}
	if !strings.Contains(send("POST", "/roles", role, 409), "ROLE_CODE_EXISTS") {
		t.Fatal("重复编码应返回明确冲突")
	}
	var count int64
	must(db.Model(&model.AdminRole{}).Where("code=?", "retry").Count(&count).Error)
	if count != 1 {
		t.Fatalf("重复创建 %d", count)
	}
	must(middleware.ReloadPolicies())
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
	// 若菜单处理器在 UPDATE 之前查询角色，提交后会遗漏刚绑定的角色。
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
		must(tx.Exec("INSERT INTO casbin_rule(ptype,v0,v1,v2,v3,v4,v5) VALUES('p',?,'/old','GET','','','')", id).Error)
		reached := make(chan struct{}, 1)
		hook := "test:menu_" + method
		must(db.Callback().Update().Before("gorm:update").Register(hook, func(q *gorm.DB) {
			if q.Statement.Table == "admin_menu" {
				reached <- struct{}{}
			}
		}))
		body, err := json.Marshal(&pb.Menu{Id: 8, Status: 1, Resources: []*pb.MenuResource{{Method: "GET", Path: "/new"}}})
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
		var paths []string
		must(db.Table("casbin_rule").Where("ptype='p' AND v0=?", id).Pluck("v1", &paths).Error)
		if method == "PUT" && (len(paths) != 1 || paths[0] != "/new") || method == "DELETE" && len(paths) > 0 {
			t.Fatalf("%s 后策略异常 %v", method, paths)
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
	exec("DELETE FROM admin_agent_role WHERE role_id=7")
	if middleware.AllowAgent(ordinary, cli.CfDb, false) {
		t.Fatal("入口撤权未生效")
	}
	ctx := middleware.DelegatedActor(t.Context(), 99)
	if len(roleTools(ctx)) != 2 {
		t.Fatal("管理员未看到读写工具")
	}
	if len(roleTools(middleware.DelegatedActor(t.Context(), 43))) != 0 {
		t.Fatal("停用账号仍可列举工具")
	}
	draft := func() (string, []byte) {
		t.Helper()
		r, e := callRoleTool(ctx, "", "read_role", toolRequest{ID: 88})
		if e != nil {
			t.Fatal(e)
		}
		run := rand.Text()
		d, e := callRoleTool(ctx, run, "draft_role_menus", toolRequest{ID: 88, Version: r["version"].(string), Menus: []int64{3}})
		if e != nil {
			t.Fatal(e)
		}
		data, _ := json.Marshal(d["approval"])
		return run, data
	}
	run, b := draft()
	exec("UPDATE admin_user SET status=0 WHERE id=99")
	if _, e := callRoleTool(ctx, run, "read_role", toolRequest{ID: 88}); e == nil || commitDecision(ctx, 99, run, b) != "denied" {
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
