# DDStarter 2.2.0 正式发行

2026-12-22 · [SHA-256 清单](SHA256SUMS) · [使用手册](../../../README.md)

同一 Codeup 提交对应 `v2.2.0`、`template/v2.2.0`、`cli/v2.2.0` 和 `agent/v0.6.0`。项目声明沿用 schema 1。

## 升级前必读

- **存量助手库先停写并备份**。按顺序检查[会话软删除](../../../agent_go/scripts/20261221_01_会话软删除.sql)和[会话分支](../../../agent_go/scripts/20261221_02_会话分支.sql)，只执行缺失字段对应的 ALTER。已有部分分支字段时先人工核对。新库只用 init.sql。出现删除记录或分支后禁止直接回退旧引擎，以免重新显示已删除记录或混合分支。
- 按引擎、API、后台顺序升级，见[助手部署说明](../../M3后台助手使用说明.md)。本地选择 API 与助手后用 `ddstarter start` 联启，需在启动环境提供模型密钥。发布不自动修改数据库或运行中的应用。
- 后台增加会话搜索、Markdown、编辑与重新生成，优化登录和移动端表格，精简系统菜单。前后端同步中英文提示，按应用交付项目级 Skill。
- 创建时校验完整模板，启动时检查项目结构与受管配置。业务文件可以独立调整，显式 `ddstarter check` 仍检查 Go 模板导入。
- 通过 Codeup Git SSH 标签分发源码。模板 ZIP、三平台 CLI、Linux AMD64 和 ARM64 引擎镜像归档以及建库 SQL 保存在发布机 `cli/bin/release-2.2.0/`。在对应归档目录使用 `shasum -a 256 -c` 核对清单，镜像通过 `docker load -i agent-0.6.0-linux-arm64.tar` 导入，按实际平台替换架构名。镜像标签为 `ddstarter-agent:0.6.0-arm64` 或 `ddstarter-agent:0.6.0-amd64`。

## Agent 镜像构建记录

本次 Docker 内下载 Go 依赖停滞。使用本机 Go 1.27.5 的依赖缓存交叉编译，指定 `CGO_ENABLED=0 GOOS=linux` 和目标 GOARCH，执行 `go build -mod=readonly -buildvcs=false -trimpath -ldflags="-s -w" -o service .`。使用原 Dockerfile 固定的 CA 来源和 scratch 运行阶段封装。双架构镜像内的程序均与从干净暂存源码重建的二进制逐字节一致，通过离线配置检查。SHA-256 对应本次导出的归档。

## 首次安装

需具备本仓库 Codeup SSH 读权限、Git、tar、Go 1.27.5 和 shasum 或 sha256sum。支持 macOS ARM64、Linux AMD64 和 Linux ARM64。用正式版本的 Go 工具链复现二进制摘要，安装器不会下载工具链或修改 shell 配置。

~~~sh
(
  set -eu
  repo=git@codeup.aliyun.com:601282d657a5c7b95a42b958/douyacun/ddstarter.git
  dir="$HOME/.local/share/ddstarter/2.2.0"
  mkdir -p "$dir"
  cd "$dir"
  git archive --remote="$repo" refs/tags/cli/v2.2.0 scripts/install.sh > installer.tar
  tar -xf installer.tar scripts/install.sh
  sha=1995539bad028c7dee6baa0a0af1009e1b9fa9b7626cd19a0c0df05a412cab97
  if command -v sha256sum >/dev/null; then
    echo "$sha  scripts/install.sh" | sha256sum -c -
  else
    echo "$sha  scripts/install.sh" | shasum -a 256 -c -
  fi
  sh scripts/install.sh
)
export PATH="$HOME/.local/bin:$PATH"
ddstarter version
ddstarter doctor --template-version 2.2.0
~~~

已有本版源码时，在仓库根执行 `sh scripts/install.sh` 即可。默认安装到 `~/.local/bin/ddstarter`，已存在的非托管入口不会被替换。自定义绝对路径用 `--prefix`，后续切换时指定相同目录。

## 版本切换和回退

新项目默认使用模板 2.2.0。已发布模板 2.1.0、2.0.0、1.5.1、1.5.0、1.4.2、1.4.1 和 1.2.1 保留原始快照，补端按项目声明选择。已有项目不会自动迁移。本地源码项目应保留创建时的源版本。

使用自升级时，从清单复制本平台 ddstarter 二进制摘要赋给 CLI_SHA256。

~~~sh
ddstarter self upgrade --version 2.2.0 --sha256 "$CLI_SHA256" --yes
ddstarter doctor --template-version 2.2.0
ddstarter create demo --targets api,admin,agent --module example.org/demo --git none --offline --dry-run
~~~

自升级后可执行 `ddstarter self rollback --dry-run`，核对后用 `ddstarter self rollback --yes` 回退。通过安装器切换正式版时可用 `sh scripts/install.sh --rollback`。回退前保留能读取新版项目的 CLI。
