// Command agent_go 启动单项目独占的 ADK gRPC 服务。
package main

import (
	"context"
	"log"
	"os"
	_ "time/tzdata"

	"ddstarter/agent_go/internal/app"
	"ddstarter/agent_go/internal/config"
	"ddstarter/agent_go/internal/transport"
)

// main 启动错误不输出连接串或模型配置。
func main() {
	// 由镜像直接执行探针，不初始化业务进程、加载模型或争用实例锁。
	if len(os.Args) == 2 && os.Args[1] == "healthcheck" {
		if !transport.Probe() {
			os.Exit(1)
		}
		return
	}
	// 项目生成和发布前可离线核对配置，不连接模型、业务服务和数据库。
	if len(os.Args) == 2 && os.Args[1] == "check-config" {
		if err := new(config.Config).Load(os.Getenv("AGENT_CONFIG")); err != nil {
			log.Fatal(err)
		}
		log.Print("助手配置检查通过")
		return
	}
	if len(os.Args) != 1 {
		log.Fatal("无参数启动服务，支持 check-config 和 healthcheck")
	}
	s, e := app.Open()
	if e != nil {
		log.Fatal("助手配置、文件目录或数据库不可用")
	}
	if s.Start(context.Background(), func() error { return transport.Serve(s, s.DB) }) != nil {
		log.Fatal("助手未能启动，请检查端口、实例锁与表结构")
	}
}
