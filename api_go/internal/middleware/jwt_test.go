package middleware

import (
	"context"
	"crypto/rand"
	"slices"
	"strings"
	"testing"
	"time"

	"ddstarter/api_go/config"
	"ddstarter/api_go/internal/cli"
	"ddstarter/api_go/internal/model"
	"gorm.io/gorm"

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

// TestAssistantEntry 本地配置引导不能授予助手调用权限，未启用时不显示入口。
func TestAssistantEntry(t *testing.T) {
	db, err := gorm.Open(nil, &gorm.Config{DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.WithValue(t.Context(), cli.SessionKey, db)
	ctx = context.WithValue(ctx, actorKey{}, &model.AdminUser{ID: 1, IsAdmin: 1})
	t.Setenv("DDSTARTER_AGENT_PROJECT", "demo")
	t.Setenv("DDSTARTER_AGENT_KEY", strings.Repeat("x", 32))
	for _, tc := range []struct{ url, setup, want string }{
		{"", "", ""}, {"", "1", "agent.assistant.setup"}, {"http://127.0.0.1:9081", "", "agent.assistant.use"},
	} {
		t.Setenv("DDSTARTER_AGENT_URL", tc.url)
		t.Setenv("DDSTARTER_AGENT_SETUP", tc.setup)
		codes, e := EffectivePermissions(ctx)
		if e != nil {
			t.Fatal(e)
		}
		for _, code := range []string{"agent.assistant.use", "agent.assistant.setup"} {
			if slices.Contains(codes, code) != (code == tc.want) {
				t.Errorf("助手权限不匹配，预期 %q", tc.want)
			}
		}
	}
}
