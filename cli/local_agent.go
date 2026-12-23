package main

import (
	"bytes"
	"crypto/rand"
	"fmt"
	"os"
	"os/exec"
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
			case "AGENT_DB_LOCAL_PORT", "AGENT_DB_PASSWORD", "AGENT_DB_ROOT_PASSWORD", "DDSTARTER_AGENT_KEY":
				if v != "" {
					values[k] = v
				}
			}
		}
	}
	if key := os.Getenv("DDSTARTER_AGENT_KEY"); key != "" {
		values["DDSTARTER_AGENT_KEY"] = key
	}
	var extra strings.Builder
	keys := []string{"DDSTARTER_AGENT_KEY"}
	if os.Getenv("AGENT_DSN") == "" {
		keys = append(keys, "AGENT_DB_PASSWORD", "AGENT_DB_ROOT_PASSWORD")
	}
	for _, k := range keys {
		if values[k] == "" {
			values[k] = rand.Text() + rand.Text()
			fmt.Fprintf(&extra, "%s=%s\n", k, values[k])
		}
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
	if !dry && extra.Len() > 0 {
		if err := privateFile(".env.agent", []byte(extra.String())); err != nil {
			return nil, err
		}
	}
	return values, nil
}

// agentDatabase 仅操作项目的独立 agent-db。非空库只检查表，禁止重复导入或清库。
func agentDatabase(c config, v map[string]string) error {
	schema, err := read(".", "agent_go/scripts/init.sql")
	if err != nil {
		return err
	}
	compose := func(args ...string) *exec.Cmd {
		cmd := exec.Command("docker", append([]string{"compose", "--project-name", c.Project.ID, "--env-file", os.DevNull, "-f", "compose.agent-db.yml"}, args...)...)
		cmd.Dir = "deploy"
		cmd.Env = slices.DeleteFunc(localProcessEnv(), func(kv string) bool {
			return strings.HasPrefix(kv, "COMPOSE_") || strings.HasPrefix(kv, "MYSQL_")
		})
		for _, key := range []string{"AGENT_DB_PASSWORD", "AGENT_DB_ROOT_PASSWORD", "AGENT_DB_LOCAL_PORT"} {
			cmd.Env = append(cmd.Env, key+"="+v[key])
		}
		return cmd
	}
	up := compose("up", "-d", "--no-recreate", "--wait", "--wait-timeout", "120", "agent-db")
	up.Stderr = os.Stderr
	if err = up.Run(); err != nil {
		return fmt.Errorf("启动独立 agent-db 失败，请检查 Docker 和助手库端口: %w", err)
	}
	mysql := func(input []byte) ([]byte, error) {
		cmd := compose("exec", "-T", "agent-db", "sh", "-c", `MYSQL_PWD="$MYSQL_PASSWORD" exec mysql -h127.0.0.1 -uassistant -N -B assistant`)
		cmd.Stdin = bytes.NewReader(input)
		return cmd.Output()
	}
	tables, err := mysql([]byte("SHOW TABLES;"))
	if err != nil {
		return fmt.Errorf("无法读取助手库，请核对 agent-db 账号配置")
	}
	if len(bytes.TrimSpace(tables)) == 0 {
		if _, err = mysql(schema); err != nil {
			return fmt.Errorf("助手建表失败，请检查 agent_go/scripts/init.sql 和已创建的表，未清库")
		}
	}
	if _, err = mysql([]byte("SELECT 1 FROM sessions,events,app_states,user_states,conversations,runs,run_events,agent_files LIMIT 0;")); err != nil {
		return conflict("独立助手库表不完整，请核对 agent_go/scripts/init.sql，未自动迁移")
	}
	return nil
}

// prepareAgent 仅自动初始化项目专属的开发容器，不向用户指定的 DSN 写入建表语句。
func prepareAgent(c config, dry bool, r *result) (localAgent, error) {
	var env localAgent
	if os.Getenv("DDSTARTER_ENV") == "prod" || os.Getenv("DDSTARTER_ENV_DIR") != "" {
		return env, invalid("本地助手不使用生产配置，请使用 ddstarter dev 并显式配置服务")
	}
	dsn := os.Getenv("AGENT_DSN")
	if dsn == "" && c.Deploy == "none" && modelKey() != "" {
		return env, invalid("无 Docker 配置，请先准备助手库并设置 AGENT_DSN")
	}
	v, err := localAgentEnv(c, dry)
	if err != nil {
		return env, err
	}
	key := v["DDSTARTER_AGENT_KEY"]
	if dsn == "" && c.Deploy != "none" {
		r.Changes = append(r.Changes, "agent-db · 启动独立 MySQL，仅空库执行 agent_go/scripts/init.sql")
		if !dry {
			if err = agentDatabase(c, v); err != nil {
				return env, err
			}
		}
		dsn = "assistant:" + v["AGENT_DB_PASSWORD"] + "@tcp(127.0.0.1:" + v["AGENT_DB_LOCAL_PORT"] + ")/assistant?parseTime=true"
	}
	model := modelKey()
	if model == "" {
		env.api = []string{"DDSTARTER_AGENT_SETUP=1"}
		r.Changes = append(r.Changes, "缺少 DEEPSEEK_API_KEY，跳过助手进程，超级管理员可查看配置说明")
		return env, nil
	}
	common := []string{"DDSTARTER_AGENT_PROJECT=" + c.Project.ID, "DDSTARTER_AGENT_KEY=" + key}
	env.api = append(common, "DDSTARTER_AGENT_URL=http://127.0.0.1:9081")
	api := os.Getenv("AGENT_API")
	if api == "" {
		api = "http://127.0.0.1:8080"
		if addr := os.Getenv("DDSTARTER_SERVER_ADDR"); strings.HasPrefix(addr, "127.0.0.1:") {
			api = "http://" + addr
		}
	}
	env.engine = append(common, "AGENT_API="+api, "AGENT_DSN="+dsn, "DEEPSEEK_API_KEY="+model, "AGENT_LISTEN=127.0.0.1:9081")
	for _, name := range []string{"LANGFUSE_BASE_URL", "LANGFUSE_PUBLIC_KEY", "LANGFUSE_SECRET_KEY"} {
		if v := os.Getenv(name); v != "" {
			env.engine = append(env.engine, name+"="+v)
		}
	}
	return env, nil
}

// localProcessEnv 屏蔽启动者的助手凭据，避免传入前端构建和其他进程。
func localProcessEnv() []string {
	return slices.DeleteFunc(os.Environ(), func(kv string) bool {
		k, _, _ := strings.Cut(kv, "=")
		return strings.HasPrefix(k, "LANGFUSE_") || strings.EqualFold(k, "DEEPSEEK_API_KEY") || strings.HasPrefix(k, "AGENT_DB_") || k == "AGENT_DSN" || k == "DDSTARTER_AGENT_KEY" || k == "DDSTARTER_AGENT_SETUP" || k == "DDSTARTER_AGENT_URL" || k == "DDSTARTER_ADMIN_PASSWORD"
	})
}
