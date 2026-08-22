package sensitive

import "golang.org/x/crypto/bcrypt"

// IPasswordImpl 加密解密方法，可以考虑更安全的sh256 + nonce，可以防止抓包获取到了sha256后直接调用接口
var IPasswordImpl = &BcryptV1{}

type BcryptV1 struct{}

func (b *BcryptV1) Mask(data string, _type string) string {
	return data
}

func (b *BcryptV1) Encrypt(password string) (string, error) {
	bytes, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(bytes), nil
}

func (b *BcryptV1) Decrypt(password string) (string, error) {
	return "", bcrypt.ErrMismatchedHashAndPassword
}

func (b *BcryptV1) Compare(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}
