package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// containerOptions 中的环境名是部署配置的索引，不接受任意命令或文件路径。
type containerOptions struct {
	cmd      string
	env      string
	tag      string
	registry string
	targets  string
	dry      bool
	yes      bool
}

var releaseName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,95}$`)
var registryName = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]*\.[a-z0-9-]+(:[0-9]+)?/[a-z0-9][a-z0-9_-]*$`)
var imageHash = regexp.MustCompile(`^sha256:[a-f0-9]{64}$`)

// containerProject 引擎仅允许从统一维护仓库构建。业务项目始终引用独立的引擎版本。
func containerProject() (config, bool, error) {
	c, e := load(declaration)
	if e == nil {
		if err := c.validate(); err != nil {
			return c, false, err
		}
		if c.Deploy == "none" {
			return c, false, invalid("项目未启用容器部署")
		}
		return c, false, nil
	}
	if !os.IsNotExist(e) {
		return c, false, e
	}
	for _, p := range []string{"cli/files.txt", "agent_go/go.mod", "deploy/compose.yml"} {
		if _, err := read(".", p); err != nil {
			return c, false, invalid("请在 DDStarter 或生成项目根目录运行")
		}
	}
	c.Project.ID = "ddstarter"
	c.Targets = []string{"api", "admin", "web", "agent"}
	return c, true, nil
}

// containerCommand 复用原生 Docker 与 Compose，写入外部环境前要求显式确认。
func containerCommand(cmd string, args []string, r *result) error {
	o := containerOptions{cmd: cmd}
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.BoolVar(&o.dry, "dry-run", false, "")
	fs.BoolVar(&o.yes, "yes", false, "")
	for _, name := range []string{"json", "verbose", "non-interactive"} {
		fs.Bool(name, false, "")
	}
	build := strings.HasPrefix(cmd, "docker ")
	if build {
		fs.StringVar(&o.targets, "targets", "", "")
	} else {
		fs.StringVar(&o.env, "env", "local", "")
	}
	if build || cmd == "deploy" || cmd == "rollback" {
		fs.StringVar(&o.tag, "version", "", "")
	}
	if cmd == "docker push" {
		fs.StringVar(&o.registry, "registry", os.Getenv("DDSTARTER_REGISTRY"), "")
	}
	if e := fs.Parse(args); e == flag.ErrHelp {
		r.Message = usage
		return nil
	} else if e != nil || fs.NArg() > 0 {
		return invalid(usage)
	}
	if !build && !releaseName.MatchString(o.env) {
		return invalid("无效环境名")
	}
	if (o.tag != "" || cmd == "docker push" || cmd == "deploy" || cmd == "rollback") && !releaseName.MatchString(o.tag) {
		return invalid("请指定有效的 --version")
	}
	if cmd == "docker push" && !registryName.MatchString(o.registry) {
		return invalid("请用 --registry 指定 ACR 域名和命名空间")
	}
	if o.dry {
		r.Status = "preview"
	} else if cmd != "status" && cmd != "docker build" && !o.yes {
		return invalid("请先 --dry-run 预览，执行需 --yes")
	}
	c, root, e := containerProject()
	if e != nil {
		return e
	}
	compose := "deploy/compose.yml"
	// 仅外部 API 加移动或桌面助手时，没有网关和整套服务编排。
	if build && agentSource(c) && !include(c, compose) {
		compose = "deploy/agent.compose.yml"
	}
	if _, e = read(".", compose); e != nil {
		return invalid("未找到部署配置")
	}
	if build {
		return buildImages(c, root, o, r)
	}
	return operate(c, o, r)
}

// imageJob 保留每个端独立的构建上下文，保证业务项目不会打包模板仓的其他源码。
type imageJob struct {
	service string
	dir     string
	target  string
	ref     string
}

// imageJobs 只选择项目声明的服务，网站的构建阶段以会员开关为准。
func imageJobs(c config, root bool, o containerOptions) ([]imageJob, error) {
	names := []string{}
	for _, n := range []string{"api", "admin", "web", "agent"} {
		if has(c, n) && (n != "agent" || root || agentSource(c)) {
			names = append(names, n)
		}
	}
	chosen := names
	if o.targets != "" {
		chosen = strings.Split(o.targets, ",")
	}
	var jobs []imageJob
	for i, n := range chosen {
		if !slices.Contains(names, n) || slices.Contains(chosen[:i], n) {
			return nil, invalid("不可构建或重复的镜像目标 " + n)
		}
		tag := o.tag
		if tag == "" {
			tag = "local"
		}
		ref := c.Project.ID + "-" + n + ":" + tag
		if o.registry != "" {
			ref = o.registry + "/" + ref
		}
		j := imageJob{n, directories[n], "", ref}
		if n == "agent" {
			j.dir = "agent_go"
		}
		if n == "web" {
			b, e := read(".", "web_nextjs/project.json")
			if e != nil {
				return nil, e
			}
			var web struct{ Member bool }
			if json.Unmarshal(b, &web) != nil {
				return nil, invalid("网站配置无效")
			}
			j.target = "static"
			if web.Member {
				j.target = "ssr"
			}
		}
		if _, e := read(j.dir, "Dockerfile"); e != nil {
			return nil, e
		}
		jobs = append(jobs, j)
	}
	if len(jobs) == 0 {
		return nil, invalid("没有可构建的服务")
	}
	return jobs, nil
}

