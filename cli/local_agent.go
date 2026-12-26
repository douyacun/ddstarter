package main

import (
	"bytes"
	"crypto/rand"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// localAgent 只向 API 和助手分别传递所需的配置，模型口令只交给助手。
type localAgent struct {
	api    []string
	engine []string
}

func modelKey() string {
	for _, name := range []string{"DEEPSEEK_API_KEY", "deepseek_api_key"} {
		if v := strings.TrimSpace(os.Getenv(name)); v != "" {
			return v
		}
	}
	return ""
}

// localAgentEnv 为未生成部署配置或后补助手的项目单独保存随机值，绝不覆盖已有配置。
func localAgentEnv(c config, dry bool) (map[string]string, error) {
	values := map[string]string{}
	for _, path := range []string{localEnv, ".env.agent"} {
		data, err := read(".", path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, line := range strings.Split(string(data), "\n") {
			k, v, ok := strings.Cut(line, "=")
			if !ok {
				continue
			}
			switch k {
			case "COMPOSE_PROJECT_NAME":
				if v != c.Project.ID {
					return nil, conflict("助手服务项目名与当前项目不一致")
				}
			case "AGENT_DSN":
				// deploy/.env 中的地址供容器解析，宿主机只读取本地助手配置。
				if path == ".env.agent" {
					values[k] = v
				}
			case "AGENT_DB_LOCAL_PORT", "AGENT_DB_PASSWORD", "AGENT_DB_ROOT_PASSWORD", "DDSTARTER_AGENT_KEY", "MYSQL_LOCAL_PORT":
				if v != "" {
					values[k] = v
				}
			}
		}
	}
	if key := os.Getenv("DDSTARTER_AGENT_KEY"); key != "" {
		values["DDSTARTER_AGENT_KEY"] = key
	}
	generateKey := values["DDSTARTER_AGENT_KEY"] == ""
	if generateKey {
		values["DDSTARTER_AGENT_KEY"] = rand.Text() + rand.Text()
	}
	if values["AGENT_DB_LOCAL_PORT"] == "" {
		values["AGENT_DB_LOCAL_PORT"] = "13307"
	}
	if port, err := strconv.ParseUint(values["AGENT_DB_LOCAL_PORT"], 10, 16); err != nil || port == 0 {
		return nil, invalid("请检查 AGENT_DB_LOCAL_PORT")
	}
	if len(values["DDSTARTER_AGENT_KEY"]) < 32 {
		return nil, invalid("DDSTARTER_AGENT_KEY 至少需要 32 字节")
	}
	if !dry && generateKey {
		if err := privateFile(".env.agent", []byte("DDSTARTER_AGENT_KEY="+values["DDSTARTER_AGENT_KEY"]+"\n")); err != nil {
			return nil, err
		}
	}
	return values, nil
}

// localMySQL 共享实例仅使用项目账号，口令经标准输入传入。
func localMySQL(shared bool, user, db, password string, sql []byte, root bool) ([]byte, error) {
	dir := "deploy"
	args := []string{"compose", "--env-file", ".env", "-f", "compose.dev.yml"}
	if shared {
		dir = filepath.Join(infraRoot(), "mysql")
		args = []string{"compose", "--project-name", "infra-mysql", "--env-file", ".env", "-f", "docker-compose.yml"}
	}

	command := []string{"sh", "-c", `IFS= read -r MYSQL_PWD; export MYSQL_PWD; exec mysql -h127.0.0.1 -u"$1" -N -B "$2"`, "sh", user, db}
	if db == "" {
		command = []string{"sh", "-c", `IFS= read -r MYSQL_PWD; export MYSQL_PWD; exec mysql -h127.0.0.1 -u"$1" -N -B`, "sh", user}
	}
	input := append([]byte(password+"\n"), sql...)
	if root && !shared {
		// 仅对当前项目独立容器执行，账号已存在时停止，不重置或扩大权限。
		command = []string{"sh", "-c", `MYSQL_PWD="$MYSQL_ROOT_PASSWORD" exec mysql --protocol=socket -uroot`}
		input = sql
	}
	cmd := exec.Command("docker", append(append(args, "exec", "-T", "mysql"), command...)...)
	cmd.Dir = dir
	cmd.Env = slices.DeleteFunc(localProcessEnv(), func(kv string) bool { return strings.HasPrefix(kv, "COMPOSE_") || strings.HasPrefix(kv, "MYSQL_") })
	cmd.Stdin = bytes.NewReader(input)
	return cmd.Output()
}

const agentTableCheck = "SELECT 1 FROM sessions,events,app_states,user_states,conversations,runs,run_events,agent_files LIMIT 0;"

// setupAgentDB 只在显式初始化时执行。共享实例只使用建库脚本分配的普通账号。
func setupAgentDB(c config, state sharedState) error {
	shared := state != ""
	schema, err := read(".", "agent_go/scripts/init.sql")
	if err != nil {
		return err
	}
	v, err := localAgentEnv(c, true)
	if err != nil {
		return err
	}
	bound := v["AGENT_DSN"] != ""
	if bound && (!shared || state == sharedReady) {
		return nil
	}
	if _, err := os.Lstat(".env.agent"); !bound && !os.IsNotExist(err) {
		return conflict("已有 .env.agent，请核对原助手库，未切换")
	}
	user, db, port, password := "assistant", "assistant", v["MYSQL_LOCAL_PORT"], rand.Text()+rand.Text()

	if shared {
		db = sharedName(c) + "_agent"
		info, err := sharedDB(db, state)
		if err != nil {
			return err
		}
		if bound && v["AGENT_DSN"] != sharedDSN(info) {
			return conflict("助手连接已变化，未初始化")
		}
		user, port, password = db, info["MYSQL_PORT"], info["MYSQL_PASSWORD"]
	}
	if !shared {
		sql := "CREATE DATABASE assistant; CREATE USER 'assistant'@'%' IDENTIFIED BY '" + password + "'; GRANT ALL ON assistant.* TO 'assistant'@'%';"
		if _, err := localMySQL(false, user, db, password, []byte(sql), true); err != nil {
			return conflict("创建助手库失败，请检查项目 MySQL 和同名库或账号")
		}
	}
	dsn := user + ":" + password + "@tcp(127.0.0.1:" + port + ")/" + db + "?parseTime=true"
	secret := "AGENT_DSN=" + dsn + "\n"
	key := v["DDSTARTER_AGENT_KEY"]
	if os.Getenv("DDSTARTER_AGENT_KEY") != "" {
		key = rand.Text() + rand.Text()
	}
	secret += "DDSTARTER_AGENT_KEY=" + key + "\n"
	if !shared {
		if err := privateFile(".env.agent", []byte(secret)); err != nil {
			return err
		}
	}
	if err := initializeAgentTables(shared, user, db, password, schema, state != sharedReady); err != nil {
		return err
	}
	if shared && !bound {
		return privateFile(".env.agent", []byte(secret))
	}
	return nil
}

// initializeAgentTables 写入前再次检查空库，已有表只做验证。
func initializeAgentTables(shared bool, user, db, password string, schema []byte, initEmpty bool) error {
	mysql := func(input []byte) ([]byte, error) { return localMySQL(shared, user, db, password, input, false) }
	tables, err := mysql([]byte("SHOW TABLES;"))
	if err != nil {
		return fmt.Errorf("无法读取助手库，请核对项目助手账号配置")
	}
	if initEmpty && len(bytes.TrimSpace(tables)) == 0 {
		if _, err = mysql(schema); err != nil {
			return fmt.Errorf("助手建表失败，请检查 agent_go/scripts/init.sql 和已创建的表，未清库")
		}
	}
	if _, err = mysql([]byte(agentTableCheck)); err != nil {
		return conflict("独立助手库表不完整，请核对 agent_go/scripts/init.sql，未自动迁移")
	}
	return nil
}

// startAgent 旧项目仍使用原独立库。启动阶段不创建容器、账号或表。
func startAgent(c config, dry bool, r *result, ports startPorts) (localAgent, error) {
	var env localAgent
	if os.Getenv("DDSTARTER_ENV") == "prod" || os.Getenv("DDSTARTER_ENV_DIR") != "" {
		return env, invalid("本地助手不使用生产配置")
	}
	v, err := localAgentEnv(c, dry || modelKey() == "" || os.Getenv("AGENT_DSN") == "")
	if err != nil {
		return env, err
	}
	key := v["DDSTARTER_AGENT_KEY"]
	dsn := os.Getenv("AGENT_DSN")
	if dsn == "" {
		dsn = v["AGENT_DSN"]
	}
	if dsn == "" && modelKey() != "" {
		if c.Deploy != "none" && v["AGENT_DB_PASSWORD"] != "" {
			r.Changes = append(r.Changes, "恢复原有 agent-db")
			if !dry {
				cmd := exec.Command("docker", "compose", "--project-name", c.Project.ID, "--env-file", os.DevNull, "-f", "compose.agent-db.yml", "start", "--wait", "agent-db")
				cmd.Dir = "deploy"
				cmd.Env = slices.DeleteFunc(localProcessEnv(), func(kv string) bool { return strings.HasPrefix(kv, "COMPOSE_") || strings.HasPrefix(kv, "MYSQL_") })
				for _, k := range []string{"AGENT_DB_PASSWORD", "AGENT_DB_ROOT_PASSWORD", "AGENT_DB_LOCAL_PORT"} {
					cmd.Env = append(cmd.Env, k+"="+v[k])
				}
				if err := cmd.Run(); err != nil {
					return env, invalid("无法恢复原助手库，请运行 ddstarter setup 或配置 AGENT_DSN")
				}
			}
			dsn = "assistant:" + v["AGENT_DB_PASSWORD"] + "@tcp(127.0.0.1:" + v["AGENT_DB_LOCAL_PORT"] + ")/assistant?parseTime=true"
		} else if !dry {
			return env, invalid("请运行 ddstarter setup 配置助手库，或提供 AGENT_DSN")
		}
	}
	model := modelKey()
	if model == "" {
		env.api = []string{"DDSTARTER_AGENT_SETUP=1"}
		r.Changes = append(r.Changes, "缺少 DEEPSEEK_API_KEY，跳过助手进程，超级管理员可查看配置说明")
		return env, nil
	}
	common := []string{"DDSTARTER_AGENT_PROJECT=" + c.Project.ID, "DDSTARTER_AGENT_KEY=" + key}
	addr := "127.0.0.1:" + ports["agent"]
	env.api = append(common, "DDSTARTER_AGENT_URL=http://"+addr)
	api := ports.url("api")
	if api == "" {
		api = os.Getenv("AGENT_API")
	}
	if api == "" {
		api = "http://127.0.0.1:8080"
		if addr := os.Getenv("DDSTARTER_SERVER_ADDR"); strings.HasPrefix(addr, "127.0.0.1:") {
			api = "http://" + addr
		}
	}
	env.engine = append(common, "AGENT_API="+api, "AGENT_DSN="+dsn, "DEEPSEEK_API_KEY="+model, "AGENT_LISTEN="+addr)
	trace, err := localTraceEnv()
	if err != nil {
		return env, err
	}
	env.engine = append(env.engine, trace...)
	return env, nil
}

// localProcessEnv 屏蔽启动者的助手凭据，避免传入前端构建和其他进程。
func localProcessEnv() []string {
	return slices.DeleteFunc(os.Environ(), func(kv string) bool {
		k, _, _ := strings.Cut(kv, "=")
		return strings.HasPrefix(k, "LANGFUSE_") || strings.EqualFold(k, "DEEPSEEK_API_KEY") || strings.HasPrefix(k, "AGENT_DB_") || k == "AGENT_DSN" || k == "DDSTARTER_AGENT_KEY" || k == "DDSTARTER_AGENT_SETUP" || k == "DDSTARTER_AGENT_URL" || k == "DDSTARTER_ADMIN_PASSWORD"
	})
}
