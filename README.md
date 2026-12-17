# DDStarter

用一条命令创建独立业务项目。可以从 Go API 和管理后台开始，按需加入官网、移动端、桌面端、会员和 AI 助手。每个项目都有自己的源码、依赖锁、开发指南和验证命令。

**当前发行版**　[CLI 1.3.1](docs/releases/1.3.1/README.md) · [模板 1.2.1 与 Agent 0.2.1](docs/releases/1.2.1/README.md) · schema 1

[安装](#安装) · [快速开始](#快速开始) · [选择项目组合](#选择项目组合) · [启动后端和管理后台](#启动后端和管理后台) · [增补客户端](#增补客户端) · [用-codex-开发](#用-codex-开发) · [命令速查](#命令速查) · [Docker 部署](#docker-部署) · [常见问题](#常见问题) · [专题文档](#专题文档)

## 安装

已安装的用户先执行 `ddstarter version`。下文使用 **1.3.1**，旧版 1.2.2 缺少 `verify` 和 `gen model --check`。

安装器支持 macOS ARM64、Linux AMD64 和 Linux ARM64。需要 Codeup SSH 读权限、Git、tar、Go 1.27.5，以及 shasum 或 sha256sum。安装器从固定标签取源码，在本机编译并校验 SHA-256。

- **没有克隆仓库**　按[免克隆安装步骤](docs/releases/1.3.1/README.md#首次安装)下载并校验安装器。
- **已有本仓库源码**　在 DDStarter 仓库根目录执行以下命令。

```sh
sh scripts/install.sh
export PATH="$HOME/.local/bin:$PATH"
ddstarter version
ddstarter doctor --template-version 1.2.1
```

安装器不会修改 shell 配置。新终端找不到命令时，将上述 `export PATH` 加入自己的 shell 配置。切换版本、离线回退见[安装与分发](docs/releases/1.3.1/README.md#版本切换和回退)。

## 快速开始

安装后可直接查看命令索引和创建参数，无需进入模板仓。

```sh
ddstarter help
ddstarter help create
```

`ddstarter create --help` 和 `ddstarter create -h` 也会列出全部创建选项。终端直接运行 `ddstarter create` 时，向导会根据所选应用询问模块前缀、API 地址或移动平台，并说明仓库布局和部署选项。

**先进入准备存放新项目的父目录。** 例如当前在 `douyacun/ddstarter`，先执行 `cd ..`。以下示例创建同级目录 `mall/`，包含 API、管理后台和 Docker 配置。把 `example.com/mall` 换成自己的 Go 模块前缀。

```sh
ddstarter create mall --name 商城 --module example.com/mall --targets api,admin --dry-run
ddstarter create mall --name 商城 --module example.com/mall --targets api,admin --yes
cd mall
ddstarter check
ddstarter verify --dry-run
```

第一行只预览，第二行才写文件。最后两步检查项目结构并列出验证计划。要运行服务，继续看[启动后端和管理后台](#启动后端和管理后台)。喜欢交互选择时，在父目录直接运行 `ddstarter create`。

| 生成项目中的文件 | 用途 |
| --- | --- |
| `README.md` | 当前项目的配置和启动步骤 |
| `AGENTS.md` | 按选用模块生成的编码约定、示例路径和验收要求 |
| `ddstarter.yaml` | 项目标识、模板来源与摘要、已选应用及平台。增补和验证时使用 |
| `proto/` | 按需生成的 Protobuf 契约，修改后重新生成对应客户端 |
| `deploy/` | 按选项提供的 Compose、网关和发布配置 |

除特别说明外，下面的开发、检查和构建命令都在**生成项目根目录**执行，也就是包含 `ddstarter.yaml` 的目录。创建项目不会安装依赖、初始化数据库或推送远端。

## 选择项目组合

`--targets` 使用英文逗号分隔。前五项是可运行的应用，最后两项是功能开关。

| 选项 | 生成内容 | 适合的场景 |
| --- | --- | --- |
| `api` | `api_go/` · Go、ConnectRPC、GORM | 业务接口、鉴权、数据访问 |
| `admin` | `admin_react/` · React、Umi、Ant Design、Ant Design X | 管理后台、角色权限、助手界面 |
| `web` | `web_nextjs/` · Next.js、Tailwind CSS、shadcn/ui | 静态官网或带会员功能的网站 |
| `mobile` | `mobile_uniapp/` · uni-app、Vue 3 | 微信小程序、Android、iOS 共用代码 |
| `desktop` | `desktop_tauri/` · Tauri、React、Rust | 本地工具和可选云端功能 |
| `member` | 在 API 和已选用户端中加入会员能力 | 登录、账号和私有文件 |
| `agent` | 配合 API 生成 `agent/` 项目配置和技能 | 对接独立维护的 Google ADK Go 引擎 |

以下示例互相独立，均在**项目父目录**执行。

```sh
# 仅 API
ddstarter create orders --module example.com/orders --targets api --yes

# 管理后台接入已有的兼容 API
ddstarter create consoleapp --targets admin --api-url https://api.example.org --yes

# 后台和 AI 助手
ddstarter create desk --module example.com/desk --targets api,admin,agent --yes

# 静态官网、微信小程序、离线桌面工具，分别建三个项目
ddstarter create portal --targets web --yes
ddstarter create field --targets mobile --platforms weixin --yes
ddstarter create paper --targets desktop --yes

# 同一个项目启用所有应用和功能
ddstarter create studio --name 工作台 --module example.com/studio \
  --targets api,admin,web,mobile,desktop,member,agent \
  --platforms weixin,android,ios --yes
```

- 项目 ID 以小写字母开头，最长 63 位，可含小写字母、数字和连字符。中文显示名用 `--name`。
- 选择 `api` 时指定 `--module`。不选 API 但使用后台或会员时，提供 `--api-url`，只写源地址，不带路径、查询串或凭据。
- 选择 `mobile` 时必须指定 `--platforms`。选择 `agent` 时需同时选 `admin` 或 `member`。启用会员和助手还要配置服务端开关与授权。
- Git 默认 `--git mono`。分仓用 `--git separate`，跳过 Git 初始化用 `--git none`。无需容器配置时指定 `--deploy none`。
- 在模板仓外默认使用固定发行版。需要当前维护分支的改动时，创建和补端均传 `--source /绝对路径/ddstarter`，保留同一份模板快照。具体差异见[维护记录](docs/progress/2026-12-B21-B23-history.md)。

## 启动后端和管理后台

以下以 `mall/` 为例。准备 Go 1.24.13、MySQL 8+、Redis、Node.js 24 和 pnpm 10.11.0。安装 CLI 和运行 API 使用不同的 Go 工具链。前端仅在所选应用目录安装依赖。

### 1. 配置本地环境

在 MySQL 中创建项目专用空库，默认库名为 `mall`。为项目分配独立的 Redis 前缀。

```sh
(cd admin_react && pnpm install --frozen-lockfile)
cp -n api_go/config/config.example.yml api_go/config/config.yml
chmod 600 api_go/config/config.yml
```

编辑 `api_go/config/config.yml`，核对数据库连接、库名、Redis 地址及前缀。请勿提交本地配置、密码或密钥。

### 2. 首次初始化

以下示例使用 zsh。临时 JWT 密钥仅对当前终端有效，重新生成会使已有登录失效。长期开发请通过本地私有环境稳定提供同一个随机密钥。

```zsh
export DDSTARTER_MIDDLEWARE_JWT_KEY="$(openssl rand -hex 32)"
(
  set -e
  cd api_go
  export GOTOOLCHAIN=go1.24.13
  read -rs 'DDSTARTER_ADMIN_PASSWORD?初始管理员密码（最多 72 字节） '
  echo
  DDSTARTER_ADMIN_PASSWORD="$DDSTARTER_ADMIN_PASSWORD" go run . init_db
)
```

初始化只对空库执行一次。初始账号为 `admin`。已有数据库请按[后端说明](docs/后端模板使用说明.md)处理迁移。

### 3. 启动和访问

在同一终端的项目根目录执行以下命令。之后重启时只需准备好环境变量和数据服务，再执行启动命令。

```sh
ddstarter dev --targets api,admin
```

API 默认监听 `127.0.0.1:8080`，管理后台通常为 [localhost:8000](http://localhost:8000)，以启动日志为准。使用 `Ctrl+C` 停止本次进程。自定义端口时同步修改代理地址。以下示例将 API 调整到 8180 端口。

```sh
DDSTARTER_SERVER_ADDR=127.0.0.1:8180 DDSTARTER_API_URL=http://127.0.0.1:8180 PORT=8100 \
  ddstarter dev --targets api,admin
```

### 其他应用

| 应用 | 安装依赖后在项目根执行 | 补充要求 |
| --- | --- | --- |
| 网站 | `ddstarter dev --targets web` | 在 `web_nextjs/` 安装前端依赖 |
| 微信小程序 | `ddstarter dev --targets mobile --platforms weixin` | 在 `mobile_uniapp/` 安装依赖，用微信开发者工具打开编译目录 |
| Android 或 iOS | `ddstarter dev --targets mobile --platforms android` | 每次指定一个平台。iOS 改用 `ios`，资源编译后仍需原生打包和签名 |
| 桌面工具 | `ddstarter dev --targets desktop` | 在 `desktop_tauri/` 安装依赖，另准备 Rust 和平台构建工具 |

以上前端依赖均在对应目录运行 `pnpm install --frozen-lockfile`。使用 AI 助手时，按[后台助手说明](docs/M3后台助手使用说明.md)配置独立引擎、数据库、内部认证和角色授权。DeepSeek 密钥只提供给引擎。

## 增补客户端

在已有项目中先预览再写入。例如为 `mall` 加入官网，再分两次加入移动平台。

```sh
ddstarter add web --dry-run
ddstarter add web --yes
ddstarter add mobile --platforms weixin --yes
ddstarter add mobile --platforms android,ios --yes
ddstarter check
```

`add` 会复核原模板及受管文件。遇到版本、摘要或同名文件冲突，先检查差异并保留业务改动。使用本地模板创建时，补端也要传原来的 `--source`。新端需要单独安装依赖。

## 用 Codex 开发

在 Codex 中打开**生成项目根目录**。让它读取项目约定，参考已有的角色管理实现。以下需求可以直接交给 Codex。

> 阅读 AGENTS.md 和 ddstarter.yaml。参考角色管理，新增商品分类列表和编辑功能。先列出契约、数据表、权限、后台页面的改动范围。只有获授权用户能编辑，并发修改时提示刷新。实现后补齐越权、重名和版本冲突测试，执行 ddstarter verify --targets api,admin，报告实际验证结果、跳过项和迁移步骤。

业务代码由 Codex 结合项目实现。CLI 负责项目生成、协议和模型同步、验证及部署。完整示例见 [Codex 开发指南](docs/Codex开发指南.md)。

## 命令速查

| 命令 | 用途 |
| --- | --- |
| `ddstarter --help` / `ddstarter version` | 查看命令和版本 |
| `ddstarter doctor --targets api,admin` | 检查模板和目标工具 |
| `ddstarter check` | 检查当前项目声明和目录结构 |
| `ddstarter dev --targets api,admin` | 启动指定应用 |
| `ddstarter build --targets api,admin` | 构建指定应用 |
| `ddstarter verify --dry-run` | 预览所选应用的验证计划 |
| `ddstarter verify --targets api,admin --json` | 执行指定应用的验证，标准输出返回结构化结果 |
| `ddstarter verify` | 验证所有已选应用，首项失败后停止 |

### 协议和模型

普通编译可直接使用已有生成源码。首次运行协议生成或包含协议检查的 `verify` 前，按 [CLI 使用说明](docs/CLI使用说明.md#协议生成)准备 Buf 1.54.0、Go 生成插件和对应前端依赖。

```sh
# 修改 proto/ 后生成，复核差异，再检查一致性
ddstarter gen proto
ddstarter gen proto --check

# 下列两步分别列出已有模型，以及连接配置的开发库比较实际差异
ddstarter gen model --dry-run
ddstarter gen model
```

新增表时同步维护初始化 SQL、升级脚本和 `api_go/command/gen_model.go` 的表清单。确认差异后执行预览返回的完整 `ddstarter gen model --apply <摘要>` 命令，再运行 `ddstarter gen model --check`。模型比较不会执行数据库迁移。

### 验证覆盖范围

`verify` 会按端运行协议检查、测试、类型检查或构建。它不会自动安装依赖、修复过期生成物或部署。

API 集成测试需要独立空库 `ddstarter_init_test`、`prime_role_test` 及专用 Redis。分别配置 `DDSTARTER_INIT_TEST_DSN`、`PRIME_ROLE_TEST_DSN` 和 `DDSTARTER_TEST_REDIS_PORT`。测试会写入数据，不能使用业务库。检查 JSON 中的 `missingIntegration`，缺少配置时即使命令成功，集成覆盖仍不完整。

## Docker 部署

以下为 **API + 管理后台** 的本地 Compose 示例。与本机源码启动二选一，使用独立空库。先在项目根目录构建镜像并创建配置。

```sh
cp -n deploy/.env.example deploy/.env
chmod 600 deploy/.env
ddstarter docker build --targets api,admin
```

编辑 `deploy/.env`，为 MySQL、Redis、JWT 设置独立随机密钥，检查项目名、镜像名、域名和端口。将 `DDSTARTER_ADMIN_PASSWORD` 通过当前终端环境临时提供后再执行以下命令。

```sh
(
  set -e
  cd deploy
  docker compose config -q
  docker compose up -d --wait mysql redis
  # 仅首次初始化空库时执行下一行
  docker compose run --rm --no-deps -e DDSTARTER_ADMIN_PASSWORD api init_db
  docker compose up -d --wait
  docker compose ps
)
unset DDSTARTER_ADMIN_PASSWORD
```

默认后台入口为 [admin.localhost:18080](http://admin.localhost:18080)。需要管理发布版本时，先看[发布与回滚](docs/M5发布与回滚.md)。以下仅构建版本镜像并预览本地部署，版本标签应保持唯一。

```sh
ddstarter docker build --version v1
ddstarter deploy --env local --version v1 --dry-run
```

## 常见问题

**为什么新项目没有维护分支的最新改动？**
CLI 和模板分别发布。CLI 1.3.1 默认下载模板 1.2.1。当前维护分支支持仅登录的纯 RPC，固定模板仍沿用原有路由映射要求。需要该能力时用本地模板创建。

**为什么离线创建失败？**
首次联网运行 `ddstarter doctor --template-version 1.2.1` 缓存发行模板，再在创建或增补时指定 `--offline`。预览不会填充缓存，Go、pnpm 和 Rust 依赖也需要分别准备。

**为什么助手入口不可用？**
`agent` 只选择相关能力。还需启动独立引擎，配置 API 到引擎的内网地址和共享认证，核对登录身份与角色。会员侧另需启用会员助手开关并授予账号权限。

**如何回退 CLI？**
在包含 1.3.1 安装器的模板仓根目录执行 `sh scripts/install.sh --rollback`。需要本机已有上一个成功安装的版本。回退 CLI 不会修改业务项目或数据库。

## 专题文档

| 任务 | 详细说明 |
| --- | --- |
| 安装与项目管理 | [发行安装指南](docs/releases/1.3.1/README.md) · [CLI 使用说明](docs/CLI使用说明.md) · [多端使用说明](docs/M4多端模板使用说明.md) |
| 接口与权限 | [后端启动](docs/后端模板使用说明.md) · [协议迁移](docs/M2使用与迁移说明.md) · [权限设计](docs/ConnectRPC权限设计.md) |
| AI 助手 | [Agent 架构](docs/Agent架构与实施方案.md) · [后台接入](docs/M3后台助手使用说明.md) |
| 客户端 | [网站](docs/网站模板架构与实施方案.md) · [统一移动端](docs/统一移动端模板架构与实施方案.md) · [桌面工具](docs/Tauri桌面工具模板架构与实施方案.md) |
| 部署与维护 | [Docker 方案](docs/Docker打包与部署方案.md) · [发布与回滚](docs/M5发布与回滚.md) · [执行批次规划](docs/执行批次规划.md) |
