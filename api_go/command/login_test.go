package command

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"testing"
	"time"

	"ddstarter/api_go/config"
	pb "ddstarter/proto/gen/go/system/v1"
	"ddstarter/api_go/internal/cli"
	"ddstarter/api_go/internal/middleware"
	"ddstarter/api_go/internal/utils/sensitive"

	"github.com/dchest/captcha"
	"gorm.io/gorm"
)

// 仅在临时实例中使用随机口令和测试验证码，验证真实路由与权限加载。
func checkLogin(t *testing.T, db *gorm.DB, password, port string) {
	t.Helper()
	t.Chdir("..")
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	oldApp, oldDB, oldRedis := config.App, cli.CfDb, cli.RedisClient

	t.Cleanup(func() {
		config.App, cli.CfDb, cli.RedisClient = oldApp, oldDB, oldRedis

	})
	t.Setenv("DDSTARTER_ENV", "test")
	t.Setenv("DDSTARTER_MIDDLEWARE_JWT_KEY", rand.Text()+rand.Text())
	must(config.LoadConfig("config/config.example.yml"))
	config.App.Redis = config.Redis{Addr: "127.0.0.1", Port: port, Prefix: "ddstarter-test-" + rand.Text()}
	must(config.App.Validate(true))

	cli.CfDb = db
	cli.RedisClient = cli.NewRedisClient(config.App.Redis)
	t.Cleanup(func() { cli.RedisClient.Close() })
	must(cli.RedisClient.Ping(t.Context()).Err())
	store := captcha.NewMemoryStore(10, time.Minute)
	captcha.SetCustomStore(store)
	t.Cleanup(func() { captcha.SetCustomStore(captcha.NewMemoryStore(captcha.CollectNum, captcha.Expiration)) })
	block, _ := pem.Decode([]byte(sensitive.PublicKey()))
	pk, err := x509.ParsePKIXPublicKey(block.Bytes)
	must(err)
	encrypted, err := rsa.EncryptOAEP(sha256.New(), rand.Reader, pk.(*rsa.PublicKey), []byte(password), nil)
	must(err)
	store.Set("member", []byte{4, 3, 2, 1})
	store.Set("rpc", []byte{1, 0, 8, 2})
	checkConnect(t, db, base64.StdEncoding.EncodeToString(encrypted), pk.(*rsa.PublicKey))
	// 用不存在的合成账号触发失败计数，核对 Redis 自动过期，不锁定管理员。
	for i := 0; i < 6; i++ {
		store.Set("limit", []byte{1, 2, 3, 4})
		_, err := middleware.Authenticate(t.Context(), &pb.LoginRequest{Username: "missing", Password: base64.StdEncoding.EncodeToString(encrypted), CaptchaId: "limit", CaptchaCode: "1234"}, "127.0.0.8")
		if err == nil {
			t.Fatal("无效账号通过登录")
		}
	}
	key := config.App.Redis.Key("login:account:missing")
	n, err := cli.RedisClient.Get(t.Context(), key).Int64()
	must(err)
	ttl, err := cli.RedisClient.TTL(t.Context(), key).Result()
	must(err)
	if n != 5 || ttl <= 0 || ttl > 30*time.Minute {
		t.Fatal("失败次数或过期异常", n, ttl)
	}

}
