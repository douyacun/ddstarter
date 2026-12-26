package main

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const adminFile = ".env.admin"
const sharedMarker = "# ddstarter:shared-redis\n"

func apiConfigured() bool {
	for _, path := range []string{localAPI, "api_go/config.yml"} {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			return true
		}
	}
	return false
}

// externalConnections 避免自动初始化覆盖终端指定的连接目标。
func externalConnections() bool {
	if os.Getenv("DDSTARTER_ENV_DIR") != "" || os.Getenv("DDSTARTER_ENV") == "prod" {
		return true
	}
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "DDSTARTER_MYSQL_") || strings.HasPrefix(kv, "DDSTARTER_REDIS_") {
			return true
		}
	}
	return false
}

// selectMode 共享模式按项目库实际状态生成计划，手动连接仍需显式授权。
func (s *setupOptions) selectMode(c config, o options, api bool) error {
	prompt := !o.dry && !o.yes && o.interactive()
	if !prompt && !o.dry && !o.yes {
		return invalid("请先 --dry-run 预览或传 --yes 执行")
	}
	if s.infra && s.mode != "" {
		return invalid("--infra 与 --mode 不能同时使用")
	}
	if s.skip && s.mode == "" && !s.initDB && !s.infra {
		return invalid("--skip-deps 需要指定模式、--infra 或 --init-db")
	}
	agentOnly := s.mode == "shared" && o.targets == "agent" && !s.initDB && agentSource(c)
	if !api && !agentOnly {
		if s.infra || s.initDB || s.mode != "" && s.mode != "deps" {
			return invalid("基础服务和空库初始化需要 api")
		}
		s.mode = "deps"
	}
	if s.initDB && !s.infra && s.mode == "" && !apiConfigured() && os.Getenv("DDSTARTER_MYSQL_DB_NAME") == "" {
		return invalid("请先配置 API 数据库连接或选择 --mode docker")
	}
	if s.infra || s.mode == "" && s.initDB {
		return nil
	}
	configured := apiConfigured()
	if s.mode == "" {
		s.mode = "deps"
		choices := []string{"setup-manual", "setup-deps"}
		if configured && !externalConnections() && (prompt || o.dry || os.Getenv("DDSTARTER_INFRA_DIR") != "") && sharedAvailable(c) {
			if data, err := read(".", localAPI); err == nil && bytes.HasPrefix(data, []byte(sharedMarker)) {
				choices = append([]string{"setup-shared"}, choices...)
				s.mode = "shared"
			}
		}
		if !configured && !externalConnections() {
			s.mode = "manual"
			if _, err := exec.LookPath("docker"); err == nil {
				if c.Deploy != "none" {
					choices = append([]string{"setup-docker"}, choices...)
					s.mode = "docker"
				}
				// 非交互执行不能自动运行相邻目录中的脚本。
				if (prompt || os.Getenv("DDSTARTER_INFRA_DIR") != "") && sharedAvailable(c) {
					choices = append([]string{"setup-shared"}, choices...)
					s.mode = "shared"
				}
			}
		}
		if prompt {
			menu := choiceMenu{bufio.NewReader(os.Stdin), os.Stderr, true}
			choice, err := menu.one("选择本地初始化方式", choices, "setup-"+s.mode)
			if err != nil {
				return err
			}
			s.mode = strings.TrimPrefix(choice, "setup-")
		}
	}
	switch s.mode {
	case "deps":
		if s.skip || s.initDB {
			return invalid("deps 只能安装依赖")
		}
	case "manual":
		if s.initDB && !configured {
			return invalid("请先填写 API 配置，再初始化空库")
		}
	case "docker", "shared":
		if os.Getenv("DDSTARTER_ENV") == "prod" {
			return invalid("本地自动初始化不适用于生产环境")
		}
		if s.mode == "shared" {
			if externalConnections() {
				return conflict("共享模式请先移除外部数据库或环境配置覆盖")
			}
			if !sharedAvailable(c) {
				return invalid("请检查 infra_docker 路径、建库脚本、Redis 配置和项目名长度（最多 32 位）")
			}
			if configured && api {
				data, err := read(".", localAPI)
				if err != nil || !bytes.HasPrefix(data, []byte(sharedMarker)) {
					return conflict("已有 API 配置不属于共享模式，未切换")
				}
			}
			return nil
		}
		if configured && !s.initDB {
			if _, err := localConfigs(c, true); err != nil {
				return conflict("已有连接与 Docker 不一致，请先备份原配置再切换")
			}
		}
		s.infra = s.mode == "docker"
		s.initDB = s.initDB || !configured
	default:
		return invalid("--mode 支持 shared、docker、manual、deps")
	}
	return nil
}

