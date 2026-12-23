# DDStarter 2.3.0 正式发行

2026-12-23 · [SHA-256 清单](SHA256SUMS) · [使用手册](../../../README.md)

Codeup 标签 `v2.3.0`、`template/v2.3.0`、`cli/v2.3.0` 和 `agent/v0.7.0` 对应同一提交，项目声明沿用 schema 1。

## 升级前必读

- **助手权限**。后台主助手按当前用户授权发现已标注的系统工具，涵盖 15 个查询、17 个写入草案及两个角色快捷工具。未标注的接口不开放。写入由本人确认，默认二次验证。升级前先处理在途审批，核对 Redis、确认表与审计表，再配套更新 API、引擎、配置和后台。详见[系统管理与审批](../../M3后台助手使用说明.md#系统管理与审批)。
- **共享协议**。新项目只提交协议源文件、工作区、配置及依赖锁。Go 和前端分别通过 go.work 和 pnpm workspace 引用共享模块。移动端使用轻量类型。首次检出或跳过依赖后运行 `ddstarter setup --mode deps --yes`。分仓时保留根仓和应用的相对目录。工具版本及离线准备见[协议生成](../../CLI使用说明.md#协议生成)。
- **构建与升级**。Docker 构建从项目根目录执行，按端生成协议。CI 可指定 DDSTARTER_PROTO_BASE 比对基线。旧项目继续使用原布局，升级 CLI 不会迁移业务源码、数据库或运行中的应用。更早的助手库请先核对 [2.2.0 升级说明](../2.2.0/README.md#升级前必读)。

## 发行产物

通过 Codeup Git SSH 标签分发源码。发布机 `cli/bin/release-2.3.0/` 保留模板 ZIP、三平台 CLI、引擎初始化 SQL 和 Linux AMD64、ARM64 镜像归档。用对应 Dockerfile 在仓库根目录执行 Buildx 构建并逐架构运行 check-config。归档校验后按主机架构用 `docker load -i agent-0.7.0-linux-arm64.tar` 导入，镜像标签为 `ddstarter-agent:0.7.0-arm64` 或 `ddstarter-agent:0.7.0-amd64`。初始化 SQL 仅用于空库。

## 首次安装

需具备本仓库 Codeup SSH 读权限、Git、tar、Go 1.27.5 和 shasum 或 sha256sum。支持 macOS ARM64、Linux AMD64 和 Linux ARM64。用正式版本的 Go 工具链复现二进制摘要，安装器不会下载工具链或修改 shell 配置。

~~~sh
(
  set -eu
  repo=git@codeup.aliyun.com:601282d657a5c7b95a42b958/douyacun/ddstarter.git
  dir="$HOME/.local/share/ddstarter/2.3.0"
  mkdir -p "$dir"
  cd "$dir"
  git archive --remote="$repo" refs/tags/cli/v2.3.0 scripts/install.sh > installer.tar
  tar -xf installer.tar scripts/install.sh
  sha=9fd0b60254fa35b0ac6be67e75b648f4c734b596752d72ec096049ef3992d5d7
  if command -v sha256sum >/dev/null; then
    echo "$sha  scripts/install.sh" | sha256sum -c -
  else
    echo "$sha  scripts/install.sh" | shasum -a 256 -c -
  fi
  sh scripts/install.sh
)
export PATH="$HOME/.local/bin:$PATH"
ddstarter version
ddstarter doctor --template-version 2.3.0
~~~

已有本版源码时，在仓库根执行 `sh scripts/install.sh` 即可。默认安装到 `~/.local/bin/ddstarter`，已存在的非托管入口不会被替换。自定义绝对路径用 `--prefix`，后续切换时指定相同目录。

## 版本切换和回退

新项目默认使用模板 2.3.0。已发布模板 2.2.0、2.1.0、2.0.0、1.5.1、1.5.0、1.4.2、1.4.1 和 1.2.1 保留原始快照，补端按项目声明选择。已有项目不会自动迁移。本地源码项目应保留创建时的源版本。

使用自升级时，从清单复制本平台 ddstarter 二进制摘要赋给 CLI_SHA256。

~~~sh
ddstarter self upgrade --version 2.3.0 --sha256 "$CLI_SHA256" --yes
ddstarter doctor --template-version 2.3.0
ddstarter create demo --targets api,admin,agent --module example.org/demo --git none --offline --dry-run
~~~

自升级后可执行 `ddstarter self rollback --dry-run`，核对后用 `ddstarter self rollback --yes` 回退。通过安装器切换正式版时可用 `sh scripts/install.sh --rollback`。回退前保留能读取新版项目的 CLI。
