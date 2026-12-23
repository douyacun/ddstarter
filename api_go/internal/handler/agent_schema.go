package handler

import (
	"bytes"
	"encoding/json"

	mcp "ddstarter/proto/gen/go/mcp/v1"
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
		// 系统消息还用于公开 RPC，只有标注 rule 的字段能进入模型参数。
		if msg.ParentFile().Package() != "mcp.v1" && rule == nil {
			continue
		}
		name := string(f.Name())
		if rule.GetRequired() {
			required = append(required, name)
		}
		schema := object{}
		switch f.Kind() {
		case protoreflect.Int32Kind, protoreflect.Int64Kind:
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
		numericRule := rule != nil && rule.Minimum != nil || rule.GetUniqueItems()
		if f.IsMap() || (f.ContainingOneof() != nil && !f.ContainingOneof().IsSynthetic()) ||
			(!f.IsList() && (rule.GetMaxItems() > 0 || rule.GetUniqueItems())) ||
			(numericRule && schema["type"] != "integer") {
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
		// 禁止同名字段重复，避免预览和业务解码对重复对象的合并语义不同。
		d := json.NewDecoder(bytes.NewReader(raw))
		if tok, e := d.Token(); e != nil || tok != json.Delim('{') {
			return false
		}
		values := map[string]json.RawMessage{}
		for d.More() {
			key, e := d.Token()
			name, ok := key.(string)
			if e != nil || !ok || values[name] != nil {
				return false
			}
			var value json.RawMessage
			if d.Decode(&value) != nil {
				return false
			}
			values[name] = value
		}
		if tok, e := d.Token(); e != nil || tok != json.Delim('}') || d.InputOffset() != int64(len(bytes.TrimRight(raw, " \n\t\r"))) {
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
		// 逐项校验嵌套的绑定对象，保留整数精度。
		var items []json.RawMessage
		if json.Unmarshal(raw, &items) != nil {
			return false
		}
		if max, ok := schema["maxItems"].(uint32); ok && len(items) > int(max) {
			return false
		}
		seen := map[int64]bool{}
		for _, item := range items {
			if !validToolJSON(schema["items"].(object), item) {
				return false
			}
			if schema["uniqueItems"] == true {
				var v int64
				if json.Unmarshal(item, &v) != nil || seen[v] {
					return false
				}
				seen[v] = true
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
