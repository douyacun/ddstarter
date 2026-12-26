package main

import (
	"archive/tar"
	"bytes"
	"context"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var cliRelease = regexp.MustCompile(`^(0|[1-9][0-9]{0,8})[.](0|[1-9][0-9]{0,8})[.](0|[1-9][0-9]{0,8})$`)

// olderCLI 按三段数字比较正式版本，允许同版本开发版切换到正式版。
func olderCLI(target, current string) bool {
	// GitHub 从 0.x 重新编号，旧 Codeup 1.x 和 2.x 只用于回退。
	legacy := func(v string) bool { _, ok := releaseHashes[v]; return ok && v != templateVersion }
	current = strings.TrimSuffix(current, "-dev")
	if strings.HasPrefix(target, "0.") && legacy(current) {
		return false
	}
	if strings.HasPrefix(current, "0.") && legacy(target) {
		return true
	}
	a, b := strings.Split(target, "."), strings.Split(strings.TrimSuffix(current, "-dev"), ".")
	for i, v := range a {
		x, _ := strconv.Atoi(v)
		y, _ := strconv.Atoi(b[i])
		if x != y {
			return x < y
		}
	}
	return false
}

// buildCLI 仅展开固定标签中 cli 下的普通文件，复用安装器发行参数，构建过程关闭模块下载。
func buildCLI(dir, tag string) (string, error) {
	data, e := releaseTar(tag, "cli", "cli")
	if e != nil {
		return "", e
	}
	tr := tar.NewReader(bytes.NewReader(data))
	for {
		h, e := tr.Next()
		if e == io.EOF {
			break
		}
		if e != nil {
			return "", e
		}
		if h.Typeflag == tar.TypeDir || h.Typeflag == tar.TypeXGlobalHeader {
			continue
		}
		if h.Typeflag != tar.TypeReg || !strings.HasPrefix(h.Name, "cli/") || !fs.ValidPath(h.Name) || strings.Contains(h.Name, "\\") || h.Size > archiveLimit {
			return "", invalid("CLI 归档条目无效")
		}
		path := filepath.Join(dir, h.Name)
		if e = os.MkdirAll(filepath.Dir(path), 0700); e != nil {
			return "", e
		}
		b, e := io.ReadAll(tr)
		if e != nil {
			return "", e
		}
		if e = privateFile(path, b); e != nil {
			return "", e
		}
	}
	bin := filepath.Join(dir, "ddstarter")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "build", "-mod=readonly", "-buildvcs=false", "-trimpath", "-ldflags", "-s -w", "-o", bin, ".")
	cmd.Dir = filepath.Join(dir, "cli")
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOENV=off", "GOFLAGS=", "GOTOOLCHAIN=local", "CGO_ENABLED=0", "GOPROXY=off")
	if e = cmd.Run(); e != nil {
		return "", fmt.Errorf("构建 CLI 失败，请检查发行要求的 Go 工具链 %w", e)
	}
	return bin, nil
}

// cliDigest 对受管目录内的普通可执行文件重新计算摘要，不跟随替换后的目录或文件链接。
func cliDigest(root, tag string) (string, error) {
	path := tag + "/ddstarter"
	b, e := read(root, path)
	if e != nil {
		return "", e
	}
	st, e := os.Stat(filepath.Join(root, path))
	if e != nil || st.Mode().Perm()&0111 == 0 {
		return "", conflict("CLI 不可执行")
	}
	return checksum(b), nil
}