// buildArgs 推送由 Buildx 直接生成双架构索引，禁止把本机单架构标签当作发布索引。
func buildArgs(j imageJob, push bool, meta, revision string) []string {
	args := []string{"buildx", "build", "-t", j.ref}
	if j.target != "" {
		args = append(args, "--target", j.target)
	}
	if revision != "" {
		args = append(args, "--label", "org.opencontainers.image.revision="+revision)
	}
	if push {
		args = append(args, "--platform", "linux/amd64,linux/arm64", "--push", "--metadata-file", meta)
	} else {
		args = append(args, "--load")
	}
	if _, err := os.Stat(filepath.Join(j.dir, "Dockerfile.dockerignore")); err == nil {
		return append(args, "-f", j.dir+"/Dockerfile", ".")
	}
	return append(args, j.dir)
}

// publishedDigest 从同一次 Buildx 调用获取摘要，按摘要读回远端索引，避免并发移动标签污染发布清单。
func publishedDigest(meta, ref string) (string, error) {
	b, e := os.ReadFile(meta)
	if e != nil {
		return "", e
	}
	var m struct {
		Digest string `json:"containerimage.digest"`
	}
	if json.Unmarshal(b, &m) != nil || !imageHash.MatchString(m.Digest) {
		return "", invalid("构建没有产出有效镜像摘要")
	}
	pinned := ref[:strings.LastIndex(ref, ":")] + "@" + m.Digest
	raw, e := exec.Command("docker", "buildx", "imagetools", "inspect", "--raw", pinned).Output()
	if e != nil || !bothPlatforms(raw) {
		return "", errors.New("远端索引缺少 AMD64 或 ARM64，未生成发行清单")
	}
	return pinned, nil
}

// bothPlatforms 忽略签名附件等非 Linux 清单，要求同一索引包含两种架构。
func bothPlatforms(raw []byte) bool {
	var index struct {
		Manifests []struct {
			Platform struct {
				OS           string
				Architecture string
			}
		}
	}
	if json.Unmarshal(raw, &index) != nil {
		return false
	}
	have := map[string]bool{}
	for _, m := range index.Manifests {
		if m.Platform.OS == "linux" {
			have[m.Platform.Architecture] = true
		}
	}
	return have["amd64"] && have["arm64"]
}

// buildImages 所有目标都完成校验才写入清单。推送中断时不将部分成功的标签用于发布。
func buildImages(c config, root bool, o containerOptions, r *result) error {
	jobs, e := imageJobs(c, root, o)
	if e != nil {
		return e
	}
	push := o.cmd == "docker push"
	rev, _ := exec.Command("git", "rev-parse", "--verify", "HEAD").Output()
	revision := strings.TrimSpace(string(rev))
	for _, j := range jobs {
		r.Changes = append(r.Changes, "docker "+strings.Join(buildArgs(j, push, "<metadata>", revision), " "))
	}
	if o.dry {
		r.Message = "镜像计划"
		return nil
	}
	var tmp, dest string
	if o.tag != "" {
		dest = releasePath(c.Project.ID, o.tag, !push)
		if err := unused(dest); err != nil {
			return err
		}
		if e = os.MkdirAll(filepath.Dir(dest), 0700); e != nil {
			return e
		}
		tmp, e = os.MkdirTemp(filepath.Dir(dest), ".build-")
		if e != nil {
			return e
		}
		defer os.RemoveAll(tmp)
	}
	m := bundle{Project: c.Project.ID, Version: o.tag, Revision: revision, Images: map[string]string{}, BaseImages: map[string][]string{}, Platforms: map[string][]string{}}
	if has(c, "api") {
		m.Database = "MySQL >= 8.0"
	}
	for _, j := range jobs {
		// 仅记录模板 Dockerfile 的固定基础镜像，避免将构建参数和环境写入清单。
		dockerfile, err := read(j.dir, "Dockerfile")
		if err != nil {
			return err
		}
		for _, line := range strings.Split(string(dockerfile), "\n") {
			fields := strings.Fields(line)
			if len(fields) < 2 || !strings.EqualFold(fields[0], "FROM") {
				continue
			}
			for _, base := range fields[1:] {
				if strings.HasPrefix(base, "--") {
					continue
				}
				if _, sum, ok := strings.Cut(base, "@"); ok && imageHash.MatchString(sum) && !slices.Contains(m.BaseImages[j.service], base) {
					m.BaseImages[j.service] = append(m.BaseImages[j.service], base)
				}
				break
			}
		}
		meta := filepath.Join(tmp, j.service+".json")
		p := exec.Command("docker", buildArgs(j, push, meta, revision)...)
		p.Stderr = os.Stderr
		p.Stdout = os.Stderr
		if e = p.Run(); e != nil {
			return fmt.Errorf("%s 镜像操作失败 %w", j.service, e)
		}
		ref := j.ref
		if push {
			m.Platforms[j.service] = []string{"linux/amd64", "linux/arm64"}
			ref, e = publishedDigest(meta, ref)
			if e != nil {
				return e
			}
			if e = os.Remove(meta); e != nil {
				return e
			}
		} else if o.tag != "" {
			id, err := exec.Command("docker", "image", "inspect", "--format", "{{.Id}} {{.Os}}/{{.Architecture}}", ref).Output()
			var platform string
			ref, platform, _ = strings.Cut(strings.TrimSpace(string(id)), " ")
			m.Platforms[j.service] = []string{platform}
			if err != nil || platform == "" || !imageHash.MatchString(ref) {
				return invalid("无法核对本地镜像 ID")
			}
		}
		m.Images[j.service] = ref
	}
	if tmp != "" {
		if e = saveBundle(tmp, dest, m); e != nil {
			return e
		}
	}
	r.Message = "已构建 " + strings.Join(slices.Sorted(maps.Values(m.Images)), ", ")
	if tmp != "" {
		r.Message += " · " + dest
	}
	return nil
}
