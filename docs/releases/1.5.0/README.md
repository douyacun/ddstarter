# DDStarter 1.5.0 正式发行

2026-12-18 · [SHA-256 清单](SHA256SUMS) · [使用手册](../../../README.md)

同一 Codeup 提交对应 `v1.5.0`、`template/v1.5.0`、`cli/v1.5.0` 和 `agent/v0.5.0`。项目声明沿用 schema 1。

- 模板包含 414 个清单文件和版本标记。后台补齐工作台、登录会话、审计、会员、系统配置和数据字典。协议增加请求与响应公共字段，统一分页规则。
- Agent 0.5.0 支持配置 v3、多入口和子助手。项目分别挂载 config、agents 和 skills，API 从 Proto 生成 MCP 工具输入和输出 Schema。
- CLI 1.5.0 按目标分发配置、指南和 API 专用工具契约，更新部署快照和协议生成。详见[使用说明](../../CLI使用说明.md)。

Codeup 通过 Git SSH 标签分发源码。发布机在 `cli/bin/release-1.5.0/` 保留 ZIP、三平台 CLI、两种 Linux 架构的 Agent 镜像归档和建表 SQL。归档和二进制未提交 Git，未推送 ACR 或部署生产服务。

## 首次安装

需具备本仓库 Codeup SSH 读权限、Git、tar、Go 1.27.5 和 shasum 或 sha256sum。支持 macOS ARM64、Linux AMD64 和 Linux ARM64。用正式版本的 Go 工具链复现二进制摘要，安装器不会下载工具链或修改 shell 配置。

~~~sh
(
  set -eu
  repo=git@codeup.aliyun.com:601282d657a5c7b95a42b958/douyacun/ddstarter.git
  dir="$HOME/.local/share/ddstarter/1.5.0"
  mkdir -p "$dir"
  cd "$dir"
  git archive --remote="$repo" refs/tags/cli/v1.5.0 scripts/install.sh > installer.tar
  tar -xf installer.tar scripts/install.sh
  sha=ab5dfc52d6afa7ae78e8502930e287cf9e6aeba4c474890e52ef7f587229a8d4
  if command -v sha256sum >/dev/null; then
    echo "$sha  scripts/install.sh" | sha256sum -c -
  else
    echo "$sha  scripts/install.sh" | shasum -a 256 -c -
  fi
  sh scripts/install.sh
)
export PATH="$HOME/.local/bin:$PATH"
ddstarter version
ddstarter doctor --template-version 1.5.0
~~~

已有本版源码时，在仓库根执行 `sh scripts/install.sh` 即可。默认安装到 `~/.local/bin/ddstarter`，已存在的非托管入口不会被替换。自定义绝对路径用 `--prefix`，后续切换时指定相同目录。

## 版本切换和回退

新项目默认使用模板 1.5.0。已发布模板 1.4.2、1.4.1 和 1.2.1 保留原始快照，补端按项目声明选择。已有项目不会自动迁移。本地源码项目应保留创建时的源版本。

使用自升级时，从清单复制本平台 ddstarter 二进制摘要赋给 CLI_SHA256。

~~~sh
ddstarter self upgrade --version 1.5.0 --sha256 "$CLI_SHA256" --yes
ddstarter doctor --template-version 1.5.0
ddstarter create demo --targets api,admin,agent --module example.org/demo --git none --offline --dry-run
~~~

自升级后可执行 `ddstarter self rollback --dry-run`，核对后用 `ddstarter self rollback --yes` 回退。通过安装器切换正式版时可用 `sh scripts/install.sh --rollback`。回退前保留能读取新版项目的 CLI。

## 应用升级

1. 从 1.4.2 升级后台先备份、停写，按[后台升级说明](../../后台系统使用与升级.md#从-142-升级)执行增量 SQL。旧后台登录令牌失效，需要重新登录。仅升级 CLI 无需迁移。
2. 在 `agent/v0.5.0` 源码根目录执行 `docker build -t ddstarter-agent:0.5.0 agent_go`。已有助手库无需重复建表。旧配置 v1、v2 可先沿用，按[迁移说明](../../Agent架构与实施方案.md#3-配置模型与技能)切换 v3 前处理在途任务，保留原助手名并执行[配置检查](../../M3后台助手使用说明.md#4-运行配置与升级)。
3. 先升级引擎，再升级 API 与后台。应用回退须恢复原版配置、挂载、镜像和数据库备份，CLI 回退不恢复业务数据。

## 验证范围

macOS ARM64 验证 CLI 测试、vet、构建、模板诊断和 107 种组合的生成、结构检查与验证计划预览。Linux CLI 为交叉编译。Agent 两个平台均执行容器配置检查。发布后用 `sh scripts/verify-install.sh` 验证 Codeup 标签、离线补端、缓存及回退。
