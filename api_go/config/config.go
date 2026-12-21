// Package config 加载项目配置并按命令检查所需依赖。
package config

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"

	"github.com/spf13/viper"
)

// App 保存加载成功的配置，启动完成后只读。
var App = &Config{}

// Config 是一次加载得到的应用配置，启动后按只读方式使用。
type Config struct {
	Env        string     `mapstructure:"env"`         // debug、test 或 prod。
	ServerAddr string     `mapstructure:"server_addr"` // HTTP 和 gRPC 共用的监听地址。
	Log        Log        `mapstructure:"log"`
	CfMysql    Mysql      `mapstructure:"mysql"`
	Middleware Middleware `mapstructure:"middleware"`
	Redis      Redis      `mapstructure:"redis"`
}

// Log 控制服务日志级别。
type Log struct {
	Level string `yaml:"level"`
}

// Mysql 指定单个业务库连接，口令仅从私有配置或环境读取。
type Mysql struct {
	Host     string `mapstructure:"host"`
	Port     string `mapstructure:"port"`
	User     string `mapstructure:"user"`
	Password string `mapstructure:"password"`
	DbName   string `mapstructure:"db_name"`
}

// Redis 配置独立库号和项目键前缀，避免项目之间共享登录计数。
type Redis struct {
	Prefix   string `mapstructure:"prefix"` // 不同项目必须使用独立键前缀。
	Addr     string `mapstructure:"addr"`
	Password string `mapstructure:"password"`
	Port     string `mapstructure:"port"`
	DB       int    `mapstructure:"db"` // Redis 逻辑库编号，0 表示默认库。
}

// Middleware 汇总请求中间件的启动配置。
type Middleware struct {
	Jwt MiddlewareJwt `mapstructure:"jwt"`
}

// MiddlewareJwt 提供令牌签名密钥，服务启动时至少需要 32 字节。
type MiddlewareJwt struct {
	Key string `mapstructure:"key"` // 至少 32 字节，各实例共享，禁止写入模板。
}

// Key 统一拼接项目命名空间，前缀末尾可带冒号。
func (r Redis) Key(suffix string) string { return strings.TrimRight(r.Prefix, ":") + ":" + suffix }

// LoadConfig 每次从独立配置实例读取，防止重复加载时沿用上一次的密钥。
// 仅在未指定文件且本地文件不存在时读取示例，格式错误和权限错误直接返回。
func LoadConfig(path string) error {
	v := viper.New()
	v.SetConfigType("yaml")
	if path == "" {
		path = "config/config.yml"
		if _, err := os.Stat(path); os.IsNotExist(err) {
			path = "config.yml"
			if _, err := os.Stat(path); os.IsNotExist(err) {
				path = "config/config.example.yml"
			}
		}
	}
	v.SetConfigFile(path)
	v.SetEnvPrefix("DDSTARTER")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AllowEmptyEnv(true)
	v.SetDefault("redis.prefix", "ddstarter")
	// 显式绑定以支持未在旧版 YAML 中声明的配置项。
	for _, key := range []string{
		"authorization", "env", "server_addr", "log.level",
		"mysql.host", "mysql.port", "mysql.user", "mysql.password", "mysql.db_name",
		"redis.addr", "redis.port", "redis.db", "redis.password", "redis.prefix",
		"middleware.jwt.key",
	} {
		if err := v.BindEnv(key); err != nil {
			return err
		}
	}
	if err := v.ReadInConfig(); err != nil {
		return fmt.Errorf("读取配置失败: %w", err)
	}
	// 旧部署若仍指定其他授权方式，须先核对有效绑定，避免静默改变授权范围。
	if mode := v.GetString("authorization"); mode != "" && mode != "rbac" {
		return fmt.Errorf("仅支持轻量 RBAC，请核对权限绑定并移除旧 authorization 配置")
	}
	var next Config
	if err := v.Unmarshal(&next); err != nil {
		return fmt.Errorf("解析配置失败: %w", err)
	}
	App = &next
	return nil
}

func validPort(value string) bool {
	p, err := strconv.ParseUint(value, 10, 16)
	return err == nil && p > 0
}

// EnsureLocalJWTKey 只为本地服务补齐未配置的密钥，生产实例必须共享显式配置。
func (c *Config) EnsureLocalJWTKey() error {
	if c.Middleware.Jwt.Key != "" || (c.Env != "debug" && c.Env != "test") {
		return nil
	}
	const path = ".env.jwt"
	// 独占创建，避免重复启动覆盖已签发令牌使用的密钥。
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err == nil {
		var raw [32]byte
		rand.Read(raw[:])
		key := hex.EncodeToString(raw[:])
		_, writeErr := f.WriteString(key)
		if err := errors.Join(writeErr, f.Close()); err != nil {
			return fmt.Errorf("保存本地 JWT 密钥: %w", err)
		}
		c.Middleware.Jwt.Key = key
		return nil
	}
	if !errors.Is(err, os.ErrExist) {
		return fmt.Errorf("创建本地 JWT 密钥: %w", err)
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() != 64 {
		return fmt.Errorf("请检查 .env.jwt 文件内容和权限（0600）")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if _, err = hex.DecodeString(string(data)); err != nil {
		return fmt.Errorf(".env.jwt 密钥格式错误")
	}
	c.Middleware.Jwt.Key = string(data)
	return nil
}

// Validate 仅服务进程需要 JWT 和 Redis，建表和模型生成只依赖 MySQL。
func (c *Config) Validate(server bool) error {
	m := c.CfMysql
	if m.Host == "" || !validPort(m.Port) || m.User == "" || strings.TrimSpace(m.DbName) == "" {
		return fmt.Errorf("请配置 MySQL 地址、端口、用户和数据库名")
	}
	switch c.Env {
	case "debug", "test", "prod":
	default:
		return fmt.Errorf("env 必须是 debug、test 或 prod")
	}
	if c.Env == "prod" && m.Password == "" {
		return fmt.Errorf("生产环境必须配置 MySQL 密码")
	}
	if !server {
		return nil
	}
	if _, port, err := net.SplitHostPort(c.ServerAddr); err != nil || !validPort(port) {
		return fmt.Errorf("server_addr 必须包含有效端口")
	}
	if len(strings.TrimSpace(c.Middleware.Jwt.Key)) < 32 {
		return fmt.Errorf("请设置 DDSTARTER_MIDDLEWARE_JWT_KEY，使用至少 32 字节的独立随机密钥")
	}
	r := c.Redis
	if r.Addr == "" || !validPort(r.Port) || r.DB < 0 || strings.TrimSpace(strings.TrimRight(r.Prefix, ":")) == "" {
		return fmt.Errorf("请检查 Redis 地址、端口、库号及项目键前缀")
	}
	return nil
}
