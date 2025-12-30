package command

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"time"

	"github.com/go-admin-prime/go_admin_prime/config"
	"github.com/go-admin-prime/go_admin_prime/internal/cli"
	"github.com/go-admin-prime/go_admin_prime/internal/utils"

	goMysql "github.com/go-sql-driver/mysql"
	"golang.org/x/crypto/ssh"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func Before() {
	var err error
	// 加载配置文件
	config.LoadConfig("")

	// 初始化日志
	cli.NewLogger()

	// 初始化数据库连接
	cli.CfDb, err = newDbClient(config.App.CfMysql)
	if err != nil {
		panic(err)
	}
	// 初始化redis连接
}

func newDbClient(cfg config.Mysql) (*gorm.DB, error) {
	if config.App.Env == "prod" {
		client, err := gorm.Open(mysql.Open(fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?charset=utf8mb4&parseTime=True&loc=Local",
			cfg.User, cfg.Password, cfg.Host, cfg.Port, cfg.DbName,
		)),
			&gorm.Config{Logger: utils.NewCustomLogger()})
		if err != nil {
			cli.Logger.Error("数据库连接失败: %+v", err)
			//panic(err)
			return nil, err
		}
		return client, nil
	} else {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		key, err := os.ReadFile(filepath.Join(home, ".ssh", "id_rsa"))
		if err != nil {
			return nil, err
		}
		signer, err := ssh.ParsePrivateKey(key)
		if err != nil {
			return nil, err
		}
		sshConfig := &ssh.ClientConfig{
			User: "you",
			Auth: []ssh.AuthMethod{
				ssh.PublicKeys(signer),
			},
			HostKeyCallback: ssh.InsecureIgnoreHostKey(),
			Timeout:         5 * time.Second,
		}
		sshClient, _ := ssh.Dial("tcp", cfg.Host+":22", sshConfig)
		goMysql.RegisterDialContext("mysql+ssh", func(ctx context.Context, addr string) (net.Conn, error) {
			return sshClient.Dial("tcp", addr)
		})

		client, err := gorm.Open(mysql.Open(fmt.Sprintf("%s:%s@mysql+ssh(127.0.0.1:3306)/%s?charset=utf8mb4&parseTime=True&loc=Local",
			cfg.User, cfg.Password, cfg.DbName,
		)),
			&gorm.Config{Logger: utils.NewCustomLogger()})
		if err != nil {
			return nil, err
		}
		return client, nil
	}
}
