package handler

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"ddstarter/api_go/internal/access"
	"ddstarter/api_go/internal/utils"

	"connectrpc.com/connect"
	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/route"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// register 保留旧 HTTP 包装及路径参数优先级，业务方法只接收协议定义中的字段。
func register[Q, R any](group *route.RouterGroup, method string, fn func(context.Context, *connect.Request[Q]) (*connect.Response[R], error)) {
	op := access.System.Methods[method]
	group.Handle(op.Method, strings.TrimPrefix(op.Path, "/api/v1"), func(ctx context.Context, c *app.RequestContext) {
		req := connect.NewRequest(new(Q))
		msg := any(req.Msg).(proto.Message)
		if !bindREST(c, msg) {
			utils.BadReq(c)
			return
		}
		req.Header().Set("Authorization", string(c.GetHeader("Authorization")))
		res, e := fn(context.WithValue(ctx, peerKey{}, c.ClientIP()), req)
		if e != nil {
			legacyError(c, e)
			return
		}
		result := legacyObject(any(res.Msg).(proto.Message).ProtoReflect())
		if items, ok := result["items"]; ok {
			total, _ := result["total"].(int64)
			utils.ListResp(c, items, total)
			return
		}
		if item, ok := result["item"]; ok {
			utils.SuccessResp(c, item)
			return
		}
		if expiry, ok := result["expires_at"].(int64); ok {
			result["expires_at"] = time.Unix(expiry, 0)
		}
		if len(result) == 0 {
			utils.SuccessResp(c, nil)
			return
		}
		utils.SuccessResp(c, result)
	})
}

// bindREST 将旧查询参数和 JSON 转为协议消息，路径编号优先，解析失败返回 false。
func bindREST(c *app.RequestContext, msg proto.Message) bool {
	m := msg.ProtoReflect()
	if c.IsGet() {
		fields := m.Descriptor().Fields()
		for i := 0; i < fields.Len(); i++ {
			f := fields.Get(i)
			v := c.Query(string(f.Name()))
			if v == "" {
				v = c.Query(f.JSONName())
			}
			if v == "" || f.Name() == "id" {
				continue
			}
			switch f.Kind() {
			case protoreflect.StringKind:
				m.Set(f, protoreflect.ValueOfString(v))
			case protoreflect.BoolKind:
				m.Set(f, protoreflect.ValueOfBool(v == "1" || v == "true"))
			case protoreflect.Int32Kind:
				n, err := strconv.ParseInt(v, 10, 32)
				if err != nil {
					return false
				}
				m.Set(f, protoreflect.ValueOfInt32(int32(n)))
			case protoreflect.Int64Kind:
				for _, part := range strings.Split(v, ",") {
					id, e := strconv.ParseInt(part, 10, 64)
					if e != nil || !f.IsList() {
						return false
					}
					m.Mutable(f).List().Append(protoreflect.ValueOfInt64(id))
				}
			}
		}
	} else if len(c.Request.Body()) > 0 {
		if err := (protojson.UnmarshalOptions{DiscardUnknown: true}).Unmarshal(c.Request.Body(), msg); err != nil {
			return false
		}
	}
	if id := c.Param("id"); id != "" {
		n, err := strconv.ParseInt(id, 10, 64)
		if err != nil || n <= 0 {
			return false
		}
		m.Set(m.Descriptor().Fields().ByName("id"), protoreflect.ValueOfInt64(n))
	}
	return true
}

// 旧协议用下划线字段名和数值 ID，只有角色菜单的两个 ID 是字符串。必须保留零值和空列表。
func legacyObject(m protoreflect.Message) map[string]any {
	out := map[string]any{}
	fields := m.Descriptor().Fields()
	for i := 0; i < fields.Len(); i++ {
		f := fields.Get(i)
		key := string(f.Name())
		if f.HasPresence() && !m.Has(f) {
			continue
		}
		v := m.Get(f)
		switch {
		case f.IsList():
			list := v.List()
			items := make([]any, list.Len())
			for j := range items {
				if f.Message() != nil {
					items[j] = legacyObject(list.Get(j).Message())
				} else {
					items[j] = list.Get(j).Interface()
				}
			}
			out[key] = items
		case f.Message() != nil:
			out[key] = legacyObject(v.Message())
		case m.Descriptor().Name() == "RoleMenu" && f.Kind() == protoreflect.Int64Kind:
			out[key] = strconv.FormatInt(v.Int(), 10)
		default:
			out[key] = v.Interface()
		}
	}
	return out
}

// legacyError 将统一业务错误转换为旧响应，保留冲突状态和业务码，未知错误只返回通用提示。
func legacyError(c *app.RequestContext, err error) {
	var e *connect.Error
	if !errors.As(err, &e) {
		utils.ErrorResp(c)
		return
	}
	switch e.Code() {
	case connect.CodeAborted, connect.CodeAlreadyExists:
		var conflict *writeConflict
		if !errors.As(e, &conflict) {
			utils.ErrorResp(c)
			return
		}
		c.JSON(409, utils.H{"success": false, "errorCode": 409, "errorName": conflict.code, "errorMessage": conflict.message})
	case connect.CodeUnauthenticated:
		utils.UnAuthResp(c, 401, e.Message())
	case connect.CodePermissionDenied:
		utils.UnAuthResp(c, 403, e.Message())
	case connect.CodeInvalidArgument:
		utils.BadReq(c)
	default:
		utils.ErrorResp(c)
	}
}
