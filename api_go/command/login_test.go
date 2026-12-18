package command

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"strconv"
	"strings"
	"testing"
	"time"

	"ddstarter/api_go/config"
	pb "ddstarter/api_go/gen/system/v1"
	"ddstarter/api_go/internal"
	"ddstarter/api_go/internal/cli"

	"ddstarter/api_go/internal/middleware"
	"ddstarter/api_go/internal/utils/sensitive"

	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"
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
	oldApp, oldDB, oldRedis, oldLogger := config.App, cli.CfDb, cli.RedisClient, cli.Logger
	oldJWT := middleware.AuthMiddleware
	t.Cleanup(func() {
		config.App, cli.CfDb, cli.RedisClient, cli.Logger = oldApp, oldDB, oldRedis, oldLogger
		middleware.AuthMiddleware = oldJWT
	})
	t.Setenv("DDSTARTER_ENV", "test")
	t.Setenv("DDSTARTER_MIDDLEWARE_JWT_KEY", rand.Text()+rand.Text())
	must(config.LoadConfig("config/config.example.yml"))
	config.App.Redis = config.Redis{Addr: "127.0.0.1", Port: port, Prefix: "ddstarter-test-" + rand.Text()}
	must(config.App.Validate(true))
	cli.NewLogger()
	cli.CfDb = db
	cli.RedisClient = cli.NewRedisClient(config.App.Redis)
	t.Cleanup(func() { cli.RedisClient.Close() })
	must(cli.RedisClient.Ping(t.Context()).Err())
	middleware.NewJwtMiddleware()
	h := server.New()
	internal.Register(h)
	store := captcha.NewMemoryStore(10, time.Minute)
	captcha.SetCustomStore(store)
	t.Cleanup(func() { captcha.SetCustomStore(captcha.NewMemoryStore(captcha.CollectNum, captcha.Expiration)) })
	store.Set("sample", []byte{2, 7, 4, 5})
	block, _ := pem.Decode([]byte(sensitive.PublicKey()))
	pk, err := x509.ParsePKIXPublicKey(block.Bytes)
	must(err)
	encrypted, err := rsa.EncryptOAEP(sha256.New(), rand.Reader, pk.(*rsa.PublicKey), []byte(password), nil)
	must(err)
	body, err := json.Marshal(map[string]string{"username": "admin", "password": base64.StdEncoding.EncodeToString(encrypted), "captcha_id": "sample", "captcha_code": "2745"})
	must(err)
	login := ut.PerformRequest(h.Engine, "POST", "/api/v1/login", &ut.Body{Body: bytes.NewReader(body), Len: len(body)}, ut.Header{Key: "Content-Type", Value: "application/json"})
	var resp struct {
		Success bool
		Data    struct {
			Token string `json:"access_token"`
		}
	}
	must(json.Unmarshal(login.Body.Bytes(), &resp))
	if !resp.Success || resp.Data.Token == "" {
		t.Fatal("登录失败")
	}
	for _, path := range []string{"current/user", "current/menus", "menus", "roles", "users"} {
		res := ut.PerformRequest(h.Engine, "GET", "/api/v1/"+path, nil, ut.Header{Key: "Authorization", Value: "Bearer " + resp.Data.Token})
		if !strings.Contains(res.Body.String(), `"success":true`) {
			t.Fatalf("%s 读取失败", path)
		}
		if path == "current/menus" && !strings.Contains(res.Body.String(), "/system/menu") {
			t.Fatal("菜单缺失")
		}
	}
	// 用登录所得身份经过完整鉴权链路写入普通角色，再读取新版本并验证过期更新被拒绝。
	type roleForm struct {
		Code    string `json:"code"`
		Name    string `json:"name"`
		Version string `json:"version"`
		Status  int    `json:"status"`
	}
	request := func(method, path string, role *roleForm, conflict bool) roleForm {
		t.Helper()
		var body *ut.Body
		if role != nil {
			payload, e := json.Marshal(role)
			must(e)
			body = &ut.Body{Body: bytes.NewReader(payload), Len: len(payload)}
		}
		result := ut.PerformRequest(h.Engine, method, "/api/v1/roles"+path, body, ut.Header{Key: "Authorization", Value: "Bearer " + resp.Data.Token}, ut.Header{Key: "Content-Type", Value: "application/json"})
		var response struct {
			Success   bool
			ErrorCode int
			Data      json.RawMessage
		}
		must(json.Unmarshal(result.Body.Bytes(), &response))
		if response.Success == conflict || (conflict && response.ErrorCode != 409) {
			t.Fatalf("%s roles%s 返回错误码 %d", method, path, response.ErrorCode)
		}
		var detail roleForm
		if method == "GET" {
			must(json.Unmarshal(response.Data, &detail))
		}
		return detail
	}
	role := roleForm{Code: "test_role", Name: "测试角色", Status: 1}
	request("POST", "", &role, false)
	var id int64
	must(db.Table("admin_role").Where("code = ? AND status=1", role.Code).Select("id").Scan(&id).Error)
	path := "/" + strconv.FormatInt(id, 10)
	role = request("GET", path, nil, false)
	role.Name = "更新后的角色"
	request("PUT", path, &role, false)
	if saved := request("GET", path, nil, false); saved.Name != role.Name || saved.Version == role.Version {
		t.Fatal("角色变更未生效")
	}
	request("PUT", path, &role, true)
	anon := ut.PerformRequest(h.Engine, "GET", "/api/v1/current/user", nil)
	if !strings.Contains(anon.Body.String(), `"errorCode":401`) {
		t.Fatal("匿名请求应拒绝")
	}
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
