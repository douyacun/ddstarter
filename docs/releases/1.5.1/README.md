# DDStarter 1.5.1 正式发行

2026-12-18 · [SHA-256 清单](SHA256SUMS) · [使用手册](../../../README.md)

同一 Codeup 提交对应 `v1.5.1`、`template/v1.5.1` 和 `cli/v1.5.1`。项目声明使用 schema 1。独立 Agent 发布标签仍为 `agent/v0.5.0`。

- 模板清单共 456 个文件。选择 agent 时交付独立 Go 模块、依赖锁、生成代码、测试样例和建表脚本。按受众裁剪配置与技能。选择 Docker 时提供独立镜像构建和 Compose 编排。
- CLI 支持单独验证、启动和构建助手。默认 dev 不启动助手，避免依赖未配置的模型密钥。详见[助手使用说明](../../M3后台助手使用说明.md)。
- 发行通过 Git SSH 标签分发。发布机的 ZIP 和三平台 CLI 位于 `cli/bin/release-1.5.1/`，未提交到 Git。

## 首次安装

需具备本仓库 Codeup SSH 读权限、Git、tar、Go 1.27.5 和 shasum 或 sha256sum。支持 macOS ARM64、Linux AMD64 和 Linux ARM64。用正式版本的 Go 工具链复现二进制摘要，安装器不会下载工具链或修改 shell 配置。

~~~sh
(
  set -eu
  repo=git@codeup.aliyun.com:601282d657a5c7b95a42b958/douyacun/ddstarter.git
  dir="$HOME/.local/share/ddstarter/1.5.1"
  mkdir -p "$dir"
  cd "$dir"
  git archive --remote="$repo" refs/tags/cli/v1.5.1 scripts/install.sh > installer.tar
  tar -xf installer.tar scripts/install.sh
  sha=b59859b86084f070720fbd2f197d77bade74067ae9be7b9cadc44b88c3d1cd0f
  if command -v sha256sum >/dev/null; then
    echo "$sha  scripts/install.sh" | sha256sum -c -
  else
    echo "$sha  scripts/install.sh" | shasum -a 256 -c -
  fi
  sh scripts/install.sh
)
export PATH="$HOME/.local/bin:$PATH"
ddstarter version
ddstarter doctor --template-version 1.5.1
~~~

已有本版源码时，在仓库根执行 `sh scripts/install.sh` 即可。默认安装到 `~/.local/bin/ddstarter`，已存在的非托管入口不会被替换。自定义绝对路径用 `--prefix`，后续切换时指定相同目录。

## 版本切换和回退

新项目默认使用模板 1.5.1。已发布模板 1.5.0、1.4.2、1.4.1 和 1.2.1 保留原始快照，补端按项目声明选择。已有项目不会自动迁移。本地源码项目应保留创建时的源版本。

使用自升级时，从清单复制本平台 ddstarter 二进制摘要赋给 CLI_SHA256。

~~~sh
ddstarter self upgrade --version 1.5.1 --sha256 "$CLI_SHA256" --yes
ddstarter doctor --template-version 1.5.1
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

新项目有独立的 `agent_go/go.mod`。1.5.0 项目补端沿用原始配置交付方式。本版无需数据库迁移。旧项目若要引入源码，先在独立目录用同一模块前缀生成新项目，对照合并已有配置、技能和部署文件。

## 验证范围

验证 macOS ARM64 CLI、107 种目标组合、分仓和补端、独立 Go 模块、Docker 构建和健康检查。Linux CLI 为交叉编译。远程安装与回退用 `sh scripts/verify-install.sh` 验证。
