package main

import (
	"archive/tar"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
)

// 发布渠道绑定固定标签和已验收的 ZIP 摘要。CLI 补丁版本可复用同一份模板。
const officialSource = "github://ddstarter"
const codeupRepo = "git@codeup.aliyun.com:601282d657a5c7b95a42b958/douyacun/ddstarter.git"
const legacyVersion = "1.2.1"
const legacySHA = "f8ad3bb680504b1b40ec2cccaf794ee63c48c4394278e42492f63e0ad021f273"
const previousVersion = "1.4.1"
const layeredVersion = "1.4.2"
const layeredSHA = "3877d1b93ce10553483cf9630e3718bbb3d2bd3cec79a284264c5a6dfaa70d3b"

const configOnlyVersion = "1.5.0"
const configOnlySHA = "27ba9861ab77f6d02894321c0b0a6eb92a3d5986a374b9e60d778ebd258a76b0"

const hertzVersion = "1.5.1"
const hertzSHA = "77df91d38f660a850fee13058bc3605ea5224ffebffc380b4dca6b85a2cc817f"

const officialSHA = "d4ef3712d1df3e30dacd5d999e0eb8993cd4b016aeb332f1969fd3ab0dbc8960"
const codeupLastSHA = "eef955af428f5db050878f7d345bb6f19b3d55ea59a1ee70e400afe917a1f04d"
const sharedProtoVersion = "2.3.0"
const sharedProtoSHA = "9dbf1fc79d17ff8870dda5f41da3172872b8793604ef2fcae745d5990495e703"
const chatVersion = "2.2.0"
const chatSHA = "04a77068957418276f8de9a5f10db5d52af63ae4f6d293b81352dbe72e863613"
const startVersion = "2.1.0"
const startSHA = "5926a4443f3255f7bf3ffdd2d26f32c12d4f216fe01dbea91164169594d8d1d7"

const rpcVersion = "2.0.0"
const rpcSHA = "bc0e57084c4b58fd0a3ec2929124d44d6bfecaee9f8810635311626cc8ffb18a"

var releaseHashes = map[string]string{templateVersion: officialSHA, "2.4.0": codeupLastSHA, sharedProtoVersion: sharedProtoSHA, chatVersion: chatSHA, startVersion: startSHA, rpcVersion: rpcSHA, hertzVersion: hertzSHA, configOnlyVersion: configOnlySHA, layeredVersion: layeredSHA, previousVersion: previousSHA, legacyVersion: legacySHA}

const previousSHA = "0ead0bf4f72b43e069da90846a399b4ec4a5ef999a08ccd44409f918f071b69d"

// defaultSource 保持维护仓内的本地开发习惯。显式版本和已发布项目优先使用固定来源。
func defaultSource(o options, c config) string {
	if o.source == "codeup://ddstarter" {
		return officialSource
	}
	if o.source != "" {
		return o.source
	}
	if c.Archive == "" && o.release == "" && o.sha == "" {
		// 同名普通文件不是维护仓。确实存在本地清单但无法读取时仍交给本地检查报错。
		if dir, err := os.Stat("cli"); err == nil && dir.IsDir() {
			if _, err := os.Stat("cli/files.txt"); err == nil || !os.IsNotExist(err) {
				return "."
			}
		}
	}
	return officialSource
}

// officialArchive 通过已有 Git SSH 通道按发布标签只读获取快照，不检出分支，不修改调用者的仓库。
func officialArchive(o options) ([]byte, error) {
	raw, err := releaseTar(o.release, "template")
	if err != nil {
		return nil, err
	}
	list, _ := templateInputs(o.sha)
	return templateFromTar(raw, list, o.release)
}

// releaseTar 新发行统一按 GitHub 标签抓取，旧项目仍使用原渠道和独立标签。
func releaseTar(tag, component string, paths ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	args := []string{"archive", "--remote=" + codeupRepo, "--format=tar", "refs/tags/" + component + "/v" + tag}
	if strings.HasPrefix(tag, "0.") {
		if !cliRelease.MatchString(tag) {
			return nil, invalid("GitHub 版本无效")
		}
		dir, err := os.MkdirTemp("", "ddstarter-tag-*")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(dir)
		for _, step := range [][]string{{"init", "-q", "--bare", dir}, {"-C", dir, "fetch", "-q", "--no-tags", "--depth=1", "https://github.com/douyacun/ddstarter.git", "refs/tags/v" + tag}} {
			fetch := exec.CommandContext(ctx, "git", step...)
			fetch.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
			if err := fetch.Run(); err != nil {
				return nil, fmt.Errorf("读取 GitHub v%s 失败，请检查 网络与标签 %w", tag, err)
			}
		}
		args = []string{"-C", dir, "archive", "--format=tar", "FETCH_HEAD"}
	}
	cmd := exec.CommandContext(ctx, "git", append(args, paths...)...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		return nil, fmt.Errorf("读取发行归档需要 Git %w", err)
	}
	raw, readErr := io.ReadAll(io.LimitReader(out, archiveLimit+1))
	out.Close()
	err = cmd.Wait()
	if len(raw) > archiveLimit {
		return nil, invalid("发行归档超过大小限制")
	}
	if ctx.Err() != nil {
		return nil, invalid("发行下载超时")
	}
	if readErr != nil || err != nil {
		return nil, invalid("无法获取 发行归档，请检查网络、SSH 读权限和发布标签")
	}
	return raw, nil
}

// templateFromTar 只取清单内的普通文件，不向磁盘展开 Git 归档。按 pack 的顺序重建 ZIP 后统一校验。
func templateFromTar(raw []byte, list, release string) ([]byte, error) {
	wanted := map[string]bool{}
	for _, name := range strings.Fields(list) {
		wanted[name] = true
	}
	data := files{}
	tr := tar.NewReader(bytes.NewReader(raw))
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, invalid("Codeup 模板归档无效")
		}
		if !wanted[h.Name] {
			continue
		}
		if _, dup := data[h.Name]; dup || h.Typeflag != tar.TypeReg || h.Size < 0 || h.Size > archiveLimit {
			return nil, invalid("Codeup 模板条目无效 " + h.Name)
		}
		b, err := io.ReadAll(tr)
		if err != nil {
			return nil, invalid("Codeup 模板条目不完整 " + h.Name)
		}
		data[h.Name] = b
	}
	return templateZIP(list, release, func(name string) ([]byte, error) {
		b, ok := data[name]
		if !ok {
			return nil, invalid("Codeup 模板缺少文件 " + name)
		}
		return b, nil
	})
}
