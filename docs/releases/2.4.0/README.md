# DDStarter 2.4.0 正式发行

2026-12-23 · [SHA-256 清单](SHA256SUMS) · [使用手册](../../../README.md)

Codeup 标签 `v2.4.0`、`template/v2.4.0`、`cli/v2.4.0` 和 `agent/v0.8.0` 对应同一提交，项目声明沿用 schema 1。

## 升级前必读

- **后台** 默认侧栏布局。选用助手后，角色卡片可自动展开 Workspace，会员端仍默认关闭。设置 `DDSTARTER_AGENT_A2UI=0` 并重启 API 可关闭后台工作台。既有权限和审批规则不变。
- **Agent** 每轮请求注入北京时间，保留会话原文。可选 Langfuse 仅导出运行元数据，默认关闭。启用时一起设置 `LANGFUSE_BASE_URL`、`LANGFUSE_PUBLIC_KEY` 和 `LANGFUSE_SECRET_KEY`，详见[助手配置](../../M3后台助手使用说明.md#时间与可选追踪)。
- **升级** 从 2.3.0 升级无需迁移数据库。升级 CLI 不会改写已有项目，既有项目按原模板补端。手动移植时核对显式开关，保持 API、后台、引擎与配置配套。更早版本先查看 [2.3.0 升级说明](../2.3.0/README.md#升级前必读)。

## 发行产物

通过 Codeup Git SSH 标签分发源码。发布机 `cli/bin/release-2.4.0/` 保留模板 ZIP、三平台 CLI、引擎初始化 SQL 和 Linux AMD64、ARM64 镜像归档。用对应 Dockerfile 在仓库根目录执行 Buildx 构建并逐架构运行 check-config。归档校验后按主机架构用 `docker load -i agent-0.8.0-linux-arm64.tar` 导入，镜像标签为 `ddstarter-agent:0.8.0-arm64` 或 `ddstarter-agent:0.8.0-amd64`。初始化 SQL 仅用于空库。

## 首次安装

需具备本仓库 Codeup SSH 读权限、Git、tar、Go 1.27.5 和 shasum 或 sha256sum。支持 macOS ARM64、Linux AMD64 和 Linux ARM64。用正式版本的 Go 工具链复现二进制摘要，安装器不会下载工具链或修改 shell 配置。

~~~sh
(
  set -eu
  repo=git@codeup.aliyun.com:601282d657a5c7b95a42b958/douyacun/ddstarter.git
  dir="$HOME/.local/share/ddstarter/2.4.0"
  mkdir -p "$dir"
  cd "$dir"
  git archive --remote="$repo" refs/tags/cli/v2.4.0 scripts/install.sh > installer.tar
  tar -xf installer.tar scripts/install.sh
  sha=f53baa579a0707d5aa53e756b0e8bbb86409a03f33ce30dbe37274a89bc7a01a
  if command -v sha256sum >/dev/null; then
    echo "$sha  scripts/install.sh" | sha256sum -c -
  else
    echo "$sha  scripts/install.sh" | shasum -a 256 -c -
  fi
  sh scripts/install.sh
)
export PATH="$HOME/.local/bin:$PATH"
ddstarter version
ddstarter doctor --template-version 2.4.0
~~~

已有本版源码时，在仓库根执行 `sh scripts/install.sh` 即可。默认安装到 `~/.local/bin/ddstarter`，已存在的非托管入口不会被替换。自定义绝对路径用 `--prefix`，后续切换时指定相同目录。

## 版本切换和回退

新项目默认使用模板 2.4.0。已发布模板 2.3.0、2.2.0、2.1.0、2.0.0、1.5.1、1.5.0、1.4.2、1.4.1 和 1.2.1 保留原始快照，补端按项目声明选择。已有项目不会自动迁移。本地源码项目应保留创建时的源版本。

使用自升级时，从清单复制本平台 ddstarter 二进制摘要赋给 CLI_SHA256。

~~~sh
ddstarter self upgrade --version 2.4.0 --sha256 "$CLI_SHA256" --yes
ddstarter doctor --template-version 2.4.0
ddstarter create demo --targets api,admin,agent --module example.org/demo --git none --offline --dry-run
~~~

自升级后可执行 `ddstarter self rollback --dry-run`，核对后用 `ddstarter self rollback --yes` 回退。通过安装器切换正式版时可用 `sh scripts/install.sh --rollback`。回退前保留能读取新版项目的 CLI。