func confirmSetup(changes []string) error {
	menu := choiceMenu{bufio.NewReader(os.Stdin), os.Stderr, true}
	choice, err := menu.one(strings.Join(changes, "\n")+"\n执行以上操作？", []string{"confirm", "cancel"}, "cancel")
	if err != nil {
		return err
	}
	if choice != "confirm" {
		return invalid("已取消操作")
	}
	return nil
}

func infraRoot() string {
	if dir := os.Getenv("DDSTARTER_INFRA_DIR"); dir != "" {
		return dir
	}
	return "../infra_docker"
}
func sharedName(c config) string { return strings.ReplaceAll(c.Project.ID, "-", "_") }

func sharedAvailable(c config) bool {
	return sharedAt(c, infraRoot())
}
func sharedAt(c config, root string) bool {
	script, err := os.Lstat(filepath.Join(root, "mysql/create-db.sh"))
	if err != nil || !script.Mode().IsRegular() || script.Mode().Perm()&0111 == 0 || len(sharedName(c)) > 32 {
		return false
	}
	_, err = os.Stat(filepath.Join(root, "redis/.env"))
	return err == nil
}

// infraValues 仅解析共享服务的字面赋值，不执行 .env 中的命令。
func infraValues(path string) (map[string]string, error) {
	data, err := read(infraRoot(), path)
	if err != nil {
		return nil, err
	}
	values := map[string]string{}
	for _, line := range strings.Split(string(data), "\n") {
		key, value, ok := strings.Cut(line, "=")
		if ok {
			values[key] = value
		}
	}
	return values, nil
}

func sharedRedis() (map[string]string, error) {
	v, err := infraValues("redis/.env")
	if err != nil {
		return nil, err
	}
	if port, e := strconv.ParseUint(v["REDIS_PORT"], 10, 16); e != nil || port == 0 || v["REDIS_PASSWORD"] == "" {
		return nil, invalid("请核对共享 Redis 端口与口令")
	}
	return v, nil
}

// sharedState 区分新项目、已删除的库、空库和可复用库。预览阶段仅查询项目账号可见的表。
type sharedState string

const (
	sharedNew     sharedState = "创建项目库和账号，初始化空库"
	sharedMissing sharedState = "用原账号重建缺失库，初始化空库"
	sharedEmpty   sharedState = "初始化已有空库"
	sharedReady   sharedState = "复用已有表，保留数据和密码"
)

func inspectShared(name string, agent bool, bound []byte) (sharedState, error) {
	v, err := sharedCredentials(name)
	if os.IsNotExist(err) && len(bound) == 0 {
		return sharedNew, nil
	}
	if err != nil {
		return "", err
	}
	if len(bound) > 0 {
		if agent {
			if bytes.Count(bound, []byte("AGENT_DSN=")) != 1 || !bytes.Contains(bound, []byte("AGENT_DSN="+sharedDSN(v)+"\n")) {
				return "", conflict("已有助手连接与共享库不符，未切换")
			}
		} else {
			target := fmt.Sprintf("mysql:\n  host: 127.0.0.1\n  port: %s\n  user: %q\n  password: %q\n  db_name: %q\n", v["MYSQL_PORT"], name, v["MYSQL_PASSWORD"], name)
			if !bytes.Contains(bound, []byte(target)) || bytes.Count(bound, []byte("\nmysql:")) != 1 {
				return "", conflict("已有 API 连接与共享项目凭据不符，未初始化")
			}
		}
	}
	return inspectDatabase(true, agent, name, name, v["MYSQL_PASSWORD"])
}

