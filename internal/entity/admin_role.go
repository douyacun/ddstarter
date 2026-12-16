package entity

type AdminRole struct {
	Version      string `json:"version,omitempty"`
	AccountCount *int64 `json:"account_count,omitempty"`
	ID           int64  `json:"id"`
	Code         string `json:"code"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	Sequence     int64  `json:"sequence"`
	Status       int32  `json:"status"`
	CreatedAt    string `json:"created_at"`
	UpdatedAt    string `json:"updated_at"`

	Menus AdminRoleMenuList `json:"menus"`
}

type AdminRoleQuery struct {
	Name     string `json:"name" query:"name"`
	Code     string `json:"code" query:"code"`
	Current  int    `json:"current" query:"current" default:"1"`
	PageSize int    `json:"page_size" default:"10"`
}

type AdminRoleList []*AdminRole
