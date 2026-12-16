package entity

import "sort"

type AdminMenu struct {
	// 仅角色分配界面需要资源分类；未知时不应参与批选。
	HasWrite    *bool  `json:"has_write,omitempty"`
	ID          int64  `json:"id"`
	Code        string `json:"code"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Sequence    int64  `json:"sequence"`
	Type        string `json:"type"`
	ParentID    int64  `json:"parent_id"`
	Path        string `json:"path"`
	Status      int32  `json:"status"`
	ParentPath  string `json:"parent_path"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`

	Children  AdminMenuList         `json:"children"`
	Resources AdminMenuResourceList `json:"resources"`
}

type AdminMenuList []*AdminMenu

func (list AdminMenuList) ToTree() AdminMenuList {
	res := make(AdminMenuList, 0)
	//  先对整个原始列表进行排序
	sort.Slice(list, func(i, j int) bool {
		return list[i].Sequence > list[j].Sequence
	})

	// 1. 定义结果集和索引 Map
	menuMap := make(map[int64]*AdminMenu)

	// 2. 将所有节点放入 Map 中，方便后续查找
	// 注意：这里一定要存指针，这样修改 Children 时才会同步到原对象
	for _, item := range list {
		// 初始化 Children，防止返回 JSON 时显示为 null (可选)
		if item.Children == nil {
			item.Children = make(AdminMenuList, 0)
		}
		menuMap[item.ID] = item
	}

	// 3. 再次遍历，根据 ParentID 构建树结构
	for _, item := range list {
		// 查找父节点
		parent, ok := menuMap[item.ParentID]

		// 如果 ParentID 为 0 或者在 Map 中找不到父节点，则视为根节点
		if item.ParentID == 0 || !ok {
			res = append(res, item)
			continue
		}

		// 如果找到了父节点，将当前节点加入到父节点的 Children 中
		parent.Children = append(parent.Children, item)
	}

	// 可以在此处对 res 或 parent.Children 进行排序 (基于 Sequence 字段)
	return res
}

type AdminMenuResource struct {
	ID        int64  `json:"id"`
	MenuID    int64  `json:"menu_id"` // 菜单id
	Method    string `json:"method"`  // 请求方法
	Path      string `json:"path"`    // 接口路径
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

type AdminMenuResourceList []*AdminMenuResource

type AdminMenuQuery struct {
	Status *int    `query:"status"`
	Ids    []int64 `json:"ids"`
}
