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
const codeupSource = "codeup://ddstarter"
const codeupRepo = "git@codeup.aliyun.com:601282d657a5c7b95a42b958/douyacun/ddstarter.git"
const officialSHA = "f8ad3bb680504b1b40ec2cccaf794ee63c48c4394278e42492f63e0ad021f273"

// defaultSource 保持维护仓内的本地开发习惯。显式版本和已发布项目优先使用固定来源。
func defaultSource(o options, c config) string {
	if o.source != "" {
		return o.source
	}
	if c.Archive == "" && o.release == "" && o.sha == "" {
		if _, err := os.Stat("cli/files.txt"); err == nil || !os.IsNotExist(err) {
			return "."
		}
	}
	return codeupSource
}

// codeupArchive 通过已有 Git SSH 通道按发布标签只读获取快照，不检出分支，不修改调用者的仓库。
func codeupArchive() ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "archive", "--remote="+codeupRepo, "--format=tar", "refs/tags/template/v"+templateVersion)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		return nil, fmt.Errorf("读取模板需要 Git %w", err)
	}
	raw, readErr := io.ReadAll(io.LimitReader(out, archiveLimit+1))
	out.Close()
	err = cmd.Wait()
	if len(raw) > archiveLimit {
		return nil, invalid("Codeup 归档超过大小限制")
	}
	if ctx.Err() != nil {
		return nil, invalid("Codeup 模板下载超时")
	}
	if readErr != nil || err != nil {
		return nil, invalid("无法获取 Codeup 模板，请检查网络、SSH 读权限和发布标签，或指定 --source")
	}
	return templateFromTar(raw)
}

// templateFromTar 只取清单内的普通文件，不向磁盘展开 Git 归档。按 pack 的顺序重建 ZIP 后统一校验。
func templateFromTar(raw []byte) ([]byte, error) {
	wanted := map[string]bool{}
	for _, name := range strings.Fields(manifest) {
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
	return templateZIP(func(name string) ([]byte, error) {
		b, ok := data[name]
		if !ok {
			return nil, invalid("Codeup 模板缺少文件 " + name)
		}
		return b, nil
	})
}
