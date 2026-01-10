package entity

type AdminUser struct {
	// ID 管理用户ID
	ID int64 `json:"id" example:"1"`
	// Username 登录用户名
	Username string `json:"username" example:"go-admin-prime"`
	// Name 昵称
	Name string `json:"name" example:"go-admin-prime"`
	// Password 脱敏处理
	Password string `json:"password" example:""`
	// Email 邮箱，脱敏处理
	Email string `json:"email" example:"example@example.com"`
	// Phone 手机号，脱敏处理
	Phone string `json:"phone" example:"13800138000"`
	// Status 状态
	Status int32 `json:"status" example:"1"`
	// Remark 备注
	Remark string `json:"remark" example:"ok"`
	// CreatedAt 创建时间
	CreatedAt string `json:"created_at" example:"2020-01-01 12:00:00"`
	// UpdatedAt 更新时间
	UpdatedAt string `json:"updated_at" example:"2020-01-01 12:00:00"`

	// Roles 相关角色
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
