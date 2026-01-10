package cli

import (
	"context"
	"fmt"
	"github.com/go-admin-prime/go_admin_prime/config"
	"gorm.io/driver/mysql"

	"gorm.io/gorm"
)

const (
	SessionKey = "__session__"
)

var CfDb *gorm.DB

func Begin(ctx context.Context) (context.Context, *gorm.DB) {
	tx := CfDb.Begin()
	ctx = context.WithValue(ctx, "SessionKey", tx)
	return ctx, tx
}

func Session(ctx context.Context) *gorm.DB {
	if tx, ok := ctx.Value(SessionKey).(*gorm.DB); ok {
		return tx.WithContext(ctx)
	} else {
		return CfDb.WithContext(ctx)
	}
}

func NewDbClient(cfg config.Mysql) (*gorm.DB, error) {
	if config.App.Env == "prod" {
		client, err := gorm.Open(mysql.Open(fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?charset=utf8mb4&parseTime=True&loc=Local",
			cfg.User, cfg.Password, cfg.Host, cfg.Port, cfg.DbName,
		)),
			&gorm.Config{Logger: NewCustomLogger()})
		if err != nil {
			Logger.Errorf("数据库连接失败: %+v", err)
			return nil, err
		}
		return client, nil
	} else {
		client, err := gorm.Open(mysql.Open(fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?charset=utf8mb4&parseTime=True&loc=Local",
			cfg.User, cfg.Password, cfg.Host, cfg.Port, cfg.DbName,
		)),
			&gorm.Config{Logger: NewCustomLogger()})
		if err != nil {
			Logger.Errorf("数据库连接失败: %+v", err)
			return nil, err
		}
		return client, nil

		// #########################
		// 大部分公司都不会直接开放ip访问的，都会通过ssh代理端口来访问数据库
		//home, err := os.UserHomeDir()
		//if err != nil {
		//	return nil, err
		//}
		//key, err := os.ReadFile(filepath.Join(home, ".ssh", "id_rsa"))
		//if err != nil {
		//	return nil, err
		//}
		//signer, err := ssh.ParsePrivateKey(key)
		//if err != nil {
		//	return nil, err
		//}
		//sshConfig := &ssh.ClientConfig{
		//	User: "root",
		//	Auth: []ssh.AuthMethod{
		//		ssh.PublicKeys(signer),
		//	},
		//	HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		//	Timeout:         5 * time.Second,
		//}
		//sshClient, _ := ssh.Dial("tcp", cfg.Host+":22", sshConfig)
		//goMysql.RegisterDialContext("mysql+ssh", func(ctx context.Context, addr string) (net.Conn, error) {
		//	return sshClient.Dial("tcp", addr)
		//})
		//
		//client, err := gorm.Open(mysql.Open(fmt.Sprintf("%s:%s@mysql+ssh(127.0.0.1:3306)/%s?charset=utf8mb4&parseTime=True&loc=Local",
		//	cfg.User, cfg.Password, cfg.DbName,
		//)),
		//	&gorm.Config{Logger: utils.NewCustomLogger()})
		//if err != nil {
		//	return nil, err
		//}
		//return client, nil
	}
}
