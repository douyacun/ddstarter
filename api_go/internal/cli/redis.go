package cli

import (
	"net"

	"ddstarter/api_go/config"

	"github.com/redis/go-redis/v9"
)

// RedisClient 是服务启动时建立的共享连接池。
var RedisClient *redis.Client

// NewRedisClient 创建客户端，连接可用性由启动命令通过 Ping 验证。
func NewRedisClient(cfg config.Redis) *redis.Client {
	return redis.NewClient(&redis.Options{
		Addr:     net.JoinHostPort(cfg.Addr, cfg.Port),
		Password: cfg.Password,
		DB:       cfg.DB,
	})
}
