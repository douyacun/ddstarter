package entity

type AdminUser struct {
	ID        int64  `json:"id"`
	Username  string `json:"username"`
	Name      string `json:"name"`
	Password  string `json:"password"`
	Email     string `json:"email"`
	Phone     string `json:"phone"`
	Status    int32  `json:"status"`
	IsAdmin   int32  `json:"is_admin"`
	Remark    string `json:"remark"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`

	Roles []*AdminUserRole `json:"roles"`
}

type AdminUserQuery struct {
	Username string `query:"username"`
	Name     string `query:"name"`
	Status   *int32 `query:"status"`
	Current  int    `query:"current" default:"1"`
	PageSize int    `query:"pageSize" default:"10"`
}

type AdminUserList []*AdminUser
