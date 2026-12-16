package config

import (
	"github.com/spf13/viper"
)

var App = &_config{}

type _config struct {
	Env        string     `mapstructure:"env"`
	ServerAddr string     `mapstructure:"server_addr"`
	Log        Log        `mapstructure:"log"`
	CfMysql    Mysql      `mapstructure:"mysql"`
	Middleware Middleware `mapstructure:"middleware"`
	Redis      Redis      `mapstructure:"redis"`
}

type Log struct {
	Level string `yaml:"level"`
}

type Mysql struct {
	Host     string `mapstructure:"host"`
	Port     string `mapstructure:"port"`
	User     string `mapstructure:"user"`
	Password string `mapstructure:"password"`
	DbName   string `mapstructure:"db_name"`
}

type Redis struct {
	Addr     string `mapstructure:"addr"`
	Password string `mapstructure:"password"`
	Port     string `mapstructure:"port"`
	DB       int    `mapstructure:"db"`
}

type Middleware struct {
	Casbin MiddlewareCasbin `mapstructure:"casbin"`
	Jwt    MiddlewareJwt    `mapstructure:"jwt"`
}

type MiddlewareCasbin struct {
	SkipPaths []string `mapstructure:"skip_paths"`
}

type MiddlewareJwt struct {
	Key       string   `mapstructure:"key"`
	SkipPaths []string `mapstructure:"skip_paths"`
}

func LoadConfig(configPath string) {
	if configPath != "" {
		// 如果 path 指向的是一个具体文件
		viper.SetConfigType("yaml")
		viper.SetConfigFile(configPath)
	} else {
		// 如果没传，去默认目录找
		viper.SetConfigName("config.yml")
		viper.SetConfigType("yaml")
		viper.AddConfigPath("./config")
		viper.AddConfigPath(".")
	}

	if err := viper.ReadInConfig(); err != nil {
		panic(err)
	}

	// 注意：App 必须是一个指针类型的全局变量或传入指针
	if err := viper.Unmarshal(App); err != nil {
		panic(err)
	}
}
