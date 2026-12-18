package handler

import (
	"bytes"
	"encoding/json"

	mcp "ddstarter/api_go/gen/mcp/v1"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// toolSchema 在注册阶段生成公开 Schema。仅支持现有工具用到的类型，不认识的声明不能降级为任意值。
func toolSchema(msg protoreflect.MessageDescriptor) object {
	return schemaFields(msg, map[protoreflect.FullName]bool{})
}

// schemaFields 限制为有限嵌套，拒绝递归消息，避免启动时无限展开。
func schemaFields(msg protoreflect.MessageDescriptor, stack map[protoreflect.FullName]bool) object {
	if stack[msg.FullName()] {
		panic("MCP 消息循环引用 " + string(msg.FullName()))
	}
	stack[msg.FullName()] = true
	defer delete(stack, msg.FullName())
	properties := object{}
	var required []string
	fields := msg.Fields()
	for i := 0; i < fields.Len(); i++ {
		f := fields.Get(i)
		rule, _ := proto.GetExtension(f.Options(), mcp.E_Rule).(*mcp.FieldRule)
		name := string(f.Name())
		if rule.GetRequired() {
			required = append(required, name)
		}
		schema := object{}
		switch f.Kind() {
		case protoreflect.Int64Kind:
			schema["type"] = "integer"
			if rule != nil && rule.Minimum != nil {
				schema["minimum"] = rule.GetMinimum()
			}
		case protoreflect.StringKind:
			schema["type"] = "string"
		case protoreflect.BoolKind:
			schema["type"] = "boolean"
		case protoreflect.MessageKind:
			schema = schemaFields(f.Message(), stack)
		default:
			panic("不支持的 MCP 字段 " + string(f.FullName()))
		}
		if f.IsMap() || f.ContainingOneof() != nil || (rule != nil && rule.Minimum != nil && f.Kind() != protoreflect.Int64Kind) ||
			(!f.IsList() && (rule.GetMaxItems() > 0 || rule.GetUniqueItems())) || (f.IsList() && f.Kind() != protoreflect.Int64Kind) {
			panic("无效的 MCP 字段约束 " + string(f.FullName()))
		}
		if f.IsList() {
			schema = object{"type": "array", "items": schema}
			if n := rule.GetMaxItems(); n > 0 {
				schema["maxItems"] = n
			}
			if rule.GetUniqueItems() {
				schema["uniqueItems"] = true
			}
		}
		properties[name] = schema
	}
	result := object{"type": "object", "properties": properties, "additionalProperties": false}
	if len(required) > 0 {
		result["required"] = required
	}
	return result
}

// validToolJSON 只校验本包生成的 Schema 子集。保留整数精度，区分空数组、缺字段与 null。
func validToolJSON(schema object, raw json.RawMessage) bool {
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return false
	}
	switch schema["type"] {
	case "object":
		var values map[string]json.RawMessage
		if json.Unmarshal(raw, &values) != nil {
			return false
		}
		required, _ := schema["required"].([]string)
		for _, name := range required {
			if values[name] == nil {
				return false
			}
		}
		fields := schema["properties"].(object)
		for k, v := range values {
			field, ok := fields[k].(object)
			if !ok || !validToolJSON(field, v) {
				return false
			}
		}
		return true
	case "array":
		// 当前数组只支持 int64。用指针保留 null，不能把它解码为合法零值。
		var items []*int64
		if json.Unmarshal(raw, &items) != nil {
			return false
		}
		if max, ok := schema["maxItems"].(uint32); ok && len(items) > int(max) {
			return false
		}
		seen := map[int64]bool{}
		for _, item := range items {
			if !validToolInteger(schema["items"].(object), item) {
				return false
			}
			if schema["uniqueItems"] == true {
				if seen[*item] {
					return false
				}
				seen[*item] = true
			}
		}
		return true
	case "integer":
		var value int64
		return json.Unmarshal(raw, &value) == nil && validToolInteger(schema, &value)
	case "string":
		var value string
		return json.Unmarshal(raw, &value) == nil
	case "boolean":
		var value bool
		return json.Unmarshal(raw, &value) == nil
	}
	return false
}

func validToolInteger(schema object, value *int64) bool {
	min, ok := schema["minimum"].(int64)
	return value != nil && (!ok || *value >= min)
}
