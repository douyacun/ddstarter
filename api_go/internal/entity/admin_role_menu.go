package entity

type AdminRoleMenu struct {
	RoleID    int64  `json:"role_id,string"`
	MenuID    int64  `json:"menu_id,string"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

type AdminRoleMenuList []*AdminRoleMenu

func (list AdminRoleMenuList) GetMenuIdList() []int64 {
	result := make([]int64, 0, len(list))
	for _, menu := range list {
		result = append(result, menu.MenuID)
	}
	return result
}
