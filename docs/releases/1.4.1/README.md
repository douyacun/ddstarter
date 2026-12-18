# DDStarter 1.4.1 正式发行

2026-12-18 · [B36 执行计划](../../执行批次规划.md) · [SHA-256 清单](SHA256SUMS) · [使用手册](../../../README.md)

| 组件 | Codeup 标签 | 发行内容 |
|---|---|---|
| DDStarter | `v1.4.1` | B24 至 B35 源码、文档和 schema 1 |
| 模板 | `template/v1.4.1` | 381 个清单文件和版本标记，轻量 RBAC、ConnectRPC、多端双模式助手 |
| CLI | `cli/v1.4.1` | 交互创建、偏好、补端、初始化、诊断、自升级和补全。保留模板 1.2.1 |
| Agent | `agent/v0.4.0` | 配置版本 2，独立引擎、DeepSeek、MCP 和 A2UI。后台与会员使用不同目录 |

Codeup 通过同一提交的四个标签分发源码。安装器按标签重建 CLI，CLI 按固定清单和摘要获取模板。发布机在 `cli/bin/release-1.4.1/` 保留二进制、ZIP、Linux ARM64 镜像归档和建表 SQL。二进制及镜像归档不入 Git。本轮没有发布到 ACR 或部署生产服务。

## 首次安装

需具备本仓库 Codeup SSH 读权限、Git、tar、Go 1.27.5 和 shasum 或 sha256sum。支持 macOS ARM64、Linux AMD64 和 Linux ARM64。用正式版本的 Go 工具链复现二进制摘要，安装器不会下载工具链或修改 shell 配置。

~~~sh
(
  set -eu
  repo=git@codeup.aliyun.com:601282d657a5c7b95a42b958/douyacun/ddstarter.git
  dir="$HOME/.local/share/ddstarter/1.4.1"
  mkdir -p "$dir"
  cd "$dir"
  git archive --remote="$repo" refs/tags/cli/v1.4.1 scripts/install.sh > installer.tar
  tar -xf installer.tar scripts/install.sh
  sha=dcdbfeac978ca025a843a953811d5fe99de566fb4dca13683223d0a2381490b2
  if command -v sha256sum >/dev/null; then
    echo "$sha  scripts/install.sh" | sha256sum -c -
  else
    echo "$sha  scripts/install.sh" | shasum -a 256 -c -
  fi
  sh scripts/install.sh
)
export PATH="$HOME/.local/bin:$PATH"
ddstarter version
ddstarter doctor --template-version 1.4.1
~~~

已有本版源码时，在仓库根执行 `sh scripts/install.sh` 即可。默认安装到 `~/.local/bin/ddstarter`，已存在的非托管入口不会被替换。自定义绝对路径用 `--prefix`，后续切换时指定相同目录。

## 创建和验证

~~~sh
ddstarter create
ddstarter create demo --module example.org/demo --targets api,admin,agent --git none --dry-run
ddstarter doctor --template-version 1.4.1 --offline
~~~

发行前验证了 107 种组合的生成、结构和验证计划，Buf 对照 1.2.1 检查兼容性，校验协议生成物，执行 Go 模块测试、vet、构建及管理端类型检查、测试、构建。macOS ARM64 实测，Linux 两个架构的 CLI 为交叉编译。数据库、浏览器和真机验收边界见 [M6](../../progress/2026-12-B32-B33-history.md) 和 [B34、B35](../../progress/2026-12-B34-B35-history.md)。

## 引擎与数据库

从本标签源码根目录执行以下命令。已有发行包可直接核对清单后用 docker load 加载相应平台的归档。独立重建的镜像时间和证明元数据会影响 tar 摘要。

~~~sh
docker build -t ddstarter-agent:0.4.0 agent_go
docker run --rm --network none -v "$PWD/agent:/config:ro" ddstarter-agent:0.4.0 check-config
~~~

仅独立新库使用 [agent_go/scripts/init.sql](../../../agent_go/scripts/init.sql)。旧项目先备份并核对配置版本、技能目录、权限映射、待审批任务和数据兼容性。新模板已移除 Casbin，切换前用 `go run . audit_permissions` 复查轻量 RBAC 授权。先升级兼容引擎和 API，再升级客户端。后台与会员展示开关均默认关闭，见[助手说明](../../M3后台助手使用说明.md)和[会员使用说明](../../M4多端模板使用说明.md)。

## 版本切换和回退

- 已有正式版可按上方安装步骤升级。支持 self 的 CLI 可按[升级说明](../../../README.md#cli-升级回退和补全)使用对应平台二进制摘要升级。安装器校验值只用于脚本。
- CLI 1.4.1 默认下载模板 1.4.1，旧版可显式指定 `--template-version 1.2.1`。补端按项目声明和摘要执行，升级不会自动迁移现有项目。离线命令需先预热对应版本。
- 使用安装器切换的正式版可运行 `sh scripts/install.sh --rollback`。使用 self 升级时先用 `ddstarter self rollback --dry-run` 核对，再用 `--yes` 执行。服务回退先关闭两个展示开关，核对回执和配置后再回退镜像。CLI 回退不会恢复业务库。
