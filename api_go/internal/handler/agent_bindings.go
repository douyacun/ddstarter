package handler

import (
	"context"
	"reflect"

	mcp "ddstarter/proto/gen/go/mcp/v1"
	"ddstarter/api_go/internal/access"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
)

// systemActions 是 Connect 与 MCP 共用的业务入口，不包含登录、签发凭证等公开方法。
type systemActions struct{}

var actions systemActions

// adminTools 只扫描系统契约中的显式声明，运行时不接受模型提供的 RPC 路径。
func adminTools() []businessTool {
	var tools []businessTool
	for _, m := range access.System.Descriptors {
		if proto.HasExtension(m.Options(), mcp.E_Tool) {
			tools = append(tools, bindAdmin(m))
		}
	}
	return tools
}

// adminMethod 只在启动时按编译后的方法名查找一次，并核对两端消息的完整类型。
// 注册后仅调用已绑定的方法，新增接口不需要维护第二份分发表。
func adminMethod(m protoreflect.MethodDescriptor) (func() proto.Message, func(context.Context, proto.Message) (proto.Message, error)) {
	in, ei := protoregistry.GlobalTypes.FindMessageByName(m.Input().FullName())
	out, eo := protoregistry.GlobalTypes.FindMessageByName(m.Output().FullName())
	fn := reflect.ValueOf(actions).MethodByName(string(m.Name()))
	if ei != nil || eo != nil || !fn.IsValid() || m.IsStreamingClient() || m.IsStreamingServer() ||
		fn.Type() != reflect.FuncOf(
			[]reflect.Type{reflect.TypeFor[context.Context](), reflect.TypeOf(in.Zero().Interface())},
			[]reflect.Type{reflect.TypeOf(out.Zero().Interface()), reflect.TypeFor[error]()}, false) {
		panic("系统工具与业务方法签名不匹配 " + string(m.FullName()))
	}
	return func() proto.Message { return in.New().Interface() }, func(ctx context.Context, q proto.Message) (proto.Message, error) {
		result := fn.Call([]reflect.Value{reflect.ValueOf(ctx), reflect.ValueOf(q)})
		if !result[1].IsNil() {
			return nil, result[1].Interface().(error)
		}
		if result[0].IsNil() {
			return nil, internalError()
		}
		return result[0].Interface().(proto.Message), nil
	}
}
