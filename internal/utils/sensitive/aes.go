package sensitive

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"io"
	"strings"
)

import (
	"errors"
)

const (
	// MaskName 姓名脱敏
	MaskName = "name"
	// MaskPhone 手机号脱敏
	MaskPhone = "phone"
	// MaskEmail 邮箱脱敏
	MaskEmail = "email"
	// MaskIdCardNum 身份证号脱敏
	MaskIdCardNum = "id_card_num"
)

// AesGcmV1 支持可逆加密的实现（适用于身份证、手机号）
type AesGcmV1 struct {
	Key []byte // 必须是 16, 24 或 32 字节 (对应 AES-128, 192, 256)
}

// Mask 掩码显示：身份证脱敏通常保留前三后四，中间加星号
func (a *AesGcmV1) Mask(data string, maskType string) string {
	if data == "" {
		return ""
	}

	switch maskType {
	case MaskName:
		// 姓名脱敏：张三 -> 张*；李小龙 -> 李*龙；欧阳锋 -> 欧**锋
		runes := []rune(data)
		length := len(runes)
		if length <= 1 {
			return data
		}
		if length == 2 {
			return string(runes[:1]) + "*"
		}
		return string(runes[:1]) + strings.Repeat("*", length-2) + string(runes[length-1:])

	case MaskEmail:
		// 邮箱脱敏：example@gmail.com -> e******e@gmail.com
		parts := strings.Split(data, "@")
		if len(parts) != 2 {
			return "****" // 格式错误返回默认掩码
		}
		prefix := parts[0]
		if len(prefix) <= 2 {
			return "*@" + parts[1]
		}
		return prefix[:1] + strings.Repeat("*", 6) + prefix[len(prefix)-1:] + "@" + parts[1]

	case MaskPhone:
		// 手机号脱敏：13812345678 -> 138****5678
		if len(data) < 11 {
			return "****"
		}
		return data[:3] + "****" + data[len(data)-4:]

	case MaskIdCardNum:
		// 身份证脱敏：前三后四，中间固定 11 位星号（或根据实际长度）
		if len(data) < 10 {
			return "****"
		}
		return data[:3] + "***********" + data[len(data)-4:]

	default:
		// 未知类型，默认全脱敏或返回原样
		return "****"
	}
}

// Encrypt 加密：使用 AES-GCM
func (a *AesGcmV1) Encrypt(plaintext string) (string, error) {
	block, err := aes.NewCipher(a.Key)
	if err != nil {
		return "", err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}

	// 1. 生成随机 Nonce (Number used once)
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}

	// 2. 加密：Seal 会把 nonce 放在密文前面，方便解密时取出
	// 结果格式：[nonce][ciphertext][tag]
	ciphertext := gcm.Seal(nonce, nonce, []byte(plaintext), nil)

	// 3. 返回 Base64 字符串以便存入数据库
	return base64.StdEncoding.EncodeToString(ciphertext), nil
}

// Decrypt 解密：将数据库中的 Base64 还原为原始信息
func (a *AesGcmV1) Decrypt(encodedData string) (string, error) {
	data, err := base64.StdEncoding.DecodeString(encodedData)
	if err != nil {
		return "", err
	}

	block, err := aes.NewCipher(a.Key)
	if err != nil {
		return "", err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}

	nonceSize := gcm.NonceSize()
	if len(data) < nonceSize {
		return "", errors.New("ciphertext too short")
	}

	// 3. 拆分 Nonce 和真正的密文
	nonce, ciphertext := data[:nonceSize], data[nonceSize:]
	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", errors.New("decryption failed: data tampered or wrong key")
	}

	return string(plaintext), nil
}

// Compare 比较：密文数据比较（可选，通常直接用 Decrypt 后的结果对比）
func (a *AesGcmV1) Compare(encodedData, password string) bool {
	decrypted, err := a.Decrypt(encodedData)
	if err != nil {
		return false
	}
	return decrypted == password
}
