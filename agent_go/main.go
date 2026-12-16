// Command agent_go 启动单项目独占的 ADK gRPC 服务。
package main

import (
	"bytes"
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	_ "time/tzdata"

	"connectrpc.com/connect"
	rpc "ddstarter/agent_go/gen/agent/v1/agentv1connect"
	driver "github.com/go-sql-driver/mysql"
	"google.golang.org/adk/v2/session/database"
	"gopkg.in/yaml.v3"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// config 配置仅选择服务端预定义模型，不接受客户端自定义地址。
type config struct {
	Version    int
	Models     map[string]string
	Assistants []assistant
}

// assistant 只加载受信目录下的文本技能，不执行脚本。
type assistant struct {
	Audience    string // 缺省为后台，会员助手不能声明管理工具
	Name        string // ADK 应用与助手标识
	Description string // 管理端显示名称
	Model       string // 项目声明的模型别名
	Skill       string // skills 根目录下的只读 Markdown
	Tools       []string
	instruction string
}

// visible 在读取、创建与恢复时复核助手的主体类型，配置变更不能扩大原会话授权。
func (a *assistant) visible(u string) bool {
	return a != nil && (a.Audience == "member") == strings.Contains(u, ":member-")
}

// find 按固定名称定位助手，已移除的助手不再执行。
func (c *config) find(name string) *assistant {
	for i := range c.Assistants {
		if c.Assistants[i].Name == name {
			return &c.Assistants[i]
		}
	}
	return nil
}

// configure 严格解析配置，技能变动也会使旧的待执行请求失效。
func (s *engine) configure(file string) error {
	b, e := os.ReadFile(file)
	if e != nil {
		return e
	}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	if dec.Decode(&s.cfg) != nil || s.cfg.Version != 1 || len(s.cfg.Assistants) == 0 {
		return invalid
	}
	root, e := os.OpenRoot(filepath.Join(filepath.Dir(file), "skills"))
	if e != nil {
		return e
	}
	defer root.Close()
	rev := digest(b)
	for i := range s.cfg.Assistants {
		a := &s.cfg.Assistants[i]
		m := s.cfg.Models[a.Model]
		if a.Audience != "" && a.Audience != "member" || a.Audience == "member" && len(a.Tools) > 0 {
			return invalid
		}
		if len(a.Name) > 64 || !keyPattern.MatchString(a.Name) || s.cfg.find(a.Name) != a || (m != "deepseek-flash" && m != "deepseek-v4-pro") || filepath.Ext(a.Skill) != ".md" {
			return invalid
		}
		skill, e := root.ReadFile(a.Skill)
		if e != nil || len(skill) > 16384 {
			return invalid
		}
		a.instruction = string(skill)
		rev = digest([]byte(rev + digest(skill)))
	}
	s.revision = rev
	return nil
}

// modelKey 优先使用标准环境变量，兼容本地 shell 导出的小写名称。
func modelKey() string {
	if key := os.Getenv("DEEPSEEK_API_KEY"); key != "" {
		return key
	}
	return os.Getenv("deepseek_api_key")
}

// openEngine 只连接显式初始化的独立库，禁用 ORM 参数日志。
func openEngine() (*engine, error) {
	s := new(engine)
	if modelKey() == "" || len(os.Getenv("DDSTARTER_AGENT_KEY")) < 32 || !keyPattern.MatchString(os.Getenv("DDSTARTER_AGENT_PROJECT")) || os.Getenv("AGENT_API") == "" {
		return nil, invalid
	}
	if e := s.configure(os.Getenv("AGENT_CONFIG")); e != nil {
		return nil, e
	}
	d, e := driver.ParseDSN(os.Getenv("AGENT_DSN"))
	if e != nil || d.DBName == "" {
		return nil, invalid
	}
	d.ParseTime = true
	d.Loc, e = time.LoadLocation("Asia/Shanghai")
	if e != nil {
		return nil, e
	}
	if d.Params == nil {
		d.Params = map[string]string{}
	}
	d.Params["time_zone"] = "'+08:00'"
	db, e := gorm.Open(mysql.Open(d.FormatDSN()), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if e != nil {
		return nil, e
	}
	s.db, e = db.DB()
	if e != nil {
		return nil, e
	}
	s.sessions, e = database.NewSessionServiceFromDB(db)
	if e != nil {
		return nil, e
	}
	dir := os.Getenv("AGENT_FILES")
	if e = os.MkdirAll(dir, 0700); e != nil {
		return nil, e
	}
	s.files, e = os.OpenRoot(dir)
	return s, e
}

// serve 固定单实例持有数据库锁。连接丢失立即停服，下一实例负责中断恢复。
func (s *engine) serve(ctx context.Context) error {
	conn, e := s.db.Conn(ctx)
	if e != nil {
		return e
	}
	defer conn.Close()
	var ok int
	if conn.QueryRowContext(ctx, "SELECT GET_LOCK(SHA2(DATABASE(),256),0)").Scan(&ok) != nil || ok != 1 {
		return errors.New("已有运行实例")
	}
	if e = s.recoverRuns(ctx); e != nil {
		return e
	}
	go func() {
		for {
			time.Sleep(2 * time.Second)
			if conn.PingContext(ctx) != nil {
				log.Fatal("实例锁连接丢失")
			}
		}
	}()
	go s.work(ctx)
	mux := http.NewServeMux()
	mux.Handle(rpc.NewAgentServiceHandler(s, connect.WithReadMaxBytes(128<<10)))
	protocols := new(http.Protocols)
	protocols.SetUnencryptedHTTP2(true)
	addr := os.Getenv("AGENT_LISTEN")
	if addr == "" {
		addr = "127.0.0.1:9081"
	}
	server := http.Server{Addr: addr, Protocols: protocols, ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 同一 h2c 端口仅对两个只读探针放行，业务仍要求 gRPC。
		if r.Method == http.MethodGet && (r.URL.Path == "/livez" || r.URL.Path == "/readyz") {
			if r.URL.Path == "/readyz" {
				check, cancel := context.WithTimeout(r.Context(), 2*time.Second)
				defer cancel()
				if s.db.PingContext(check) != nil {
					w.WriteHeader(http.StatusServiceUnavailable)
					return
				}
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/grpc") || strings.HasPrefix(r.Header.Get("Content-Type"), "application/grpc-web") {
			http.Error(w, "仅支持 gRPC", 415)
			return
		}
		mux.ServeHTTP(w, r)
	})}
	return server.ListenAndServe()
}

// main 启动错误不输出连接串或模型配置。
func main() {
	// 由镜像直接执行探针，不初始化业务进程、加载模型或争用实例锁。
	if len(os.Args) == 2 && os.Args[1] == "healthcheck" {
		if !probe() {
			os.Exit(1)
		}
		return
	}
	s, e := openEngine()
	if e != nil {
		log.Fatal("助手配置、文件目录或数据库不可用")
	}
	if s.serve(context.Background()) != nil {
		log.Fatal("助手未能启动，请检查端口、实例锁与表结构")
	}
}

// probe 仅向容器自身的约定端口查询就绪状态，精简运行镜像无需额外命令行工具。
func probe() bool {
	protocols := new(http.Protocols)
	protocols.SetUnencryptedHTTP2(true)
	c := http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{Protocols: protocols}}
	res, e := c.Get("http://127.0.0.1:9081/readyz")
	if e != nil {
		return false
	}
	defer res.Body.Close()
	return res.StatusCode == http.StatusNoContent
}
