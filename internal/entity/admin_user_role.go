package entity

type AdminUserRole struct {
	UserId   int64  `json:"user_id"`
	RoleId   int64  `json:"role_id"`
	RoleName string `json:"role_name"`
}

type AdminUserRoleList []*AdminUserRole
