package entity

// AdminUserRole 用户与角色的关联关系
type AdminUserRole struct {
	// UserId 用户ID
	UserId int64 `json:"user_id"`
	// RoleId 角色ID
	RoleId int64 `json:"role_id"`
	// RoleName 角色名称
	RoleName string `json:"role_name"`
}

type AdminUserRoleList []*AdminUserRole
