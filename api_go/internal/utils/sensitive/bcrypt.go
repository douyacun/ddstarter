package sensitive

import "golang.org/x/crypto/bcrypt"

// IPasswordImpl 仅用于计算和验证单向摘要，不支持从摘要恢复密码。
var IPasswordImpl = &BcryptV1{}

// BcryptV1 通过单向摘要校验密码，不支持还原明文。
type BcryptV1 struct{}

// Encrypt 生成含随机盐的 bcrypt 摘要，失败时不得保存输入值。
func (b *BcryptV1) Encrypt(password string) (string, error) {
	bytes, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(bytes), nil
}

// Compare 校验候选密码，摘要无效或密码不匹配时返回 false。
func (b *BcryptV1) Compare(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}
