# DDStarter 2.0.0 正式发行

2026-12-18 · [SHA-256 清单](SHA256SUMS) · [使用手册](../../../README.md)

同一 Codeup 提交对应 `v2.0.0`、`template/v2.0.0` 和 `cli/v2.0.0`。项目声明使用 schema 1。独立 Agent 发布标签仍为 `agent/v0.5.0`。

## 升级前必读

新项目可直接创建。已有项目升级涉及数据库和协议破坏性变更，安装 CLI 不会自动修改项目或数据库。

- 业务入口统一使用 ConnectRPC 和 net/http，移除 Hertz、Sonic、旧 REST 和调试文档。验证码图片仍使用原路径。API 支持 Go 1.24.13 和 1.27.5。
- 菜单按 RPC 全名绑定。升级旧库前停写、备份并按[迁移步骤](../../后台系统使用与升级.md#菜单资源迁移)核对权限，再执行脚本。回退时恢复对应数据库备份与程序。
- 相对 1.5.1 删除 7 个 Proto 字段，已保留字段编号和名称。列表统一使用 Page，成功响应和流式事件必须携带 BaseResp。先确认引擎支持公共结果，再同步更新 API 与各端。详见[契约变更](../../ConnectRPC架构决策与实施方案.md)。
- bcrypt 只保留摘要生成与验证。管理端移除旧请求封装及携带令牌的导出入口。
- 模板清单共 365 个文件。选择 agent 时交付独立模块和源码。
- 发行通过 Git SSH 标签分发。发布机的 ZIP 和三平台 CLI 位于 `cli/bin/release-2.0.0/`，未提交到 Git。

## 首次安装

需具备本仓库 Codeup SSH 读权限、Git、tar、Go 1.27.5 和 shasum 或 sha256sum。支持 macOS ARM64、Linux AMD64 和 Linux ARM64。用正式版本的 Go 工具链复现二进制摘要，安装器不会下载工具链或修改 shell 配置。

~~~sh
(
  set -eu
  repo=git@codeup.aliyun.com:601282d657a5c7b95a42b958/douyacun/ddstarter.git
  dir="$HOME/.local/share/ddstarter/2.0.0"
  mkdir -p "$dir"
  cd "$dir"
  git archive --remote="$repo" refs/tags/cli/v2.0.0 scripts/install.sh > installer.tar
  tar -xf installer.tar scripts/install.sh
  sha=3bd78959cc9d00b04e9ce41daa0f4ff5cf0ec39108969e3b62c07affdfa90f2d
  if command -v sha256sum >/dev/null; then
    echo "$sha  scripts/install.sh" | sha256sum -c -
  else
    echo "$sha  scripts/install.sh" | shasum -a 256 -c -
  fi
  sh scripts/install.sh
)
export PATH="$HOME/.local/bin:$PATH"
ddstarter version
ddstarter doctor --template-version 2.0.0
~~~

已有本版源码时，在仓库根执行 `sh scripts/install.sh` 即可。默认安装到 `~/.local/bin/ddstarter`，已存在的非托管入口不会被替换。自定义绝对路径用 `--prefix`，后续切换时指定相同目录。

## 版本切换和回退

新项目默认使用模板 2.0.0。已发布模板 1.5.1、1.5.0、1.4.2、1.4.1 和 1.2.1 保留原始快照，补端按项目声明选择。已有项目不会自动迁移。本地源码项目应保留创建时的源版本。

使用自升级时，从清单复制本平台 ddstarter 二进制摘要赋给 CLI_SHA256。

~~~sh
ddstarter self upgrade --version 2.0.0 --sha256 "$CLI_SHA256" --yes
ddstarter doctor --template-version 2.0.0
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
