package sensitive

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"sync"
)

var rsaKey struct {
	sync.Once
	privateKey *rsa.PrivateKey
	publicKey  string
}

// initRSAKey 首次访问时创建本进程的密钥对，并发请求复用同一结果。
func initRSAKey() {
	rsaKey.Do(func() {
		key, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			panic(err)
		}
		publicDER, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
		if err != nil {
			panic(err)
		}
		rsaKey.privateKey = key
		rsaKey.publicKey = string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: publicDER}))
	})
}

// PublicKey 返回当前进程的 PEM 公钥，实例重启后客户端应重新获取。
func PublicKey() string {
	initRSAKey()
	return rsaKey.publicKey
}

// DecryptPassword 解码并解密登录密文，格式错误、密钥不匹配或空密码均失败。
func DecryptPassword(ciphertext string) (string, error) {
	initRSAKey()
	data, err := base64.StdEncoding.DecodeString(ciphertext)
	if err != nil {
		return "", err
	}
	password, err := rsa.DecryptOAEP(sha256.New(), rand.Reader, rsaKey.privateKey, data, nil)
	if err != nil {
		return "", err
	}
	if len(password) == 0 {
		return "", errors.New("密码不能为空")
	}
	return string(password), nil
}
