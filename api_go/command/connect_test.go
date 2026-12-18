package command

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	pb "ddstarter/api_go/gen/system/v1"
	rpc "ddstarter/api_go/gen/system/v1/systemv1connect"
	"ddstarter/api_go/internal"
	"ddstarter/api_go/internal/access"
	"ddstarter/api_go/internal/middleware"
	"ddstarter/api_go/internal/model"
	"ddstarter/api_go/scripts"

	"connectrpc.com/connect"
	"gorm.io/gorm"
)

func signed[T any](msg *T, token string) *connect.Request[T] {
	req := connect.NewRequest(msg)
	req.Header().Set("Authorization", "Bearer "+token)
	return req
}

// 复用真实初始化库与登录回归的测试验证码。跨协议读写相同角色，同一份授权变更只执行业务一次。
func checkConnect(t *testing.T, db *gorm.DB, encrypted string, pk *rsa.PublicKey) {
	ctx := t.Context()
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	srv := httptest.NewUnstartedServer(internal.NewHandler())
	srv.EnableHTTP2 = true
	srv.StartTLS()
	defer srv.Close()
	client := srv.Client()
	account := rpc.NewAccountServiceClient(client, srv.URL+"/api", connect.WithProtoJSON())
	token, e := account.Login(ctx, connect.NewRequest(&pb.LoginRequest{Username: "admin", Password: encrypted, CaptchaId: "rpc", CaptchaCode: "1082"}))
	must(e)
	admin := token.Msg.AccessToken
	if admin == "" || token.Header().Get("X-Trace-Id") == "" {
		t.Fatal("登录或追踪失败")
	}
	roles := rpc.NewRoleServiceClient(client, srv.URL)
	users := rpc.NewUserServiceClient(client, srv.URL)
	menus := rpc.NewMenuServiceClient(client, srv.URL)
	_, e = roles.ListRoles(ctx, connect.NewRequest(&pb.ListRolesRequest{}))
	if connect.CodeOf(e) != connect.CodeUnauthenticated {
		t.Fatal("匿名请求未被拒绝", e)
	}
	var id int64
	must(db.Table("admin_role").Where("code='test_role' AND status=1").Select("id").Scan(&id).Error)
	detail, e := roles.GetRole(ctx, signed(&pb.GetRoleRequest{Id: id}, admin))
	must(e)
	if detail.Msg.Item.Name != "更新后的角色" {
		t.Fatal("REST 更新未同步")
	}
	update := &pb.UpdateRoleRequest{Id: id, Version: detail.Msg.Item.Version, Name: "RPC 角色", Code: "test_role", Status: 1, Menus: []*pb.RoleMenu{{MenuId: 8}, {MenuId: 13}}}
	_, e = roles.UpdateRole(ctx, signed(update, admin))
	must(e)
	_, e = roles.UpdateRole(ctx, signed(update, admin))
	if connect.CodeOf(e) != connect.CodeAborted {
		t.Fatal("未阻止过期写入", e)
	}
	_, e = roles.CreateRole(ctx, signed(&pb.CreateRoleRequest{Code: "test_role", Status: 1}, admin))
	if connect.CodeOf(e) != connect.CodeAlreadyExists {
		t.Fatal("重复编码未拒绝", e)
	}
	rest := func(path, auth string) string {
		t.Helper()
		req, e := http.NewRequestWithContext(ctx, "GET", srv.URL+"/api/v1/"+path, nil)
		must(e)
		req.Header.Set("Authorization", "Bearer "+auth)
		res, e := client.Do(req)
		must(e)
		defer res.Body.Close()
		b, e := io.ReadAll(res.Body)
		must(e)
		if !json.Valid(b) {
			t.Fatalf("非法 REST 响应 %d", res.StatusCode)
		}
		return string(b)
	}
	if !strings.Contains(rest("roles", admin), "RPC 角色") {
		t.Fatal("RPC 写入不可见")
	}
	if strings.Contains(rest("users", admin), "password") {
		t.Fatal("返回了密码")
	}
	list, e := users.ListUsers(ctx, signed(&pb.ListUsersRequest{Current: 1, PageSize: 1}, admin))
	must(e)
	if len(list.Msg.Items) != 1 || list.Msg.Total < 2 {
		t.Fatal("分页返回不一致")
	}
	_, e = account.UpdateCurrentUser(ctx, signed(&pb.UpdateCurrentUserRequest{Name: "当前账号"}, admin))
	must(e)
	next, e := rsa.EncryptOAEP(sha256.New(), rand.Reader, pk, []byte(rand.Text()), nil)
	must(e)
	_, e = account.ChangePassword(ctx, signed(&pb.ChangePasswordRequest{OldPassword: encrypted, NewPassword: base64.StdEncoding.EncodeToString(next)}, admin))
	must(e)
	current, e := account.GetCurrentUser(ctx, signed(&pb.GetCurrentUserRequest{}, admin))
	must(e)
	if len(current.Msg.Permissions) != 26 {
		t.Fatal("管理员权限不完整")
	}
	if current.Msg.Item.Name != "当前账号" || current.Msg.Item.Status != 1 {
		t.Fatal("修改密码覆盖了资料")
	}
	tree, e := menus.ListMenus(ctx, signed(&pb.ListMenusRequest{ForRole: true}, admin))
	must(e)
	if len(tree.Msg.Items) == 0 || tree.Msg.Items[0].HasWrite == nil {
		t.Fatal("菜单分类缺失")
	}
	_, e = account.ListCurrentMenus(ctx, signed(&pb.ListCurrentMenusRequest{}, admin))
	must(e)

	// 普通账号通过实际用户写入接口建立分组，同时验证原生 gRPC、Connect 和兼容 REST。
	username := "member" + rand.Text()[:8]
	_, e = users.CreateUser(ctx, signed(&pb.CreateUserRequest{Username: username, Password: encrypted, Status: 1, Roles: []*pb.UserRole{{RoleId: id}}}, admin))
	must(e)
	// 登录名按 MySQL 的排序规则在全表唯一，冲突不能创建额外的角色绑定。
	_, e = users.CreateUser(ctx, signed(&pb.CreateUserRequest{Username: strings.ToUpper(username), Password: encrypted, Status: 1}, admin))
	var duplicate *connect.Error
	if !errors.As(e, &duplicate) || duplicate.Code() != connect.CodeAlreadyExists || duplicate.Meta().Get("X-Error-Code") != "USER_USERNAME_EXISTS" {
		t.Fatal("重复登录名未返回业务冲突", e)
	}
	var uid int64
	must(db.Table("admin_user").Where("username=?", username).Select("id").Scan(&uid).Error)
	ordinary, _, e := middleware.AuthMiddleware.TokenGenerator(&middleware.AdminUser{Id: uid})
	must(e)
	must(db.Exec("INSERT INTO admin_session(user_id,digest,ip,expires_at) VALUES (?,SHA2(?,256),'127.0.0.1',UNIX_TIMESTAMP()+600)", uid, ordinary).Error)
	grpc := rpc.NewRoleServiceClient(client, srv.URL, connect.WithGRPC())
	_, e = grpc.ListRoles(ctx, signed(&pb.ListRolesRequest{}, ordinary))
	must(e)
	profile, err := account.GetCurrentUser(ctx, signed(&pb.GetCurrentUserRequest{}, ordinary))
	must(err)
	ordinaryUsers, e := users.ListUsers(ctx, signed(&pb.ListUsersRequest{}, ordinary))
	must(e)
	for _, row := range ordinaryUsers.Msg.Items {
		if row.Id == 1 {
			t.Fatal("普通账号列表包含超级管理员")
		}
	}
	_, e = users.GetUser(ctx, signed(&pb.GetUserRequest{Id: 1}, ordinary))
	if connect.CodeOf(e) != connect.CodePermissionDenied {
		t.Fatal("普通账号不应读取超级管理员详情", e)
	}
	if strings.Join(profile.Msg.Permissions, ",") != "system.menu.list,system.role.list,system.role.read,system.user.list,system.user.read" {
		t.Fatal("普通账号操作不一致", profile.Msg.Permissions)
	}
	_, e = roles.DeleteRole(ctx, signed(&pb.DeleteRoleRequest{Id: id}, ordinary))
	if connect.CodeOf(e) != connect.CodePermissionDenied {
		t.Fatal("不应获得删除权限", e)
	}
	if !strings.Contains(rest("roles", ordinary), `"success":true`) {
		t.Fatal("兼容权限不一致")
	}
	// 模拟数据源不可用。不能借用实例内的旧授权快照继续执行。
	actor, err := middleware.Identity(ctx, "Bearer "+ordinary)
	must(err)
	closed := db.Begin()
	must(closed.Rollback().Error)
	if _, err = middleware.Authorize(actor, rpc.RoleServiceListRolesProcedure, closed, false); connect.CodeOf(err) != connect.CodeUnavailable {
		t.Fatal("授权数据源不可用时应拒绝", err)
	}
	// 给普通账号角色编辑权，但它不能把未拥有的删除操作授予自己。
	item, err := roles.GetRole(ctx, signed(&pb.GetRoleRequest{Id: id}, admin))
	must(err)
	update.Version = item.Msg.Item.Version
	update.Menus = append(update.Menus, &pb.RoleMenu{MenuId: 10})
	_, e = roles.UpdateRole(ctx, signed(update, admin))
	must(e)
	item, err = roles.GetRole(ctx, signed(&pb.GetRoleRequest{Id: id}, ordinary))
	must(err)
	update.Version = item.Msg.Item.Version
	update.Menus = append(update.Menus, &pb.RoleMenu{MenuId: 11})
	_, e = roles.UpdateRole(ctx, signed(update, ordinary))
	if connect.CodeOf(e) != connect.CodePermissionDenied {
		t.Fatal("不得授予范围外权限", e)
	}
	// 两个菜单共用列表操作，撤销最后一条后新请求必须立即拒绝。
	for _, menu := range []int64{8, 13} {
		must(db.Exec("UPDATE admin_menu SET status=0 WHERE id=?", menu).Error)
		_, e = roles.ListRoles(ctx, signed(&pb.ListRolesRequest{}, ordinary))
		if menu == 8 {
			must(e)
		} else if connect.CodeOf(e) != connect.CodePermissionDenied {
			t.Fatal(e)
		}
	}
	must(db.Exec("UPDATE admin_menu SET status=1 WHERE id IN (8,13)").Error)
	_, e = users.UpdateUser(ctx, signed(&pb.UpdateUserRequest{Id: uid, Status: 1}, admin))
	must(e)
	_, e = roles.ListRoles(ctx, signed(&pb.ListRolesRequest{}, ordinary))
	if connect.CodeOf(e) != connect.CodePermissionDenied {
		t.Fatal("移除分组未生效")
	}
	// 同一令牌在不同协议入口均须立即失去权限。
	_, e = grpc.ListRoles(ctx, signed(&pb.ListRolesRequest{}, ordinary))
	if connect.CodeOf(e) != connect.CodePermissionDenied || strings.Contains(rest("roles", ordinary), `"success":true`) {
		t.Fatal("跨入口撤权未生效", e)
	}
	checkOperations(t, client, srv.URL, admin, ordinary, encrypted)
	_, e = users.DeleteUser(ctx, signed(&pb.DeleteUserRequest{Id: uid}, admin))
	must(e)
	_, e = account.GetCurrentUser(ctx, signed(&pb.GetCurrentUserRequest{}, ordinary))
	if connect.CodeOf(e) != connect.CodeUnauthenticated {
		t.Fatal("停用账号未失效", e)
	}
	_, e = roles.DeleteRole(ctx, signed(&pb.DeleteRoleRequest{Id: id}, admin))
	must(e)
	_, e = account.Logout(ctx, signed(&pb.LogoutRequest{}, admin))
	must(e)
	_, e = account.GetCurrentUser(ctx, signed(&pb.GetCurrentUserRequest{}, admin))
	if connect.CodeOf(e) != connect.CodeUnauthenticated {
		t.Fatal("退出后会话仍有效", e)
	}
}

