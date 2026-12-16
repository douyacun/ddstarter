package handler

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/casbin/casbin/v2"
	casbinmodel "github.com/casbin/casbin/v2/model"
	"github.com/casbin/casbin/v2/persist"
	gormadapter "github.com/casbin/gorm-adapter/v3"
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"
	"github.com/go-admin-prime/go_admin_prime/internal/cli"
	"github.com/go-admin-prime/go_admin_prime/internal/dao"
	"github.com/go-admin-prime/go_admin_prime/internal/entity"
	"github.com/go-admin-prime/go_admin_prime/internal/middleware"
	"github.com/go-admin-prime/go_admin_prime/internal/model"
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
	ddl, err := os.ReadFile("../../scripts/go_admin_prime初始化.sql")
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
	exec("INSERT INTO admin_user(id,status) VALUES(41,-1),(42,1),(43,0)")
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
	must(dao.AdminRole.Update(ctx, &entity.AdminRole{ID: 7, Name: "rollback"}))
	must(tx.Rollback().Error)
	h := server.New()
	h.GET("/roles/:id", AdminRoleInfo)
	h.GET("/menus", AdminMenuList)
	h.PUT("/roles/:id", AdminRoleUpdate)
	h.PUT("/menus/:id", AdminMenuEdit)
	h.POST("/roles", AdminRoleAdd)
	h.DELETE("/menus/:id", AdminMenuDelete)
	read := func() entity.AdminRole {
		t.Helper()
		detail := ut.PerformRequest(h.Engine, "GET", "/roles/7", nil)
		var result struct {
			Data entity.AdminRole `json:"data"`
		}
		if err := json.Unmarshal(detail.Body.Bytes(), &result); err != nil || result.Data.Version == "" {
			t.Fatalf("角色版本缺失 %s", detail.Body.String())
		}
		if result.Data.Name != "" || result.Data.AccountCount == nil || *result.Data.AccountCount != 2 {
			t.Fatal("回滚或账号统计异常")
		}
		return result.Data
	}
	var tree struct{ Data entity.AdminMenuList }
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
	role.Menus = entity.AdminRoleMenuList{{MenuID: 3}, {MenuID: 8}}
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
	menu := entity.AdminMenu{ID: 3, Status: 0, Resources: entity.AdminMenuResourceList{{Path: "/shared", Method: "GET"}}}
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
		must(lockRoleMenus(tx, entity.AdminRoleMenuList{{MenuID: 8}}))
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
		body, err := json.Marshal(entity.AdminMenu{ID: 8, Status: 1, Resources: entity.AdminMenuResourceList{{Method: "GET", Path: "/new"}}})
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
