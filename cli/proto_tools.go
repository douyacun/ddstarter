package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// sharedProto 以项目内的模块清单区分共享布局和已发行的分端布局。
func sharedProto() bool {
	for _, name := range []string{"proto/go.mod", "proto/package.json"} {
		if _, err := os.Stat(name); err == nil {
			return true
		}
	}
	return false
}

// protoTools 只为所选语言准备固定版本。ES 插件来自前端锁文件，不全局安装。
func protoTools(path string, goCode, ts bool) (string, string, error) {
	type tool struct{ name, version, module string }
	required := []tool{{"buf", "1.54.0", "github.com/bufbuild/buf/cmd/buf"}}
	if goCode {
		required = append(required, tool{"protoc-gen-go", "1.36.6", "google.golang.org/protobuf/cmd/protoc-gen-go"}, tool{"protoc-gen-connect-go", "1.18.1", "connectrpc.com/connect/cmd/protoc-gen-connect-go"})
	}
	if ts {
		required = append(required, tool{"protoc-gen-es", "2.5.1", ""})
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", "", err
	}
	var buf string
	for _, t := range required {
		file := t.name
		if runtime.GOOS == "windows" {
			file += ".exe"
		}
		dir := filepath.Join(cache, "ddstarter", "tools", t.name+"-"+t.version)
		matches := func(bin string) bool {
			b, e := exec.Command(bin, "--version").Output()
			return e == nil && strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(string(b)), t.name+" "), "v") == t.version
		}
		found := ""
		for _, base := range append(filepath.SplitList(path), dir) {
			if filepath.IsAbs(base) && matches(filepath.Join(base, file)) {
				found = base
				break
			}
		}
		if found == "" {
			if t.module == "" {
				return "", "", invalid("缺少 " + t.name + " " + t.version + "，请先安装前端锁定依赖")
			}
			if err = os.MkdirAll(dir, 0755); err != nil {
				return "", "", err
			}
			cmd := exec.Command("go", "install", t.module+"@v"+t.version)
			cmd.Env = append(os.Environ(), "GOWORK=off", "GOBIN="+dir)
			cmd.Stderr = os.Stderr
			if err = cmd.Run(); err != nil || !matches(filepath.Join(dir, file)) {
				return "", "", fmt.Errorf("请安装 %s %s 后重试", t.name, t.version)
			}
			found = dir
		}
		if t.name == "buf" {
			buf = filepath.Join(found, file)
		}
		path = found + string(os.PathListSeparator) + path
	}
	return buf, path, nil
}

// protocolTargets 排除离线端和无会员功能的静态站点。
func protocolTargets(c config, apps []string) []string {
	var targets []string
	for _, t := range apps {
		if t == "api" || t == "admin" || t == "agent" && agentSource(c) || has(c, "member") && (t == "web" || t == "mobile") {
			targets = append(targets, t)
		}
	}
	return targets
}

// ensureProto 复用同一生成路径。只有启动时允许通过输入和产物的完整摘要跳过生成。
func ensureProto(root string, targets []string, cached bool) error {
	if len(targets) == 0 {
		return nil
	}
	if root != "." {
		cwd, err := os.Getwd()
		if err != nil {
			return err
		}
		if err = os.Chdir(root); err != nil {
			return err
		}
		defer os.Chdir(cwd)
	}
	if !sharedProto() {
		return nil
	}
	key := strings.Join(targets, ",")
	state := func() (string, error) {
		f, e := snapshot(".", []string{"proto"})
		if e != nil {
			return "", e
		}
		delete(f, "proto/gen/.stamp")
		f["targets"] = []byte(key)
		return digest(f), nil
	}
	const stamp = "proto/gen/.stamp"
	if cached {
		hash, e := state()
		if e != nil {
			return e
		}
		if b, e := read(".", stamp); e == nil && string(b) == hash {
			return nil
		}
	}
	if err := protoGen(options{targets: key}, &result{}); err != nil {
		return err
	}
	hash, e := state()
	if e != nil {
		return e
	}
	file, e := os.CreateTemp("proto/gen", ".stamp-")
	if e != nil {
		return e
	}
	defer os.Remove(file.Name())
	_, e = file.WriteString(hash)
	closeErr := file.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(file.Name(), stamp)
}