// inspectDatabase 只认明确的未知库错误，连接和鉴权失败均停止启动。
func inspectDatabase(shared, agent bool, name, user, password string) (sharedState, error) {
	query := func(q string) ([]byte, error) {
		return localMySQL(shared, user, name, password, []byte(q), false)
	}
	tables, err := query("SHOW TABLES;")
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && bytes.Contains(exit.Stderr, []byte("ERROR 1049 (42000): Unknown database '"+name+"'")) {
			return sharedMissing, nil
		}
		return "", conflict("无法查询数据库 " + name + "，请核对服务、项目账号和权限")
	}
	if len(bytes.TrimSpace(tables)) == 0 {
		return sharedEmpty, nil
	}
	check := "SELECT admin_menu_resource.permission FROM admin_user,admin_session,admin_audit,admin_option,admin_menu_resource LIMIT 0;"
	if agent {
		check = agentTableCheck
	}
	if _, err = query(check); err != nil {
		return "", conflict("数据库 " + name + " 非空且核心表校验失败，请核对迁移，未自动修改")
	}
	return sharedReady, nil
}

func sharedDSN(v map[string]string) string {
	return v["MYSQL_USER"] + ":" + v["MYSQL_PASSWORD"] + "@tcp(127.0.0.1:" + v["MYSQL_PORT"] + ")/" + v["MYSQL_DATABASE"] + "?parseTime=true"
}

// sharedConfigs 先确认 Redis 可达，建库后只读取本项目账号并校验目标。
func sharedConfigs(c config, state sharedState) (files, error) {
	redis, err := sharedRedis()
	if err != nil {
		return nil, err
	}
	conn, err := net.DialTimeout("tcp", "127.0.0.1:"+redis["REDIS_PORT"], 2*time.Second)
	if err != nil {
		return nil, invalid("无法连接共享 Redis，请先启动 infra_docker 的 Redis 服务")
	}
	conn.Close()
	v, err := sharedDB(sharedName(c), state)
	if err != nil {
		return nil, err
	}
	if apiConfigured() {
		return nil, nil
	}
	v["REDIS_LOCAL_PORT"] = redis["REDIS_PORT"]
	v["REDIS_PASSWORD"] = ""
	v["DDSTARTER_MIDDLEWARE_JWT_KEY"] = rand.Text() + rand.Text()
	pending, err := renderAPI(c, files{}, v, true)
	if err != nil {
		return nil, err
	}
	pending[localAPI] = append([]byte(sharedMarker), pending[localAPI]...)
	return pending, nil
}

// sharedDB 只对新项目或已确认缺库的项目执行建库脚本。
func sharedDB(name string, state sharedState) (map[string]string, error) {
	if state == sharedNew || state == sharedMissing {
		script := exec.Command(filepath.Join(infraRoot(), "mysql/create-db.sh"), name)
		if state == sharedMissing {
			script.Args = append(script.Args, "--restore")
		}
		for _, kv := range os.Environ() {
			key, _, _ := strings.Cut(kv, "=")
			if !strings.HasPrefix(key, "LANGFUSE_") && !strings.HasPrefix(key, "DDSTARTER_") && !strings.EqualFold(key, "DEEPSEEK_API_KEY") {
				script.Env = append(script.Env, kv)
			}
		}
		if err := script.Run(); err != nil {
			return nil, fmt.Errorf("共享库 %s 创建或验证失败，请检查 infra_docker 服务和同名账号", name)
		}
	}
	return sharedCredentials(name)
}

func sharedCredentials(name string) (map[string]string, error) {
	v, err := infraValues("mysql/projects/" + name + ".env")
	if err != nil {
		return nil, err
	}
	port, e := strconv.ParseUint(v["MYSQL_PORT"], 10, 16)
	if e != nil || port == 0 || v["MYSQL_HOST"] != "127.0.0.1" || v["MYSQL_DATABASE"] != name || v["MYSQL_USER"] != name || v["MYSQL_PASSWORD"] == "" {
		return nil, conflict("共享项目凭据与目标库不符")
	}
	v["MYSQL_LOCAL_PORT"] = v["MYSQL_PORT"]
	return v, nil
}