func checkMigration(t *testing.T, db *gorm.DB) {
	t.Helper()
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	// 只在初始化测试专用库内还原 M1 字段，保留路径和关联数据。
	var name string
	must(db.Raw("SELECT DATABASE()").Scan(&name).Error)
	if name != "ddstarter_init_test" {
		t.Fatal("仅允许专用测试库")
	}
	must(db.Exec("ALTER TABLE admin_menu_resource DROP COLUMN permission").Error)
	must(migratePermissions(db))
	must(migratePermissions(db))
	var comment string
	must(db.Raw("SELECT column_comment FROM information_schema.columns WHERE table_schema=DATABASE() AND table_name='admin_menu_resource' AND column_name='permission'").Scan(&comment).Error)
	if !strings.Contains(scripts.Schema, "COMMENT '"+comment+"'") || comment == "" {
		t.Fatal("权限列与新库注释不一致")
	}
	var rows []model.AdminMenuResource
	must(db.Find(&rows).Error)
	codes := map[string]int{}
	for _, r := range rows {
		code := access.Permission(r.Method, r.Path)
		if code == "" || code != r.Permission {
			t.Fatal(r.ID)
		}
		codes[code]++
	}
	if len(rows) != 28 || len(codes) != 26 || codes["system.role.list"] != 2 || codes["system.menu.list"] != 2 {
		t.Fatal(codes)
	}
	_, e := auditPermissions(db)
	must(e)
	must(db.Exec("UPDATE admin_menu_resource SET permission='wrong' WHERE id=7").Error)
	if _, e := auditPermissions(db); e == nil {
		t.Fatal("未检出权限码冲突")
	}
	if e := migratePermissions(db); e == nil {
		t.Fatal("回填不应覆盖冲突")
	}
	must(db.Exec("UPDATE admin_menu_resource SET permission='system.role.list' WHERE id=7").Error)
	// 两个普通角色提供同一权限，独立验证任一角色失效及最后一次撤权。
	must(db.Exec("INSERT INTO admin_role(id,code,status) VALUES(71,'first',1),(72,'second',1)").Error)
	must(db.Exec("INSERT INTO admin_user_role(user_id,role_id) VALUES(2,71),(2,72)").Error)
	must(db.Exec("INSERT INTO admin_role_menu(role_id,menu_id) VALUES(71,8),(72,13)").Error)
	for _, role := range []int{0, 71, 72} {
		if role != 0 {
			must(db.Exec("UPDATE admin_role SET status=0 WHERE id=?", role).Error)
		}
		ok, e := middleware.Allowed(db, 2, "system.role.list", false)
		must(e)
		if ok != (role != 72) {
			t.Fatal(role, ok)
		}
		_, e = auditPermissions(db)
		must(e)
	}
}
