package main

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestStartPorts(t *testing.T) {
	l, err := net.Listen("tcp4", "127.0.0.1:10001")
	if err == nil {
		defer l.Close()
	}
	v6, e := net.Listen("tcp6", "[::1]:10002")
	if e == nil {
		defer v6.Close()
	}
	p, err := allocatePorts([]task{{label: "api"}, {label: "admin"}, {label: "agent"}, {label: "web"}, {label: "mobile/weixin"}})
	must(t, err)
	prev := 10001
	for _, name := range []string{"api", "web", "agent", "admin"} {
		port, e := strconv.Atoi(p[name])
		must(t, e)
		if port <= prev || (v6 != nil && port == 10002) {
			t.Fatal(p)
		}
		prev = port
	}
	for name, key := range map[string]string{"admin": "DDSTARTER_API_URL", "web": "MEMBER_API_URL", "mobile/weixin": "VITE_API_URL", "agent": "AGENT_API"} {
		cmd := exec.Command("go")
		p.configure(cmd, name)
		if !slices.Contains(cmd.Env, key+"="+p.url("api")) {
			t.Fatal(name)
		}
	}
}

func TestServiceLog(t *testing.T) {
	t.Chdir(t.TempDir())
	w, e := openServiceLog("mobile/weixin", []string{"DEEPSEEK_API_KEY=sample-secret"}, false)
	must(t, e)
	for _, s := range []string{"hello sample-", "secret\nAuthorization: Bearer private\n", "done"} {
		_, e = w.Write([]byte(s))
		must(t, e)
	}
	w.Close()
	path := "logs/mobile-weixin.log"
	data, e := os.ReadFile(path)
	must(t, e)
	if string(data) != "hello ***\nAuthorization:***\ndone\n" && string(data) != "hello ***\nAuthorization: ***\ndone\n" {
		t.Fatal("日志分块脱敏或退出刷新失败")
	}
	w, e = openServiceLog("mobile/weixin", nil, false)
	must(t, e)
	w.size = 10 << 20
	_, e = w.Write([]byte("rotate\n"))
	must(t, e)
	w.Close()
	files, e := filepath.Glob(path + ".*")
	must(t, e)
	if len(files) != 1 {
		t.Fatal("未轮转")
	}
	data, e = os.ReadFile(path)
	must(t, e)
	if !strings.Contains(string(data), "rotate") {
		t.Fatal("日志缺失")
	}
	must(t, os.Symlink("mobile-weixin.log", "logs/api.log"))
	if _, err := openServiceLog("api", nil, false); err == nil {
		t.Fatal("允许写入链接")
	}
}
