package entity

import (
	"encoding/json"
	"testing"
)

func TestAdminMenuList_ToTree(t *testing.T) {
	// 模拟从数据库查出的扁平化数据（乱序）
	data := AdminMenuList{
		{ID: 1, Name: "系统管理", ParentID: 0, Sequence: 2},
		{ID: 2, Name: "用户管理", ParentID: 1, Sequence: 20},
		{ID: 3, Name: "菜单管理", ParentID: 1, Sequence: 10},
		{ID: 4, Name: "首页", ParentID: 0, Sequence: 1},
		{ID: 5, Name: "权限设置", ParentID: 3, Sequence: 1}, // 菜单管理的子项
		{ID: 6, Name: "角色管理", ParentID: 1, Sequence: 15},
	}

	// 转换为树
	tree := data.ToTree()

	// 打印结果 (JSON 格式方便查看层次)
	bytes, _ := json.MarshalIndent(tree, "", "  ")
	t.Logf("%s", bytes)
}
