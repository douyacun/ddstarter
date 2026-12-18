package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"regexp"

	"ddstarter/api_go/internal/cli"
	"ddstarter/api_go/internal/middleware"
)

// businessTool 将模型可见的说明、参数结构和实际授权要求绑定。处理函数只读或冻结草案，不能提交决议。
type businessTool struct {
	name        string
	description string
	schema      object
	procedures  []string // 必须同时满足的业务操作，由服务端提供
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
			if !valid.MatchString(t.name) || names[t.name] || t.description == "" || t.schema == nil || len(t.procedures) == 0 || t.handle == nil {
				panic("助手工具名称重复或定义不完整")
			}
			names[t.name] = true
			all = append(all, t)
		}
	}
	return all
}

var businessTools = registerTools(roleTools())

// toolHandler 仅解析指定工具的参数。请求身份与任务编号来自已校验的委托，不从模型参数读取。
func toolHandler[T any](fn func(context.Context, string, T) (object, error)) func(context.Context, string, json.RawMessage) (object, error) {
	return func(ctx context.Context, run string, raw json.RawMessage) (object, error) {
		var input T
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) || dec.Decode(&input) != nil || dec.Decode(new(any)) != io.EOF {
			return nil, bad()
		}
		return fn(ctx, run, input)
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
	for _, t := range reg {
		if _, err := t.authorize(ctx); err == nil {
			out = append(out, object{"name": t.name, "description": t.description, "inputSchema": t.schema})
		}
	}
	return out
}

// call 只执行显式注册的单个工具。未知名称和无权操作均不调用业务代码。
func (reg toolRegistry) call(ctx context.Context, run, name string, args json.RawMessage) (object, error) {
	for _, t := range reg {
		if t.name == name {
			ctx, err := t.authorize(ctx)
			if err != nil {
				return nil, err
			}
			return t.handle(ctx, run, args)
		}
	}
	return nil, bad()
}
