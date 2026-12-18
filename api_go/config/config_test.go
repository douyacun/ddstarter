package config

import (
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
