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

func PublicKey() string {
	initRSAKey()
	return rsaKey.publicKey
}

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
		return "", errors.New("password is empty")
	}
	return string(password), nil
}
