package main

import (
	"net/url"
	"os"
	"strconv"
	"strings"
)

const captureFlag = "LANGFUSE_TRACE_CAPTURE_INPUT"

// 只对本机回环地址默认开启正文。远程收集器必须显式选择。
func traceCapture(base, value string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "true":
		return "true", nil
	case "false":
		return "false", nil
	case "":
		u, err := url.Parse(base)
		return strconv.FormatBool(err == nil && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1")), nil
	default:
		return "", invalid(captureFlag + " 仅支持 true 或 false")
	}
}

const traceFile = ".env.langfuse"

var traceKeys = []string{"LANGFUSE_BASE_URL", "LANGFUSE_PUBLIC_KEY", "LANGFUSE_SECRET_KEY"}

// planLangfuse 在服务向导中单独选择追踪，避免切换数据库时连带更换追踪项目。
func planLangfuse(c config, mode string, menu choiceMenu, prompt bool, creating bool) ([]byte, error) {
	if !agentSource(c) {
		if mode != "" {
			return nil, invalid("--langfuse 需要 agent 源码")
		}
		return nil, nil
	}
	if !creating {
		if _, err := os.Lstat(traceFile); !os.IsNotExist(err) {
			if mode != "" {
				return nil, conflict("已有 .env.langfuse，请直接编辑，未覆盖")
			}
			return nil, nil
		}
	}
	if mode == "" && prompt {
		choices := []string{"trace-off", "trace-manual"}
		if os.Getenv(traceKeys[0]) != "" && os.Getenv(traceKeys[1]) != "" && os.Getenv(traceKeys[2]) != "" {
			choices = append([]string{"trace-env"}, choices...)
		}
		choice, err := menu.one("本地 Langfuse 追踪（回环地址默认采集提示词、回复和工具内容）", choices, choices[0])
		if err != nil {
			return nil, err
		}
		mode = strings.TrimPrefix(choice, "trace-")
	}
	if mode == "" {
		return nil, nil
	}
	if mode != "env" && mode != "manual" && mode != "off" {
		return nil, invalid("--langfuse 支持 env、manual、off")
	}
	var data strings.Builder
	for _, k := range traceKeys {
		v := ""
		if mode == "env" {
			v = os.Getenv(k)
			if strings.TrimSpace(v) == "" || strings.ContainsAny(v, "\r\n") {
				return nil, invalid("请检查终端环境变量 " + k)
			}
		}
		data.WriteString(k + "=" + v + "\n")
	}
	if mode == "env" {
		flag, err := traceCapture(os.Getenv(traceKeys[0]), os.Getenv(captureFlag))
		if err != nil {
			return nil, err
		}
		data.WriteString(captureFlag + "=" + flag + "\n")
	} else if mode == "manual" {
		data.WriteString(captureFlag + "=\n")
	}
	return []byte(data.String()), nil
}

// 项目文件整体优先，空值关闭追踪，不混用终端和项目的密钥。
func localTraceEnv() ([]string, error) {
	data, err := read(".", traceFile)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	values := map[string]string{}
	if err == nil {
		for _, line := range strings.Split(string(data), "\n") {
			k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
			if ok {
				values[k] = strings.TrimSpace(v)
			}
		}
	}
	var env []string
	for _, k := range traceKeys {
		v := values[k]
		if err != nil {
			v = os.Getenv(k)
		}
		if v != "" {
			env = append(env, k+"="+v)
		}
	}
	if len(env) != 0 && len(env) != len(traceKeys) {
		return nil, invalid("Langfuse 配置不完整，请同时设置 LANGFUSE_BASE_URL、LANGFUSE_PUBLIC_KEY、LANGFUSE_SECRET_KEY 或全部留空")
	}
	if len(env) > 0 {
		value := values[captureFlag]
		if err != nil {
			value = os.Getenv(captureFlag)
		}
		flag, e := traceCapture(strings.TrimPrefix(env[0], traceKeys[0]+"="), value)
		if e != nil {
			return nil, e
		}
		env = append(env, captureFlag+"="+flag)
	}
	return env, nil
}