// selfCommand 只切换安装器维护的入口。升级要求外部可信摘要，回退以之前记录的版本和摘要为准。
func selfCommand(args []string, r *result) error {
	if len(args) == 0 || (args[0] != "upgrade" && args[0] != "rollback") {
		return invalid(commandHelp["self"])
	}
	rollback := args[0] == "rollback"
	r.Command = "self " + args[0]
	home, e := os.UserHomeDir()
	if e != nil {
		return e
	}
	f := flag.NewFlagSet(r.Command, flag.ContinueOnError)
	f.SetOutput(io.Discard)
	prefix := f.String("prefix", filepath.Join(home, ".local"), "")
	dry := f.Bool("dry-run", false, "")
	yes := f.Bool("yes", false, "")
	f.Bool("json", false, "")
	sum := f.String("sha256", "", "")
	var tag, binary string
	var offline bool
	if !rollback {
		f.StringVar(&tag, "version", "", "")
		f.StringVar(&binary, "binary", "", "")
		f.BoolVar(&offline, "offline", false, "")
	}
	if e = f.Parse(args[1:]); e != nil || f.NArg() != 0 || !filepath.IsAbs(*prefix) || !*yes && !*dry || offline && binary != "" {
		return invalid(commandHelp["self"])
	}
	root := filepath.Join(*prefix, "lib", "ddstarter")
	entry := filepath.Join(*prefix, "bin", "ddstarter")
	if !*dry {
		lock := filepath.Join(root, "lock")
		if e = os.Mkdir(lock, 0700); e != nil {
			return conflict("请检查安装前缀或其他安装任务 " + lock)
		}
		defer os.Remove(lock)
	}
	link, e := os.Readlink(entry)
	if e != nil {
		return conflict("仅支持安装器管理的链接 " + entry)
	}
	current := filepath.Base(filepath.Dir(link))
	if !cliRelease.MatchString(strings.TrimSuffix(current, "-dev")) || link != filepath.Join(root, current, "ddstarter") {
		return conflict("保留非受管入口 " + entry)
	}
	oldHash, e := cliDigest(root, current)
	if e != nil {
		return e
	}
	if rollback {
		prev, err := read(root, "previous")
		if err != nil {
			return conflict("没有可回退的版本")
		}
		tag = strings.TrimSpace(string(prev))
		if !cliRelease.MatchString(strings.TrimSuffix(tag, "-dev")) || tag == current {
			return conflict("回退版本记录无效")
		}
		saved, err := read(root, "previous.sha256")
		if err == nil && strings.HasSuffix(string(saved), "  "+tag+"\n") {
			recorded, _, _ := strings.Cut(string(saved), " ")
			if *sum != "" && *sum != recorded {
				return conflict("回退摘要与记录不一致")
			}
			*sum = recorded
		} else if err != nil && !os.IsNotExist(err) {
			return err
		}
	} else if !cliRelease.MatchString(tag) || olderCLI(tag, current) {
		return invalid("请指定不低于当前版本的正式版本，回退请使用 self rollback")
	}
	if !regexp.MustCompile("^[0-9a-f]{64}$").MatchString(*sum) {
		return invalid("请用 --sha256 提供目标平台可信二进制摘要")
	}
	r.Message = fmt.Sprintf("%s · %s → %s", entry, current, tag)
	digest, e := cliDigest(root, tag)
	present := e == nil
	if !present && (!os.IsNotExist(e) || rollback || offline) {
		return conflict("已安装版本不可用 " + tag)
	}
	if present && digest != *sum {
		return conflict("已安装版本 SHA-256 不匹配")
	}
	if *dry {
		r.Status = "preview"
		return nil
	}
	if current == tag {
		return nil
	}
	work, e := os.MkdirTemp(root, ".self-*")
	if e != nil {
		return e
	}
	defer os.RemoveAll(work)
	target := filepath.Join(root, tag, "ddstarter")
	if !present {
		if binary == "" {
			binary, e = buildCLI(work, tag)
			if e != nil {
				return e
			}
		}
		b, err := os.ReadFile(binary)
		if err != nil {
			return err
		}
		if checksum(b) != *sum {
			return conflict("CLI 二进制 SHA-256 不匹配，未切换")
		}
		// 先在临时目录验证版本，错误的包不能占用正式版本目录。
		candidate := filepath.Join(work, "candidate")
		if e = os.Mkdir(candidate, 0700); e != nil {
			return e
		}
		path := filepath.Join(candidate, "ddstarter")
		if e = os.WriteFile(path, b, 0700); e != nil {
			return e
		}
		if e = verifyCLI(path, work, tag); e != nil {
			return e
		}
		if _, err = os.Lstat(filepath.Dir(target)); !os.IsNotExist(err) {
			return conflict("保留已有的版本目录")
		}
		if e = os.Rename(candidate, filepath.Dir(target)); e != nil {
			return e
		}
	} else if e = verifyCLI(target, work, tag); e != nil {
		return e
	}
	// 先准备回退记录，最后一次 rename 原子切换入口，绝不先删除旧程序。
	if now, err := os.Readlink(entry); err != nil || now != link {
		return conflict("安装入口已改变，取消切换")
	}
	next := filepath.Join(work, "entry")
	if e = os.Symlink(target, next); e != nil {
		return e
	}
	// 先备份旧记录，目录只读或跨文件系统导致最终切换失败时恢复上一次回退能力。
	var updated []string
	switched := false
	defer func() {
		if switched {
			return
		}
		for _, name := range updated {
			backup := filepath.Join(work, name+".bak")
			if _, err := os.Stat(backup); err == nil {
				_ = os.Rename(backup, filepath.Join(root, name))
			} else {
				_ = os.Remove(filepath.Join(root, name))
			}
		}
	}()
	for _, file := range []struct{ name, data string }{{"previous.sha256", oldHash + "  " + current + "\n"}, {"previous", current + "\n"}} {
		old, err := read(root, file.name)
		if err == nil {
			if e = privateFile(filepath.Join(work, file.name+".bak"), old); e != nil {
				return e
			}
		} else if !os.IsNotExist(err) {
			return err
		}
		path := filepath.Join(work, file.name)
		if e = privateFile(path, []byte(file.data)); e != nil {
			return e
		}
		if e = os.Rename(path, filepath.Join(root, file.name)); e != nil {
			return e
		}
		updated = append(updated, file.name)
	}
	e = os.Rename(next, entry)
	switched = e == nil
	return e
}

// verifyCLI 在无项目声明的目录检查候选文件平台与版本，校验摘要之前不能执行。
func verifyCLI(bin, dir, tag string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "version")
	cmd.Dir = dir
	out, e := cmd.Output()
	if e != nil || !strings.HasPrefix(string(out), "ddstarter "+tag+" · schema ") {
		return conflict("候选 CLI 版本或运行平台不匹配")
	}
	return nil
}
