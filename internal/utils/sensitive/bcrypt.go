package sensitive

import (
	"crypto/sha256"
	"fmt"
	"github.com/pkg/errors"
	"golang.org/x/crypto/bcrypt"
)

// IPasswordImpl 加密解密方法，可以考虑更安全的sh256 + nonce，可以防止抓包获取到了sha256后直接调用接口
var IPasswordImpl = &BcryptV1{}

type BcryptV1 struct{}

func (b *BcryptV1) Mask(data string, _type string) string {
	// Sum256 接收字节切片 []byte，返回一个 [32]byte 数组
	hash := sha256.Sum256([]byte(data))
	return fmt.Sprintf("%x", hash)
}

func (b *BcryptV1) Encrypt(password string) (string, error) {
	_sh256 := b.Mask(password, "")
	bytes, err := bcrypt.GenerateFromPassword([]byte(_sh256), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(bytes), nil
}

func (b *BcryptV1) Decrypt(password string) (string, error) {
	return "", errors.New("Not supported")
}

func (b *BcryptV1) Compare(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}
