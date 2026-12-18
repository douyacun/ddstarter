package middleware

import (
	"crypto/rand"
	"testing"
	"time"

	"ddstarter/api_go/config"

	"connectrpc.com/connect"
	"github.com/golang-jwt/jwt/v4"
)

// TestIdentity 覆盖旧令牌字段、签名算法、过期时间和大整数账号编号。
func TestIdentity(t *testing.T) {
	old := config.App
	t.Cleanup(func() { config.App = old })
	config.App = &config.Config{}
	key := rand.Text() + rand.Text()
	config.App.Middleware.Jwt.Key = key
	const uid int64 = 9007199254740993
	claims := jwt.MapClaims{"admin_user_id": uid, "orig_iat": time.Now().Unix(), "exp": time.Now().Add(time.Hour).Unix(), "jti": rand.Text()}
	sign := func(method jwt.SigningMethod, secret string) string {
		s, err := jwt.NewWithClaims(method, claims).SignedString([]byte(secret))
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	valid := sign(jwt.SigningMethodHS256, key)
	ctx, err := Identity(t.Context(), "Bearer "+valid)
	if err != nil || CtxUserId(ctx) != uid || SessionDigest(ctx) == "" {
		t.Fatal("有效令牌解析异常")
	}
	invalid := []string{"", valid, "Basic " + valid, "Bearer " + sign(jwt.SigningMethodHS384, key), "Bearer " + sign(jwt.SigningMethodHS256, rand.Text())}
	claims["exp"] = time.Now().Add(-time.Minute).Unix()
	invalid = append(invalid, "Bearer "+sign(jwt.SigningMethodHS256, key))
	delete(claims, "exp")
	invalid = append(invalid, "Bearer "+sign(jwt.SigningMethodHS256, key))
	for i, h := range invalid {
		if _, err := Identity(t.Context(), h); connect.CodeOf(err) != connect.CodeUnauthenticated {
			t.Fatalf("无效令牌 %d 未被拒绝", i)
		}
	}
}
