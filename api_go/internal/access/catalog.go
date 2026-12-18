// Package access 从编译后的方法描述符建立唯一的 RPC、REST 与权限编码映射。
package access

import (
	"fmt"
	"regexp"
	"strings"

	common "ddstarter/api_go/gen/common/v1"
	pb "ddstarter/api_go/gen/system/v1"

	"google.golang.org/protobuf/proto"
)

// Operation 保存方法的唯一授权声明，兼容路由与 RPC 共用同一权限。
type Operation struct {
	Procedure  string // 全限定 RPC 路径
	Method     string // 兼容 HTTP 方法
	Path       string // 兼容路由模板
	Permission string // 为空时由 Public 区分公开与仅登录
	Public     bool
}

// Catalog 按 RPC 路径和 HTTP 方法加路由模板建立双向查询入口。
type Catalog struct {
	Methods map[string]Operation
	Routes  map[string]Operation
}

var code = regexp.MustCompile("^[a-z][a-z0-9_]*(\\.[a-z][a-z0-9_]*)+$")

// register 注册单个方法，缺失访问模式或重复路由时拒绝建立目录。
func (c Catalog) register(name string, a *common.Access) error {
	// 纯 RPC 权限资源直接使用 POST 与完整方法名，不额外注册 REST。
	if a == nil {
		return fmt.Errorf("%s 缺少授权声明", name)
	}
	rpcOnly := a.Method == "" && a.Path == ""
	if rpcOnly {
		if _, ok := a.Mode.(*common.Access_Authenticated); !ok && a.GetPermission() == "" {
			return fmt.Errorf("%s 纯 RPC 需要显式登录授权", name)
		}
	} else if a.Method == "" || !strings.HasPrefix(a.Path, "/api/v1/") {
		return fmt.Errorf("%s 兼容方法与路径需成对声明", name)
	}
	op := Operation{Procedure: name, Method: a.Method, Path: a.Path}
	switch m := a.Mode.(type) {
	case *common.Access_Public:
		op.Public = true
	case *common.Access_Authenticated:
	case *common.Access_Permission:
		if !code.MatchString(m.Permission) {
			return fmt.Errorf("%s 权限编码无效", name)
		}
		op.Permission = m.Permission
	default:
		return fmt.Errorf("%s 未声明授权模式", name)
	}
	if _, exists := c.Methods[name]; exists {
		return fmt.Errorf("%s 重复声明", name)
	}
	if rpcOnly {
		c.Methods[name] = op
		return nil
	}
	key := a.Method + " " + a.Path
	if _, ok := c.Routes[key]; ok {
		return fmt.Errorf("%s 路由冲突 %s", name, key)
	}
	c.Methods[name] = op
	c.Routes[key] = op
	return nil
}

// build 遍历编译后的系统服务描述符，错误声明应在进程接受请求前暴露。
func build() Catalog {
	c := Catalog{map[string]Operation{}, map[string]Operation{}}
	services := pb.File_system_v1_system_proto.Services()
	for i := 0; i < services.Len(); i++ {
		service := services.Get(i)
		for j := 0; j < service.Methods().Len(); j++ {
			m := service.Methods().Get(j)
			name := "/" + string(service.FullName()) + "/" + string(m.Name())
			a, _ := proto.GetExtension(m.Options(), common.E_Access).(*common.Access)
			if err := c.register(name, a); err != nil {
				panic(err)
			}
		}
	}
	return c
}

// System 由系统服务描述符构建，启动后各入口共享只读目录。
var System = build()

// Permission 根据 HTTP 方法和路由模板精确查询，未映射或无需操作权限时返回空串。
func Permission(method, path string) string {
	if method == "POST" {
		if op, ok := System.Methods[path]; ok && op.Path == "" {
			return op.Permission
		}
	}
	return System.Routes[method+" "+path].Permission
}
