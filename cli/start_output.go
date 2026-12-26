package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// startPorts 使用同一递增序列。管理后台最后分配，给 Umi 的辅助服务留出后续端口。
type startPorts map[string]string

func allocatePorts(jobs []task) (startPorts, error) {
	ports := startPorts{}
	port := 10001
	for _, name := range []string{"api", "web", "agent", "desktop", "admin"} {
		for _, j := range jobs {
			if j.label != name {
				continue
			}
			for port <= 65535 && !availablePort(port) {
				port++
			}
			if port > 65535 {
				return nil, invalid("没有可用的本地开发端口")
			}
			ports[name] = strconv.Itoa(port)
			port++
		}
	}
	return ports, nil
}

func availablePort(port int) bool {
	for _, host := range []string{"127.0.0.1", "::1"} {
		ln, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(port)))
		if host == "::1" && (errors.Is(err, syscall.EAFNOSUPPORT) || errors.Is(err, syscall.EADDRNOTAVAIL)) {
			continue
		}
		if err != nil {
			return false
		}
		ln.Close()
	}
	return true
}

func (p startPorts) url(name string) string {
	if p[name] == "" {
		return ""
	}
	return "http://127.0.0.1:" + p[name]
}

func (p startPorts) configure(cmd *exec.Cmd, name string) {
	if cmd.Env == nil {
		cmd.Env = localProcessEnv()
	}
	api := p.url("api")
	service, _, _ := strings.Cut(name, "/")
	switch service {
	case "api":
		cmd.Env = append(cmd.Env, "DDSTARTER_SERVER_ADDR=127.0.0.1:"+p[name])
	case "agent":
		cmd.Env = append(cmd.Env, "AGENT_LISTEN=127.0.0.1:"+p[name])
	case "admin", "web":
		cmd.Env = append(cmd.Env, "PORT="+p[name], "HOST=127.0.0.1")
		if name == "web" {
			cmd.Args = append(cmd.Args, "--hostname", "127.0.0.1")
		}
	case "desktop":
		config := fmt.Sprintf(`{"build":{"devUrl":"%s","beforeDevCommand":"pnpm exec vite --host 127.0.0.1 --port %s --strictPort"}}`, p.url(name), p[name])
		cmd.Args = append(cmd.Args, "--config", config)
	}
	if api != "" {
		key := map[string]string{"admin": "DDSTARTER_API_URL", "web": "MEMBER_API_URL", "mobile": "VITE_API_URL", "agent": "AGENT_API", "desktop": "DDSTARTER_API_URL"}[service]
		if key != "" {
			cmd.Env = append(cmd.Env, key+"="+api)
		}
	}
}

var logSecrets = regexp.MustCompile(`(?i)((?:authorization|cookie|password|passwd|api[_-]?key|agent_dsn|access_token|refresh_token|jwt_key|agent_key)["']?\s*[:=]\s*).*`)
var logANSI = regexp.MustCompile("\\x1b\\[[0-9;?]*[a-zA-Z]")

// serviceLog stdout 与 stderr 使用同一写入器，按行过滤凭据。单文件 10 MiB，旧分片保留七天。
type serviceLog struct {
	file    *os.File
	size    int64
	pending []byte
	echo    io.Writer
	secrets []string
}

func openServiceLog(label string, env []string, verbose bool) (*serviceLog, error) {
	name := strings.ReplaceAll(label, "/", "-")
	if err := os.Mkdir("logs", 0700); err != nil && !os.IsExist(err) {
		return nil, err
	}
	if info, err := os.Lstat("logs"); err != nil || !info.IsDir() {
		return nil, invalid("logs 必须是本地目录")
	}
	// 旧项目也应排除运行日志，不改写已有的根目录忽略规则。
	if err := privateFile("logs/.gitignore", []byte("*\n")); err != nil && !os.IsExist(err) {
		return nil, err
	}
	path := filepath.Join("logs", name+".log")
	if st, err := os.Lstat(path); err == nil && !st.Mode().IsRegular() {
		return nil, invalid("日志路径不是普通文件 " + path)
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return nil, err
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	if st.Mode().Perm()&0077 != 0 {
		if err := f.Chmod(0600); err != nil {
			f.Close()
			return nil, err
		}
	}
	w := &serviceLog{file: f, size: st.Size()}
	if verbose {
		w.echo = tagged(label)
	}
	for _, kv := range env {
		key, value, _ := strings.Cut(kv, "=")
		switch strings.ToUpper(key) {
		case "DEEPSEEK_API_KEY", "DDSTARTER_AGENT_KEY", "DDSTARTER_REDIS_PASSWORD", "DDSTARTER_MYSQL_PASSWORD", "LANGFUSE_SECRET_KEY", "AGENT_DSN":
			if value != "" {
				w.secrets = append(w.secrets, value)
			}
		}
	}
	entries, _ := filepath.Glob(path + ".*")
	for _, old := range entries {
		if at, e := time.Parse("20060102T150405.000000000", strings.TrimPrefix(old, path+".")); e == nil && time.Since(at) > 7*24*time.Hour {
			os.Remove(old)
		}
	}
	return w, nil
}

func (w *serviceLog) Write(p []byte) (int, error) {
	w.pending = append(w.pending, p...)
	for {
		n := bytes.IndexByte(w.pending, '\n')
		if n < 0 {
			if len(w.pending) > 1024*1024 {
				w.pending = []byte("[超长日志已省略]")
			}
			break
		}
		if err := w.line(string(w.pending[:n+1])); err != nil {
			return 0, err
		}
		w.pending = w.pending[n+1:]
	}
	return len(p), nil
}
func (w *serviceLog) line(s string) error {
	s = logANSI.ReplaceAllString(s, "")
	for _, secret := range w.secrets {
		s = strings.ReplaceAll(s, secret, "***")
	}
	s = logSecrets.ReplaceAllString(s, "${1}***")
	if w.size+int64(len(s)) > 10<<20 {
		path := w.file.Name()
		if err := w.file.Close(); err != nil {
			return err
		}
		if err := os.Rename(path, path+"."+time.Now().UTC().Format("20060102T150405.000000000")); err != nil {
			return err
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		w.file = f
		w.size = 0
	}
	if w.echo != nil {
		io.WriteString(w.echo, s)
	}
	n, err := io.WriteString(w.file, s)
	w.size += int64(n)
	return err
}
func (w *serviceLog) Close() {
	if len(w.pending) > 0 {
		w.line(string(w.pending) + "\n")
	}
	w.file.Close()
}
