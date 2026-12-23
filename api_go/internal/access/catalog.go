// Package access 从编译后的方法描述符建立 RPC、菜单资源与权限编码映射。
package access

import (
	"fmt"
	"regexp"
	"sort"

	common "ddstarter/proto/gen/go/common/v1"
	pb "ddstarter/proto/gen/go/system/v1"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
)

// Operation 只从服务端描述符读取权限和读写属性。
type Operation struct {
	Permission string // 为空时由 Public 区分公开与仅登录
	Public     bool
	ReadOnly   bool
}

// Catalog 以 RPC 完整方法名为唯一索引。
type Catalog struct {
	Methods     map[string]Operation
	Descriptors []protoreflect.MethodDescriptor
}

var code = regexp.MustCompile("^[a-z][a-z0-9_]*(\\.[a-z][a-z0-9_]*)+$")

// register 要求显式授权模式，重复注册在启动时失败。
func (c Catalog) register(name string, a *common.Access) error {
	if a == nil {
		return fmt.Errorf("%s 缺少授权声明", name)
	}
	op := Operation{ReadOnly: a.ReadOnly}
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
	c.Methods[name] = op
	return nil
}

// build 遍历编译后的系统服务描述符，错误声明应在进程接受请求前暴露。
func build() Catalog {
	c := Catalog{Methods: map[string]Operation{}}
	var files []protoreflect.FileDescriptor
	protoregistry.GlobalFiles.RangeFilesByPackage(pb.File_system_v1_system_proto.Package(), func(f protoreflect.FileDescriptor) bool {
		files = append(files, f)
		return true
	})
	sort.Slice(files, func(i, j int) bool { return files[i].Path() < files[j].Path() })
	for _, f := range files {
		services := f.Services()
		for i := 0; i < services.Len(); i++ {
			service := services.Get(i)
			for j := 0; j < service.Methods().Len(); j++ {
				m := service.Methods().Get(j)
				c.Descriptors = append(c.Descriptors, m)
				name := "/" + string(service.FullName()) + "/" + string(m.Name())
				a, _ := proto.GetExtension(m.Options(), common.E_Access).(*common.Access)
				if err := c.register(name, a); err != nil {
					panic(err)
				}
			}
		}
	}
	return c
}

// System 由系统服务描述符构建，启动后各入口共享只读目录。
var System = build()

// Permission 仅精确匹配已声明的受控 RPC，公开和仅登录的方法不能绑定菜单。
func Permission(procedure string) string { return System.Methods[procedure].Permission }
