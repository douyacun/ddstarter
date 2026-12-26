package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const templateVersion = version
const archiveLimit = 64 << 20

func checksum(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }

// pack 只读取嵌入清单，禁止把本地配置、构建产物或工作树额外文件带进分发包。
func pack(o options, r *result) error {
	if o.output == "" {
		return invalid("请使用 --output 指定 zip 文件")
	}
	b, err := templateZIP(manifest, templateVersion, func(name string) ([]byte, error) { return read(o.source, name) })
	if err != nil {
		return err
	}
	if e := exclusive(o.output, b); e != nil {
		return e
	}
	r.Message = templateVersion + " sha256 " + checksum(b)
	return nil
}

// templateZIP 统一磁盘打包与 Codeup 快照的文件顺序、版本标记和压缩方式。
func templateZIP(list, release string, load func(string) ([]byte, error)) ([]byte, error) {
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for _, p := range append(strings.Fields(list), "template.version") {
		data := []byte(release)
		if p != "template.version" {
			v, e := load(p)
			if e != nil {
				return nil, e
			}
			data = v
		}
		f, e := w.Create(p)
		if e != nil {
			return nil, e
		}
		if _, e = f.Write(data); e != nil {
			return nil, e
		}
	}
	if e := w.Close(); e != nil {
		return nil, e
	}
	return b.Bytes(), nil
}

func exclusive(path string, b []byte) error {
	f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if e != nil {
		return e
	}
	_, e = f.Write(b)
	ce := f.Close()
	if e == nil {
		e = ce
	}
	if e != nil {
		os.Remove(path)
	}
	return e
}

// 远程与缓存都重新核验外部固定摘要。禁止跳转，缓存失败不回退到其他版本。
func archive(o options) ([]byte, error) {
	if o.source != officialSource {
		if err := validateOrigin(origin(o.source)); err != nil {
			return nil, err
		}
	}
	home, e := os.UserHomeDir()
	if e != nil {
		return nil, e
	}
	dir := filepath.Join(home, ".ddstarter", "cache", "templates")
	file := filepath.Join(dir, o.sha+".zip")
	if info, e := os.Lstat(file); e == nil && info.Mode().IsRegular() && info.Size() <= archiveLimit {
		if b, e := os.ReadFile(file); e == nil && checksum(b) == o.sha {
			return b, nil
		}
	}
	if o.offline {
		return nil, invalid("离线模板缓存缺失或摘要不匹配")
	}
	var b []byte
	if o.source == officialSource {
		b, e = officialArchive(o)
	} else {
		b, e = httpArchive(o.source)
	}
	if e != nil {
		return nil, e
	}
	if len(b) > archiveLimit || checksum(b) != o.sha {
		return nil, invalid("模板长度或 SHA256 不匹配")
	}
	if !o.dry {
		if e = os.MkdirAll(dir, 0700); e != nil {
			return nil, e
		}
		tmp, e := os.CreateTemp(dir, ".download-")
		if e != nil {
			return nil, e
		}
		defer os.Remove(tmp.Name())
		_, e = tmp.Write(b)
		ce := tmp.Close()
		if e != nil {
			return nil, e
		}
		if ce != nil {
			return nil, ce
		}
		if e = os.Rename(tmp.Name(), file); e != nil {
			return nil, e
		}
	}
	return b, nil
}

// httpArchive 为自建模板站保留显式 URL 下载，禁止重定向到其他来源。
func httpArchive(source string) ([]byte, error) {
	client := http.Client{Timeout: 60 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, e := client.Get(source)
	if e != nil {
		return nil, e
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, invalid("模板下载失败 " + resp.Status)
	}
	b, e := io.ReadAll(io.LimitReader(resp.Body, archiveLimit+1))
	return b, e
}

func origin(raw string) string {
	u, e := url.Parse(raw)
	if e != nil || u.User != nil || u.Host == "" || u.RawQuery != "" || u.Fragment != "" {
		return "invalid"
	}
	return u.Scheme + "://" + u.Host
}

// resolve 只解压逐项核对过的固定清单，限制累计展开量，版本不匹配立即销毁临时目录。
func resolve(o *options, c *config) (func(), error) {
	noop := func() {}
	o.source = defaultSource(*o, *c)
	remote := strings.Contains(o.source, "://")
	if !remote {
		if o.sha != "" || o.release != "" || c.Archive != "" || c.Template.Version != "local" {
			return noop, invalid("模板版本与本地来源不符")
		}
		return noop, localRoot(o.source)
	}
	if c.Archive != "" {
		if o.sha != "" && o.sha != c.Archive || o.release != "" && o.release != c.Template.Version {
			return noop, invalid("请使用原模板版本和摘要")
		}
		o.sha = c.Archive
		o.release = c.Template.Version
	}
	// 版本和摘要成对绑定。旧项目补端仍使用原始清单、ZIP 版本标记和生成说明。
	if o.source == officialSource {
		if o.release == "" {
			o.release = templateVersion
		}
		pinned, ok := releaseHashes[o.release]
		if !ok {
			return noop, invalid("模板版本不在发行清单中")
		}
		if o.sha != "" && o.sha != pinned {
			return noop, invalid("版本或摘要与内置发布清单不符，请使用匹配的 CLI 或显式模板来源")
		}
		o.sha = pinned
	}
	// 自建模板仅允许当前版本自定义摘要，历史快照必须与版本完全匹配。
	valid := o.release == templateVersion
	for v, sum := range releaseHashes {
		if v != templateVersion && (o.release == v || o.sha == sum) {
			valid = o.release == v && o.sha == sum
			break
		}
	}
	if !valid || !regexp.MustCompile("^[a-f0-9]{64}$").MatchString(o.sha) {
		return noop, invalid("远程模板需要匹配 --template-version 和 --sha256")
	}
	b, e := archive(*o)
	if e != nil {
		return noop, e
	}
	z, e := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if e != nil {
		return noop, e
	}
	tmp, e := os.MkdirTemp("", "ddstarter-release-")
	if e != nil {
		return noop, e
	}
	cleanup := func() { os.RemoveAll(tmp) }
	list, _ := templateInputs(o.sha)
	if e = extract(z, tmp, list, o.release); e != nil {
		cleanup()
		return noop, e
	}
	o.source = tmp
	c.Template.Version = o.release
	c.Archive = o.sha
	return cleanup, nil
}
func extract(z *zip.Reader, tmp, list, release string) error {
	expected := map[string]bool{"template.version": true}
	for _, p := range strings.Fields(list) {
		expected[p] = true
	}
	remaining := int64(128 << 20)
	for _, item := range z.File {
		p := item.Name
		if !expected[p] || !item.Mode().IsRegular() || item.UncompressedSize64 > uint64(remaining) {
			return invalid("模板包含意外文件或大小异常")
		}
		delete(expected, p)
		f, e := item.Open()
		if e != nil {
			return e
		}
		data, e := io.ReadAll(io.LimitReader(f, remaining+1))
		f.Close()
		if e != nil || int64(len(data)) > remaining {
			return invalid("模板解压失败")
		}
		remaining -= int64(len(data))
		if p == "template.version" && string(data) != release {
			return invalid("模板版本不匹配")
		}
		name := filepath.Join(tmp, p)
		if e = os.MkdirAll(filepath.Dir(name), 0755); e != nil {
			return e
		}
		if e = exclusive(name, data); e != nil {
			return e
		}
	}
	if len(expected) != 0 {
		return invalid("模板缺少文件")
	}
	return nil
}
