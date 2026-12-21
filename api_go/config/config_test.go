package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfigIsolation(t *testing.T) {
	old := App
	t.Cleanup(func() { App = old })
	t.Setenv("DDSTARTER_ENV", "debug")
	t.Setenv("DDSTARTER_MYSQL_PORT", "3333")
	t.Setenv("DDSTARTER_REDIS_PREFIX", "first:")
	t.Setenv("DDSTARTER_MIDDLEWARE_JWT_KEY", strings.Repeat("x", 32))
	if err := LoadConfig("config.example.yml"); err != nil {
		t.Fatal(err)
	}
	first := App
	if err := first.Validate(true); err != nil {
		t.Fatal(err)
	}
	if first.CfMysql.Port != "3333" || first.Redis.Key("login") != "first:login" {
		t.Fatal("环境覆盖或默认路径错误")
	}
	t.Setenv("DDSTARTER_MIDDLEWARE_JWT_KEY", "")
	t.Setenv("DDSTARTER_REDIS_PREFIX", "second")
	if err := LoadConfig("config.example.yml"); err != nil {
		t.Fatal(err)
	}
	if App.Validate(false) != nil || App.Validate(true) == nil || App.Redis.Key("login") != "second:login" || first.Redis.Key("login") != "first:login" {
		t.Fatal("重复加载泄漏旧配置或未按命令校验")
	}
	if err := LoadConfig(filepath.Join(t.TempDir(), "missing.yml")); err == nil {
		t.Fatal("显式路径不存在时不能回退")
	}
}

func TestConfigValidation(t *testing.T) {
	c := Config{Env: "prod", ServerAddr: ":8080", CfMysql: Mysql{Host: "localhost", Port: "3306", User: "test", DbName: "test"}, Redis: Redis{Addr: "localhost", Port: "6379", Prefix: "project"}}
	c.Middleware.Jwt.Key = strings.Repeat("x", 32)
	if c.Validate(false) == nil {
		t.Fatal("生产环境缺失数据库密码")
	}
	c.CfMysql.Password = "test"
	if err := c.Validate(true); err != nil {
		t.Fatal(err)
	}
	c.Redis.Prefix = ":"
	if c.Validate(true) == nil {
		t.Fatal("空命名空间")
	}
	c.CfMysql.Port = "65536"
	if c.Validate(false) == nil {
		t.Fatal("端口越界")
	}
}

// TestRetiredAuthorization 避免旧部署在未核对绑定时静默切换授权方式。
func TestRetiredAuthorization(t *testing.T) {
	old := App
	t.Cleanup(func() { App = old })
	for _, mode := range []string{"", "rbac", "other", "rbac,role=other"} {
		t.Setenv("DDSTARTER_AUTHORIZATION", mode)
		err := LoadConfig("config.example.yml")
		if (err == nil) != (mode == "" || mode == "rbac") {
			t.Fatalf("旧配置 %q 校验异常 %v", mode, err)
		}
	}
}

// TestLocalJWTKey 验证本地密钥跨重启复用，配置优先，生产环境不读写本地密钥。
func TestLocalJWTKey(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, c := range []*Config{{Env: "prod"}, {Env: "debug", Middleware: Middleware{Jwt: MiddlewareJwt{Key: "short"}}}} {
		old := c.Middleware.Jwt.Key
		if err := c.EnsureLocalJWTKey(); err != nil || c.Middleware.Jwt.Key != old {
			t.Fatal("覆盖显式配置或生产配置")
		}
	}
	if _, err := os.Stat(".env.jwt"); !os.IsNotExist(err) {
		t.Fatal("意外生成本地密钥")
	}
	first := Config{Env: "debug"}
	if err := first.EnsureLocalJWTKey(); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(".env.jwt")
	if err != nil || info.Mode().Perm() != 0600 || len(first.Middleware.Jwt.Key) != 64 {
		t.Fatal("密钥长度或权限错误")
	}
	next := Config{Env: "test"}
	if err := next.EnsureLocalJWTKey(); err != nil || next.Middleware.Jwt.Key != first.Middleware.Jwt.Key {
		t.Fatal("重启未复用原密钥")
	}
	prod := Config{Env: "prod"}
	if err := prod.EnsureLocalJWTKey(); err != nil || prod.Middleware.Jwt.Key != "" {
		t.Fatal("生产环境误用本地密钥")
	}
	if err := os.WriteFile(".env.jwt", []byte("bad"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := (&Config{Env: "debug"}).EnsureLocalJWTKey(); err == nil {
		t.Fatal("不应静默替换损坏密钥")
	}
}
