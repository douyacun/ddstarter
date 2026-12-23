package handler

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"

	mcp "ddstarter/proto/gen/go/mcp/v1"
	rpc "ddstarter/proto/gen/go/system/v1/systemv1connect"
	"ddstarter/api_go/internal/access"
	"ddstarter/api_go/internal/cli"
	"ddstarter/api_go/internal/middleware"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// businessTool 将模型可见的说明、参数结构和实际授权要求绑定。处理函数只读或冻结草案，不能提交决议。
type businessTool struct {
	name        string
	description string
	input       object
	output      object
	readOnly    bool
	procedures  []string // 必须同时满足的业务操作，由服务端提供
	apply       func(context.Context, json.RawMessage, approvalProof) error
	handle      func(context.Context, string, json.RawMessage) (object, error)
}

type toolRegistry []businessTool

// registerTools 在组装时拒绝重复或不完整的定义，工具顺序即列举顺序。
// 业务项目在这里组合各模块的工具，运行时不接受来自模型的注册请求。
func registerTools(groups ...[]businessTool) toolRegistry {
	names := map[string]bool{}
	valid := regexp.MustCompile(`^[a-z][a-z0-9]*(_[a-z0-9]+)*$`)
	var all toolRegistry
	for _, group := range groups {
		for _, t := range group {
			if !valid.MatchString(t.name) || names[t.name] || t.description == "" || t.input == nil || t.output == nil || len(t.procedures) == 0 || t.handle == nil || t.readOnly != (t.apply == nil) {
				panic("助手工具名称重复或定义不完整")
			}
			for _, procedure := range t.procedures {
				if op, ok := access.System.Methods[procedure]; !ok || op.Public {
					panic("工具未绑定受保护的业务方法 " + procedure)
				}
			}
			names[t.name] = true
			all = append(all, t)
		}
	}
	return all
}

var businessTools = registerTools(roleTools(), adminTools())

// toolHandler 仅把编译期指定的函数绑定到契约，禁止从模型参数解析身份或动态选择 RPC。
func toolHandler[I any, P interface {
	*I
	proto.Message
}](m protoreflect.MethodDescriptor, fn func(context.Context, string, P) (object, error)) businessTool {
	if m == nil || fn == nil {
		panic("工具方法或处理函数不存在")
	}
	meta, _ := proto.GetExtension(m.Options(), mcp.E_Tool).(*mcp.Tool)
	if meta == nil || m.IsStreamingClient() || m.IsStreamingServer() || m.Input() != P(new(I)).ProtoReflect().Descriptor() {
		panic("工具声明与处理函数不匹配 " + string(m.FullName()))
	}
	input, output := toolSchema(m.Input()), toolSchema(m.Output())
	return businessTool{
		name:        meta.Name,
		description: meta.Description,
		input:       input,
		output:      output,
		readOnly:    m.Options().(*descriptorpb.MethodOptions).GetIdempotencyLevel() == descriptorpb.MethodOptions_NO_SIDE_EFFECTS,
		procedures:  meta.Procedures,
		handle: func(ctx context.Context, run string, raw json.RawMessage) (object, error) {
			in := P(new(I))
			if !validToolJSON(input, raw) || json.Unmarshal(raw, in) != nil {
				return nil, bad()
			}
			return fn(ctx, run, in)
		},
	}
}

// authorize 在列举和真正调用时分别读取有效授权，避免沿用已失效的工具列表。
// 网关已验证助手入口，工具额外要求全部操作可用，业务处理函数再检查对象范围。
func (t businessTool) authorize(ctx context.Context) (context.Context, error) {
	db := cli.Session(ctx)
	for _, procedure := range t.procedures {
		var err error
		ctx, err = middleware.Authorize(ctx, procedure, db, false)
		if err != nil {
			return ctx, err
		}
	}
	return ctx, nil
}

// list 只公开当前操作者可用的工具，不向模型发送内部 RPC 名称。
func (reg toolRegistry) list(ctx context.Context) []object {
	out := []object{}
	// 一次取出本人有效权限，避免工具数量增加导致每次模型调用重复查询。实际执行仍逐项复核。
	ctx, err := middleware.Authorize(ctx, rpc.AccountServiceGetCurrentUserProcedure, cli.Session(ctx), false)
	if err != nil {
		return out
	}
	permissions, err := middleware.EffectivePermissions(ctx)
	if err != nil || !slices.Contains(permissions, "agent.assistant.use") {
		return out
	}
	for _, t := range reg {
		allowed := true
		for _, method := range t.procedures {
			code := access.System.Methods[method].Permission
			if code != "" && !slices.Contains(permissions, code) {
				allowed = false
				break
			}
		}
		if allowed {
			out = append(out, object{
				"name": t.name, "description": t.description,
				"inputSchema": t.input, "outputSchema": t.output,
				"annotations": object{"readOnlyHint": t.readOnly},
			})
		}
	}
	return out
}

// call 只执行显式注册的单个工具。未知名称和无权操作均不调用业务代码。
func (reg toolRegistry) call(ctx context.Context, run, name string, args json.RawMessage) (object, error) {
	for _, t := range reg {
		if t.name == name {
			ctx, err := t.authorize(ctx)
			var out object
			if err == nil {
				if len(args) == 0 {
					args = json.RawMessage("{}")
				}
				out, err = t.handle(ctx, run, args)
				if err == nil {
					data, e := json.Marshal(out)
					if e != nil || !validToolJSON(t.output, data) {
						err = internalError()
					}
				}
			}
			result := "read"
			if err != nil {
				result = "denied"
			} else if out["approval"] != nil {
				result = "draft"
			}
			if e := auditTool(ctx, run, t.name, result, targetID(args)); e != nil {
				return nil, e
			}
			return out, err
		}
	}
	_ = auditTool(ctx, run, "unknown", "denied", 0)
	return nil, bad()
}