// injectSharedRedis 共享口令仅供本机 API 进程，不落到生成项目或前端环境。
func injectSharedRedis(p *exec.Cmd) error {
	data, err := read(".", localAPI)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !bytes.HasPrefix(data, []byte(sharedMarker)) || os.Getenv("DDSTARTER_REDIS_PASSWORD") != "" {
		return nil
	}
	v, err := sharedRedis()
	if err != nil {
		return err
	}
	p.Env = append(p.Environ(), "DDSTARTER_REDIS_ADDR=127.0.0.1", "DDSTARTER_REDIS_PORT="+v["REDIS_PORT"], "DDSTARTER_REDIS_PASSWORD="+v["REDIS_PASSWORD"])
	return nil
}

// checkConnections 复用项目自己的配置加载和数据库驱动，仅做连接验证。临时源码不含凭据。
func checkConnections(c config) error {
	dir, err := os.MkdirTemp("api_go", ".ddstarter-check-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	source := fmt.Sprintf(`package main
import (
 "context"
 "os"
 "time"
 %q
 %q
)
func main(){
 if config.LoadConfig("")!=nil || config.App.Validate(false)!=nil {os.Exit(2)}
 if _,err:=cli.NewDbClient(config.App.CfMysql);err!=nil{os.Exit(3)}
 ctx,cancel:=context.WithTimeout(context.Background(),5*time.Second)
 defer cancel()
 if cli.NewRedisClient(config.App.Redis).Ping(ctx).Err()!=nil {os.Exit(4)}
}
`, c.Project.Module+"/api_go/config", c.Project.Module+"/api_go/internal/cli")
	if err = os.WriteFile(filepath.Join(dir, "main.go"), []byte(source), 0600); err != nil {
		return err
	}
	cmd := exec.Command("go", "run", "-mod=readonly", filepath.Base(dir)+"/main.go")
	cmd.Dir = "api_go"
	cmd.Env = localProcessEnv()
	if err = injectSharedRedis(cmd); err != nil {
		return err
	}
	if err = cmd.Run(); err != nil {
		return fmt.Errorf("API 连接检查失败，请核对 Go 依赖、MySQL 和 Redis 配置：%w", err)
	}
	return nil
}

// switchServices 只切换本机连接。原库和部署凭据不动，失败时保留新文件并恢复旧配置。
func (s setupOptions) switchServices(c config, o options, r *result) error {
	if !has(c, "api") || o.targets != "" || externalConnections() || s.infra || s.initDB || (s.mode != "manual" && s.mode != "shared" && s.mode != "docker") {
		return invalid("--reconfigure 仅支持完整本地项目，请指定 --mode shared、docker 或 manual 并清除外部连接覆盖")
	}
	if _, err := read(".", localAPI); err != nil {
		return invalid("需要已有 api_go/config/config.yml，首次配置请直接运行 setup")
	}
	if _, err := os.Lstat("api_go/config.yml"); !os.IsNotExist(err) {
		return conflict("存在备用 API 配置，请手动核对")
	}
	r.Changes = append(r.Changes, "备份 API 连接、管理员初始密码和助手配置，切换至 "+s.mode+"，自动模式仅初始化新空库，不迁移数据")
	if o.dry {
		r.Status = "preview"
		return nil
	}
	if !o.yes {
		if !o.interactive() {
			return invalid("请传 --yes 确认切换")
		}
		if err := confirmSetup(r.Changes); err != nil {
			return err
		}
	}
	backup, err := os.MkdirTemp(".", ".env.backup-")
	if err != nil {
		return err
	}
	paths := []string{localAPI, adminFile, ".env.agent"}
	var moved []string
	for _, path := range paths {
		if _, e := read(".", path); os.IsNotExist(e) {
			continue
		} else if e != nil {
			err = e
			break
		}
		if err = os.Rename(path, filepath.Join(backup, filepath.Base(path))); err != nil {
			break
		}
		moved = append(moved, path)
	}
	if err == nil {
		o.yes = true
		s.reconfigure = false
		err = s.execute(c, o, r)
		if err == nil {
			r.Message += "\n原连接备份 " + backup
			return nil
		}
		for _, path := range paths {
			if e := os.Rename(path, filepath.Join(backup, "new-"+filepath.Base(path))); e != nil && !os.IsNotExist(e) {
				err = errors.Join(err, e)
			}
		}
	}
	for _, path := range moved {
		err = errors.Join(err, os.Rename(filepath.Join(backup, filepath.Base(path)), path))
	}
	return fmt.Errorf("切换失败，请核对原配置和备份 %s：%w", backup, err)
}
