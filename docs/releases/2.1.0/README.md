# DDStarter 2.1.0 正式发行

2026-12-21 · [SHA-256 清单](SHA256SUMS) · [使用手册](../../../README.md)

同一 Codeup 提交对应 `v2.1.0`、`template/v2.1.0` 和 `cli/v2.1.0`。项目声明使用 schema 1。独立 Agent 发布标签仍为 `agent/v0.5.0`。

## 变化与升级

- `create` 默认在 master 上提交「项目初始化」，分仓模式分别提交。需配置 Git 用户名和邮箱。选择 `--git none` 可跳过建仓。
- 创建后按锁文件安装依赖。离线创建或指定 `--skip-deps` 会跳过安装。依赖安装失败时进入已创建目录执行 `ddstarter setup --mode deps --yes`。
- `start` 准备本地数据服务并启动应用。首次启动 API 默认使用独立 Docker，也可通过 DDSTARTER_INFRA_DIR 指定可信共享服务。用户自行管理的连接只启动应用。
- `setup` 支持共享服务、独立 Docker、手动配置和仅安装依赖。旧脚本如果只需安装依赖，请改用 `ddstarter setup --mode deps --yes`。初始化只允许空库，随机管理员密码保存在项目根目录 .env.admin。登录后请修改并移除文件。
- 新模板在 debug 和 test 环境缺少 JWT 密钥时自动生成并复用 .env.jwt。生产环境必须显式配置密钥。
- 从 2.0.0 升级无需迁移数据库。旧项目保留原模板和配置。早于 2.0.0 的项目请先核对[协议与权限迁移说明](../2.0.0/README.md#升级前必读)。
- 通过 Codeup Git SSH 标签分发。模板 ZIP 和三个平台的 CLI 构建产物保存在发布机 `cli/bin/release-2.1.0/`，不提交二进制。

## 首次安装

需具备本仓库 Codeup SSH 读权限、Git、tar、Go 1.27.5 和 shasum 或 sha256sum。支持 macOS ARM64、Linux AMD64 和 Linux ARM64。用正式版本的 Go 工具链复现二进制摘要，安装器不会下载工具链或修改 shell 配置。

~~~sh
(
  set -eu
  repo=git@codeup.aliyun.com:601282d657a5c7b95a42b958/douyacun/ddstarter.git
  dir="$HOME/.local/share/ddstarter/2.1.0"
  mkdir -p "$dir"
  cd "$dir"
  git archive --remote="$repo" refs/tags/cli/v2.1.0 scripts/install.sh > installer.tar
  tar -xf installer.tar scripts/install.sh
  sha=ee1e33ee519286fae12ca156c8de6a910ca60f08a4cb6230a22057ed46fe1a82
  if command -v sha256sum >/dev/null; then
    echo "$sha  scripts/install.sh" | sha256sum -c -
  else
    echo "$sha  scripts/install.sh" | shasum -a 256 -c -
  fi
  sh scripts/install.sh
)
export PATH="$HOME/.local/bin:$PATH"
ddstarter version
ddstarter doctor --template-version 2.1.0
~~~

已有本版源码时，在仓库根执行 `sh scripts/install.sh` 即可。默认安装到 `~/.local/bin/ddstarter`，已存在的非托管入口不会被替换。自定义绝对路径用 `--prefix`，后续切换时指定相同目录。

## 版本切换和回退

新项目默认使用模板 2.1.0。已发布模板 2.0.0、1.5.1、1.5.0、1.4.2、1.4.1 和 1.2.1 保留原始快照，补端按项目声明选择。已有项目不会自动迁移。本地源码项目应保留创建时的源版本。

使用自升级时，从清单复制本平台 ddstarter 二进制摘要赋给 CLI_SHA256。

~~~sh
ddstarter self upgrade --version 2.1.0 --sha256 "$CLI_SHA256" --yes
ddstarter doctor --template-version 2.1.0
ddstarter create demo --targets api,admin,agent --module example.org/demo --git none --offline --dry-run
~~~

自升级后可执行 `ddstarter self rollback --dry-run`，核对后用 `ddstarter self rollback --yes` 回退。通过安装器切换正式版时可用 `sh scripts/install.sh --rollback`。回退前保留能读取新版项目的 CLI。

## 验证助手源码

在项目父目录执行。协议检查需安装 [Buf 和 Go 插件](../../CLI使用说明.md)，Go 模块要求 Go 1.26.10 或更高版本。

~~~sh
ddstarter create desk --targets api,admin,agent --module example.org/desk --git none --yes
cd desk
ddstarter verify --targets agent
ddstarter build --targets agent
~~~

新项目有独立的 `agent_go/go.mod`。1.5.0 项目补端沿用原始配置交付方式。旧项目若要引入源码，先在独立目录用同一模块前缀生成新项目，对照合并已有配置、技能和部署文件。

## 验证范围

验证 macOS ARM64 CLI、107 种目标组合、API 及管理端生成构建、权限迁移和重复执行。Linux CLI 为交叉编译。远程安装与回退使用 `sh scripts/verify-install.sh` 验证。
