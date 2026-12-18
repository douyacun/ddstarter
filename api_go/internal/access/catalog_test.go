package access

import (
	"testing"

	common "ddstarter/api_go/gen/common/v1"
	pb "ddstarter/api_go/gen/system/v1"
)

func TestDeclarations(t *testing.T) {
	counts := map[string]int{}
	for _, op := range System.Methods {
		if op.Permission != "" {
			counts[op.Permission]++
		}
	}
	if len(System.Methods) != 23 || len(counts) != 15 {
		t.Fatal("方法或编码数量变化，请核对权限映射")
	}
	for _, n := range counts {
		if n != 1 {
			t.Fatal("重复权限编码")
		}
	}
	c := Catalog{map[string]Operation{}, map[string]Operation{}}
	a := &common.Access{Method: "POST", Path: "/api/v1/test"}
	if c.register("missing", nil) == nil || c.register("unknown", a) == nil {
		t.Fatal("无效声明未阻止")
	}
	a.Mode = &common.Access_Permission{}
	if c.register("empty", a) == nil {
		t.Fatal("空编码未拒绝")
	}
	a.Mode = &common.Access_Permission{Permission: "system.test.write"}
	if c.register("ok", a) != nil || c.register("conflict", a) == nil {
		t.Fatal("重复路由未拒绝")
	}
	if (&pb.User{}).ProtoReflect().Descriptor().Fields().ByName("password") != nil {
		t.Fatal("用户响应出现密码")
	}
}

// TestRPCOnly 登录型 RPC 仅进入方法目录，拒绝重复注册、缺少授权、半条兼容映射和无路由的权限码操作。
func TestRPCOnly(t *testing.T) {
	c := Catalog{map[string]Operation{}, map[string]Operation{}}
	login := &common.Access_Authenticated{}
	if err := c.register("/test.Query/List", &common.Access{Mode: login}); err != nil {
		t.Fatal(err)
	}
	op, ok := c.Methods["/test.Query/List"]
	if !ok || op.Public || op.Permission != "" || len(c.Routes) != 0 {
		t.Fatal("登录型方法意外公开或注册兼容路由")
	}
	if c.register("/test.Query/List", &common.Access{Mode: login}) == nil {
		t.Fatal("重复方法未拒绝")
	}
	for _, a := range []*common.Access{{}, {Mode: login, Method: "POST"}, {Mode: login, Path: "/api/v1/query"}, {Mode: &common.Access_Public{}}, {Mode: &common.Access_Permission{Permission: "system.test.read"}}} {
		if c.register("/test.Query/Invalid", a) == nil {
			t.Fatal("错误声明未拒绝")
		}
	}
}
