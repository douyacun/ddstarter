// Package a2ui 将可信结果投影为白名单组件。
package a2ui

import (
	"encoding/json"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"ddstarter/agent_go/internal/contract"
	pb "ddstarter/proto/gen/go/agent/v1"
)

// 后台支持角色详情、菜单对照和只读查询。由固定构造器产生指令，不接受模型提供的布局、URL 或可执行代码。
const CatalogID = "urn:ddstarter:admin:roles:1"
const ReadTool = "read_role"
const DraftTool = "draft_role_menus"

var queryName = regexp.MustCompile("^[a-z][a-z0-9]*(_[a-z0-9]+)*$")
var versionHash = regexp.MustCompile("^[a-f0-9]{64}$")

const MemberCatalog = "urn:ddstarter:member:text:1"

// SupportsMemberUI 只允许签名会员协商本人的文本结果目录。
func SupportsMemberUI(u string, c *pb.UICapability) bool {
	return strings.Contains(u, ":member-") && c.GetVersion() == "v0.9" && c.GetCatalogId() == MemberCatalog
}

// SupportsUI 后台业务卡和动作永远不匹配会员身份。
func SupportsUI(u string, c *pb.UICapability) bool {
	return !strings.Contains(u, ":member-") && c.GetVersion() == "v0.9" && c.GetCatalogId() == CatalogID
}

// RoleView 只投影可展示字段。整数限制在 JS 精确范围，避免浏览器向错误对象提交。
type RoleView struct {
	ID      int64   `json:"id"`
	Name    string  `json:"name"`
	Version string  `json:"version"`
	Menus   []int64 `json:"menus"`
}

// ValidMenus 验证菜单编号长度、范围和唯一性。
func ValidMenus(ids []int64) bool {
	if len(ids) > 200 {
		return false
	}
	seen := map[int64]bool{}
	for _, id := range ids {
		if id <= 0 || id >= 1<<53 || seen[id] {
			return false
		}
		seen[id] = true
	}
	return true
}

// Valid 检查快照是否可作为动作来源。
func (v RoleView) Valid() bool {
	return v.ID > 0 && v.ID < 1<<53 && len(v.Name) <= 512 && versionHash.MatchString(v.Version) && v.Menus != nil && ValidMenus(v.Menus)
}

// CardMessages 只把经过类型投影的 MCP 结果编译为固定深度的目录组件。
// 每类结果仅首次展示，每份三条指令。整组通过后才能发布。
func CardMessages(r *pb.Run, name string, raw []byte) []*pb.UIMessage {
	messages, _ := ProjectCard(r, name, raw)
	return messages
}

// ProjectCard 返回同一次校验生成的指令和公开数据，避免追踪直接读取原始工具响应。
func ProjectCard(r *pb.Run, name string, raw []byte) ([]*pb.UIMessage, any) {
	if r.GetUi().GetCatalogId() != CatalogID || len(raw) > 32<<10 {
		return nil, nil
	}
	type obj = map[string]any
	surface := r.RunId + "-" + name
	root := obj{"id": "root", "value": obj{"path": "/result"}}
	fallback := "角色查询结果"
	var data any
	switch name {
	case ReadTool:
		var v RoleView
		if json.Unmarshal(raw, &v) != nil || !v.Valid() {
			return nil, nil
		}
		data = v
		root["component"] = "RoleResult"
		root["refresh"] = obj{"event": obj{"name": ReadTool}}
		root["draft"] = obj{"event": obj{"name": DraftTool, "context": obj{"menus": obj{"path": "/result/menus"}}}}
	case DraftTool:
		var d struct {
			Approval      *pb.Approval
			Before, After []int64
		}
		if json.Unmarshal(raw, &d) != nil || d.Approval == nil || !contract.KeyPattern.MatchString(d.Approval.Id) || !versionHash.MatchString(d.Approval.Digest) || d.Approval.ExpiresAt <= time.Now().UnixMilli() || len(d.Approval.Summary) > 8192 || d.Before == nil || d.After == nil || !ValidMenus(d.Before) || !ValidMenus(d.After) {
			return nil, nil
		}
		fallback = "菜单变更草案，请在原审批入口核对"
		root["component"] = "MenuDiff"
		data = obj{"before": d.Before, "after": d.After, "approvalId": d.Approval.Id}
	default:
		if strings.HasPrefix(name, "draft_") || !queryName.MatchString(name) {
			return nil, nil
		}
		// 通用查询只渲染受限数据，不携带动作或模型生成的组件描述。
		var out struct{ Result string }
		var result map[string]json.RawMessage
		if json.Unmarshal(raw, &out) != nil || json.Unmarshal([]byte(out.Result), &result) != nil || result == nil {
			return nil, nil
		}
		root["component"] = "AdminQuery"
		fallback = "系统查询结果"
		data = obj{"result": out.Result, "tool": name}
	}
	return surfaceFrames(surface, CatalogID, name, fallback, root, data), data
}

// MemberFrames 只投影终态快照的统计。正文独立展示为纯文本，模型无法指定组件、动作或文件路径。
func MemberFrames(r *pb.Run) []*pb.UIMessage {
	if r.State != "completed" || r.Text == "" {
		return nil
	}
	root := map[string]any{"id": "root", "component": "TextResult", "value": map[string]string{"path": "/result"}}
	data := map[string]int{"characters": utf8.RuneCountInString(r.Text), "lines": 1 + strings.Count(r.Text, "\n")}
	return surfaceFrames(r.RunId+"-member_text", MemberCatalog, "member_text", "文本整理结果", root, data)
}

// surfaceFrames 两套目录共用固定的创建、绑定、赋值顺序。三帧必须一起发布。
func surfaceFrames(surface, CatalogID, name, fallback string, root map[string]any, data any) []*pb.UIMessage {
	type obj = map[string]any
	cmds := []obj{
		{"createSurface": obj{"surfaceId": surface, "catalogId": CatalogID}},
		{"updateComponents": obj{"surfaceId": surface, "components": []obj{root}}},
		{"updateDataModel": obj{"surfaceId": surface, "path": "/result", "value": data}},
	}
	var out []*pb.UIMessage
	for _, cmd := range cmds {
		cmd["version"] = "v0.9"
		b, e := json.Marshal(cmd)
		if e != nil || len(b) > 16<<10 {
			return nil
		}
		out = append(out, &pb.UIMessage{Payload: b, Fallback: fallback, ToolName: name})
	}
	return out
}
