package cli

import (
	"fmt"
	"github.com/go-admin-prime/go_admin_prime/config"
	"github.com/redis/go-redis/v9"
)

var RedisClient *redis.Client

func NewRedisClient(cfg config.Redis) *redis.Client {
	return redis.NewClient(&redis.Options{
		Addr:     fmt.Sprintf("%s:%s", cfg.Addr, cfg.Port), // Redis server address
		Password: cfg.Password,                             // No password set
		DB:       cfg.DB,                                   // Use default DB
	})
}
