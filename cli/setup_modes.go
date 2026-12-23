package main

import (
	"bufio"
	"bytes"
	"crypto/rand"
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

// selectMode 只为首次生成的本地配置自动建表。已有连接和手动模式必须显式授权。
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
	if !api {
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
			if configured {
				data, err := read(".", localAPI)
				if err != nil || !bytes.HasPrefix(data, []byte(sharedMarker)) || s.initDB {
					return conflict("已有 API 配置，请核对后单独使用 --init-db")
				}
				s.mode = "deps"
				return nil
			}
			if !sharedAvailable(c) {
				return invalid("请检查 infra_docker 路径、建库脚本、Redis 配置和项目名长度（最多 32 位）")
			}
			if _, err := os.Lstat(filepath.Join(infraRoot(), sharedFile(c))); !os.IsNotExist(err) && !s.initDB {
				return conflict("共享库凭据已存在，请核对项目归属，手动配置连接或显式指定 --init-db")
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
func sharedFile(c config) string { return "mysql/projects/" + sharedName(c) + ".env" }
func sharedAvailable(c config) bool {
	script, err := os.Lstat(filepath.Join(infraRoot(), "mysql/create-db.sh"))
	if err != nil || !script.Mode().IsRegular() || script.Mode().Perm()&0111 == 0 || len(sharedName(c)) > 32 {
		return false
	}
	_, err = sharedRedis()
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

// sharedConfigs 先确认 Redis 可达，建库后只读取本项目账号并校验目标。
func sharedConfigs(c config) (files, error) {
	redis, err := sharedRedis()
	if err != nil {
		return nil, err
	}
	conn, err := net.DialTimeout("tcp", "127.0.0.1:"+redis["REDIS_PORT"], 2*time.Second)
	if err != nil {
		return nil, invalid("无法连接共享 Redis，请先启动 infra_docker 的 Redis 服务")
	}
	conn.Close()
	name := sharedName(c)
	script := exec.Command(filepath.Join(infraRoot(), "mysql/create-db.sh"), name)
	for _, kv := range os.Environ() {
		key, _, _ := strings.Cut(kv, "=")
		if !strings.HasPrefix(key, "LANGFUSE_") && !strings.HasPrefix(key, "DDSTARTER_") && !strings.EqualFold(key, "DEEPSEEK_API_KEY") {
			script.Env = append(script.Env, kv)
		}
	}
	if err = script.Run(); err != nil {
		return nil, fmt.Errorf("共享库 %s 创建或验证失败，请检查 infra_docker 服务和同名账号", name)
	}
	v, err := infraValues(sharedFile(c))
	if err != nil {
		return nil, err
	}
	port, e := strconv.ParseUint(v["MYSQL_PORT"], 10, 16)
	if e != nil || port == 0 || v["MYSQL_HOST"] != "127.0.0.1" || v["MYSQL_DATABASE"] != name || v["MYSQL_USER"] != name || v["MYSQL_PASSWORD"] == "" {
		return nil, conflict("共享项目凭据与目标库不符")
	}
	v["MYSQL_LOCAL_PORT"] = v["MYSQL_PORT"]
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
