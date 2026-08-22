package entity

type LoginForm struct {
	Username    string `json:"username"`
	Password    string `json:"password"`
	CaptchaId   string `json:"captcha_id"`
	CaptchaCode string `json:"captcha_code"`
}

type UpdateLoginPassword struct {
	OldPassword string `json:"old_password"`
	NewPassword string `json:"new_password"`
}
