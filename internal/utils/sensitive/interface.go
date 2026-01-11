package sensitive

type ISensitive interface {
	// Mask 前端信息脱敏
	Mask(data string, _type string) string
	// Encrypt 加密信息
	Encrypt(password string) (string, error)
	// Decrypt 解密信息
	Decrypt(password string) (string, error)
	// Compare 信息检测
	Compare(hash, password string) bool
}
