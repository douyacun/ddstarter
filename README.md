# DDStarter

用一条命令创建独立业务项目。可以从 Go API 和管理后台开始，按需加入官网、移动端、桌面端、会员和 AI 助手。每个项目都有自己的源码、依赖锁、开发指南和验证命令。

**当前发行版**　[CLI 2.4.0](docs/releases/2.4.0/README.md) · [模板 2.4.0 与 Agent 0.8.0](docs/releases/2.4.0/README.md) · schema 1

[安装](#安装) · [快速开始](#快速开始) · [向导](#交互菜单) · [项目预设](#项目预设) · [个人配置](#个人配置) · [选择项目组合](#选择项目组合) · [启动后端和管理后台](#启动后端和管理后台) · [增补客户端](#增补客户端) · [用-codex-开发](#用-codex-开发) · [命令速查](#命令速查) · [Docker 部署](#docker-部署) · [常见问题](#常见问题) · [专题文档](#专题文档)

## 安装

本版包含交互向导、项目初始化、轻量 RBAC 和多端助手。见[后台助手](docs/M3后台助手使用说明.md)和[会员工作台](docs/M4多端模板使用说明.md)。升级前核对[兼容性与回退](docs/releases/2.4.0/README.md#版本切换和回退)。

当前源码模板使用后台侧栏布局，默认开启后台 Workspace，会员工作台仍默认关闭。助手按北京时间理解日期，Langfuse 追踪可选，见[配置说明](docs/M3后台助手使用说明.md#时间与可选追踪)。已发布的 2.3.0 快照及已有项目保持原配置。

已安装的用户先执行 `ddstarter version`。下文使用 **2.4.0**，旧版 1.2.2 缺少 `verify` 和 `gen model --check`。

安装器支持 macOS ARM64、Linux AMD64 和 Linux ARM64。需要 Codeup SSH 读权限、Git、tar、Go 1.27.5，以及 shasum 或 sha256sum。安装器从固定标签取源码，在本机编译并校验 SHA-256。

- **没有克隆仓库**　按[免克隆安装步骤](docs/releases/2.4.0/README.md#首次安装)下载并校验安装器。
- **已有本仓库源码**　在 DDStarter 仓库根目录执行以下命令。

```sh
sh scripts/install.sh
export PATH="$HOME/.local/bin:$PATH"
ddstarter version
ddstarter doctor --template-version 2.4.0
```

安装器不会修改 shell 配置。新终端找不到命令时，将上述 `export PATH` 加入自己的 shell 配置。切换版本、离线回退见[安装与分发](docs/releases/2.4.0/README.md#版本切换和回退)。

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
ddstarter start
```

第一行只预览，第二行创建项目并安装依赖。进入项目后用 `ddstarter start` 启动本地服务。数据库配置见[启动后端和管理后台](#启动后端和管理后台)。喜欢交互选择时，在父目录直接运行 `ddstarter create`。

| 生成项目中的文件 | 用途 |
| --- | --- |
| `README.md` | 当前项目的配置和启动步骤 |
| `AGENTS.md` | 按应用链接到[模块开发指南](docs/Codex开发指南.md) |
| `ddstarter.yaml` | 项目标识、模板来源与摘要、已选应用及平台。增补和验证时使用 |
| `proto/` | Protobuf 契约、共享模块和生成配置 |
| `deploy/` | 按选项提供的 Compose、网关和发布配置 |

除特别说明外，下面的开发、检查和构建命令都在**生成项目根目录**执行，也就是包含 `ddstarter.yaml` 的目录。创建时默认在 `master` 分支提交 `项目初始化`，然后按锁文件安装依赖。请先配置 Git 的 `user.name` 和 `user.email`。CLI 不推送远端。

### 交互菜单

安装正式版后，在项目父目录运行向导。无需克隆模板仓库。

```sh
ddstarter create
```

- **应用和功能、移动平台**支持多选。用 ↑ ↓ 移动，空格勾选或取消，回车确认。默认勾选 API 和管理后台。要加上网站，按两次 ↓，按空格，再按回车。
- **Git 布局、部署配置**为单选。用 ↑ ↓ 选中后按回车。菜单中按 q 或 Ctrl+C 取消创建。
- 如果终端过窄、不支持光标移动或找不到系统 `stty`，按显示的编号选择。例如在应用菜单输入 `1,2,3` 选择 API、后台和网站。自动化脚本仍可使用 `--targets api,admin,web`。

向导从官方固定模板、本地目录和自建 HTTPS 模板中选择来源。自建模板需要匹配的 ZIP 摘要。项目 ID、名称和地址在输入时检查。功能缺少前置应用时，向导会提示重新选择。

- 方向键菜单按 b 返回、q 取消。文本输入框用 `:back` 和 `:q`。设置 `NO_COLOR=1` 可关闭颜色。
- 确认前先查看配置摘要。选择“查看文件清单”展开路径，“返回修改”保留已填选项。重新确认前会按最新选择计算文件计划。
- `--skip-deps` 或 `--offline` 跳过安装。若安装失败，已创建的项目和首次提交会保留。进入项目运行 `ddstarter setup --mode deps --yes` 补装。

### 项目预设

在菜单选择预设后，仍可勾选具体应用。脚本使用 `--preset`，与 `--targets` 和 `--config` 互斥。自定义脚本组合直接使用 `--targets`。

| 预设 | 名称 | 初始选择 |
| --- | --- | --- |
| `management` | 管理系统 | api,admin |
| `ai` | AI 应用 | api,admin,agent |
| `site` | 企业官网 | web |
| `saas` | SaaS 平台 | api,admin,web,member |
| `app` | 移动应用 | api,admin,mobile,member，默认微信 |
| `tool` | 桌面工具 | desktop |
| `all` | 全端项目 | 全部应用、功能及三个移动平台 |
| `custom` | 自定义 | 保留当前勾选，初始为 api,admin |

```sh
ddstarter create mall --preset management --module example.com/mall --dry-run
ddstarter create field --preset app --platforms android,ios --module example.com/field --dry-run
```

### 个人配置

在任意目录执行。以下命令会保存个人偏好，示例域名请换成自己的模块前缀。

```sh
ddstarter config set modulePrefix example.com/team
ddstarter config set git mono
ddstarter config set deploy docker
ddstarter config set templateSource codeup
ddstarter config list
```

此时创建 `mall` 的默认模块前缀为 `example.com/team/mall`。可用 `ddstarter config reset git` 清除单项，或用 `ddstarter config reset` 清除全部个人偏好。配置存放在 `~/.ddstarter/config.yaml`，使用 JSON 形式的 YAML。仅保存上述偏好及 `packageManager`，目前只支持 pnpm。模板来源也可填写本地绝对目录。不要放入凭据。

显式命令行参数优先。使用 `--config` 创建时不加载个人偏好。增补沿用原模板，不能用个人配置替换既有项目的服务地址或模块路径。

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
| `agent` | 生成完整 `agent_go/` 源码，按受众裁剪配置和技能 | 独立 Go 模块、Google ADK、DeepSeek、MCP |

**独立开发助手**　在项目父目录使用 2.4.0 创建。旧模板 1.5.0 仍按原快照交付配置。

~~~sh
ddstarter create desk --module example.org/desk --targets api,admin,agent --git none --yes
cd desk
ddstarter verify --targets agent
ddstarter build --targets agent
~~~

完成[助手库和环境配置](docs/M3后台助手使用说明.md)后，原生开发用 `ddstarter dev --targets agent`，独立容器部署用 `docker compose -f deploy/agent.compose.yml up -d --build`。默认 dev 不拉起助手。

**Agent 0.8.0**　[配置清单](agent_go/config/config.yaml) 管理多个入口。每个助手用[一份 YAML](agent_go/agents/admin.yaml) 声明模型、指令、技能和工具，可移交对话或作为工具调用。详见[新增入口、部署与迁移](docs/Agent架构与实施方案.md#3-配置模型与技能)。源码项目使用配置 v3，默认构建 `项目ID-agent:local`。旧模板 1.4.2 仍生成 `agent/`，配套 0.4.0。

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
- Git 默认 `--git mono`。分仓用 `--git separate`，根仓和各端分别完成首次提交，跳过 Git 初始化用 `--git none`。无需容器配置时指定 `--deploy none`。
- 在模板仓外默认使用固定发行版。需要当前维护分支的改动时，创建和补端均传 `--source /绝对路径/ddstarter`，保留同一份模板快照。具体差异见[维护记录](docs/progress/2026-12-B21-B23-history.md)。

## 启动后端和管理后台

后台登录时可点击验证码图片换一张。选中 Agent 且账号有对话权限时，默认打开新对话。其他情况进入工作台。登录前指定的站内页面优先。详见[后台登录与导航](docs/后台系统使用与升级.md#登录与导航)。

当前源码的系统设置保留菜单管理、角色管理、用户管理、操作审计和系统配置。在线会话并入用户管理，登录日志并入操作审计。后台不再提供会员管理和数据字典页面。

从 1.4.2 升级须先阅读[后台系统使用与升级](docs/后台系统使用与升级.md)，已有后台账号需要重新登录。

已有项目从 1.5.1 升级前，请核对[契约变更](docs/ConnectRPC架构决策与实施方案.md)并完成[菜单资源迁移](docs/后台系统使用与升级.md#菜单资源迁移)。新项目无需执行旧库脚本。

以下以 `mall/` 为例。准备 Go 1.24.2 或更高版本、MySQL 8+、Redis、Node.js 24 和 pnpm 10.11.0。前端仅在所选应用目录安装依赖。

### 登录页与品牌

本地源码模板的管理端登录页支持中英文和浅色、深色、跟随系统三种主题。登录页与导航共用 `admin_react/config/defaultSettings.ts` 中的项目名、Logo 地址和主色。默认图标位于 `admin_react/public/logo.svg`，更换品牌时请同时更新 `public/favicon.ico` 和 `public/icons/` 中的三种尺寸。已有项目不会自动覆盖自定义登录页。

### 直接启动

在新项目根目录运行 `ddstarter start`。首次启动 API 时使用 `DDSTARTER_INFRA_DIR` 指定的共享服务，否则使用项目独立 Docker 并初始化空库。已有自定义连接时直接启动应用，不建表。使用自备服务请先按下节配置。

重复启动时，若 API 配置仍与项目 Docker 配置一致，会自动启动已停止的数据容器。Ctrl+C 停止本次应用进程，数据容器保留。只启动应用可用 `ddstarter dev`。

`ddstarter start --dry-run` 可预览命令。`--targets admin` 只启动后台，指定 `--targets` 时只启动列出的应用。移动端默认使用首个已选平台，也可用 `--platforms weixin` 指定。

### 本地联启 AI 助手

同时选择 `api,admin,agent` 后，在启动终端导出 `DEEPSEEK_API_KEY`（也支持 `deepseek_api_key`），执行 `ddstarter start`。API、后台和独立助手默认使用 8080、8000、9081 端口。模型密钥只传给助手进程。超级管理员可访问 `/assistant`，普通账号仍需角色授权。缺少模型密钥时跳过助手进程，新模板的超级管理员可查看配置说明。

[聊天与历史对话](docs/M3后台助手使用说明.md#聊天与历史对话)支持侧栏搜索、Markdown、编辑提问和回复版本切换。已有助手库先按文档备份并升级会话表。

后台助手按当前账号权限自动发现已声明的系统工具。可试问“列出角色”或“把角色 88 的菜单改为 1、2”。写操作先生成草案，需本人在页面确认。详见[系统管理与审批](docs/M3后台助手使用说明.md#系统管理与审批)和[新增业务工具](docs/Agent架构与实施方案.md#新增业务工具)。

助手使用项目独立 MySQL 容器 `agent-db`（默认本机 13307），即使业务 API 使用共享服务也保持隔离。仅空库导入 `agent_go/scripts/init.sql`，非空库只检查表。项目签名密钥和助手库密码优先复用 `deploy/.env`，缺失时生成到项目根目录 `.env.agent`（0600）。不使用 Docker 时先手动准备助手库并导出 `AGENT_DSN`，CLI 不会自动修改该库的表结构。

仅启动 API 和后台用 `ddstarter start --targets api,admin`。外部 API 项目、独立部署及指定其他服务地址时按[助手说明](docs/M3后台助手使用说明.md)显式配置。

### 一键初始化

在生成项目根目录运行 `ddstarter setup`，选择方式并确认。新项目没有共享服务时，启动 Docker，确认本机端口 13306 和 16379 空闲，即可执行以下命令。

```sh
ddstarter setup --dry-run
ddstarter setup --yes
ddstarter dev
```

| 方式 | 行为 |
| --- | --- |
| `--mode docker` | 需要项目含 Docker 配置。使用项目独立 MySQL 和 Redis，生成 `deploy/.env`、API 配置、数据库账号和随机密钥，等待容器健康。首次初始化空库 |
| `--mode shared` | 复用已启动的 `../infra_docker`，可用 `DDSTARTER_INFRA_DIR` 指定可信目录。执行 `mysql/create-db.sh` 创建项目数据库和账号，项目 ID 最长 32 位，连字符转下划线。Redis 使用项目键前缀，共享密码仅在 `ddstarter dev` 启动 API 时注入 |
| `--mode manual` | 自备 MySQL 和 Redis。补齐 `api_go/config/config.yml`，填写连接并确认项目库为空后，执行 `ddstarter setup --skip-deps --init-db --yes` |
| `--mode deps` | 只按锁文件恢复依赖，适合 CI。可用 `--targets api,admin` 限定应用 |

交互模式会识别相邻的共享目录。无人值守的 `--yes` 仅自动使用显式指定的共享目录，否则优先选择独立 Docker。找不到 Docker 命令或项目没有部署配置时进入手动配置。已有 API 配置、外部连接变量或未选择 API 时，默认只安装依赖。可用 `--dry-run --json` 预览。

首次初始化创建管理员 `admin`。随机初始密码保存在项目根目录 `.env.admin`，登录后请修改并移除该文件。也可事先设置 `DDSTARTER_ADMIN_PASSWORD`（最多 72 字节），自设密码不写文件。私有文件权限为 0600，不提交到 Git。生产环境请使用独立配置和密钥。

`--skip-deps` 跳过依赖安装。`--infra` 仅补齐独立 Docker 配置并启动服务，可与 `--init-db` 同用。单独执行 `--init-db` 时请核对 API 配置和环境变量指向的目标库。非空库拒绝初始化，失败可能保留部分表，CLI 不清库或重置密码。选择助手源码时，Docker 和共享模式会额外准备助手独立库。

以下为手动操作步骤，已完成自动初始化可跳过配置和建库。

### 1. 配置本地环境

在 MySQL 中创建项目专用空库，默认库名为 `mall`。为项目分配独立的 Redis 前缀。

```sh
(cd admin_react && pnpm install --frozen-lockfile)
cp -n api_go/config/config.example.yml api_go/config/config.yml
chmod 600 api_go/config/config.yml
```

编辑 `api_go/config/config.yml`，核对数据库连接、库名、Redis 地址及前缀。请勿提交本地配置、密码或密钥。

### 2. 首次初始化

以下示例使用 zsh。在 api_go 目录启动服务时，debug 和 test 环境未配置 JWT 密钥会自动生成并复用 `.env.jwt`（权限 0600）。不要提交或删除该文件，换密钥会使已有登录失效。生产环境须显式设置 `DDSTARTER_MIDDLEWARE_JWT_KEY`（至少 32 字节），所有实例使用同一密钥。

```zsh
(
  set -e
  cd api_go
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

在生成项目根直接执行 `ddstarter add`，已安装项单独列出，菜单只允许增补。已包含移动端时可再次选择 mobile 添加未安装的平台。确认前可查看受影响的文件，取消不会修改项目。本地模板项目需要指定原模板目录。

在已有项目中先预览再写入。例如为 `mall` 加入官网，再分两次加入移动平台。

```sh
ddstarter add web --dry-run
ddstarter add web --yes
ddstarter add mobile --platforms weixin --yes
ddstarter add mobile --platforms android,ios --yes
ddstarter check
```

`add` 会复核原模板及受管文件。遇到版本、摘要或同名文件冲突，先检查差异并保留业务改动。使用本地模板创建时，补端也要传原来的 `--source`。新端需要单独安装依赖。

创建时，CLI 按模板清单检查交付文件。已有项目运行 `ddstarter start` 或 `doctor` 时，只核对项目声明、目录边界和各端的模块与包配置。`ddstarter check` 还会检查现有 Go 源码中残留的模板导入。删除或重命名业务文件后无需修改模板清单，但要同步更新引用。用 `ddstarter build --targets admin` 等命令验证实际构建。

## 用 Codex 开发

在 Codex 中打开**生成项目根目录**。让它读取项目约定，参考已有的角色管理实现。以下需求可以直接交给 Codex。

> 阅读 AGENTS.md 和 ddstarter.yaml。参考角色管理，新增商品分类列表和编辑功能。先列出契约、数据表、权限、后台页面的改动范围。只有获授权用户能编辑，并发修改时提示刷新。实现后补齐越权、重名和版本冲突测试，执行 ddstarter verify --targets api,admin，报告实际验证结果、跳过项和迁移步骤。

业务代码由 Codex 结合项目实现。CLI 负责项目生成、协议和模型同步、验证及部署。完整示例见 [Codex 开发指南](docs/Codex开发指南.md)。业务修复具有通用价值时，参考[模板反哺流程](docs/Codex开发指南.md#从业务项目反哺模板)。

## 命令速查

| 命令 | 用途 |
| --- | --- |
| `ddstarter --help` / `ddstarter version` | 查看命令和版本 |
| `ddstarter doctor --targets api,admin` | 检查模板或本地项目与工具版本 |
| `ddstarter info`、`ddstarter setup --dry-run` | 查看项目声明、预览依赖安装 |
| `ddstarter help self`、`ddstarter help completion` | 查看 CLI 升级、回退和补全 |
| `ddstarter check` | 检查当前项目声明和目录结构 |
| `ddstarter dev --targets api,admin` | 启动指定应用 |
| `ddstarter build --targets api,admin` | 构建指定应用 |
| `ddstarter verify --dry-run` | 预览所选应用的验证计划 |
| `ddstarter verify --targets api,admin --json` | 执行指定应用的验证，标准输出返回结构化结果 |
| `ddstarter verify` | 验证所有已选应用，首项失败后停止 |

### 协议和模型

当前源码模板只提交 Proto 契约、模块和生成配置。Go 通过 go.work 引用共享模块，前端通过 pnpm workspace 引用 `@ddstarter/proto`，移动端只引入轻量类型。生成目录 `proto/gen/` 由 Git 忽略。

默认创建和 `ddstarter setup --mode deps --yes` 自动生成。新克隆或用 `--skip-deps` 创建后先运行上述 setup。启动、开发和构建按需更新，分仓项目需按原目录检出根仓和所用应用。工具版本及离线准备见[协议生成](docs/CLI使用说明.md#协议生成)。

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

`verify` 会按端运行协议检查、测试、类型检查或构建。共享协议项目会重新生成所选端产物。应用依赖需提前安装，验证不会部署。

API 集成测试需要独立空库 `ddstarter_init_test`、`prime_role_test` 及专用 Redis。分别配置 `DDSTARTER_INIT_TEST_DSN`、`PRIME_ROLE_TEST_DSN` 和 `DDSTARTER_TEST_REDIS_PORT`。测试会写入数据，不能使用业务库。检查 JSON 中的 `missingIntegration`，缺少配置时即使命令成功，集成覆盖仍不完整。

## CLI 升级、回退和补全

首次安装按[安装指南](docs/releases/2.4.0/README.md)操作。自升级管理安装器创建的链接，默认前缀为 `~/.local`，自定义目录需传 `--prefix 绝对路径`。项目文件、模板及应用部署不随 CLI 切换。

先从可信发行清单核对版本和当前系统、架构对应的**二进制** SHA-256，分别设置 `CLI_VERSION`、`CLI_SHA256`。默认通过 Git SSH 获取 Codeup 的 `cli/v版本号` 标签，使用发行指定的 Go 工具链构建。可用 `--binary 文件路径` 指定本地发行文件，或用 `--offline` 仅切换到已安装版本。

```sh
ddstarter self upgrade --version "$CLI_VERSION" --sha256 "$CLI_SHA256" --dry-run
ddstarter self upgrade --version "$CLI_VERSION" --sha256 "$CLI_SHA256" --yes
ddstarter version
```

回退先执行 `ddstarter self rollback --dry-run`，核对版本后执行 `ddstarter self rollback --yes`。旧安装器只有版本记录时，需额外提供 `--sha256` 指定回退版本摘要。若已切到缺少 self 的旧版本，可从新版二进制的绝对路径再次运行回退。

补全脚本只输出到终端。按当前 Shell 选择一组命令，需长期生效可将对应命令加入个人启动文件。

```sh
# Bash
source <(ddstarter completion bash)

# Zsh，已有 compinit 时只需第二行
autoload -Uz compinit && compinit
source <(ddstarter completion zsh)
```

输入 `ddstarter create --preset ` 或 `ddstarter setup --targets api,` 后按 Tab 查看候选项。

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
CLI 和模板独立锁版，新项目默认使用模板 2.4.0。可选旧模板 `--template-version 2.3.0`、`--template-version 2.2.0`、`--template-version 2.1.0`、`--template-version 2.0.0`、`--template-version 1.5.1`、`--template-version 1.5.0`、`--template-version 1.4.2`、`--template-version 1.4.1` 或 `--template-version 1.2.1`，补端沿用项目声明。升级 CLI 不自动迁移已有项目。

**为什么离线创建失败？**
首次联网运行 `ddstarter doctor --template-version 2.4.0` 缓存发行模板，再在创建或增补时指定 `--offline`。预览不会填充缓存，Go、pnpm 和 Rust 依赖也需要分别准备。

**为什么助手入口不可用？**
先检查 `ddstarter start --dry-run` 是否包含助手，确认启动终端已导出模型密钥，重新启动后刷新后台。旧版 CLI 2.1 请按[助手说明](docs/M3后台助手使用说明.md)手动配置。会员侧另需启用会员助手开关并授予账号权限。

**如何回退 CLI？**
在包含 2.4.0 安装器的模板仓根目录执行 `sh scripts/install.sh --rollback`。需要本机已有上一个成功安装的版本。回退 CLI 不会修改业务项目或数据库。

## 专题文档

| 任务 | 详细说明 |
| --- | --- |
| 安装与项目管理 | [发行安装指南](docs/releases/2.4.0/README.md) · [CLI 使用说明](docs/CLI使用说明.md) · [多端使用说明](docs/M4多端模板使用说明.md) |
| 接口与权限 | [后端启动](docs/后端模板使用说明.md) · [协议迁移](docs/M2使用与迁移说明.md) · [权限设计](docs/ConnectRPC权限设计.md) |
| AI 助手 | [Agent 架构](docs/Agent架构与实施方案.md) · [后台接入](docs/M3后台助手使用说明.md) |
| 客户端 | [网站](docs/网站模板架构与实施方案.md) · [统一移动端](docs/统一移动端模板架构与实施方案.md) · [桌面工具](docs/Tauri桌面工具模板架构与实施方案.md) |
| 部署与维护 | [Docker 方案](docs/Docker打包与部署方案.md) · [发布与回滚](docs/M5发布与回滚.md) · [执行批次规划](docs/执行批次规划.md) |
