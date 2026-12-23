package access

import (
	"testing"

	common "ddstarter/proto/gen/go/common/v1"
	pb "ddstarter/proto/gen/go/system/v1"
)

func TestDeclarations(t *testing.T) {
	counts := map[string]int{}
	for _, op := range System.Methods {
		if op.Permission != "" {
			counts[op.Permission]++
		}
	}
	if len(System.Methods) != len(System.Descriptors) || len(counts) == 0 {
		t.Fatal("方法或编码数量变化，请核对权限映射")
	}
	for _, n := range counts {
		if n != 1 {
			t.Fatal("重复权限编码")
		}
	}
	c := Catalog{Methods: map[string]Operation{}}
	a := &common.Access{}
	if c.register("missing", nil) == nil || c.register("unknown", a) == nil {
		t.Fatal("无效声明未阻止")
	}
	a.Mode = &common.Access_Permission{}
	if c.register("empty", a) == nil {
		t.Fatal("空编码未拒绝")
	}
	a.Mode = &common.Access_Permission{Permission: "system.test.write"}
	if c.register("ok", a) != nil || c.register("ok", a) == nil {
		t.Fatal("重复方法未拒绝")
	}
	if (&pb.User{}).ProtoReflect().Descriptor().Fields().ByName("password") != nil {
		t.Fatal("用户响应出现密码")
	}
}

// TestRPCOnly 只允许精确匹配受控方法，旧路由、公开方法和本人接口都不能用于授权。
func TestRPCOnly(t *testing.T) {
	for _, name := range []string{"/api/v1/roles", "/system.v1.RoleService/*", "/system.v1.AccountService/Login", "/system.v1.AccountService/GetCurrentUser"} {
		if Permission(name) != "" {
			t.Fatal(name)
		}
	}
	const list = "/system.v1.RoleService/ListRoles"
	if Permission(list) != "system.role.list" || !System.Methods[list].ReadOnly || System.Methods["/system.v1.RoleService/UpdateRole"].ReadOnly {
		t.Fatal("角色授权声明异常")
	}
}
