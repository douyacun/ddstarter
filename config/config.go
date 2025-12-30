package config

import (
	"github.com/spf13/viper"
)

var App = &_config{}

type _config struct {
	Env        string     `mapstructure:"env"`
	ServerAddr string     `mapstructure:"server_addr"`
	Log        Log        `mapstructure:"log"`
	CfMysql    Mysql      `mapstructure:"cf_mysql"`
	Middleware Middleware `mapstructure:"middleware"`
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

type Middleware struct {
	Auth MiddlewareAuth `mapstructure:"auth"`
}

type MiddlewareAuth struct {
	JwtSkipPaths    []string `mapstructure:"jwt_skip_paths"`
	CasbinSkipPaths []string `mapstructure:"casbin_skip_paths"`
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
