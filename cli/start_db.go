package main

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"time"
)

// checkStartDatabases 只接管由 setup 绑定的本地连接。先查完所选库，再一次性确认。
func checkStartDatabases(c config, o options, r *result, api, agent bool) error {
	if externalConnections() || (!api && !agent) {
		return nil
	}
	if !apiConfigured() {
		if !api {
			return nil
		}
		const hint = "请先运行 ddstarter setup 配置 MySQL 和 Redis"
		if !o.dry {
			return invalid(hint)
		}
		r.Changes = append(r.Changes, hint)
		return nil
	}
	data, err := read(".", localAPI)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	shared := bytes.HasPrefix(data, []byte(sharedMarker))
	var user, password, agentPassword string
	if !shared {
		if _, err := os.Lstat(localEnv); err != nil {
			return nil
		}
		values := map[string]string{}
		if _, err := dockerConfigs(c, true, values); err != nil {
			return nil
		}
		user, password = values["MYSQL_USER"], values["MYSQL_PASSWORD"]
		r.Changes = append(r.Changes, "启动已有 Docker 服务 mysql redis")
		if o.dry {
			r.Changes = append(r.Changes, "恢复 Docker 后检查所选数据库，缺库或空库须确认初始化")
			return nil
		}
		if err := resumeDocker(user, password); err != nil {
			return err
		}
	}
	var plan, targets []string
	var apiState, agentState sharedState
	add := func(target, name string, state sharedState) {
		if o.dry {
			r.Changes = append(r.Changes, name+" · "+string(state))
		}
		if state != sharedReady {
			targets = append(targets, target)
			plan = append(plan, name+" · "+string(state))
		}
	}
	if api {
		name := c.Project.ID
		if shared {
			name = sharedName(c)
			apiState, err = inspectShared(name, false, data)
		} else {
			apiState, err = inspectDatabase(false, false, name, user, password)
		}
		if err != nil {
			return err
		}
		add("api", name, apiState)
	}
	if agent {
		bound, e := read(".", ".env.agent")
		if e != nil && !os.IsNotExist(e) {
			return e
		}
		name := sharedName(c) + "_agent"
		if shared {
			if e == nil && !bytes.Contains(bound, []byte("AGENT_DSN=")) {
				return invalid("助手连接缺少 AGENT_DSN，请核对 .env.agent")
			}
			agentState, err = inspectShared(name, true, bound)
			if agentState == sharedReady && e != nil && err == nil {
				plan = append(plan, "恢复现有助手库连接 "+name)
				targets = append(targets, "agent")
			}
		} else if e == nil {
			v, e := localAgentEnv(c, true)
			if e != nil {
				return e
			}
			name = "assistant"
			var ok bool
			agentPassword, ok = strings.CutPrefix(v["AGENT_DSN"], "assistant:")
			if ok {
				agentPassword, ok = strings.CutSuffix(agentPassword, "@tcp(127.0.0.1:"+v["MYSQL_LOCAL_PORT"]+")/assistant?parseTime=true")
			}
			if ok && !strings.ContainsAny(agentPassword, "\r\n@") {
				agentState, err = inspectDatabase(false, true, name, name, agentPassword)
			}
		}
		if err != nil {
			return err
		}
		if agentState != "" {
			add("agent", name, agentState)
		}
	}
	if len(plan) == 0 {
		return nil
	}
	var setup setupOptions
	setup.skip = true
	if (apiState == sharedMissing || apiState == sharedEmpty) && os.Getenv("DDSTARTER_ADMIN_PASSWORD") == "" {
		if b, e := read(".", adminFile); e == nil {
			value, ok := strings.CutPrefix(strings.TrimSuffix(string(b), "\n"), "DDSTARTER_ADMIN_PASSWORD=")
			if !ok || len(value) < 1 || len(value) > 72 || strings.ContainsAny(value, "\r\n") {
				return conflict("请核对 .env.admin 初始密码格式")
			}
			setup.initialAdminPassword = value
			plan = append(plan, "使用已有 .env.admin 中的初始密码创建 admin")
		} else if !os.IsNotExist(e) {
			return e
		}
	}
	if o.dry {
		r.Changes = append(r.Changes, "启动前需确认，取消后不写库")
		return nil
	}
	if !o.interactive() {
		return invalid(strings.Join(plan, "；") + "。请在交互终端运行 ddstarter start 确认，未写库")
	}
	if err := confirmSetup(append(plan, "初始化不会恢复已删除的数据，取消将停止启动。")); err != nil {
		return err
	}
	var details result
	if shared {
		setup.mode = "shared"
		err = setup.execute(c, options{yes: true, targets: strings.Join(targets, ",")}, &details)
	} else {
		err = setup.initDockerStart(c, apiState, agentState, user, password, agentPassword, &details)
	}
	if details.initialPassword != "" {
		details.showInitialPassword()
	}
	if err != nil {
		return err
	}
	if details.Message != "" {
		fmt.Fprintln(os.Stderr, details.Message)
	}
	return nil
}

// initDockerStart 使用项目原账号的库级授权，只在明确缺库时创建同名库。
func (setup setupOptions) initDockerStart(c config, api, agent sharedState, user, password, agentPassword string, r *result) error {
	create := func(name, user, pw string) error {
		sql := "CREATE DATABASE `" + name + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;"
		if _, err := localMySQL(false, user, "", pw, []byte(sql), false); err != nil {
			return conflict("无法用原账号创建 " + name + "，请核对权限和库状态")
		}
		return nil
	}
	if api == sharedMissing {
		if err := create(c.Project.ID, user, password); err != nil {
			return err
		}
	}
	if api == sharedMissing || api == sharedEmpty {
		setup.initDB = true
		if err := setup.execute(c, options{targets: "api", yes: true}, r); err != nil {
			return err
		}
	}
	if agent == sharedMissing {
		if err := create("assistant", "assistant", agentPassword); err != nil {
			return err
		}
	}
	if agent == sharedMissing || agent == sharedEmpty {
		schema, err := read(".", "agent_go/scripts/init.sql")
		if err != nil {
			return err
		}
		return initializeAgentTables(false, "assistant", "assistant", agentPassword, schema, true)
	}
	return nil
}

// MySQL 健康检查依赖业务库，删库后不能等待它变为健康。用原账号先验证服务可连接。
func resumeDocker(user, password string) error {
	prefix := "docker compose --env-file .env -f compose.dev.yml start "
	for _, args := range []string{"mysql", "--wait redis"} {
		if err := runSetup(".", task{"infra", "deploy", strings.Fields(prefix + args)}, true, ""); err != nil {
			return err
		}
	}
	deadline := time.Now().Add(30 * time.Second)
	for {
		if _, err := localMySQL(false, user, "", password, []byte("SELECT 1;"), false); err == nil {
			return nil
		}
		if time.Now().After(deadline) {
			return invalid("MySQL 未就绪，请核对容器状态和项目账号")
		}
		time.Sleep(time.Second)
	}
}
