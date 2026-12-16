// Package sensitive 提供敏感数据处理和口令校验能力。
package sensitive

// ISensitive 定义敏感字段的处理能力，单向摘要实现不提供可逆解密。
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
