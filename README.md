# DDStarter

**用 Go 和 React 搭建带 AI 助手的业务系统。** 从 API 和管理后台起步，按需加入网站、微信小程序、Android、iOS 和桌面工具。CLI 生成可独立开发、构建和部署的项目源码。

[GitHub v0.1.1](https://github.com/douyacun/ddstarter/releases/tag/v0.1.1) · [整体架构](#整体架构) · [AI Agent](#ai-agent) · [运行截图](#运行截图) · [快速开始](#快速开始) · [使用手册](docs/使用手册.md)

例如，管理员可以在对话中查询一个角色的菜单权限，在右侧工作台勾选要调整的范围，核对变更后再确认。**助手只能调用当前账号有权使用的工具，最终写入由业务 API 决定。**

![后台助手查询角色权限，右侧工作台展示已授权菜单和可调整的权限树](docs/images/workspace.png)

## 整体架构

默认项目把系统管理和业务模块放在同一个 Go API 进程中。选择 `agent` 后，独立的 Agent 进程负责模型调用、工具调度和会话恢复。客户端始终通过业务 API 访问助手，模型凭据留在服务端。

```mermaid
flowchart TB
    Admin["管理后台 · React"] -->|ConnectRPC| API
    Clients["网站 / 移动端 / 桌面端"] -->|用户登录| API
    API["api_go · 业务 API"] --> RBAC["身份认证 · RBAC · 业务规则"]
    RBAC --> DB[("业务 MySQL")]
    RBAC --> Cache[("Redis")]
    API -->|gRPC 签名委托| Agent["agent_go · Google ADK"]
    Agent -->|MCP 发现与调用工具| API
    Agent --> Model["模型 · 默认 DeepSeek"]
    Agent --> Store[("助手 MySQL")]
    Agent -. 可选追踪 .-> Trace["Langfuse"]
    Proto["proto · Protobuf 契约"] -. 生成服务接口 .-> API
    Proto -. 生成通信类型 .-> Agent
```

实线表示运行时调用，虚线表示代码生成或可选追踪。图中展示启用助手后的组合。网站、移动端和桌面端默认支持用户登录。

| 目录 | 技术与职责 |
| --- | --- |
| [proto](proto/) | Protobuf 定义 RPC、权限和 MCP 工具契约，Buf 生成 Go 与 TypeScript 代码 |
| [api_go](api_go/) | Go、ConnectRPC、GORM。管理用户、角色、菜单、审批与审计，持有业务数据 |
| [agent_go](agent_go/) | Google ADK Go。一个运行时承载多个助手入口，独立保存会话、运行记录和事件 |
| [admin_react](admin_react/) | React、Umi、Ant Design、Ant Design X。侧栏导航、系统管理、对话与工作台 |
| [web_nextjs](web_nextjs/) | Next.js、Tailwind CSS、shadcn/ui。带用户登录的动态站点 |
| [mobile_uniapp](mobile_uniapp/) | uni-app、Vue 3。共用移动端源码，分别构建微信小程序、Android 和 iOS 资源 |
| [desktop_tauri](desktop_tauri/) | Tauri、React、Rust。提供本地文件操作和用户登录 |
| [infra_docker](infra_docker/README.md) | 单机独立部署，初始化后在服务目录执行 make deploy |
| [cli](cli/) 与 [deploy](deploy/) | 项目生成、增补应用、协议生成、验证与 Docker 部署 |

### 为什么统一协议

以新增一个查询为例，先在 [系统协议](proto/system/v1/system.proto) 定义字段和访问权限，再实现 Go 方法。后台通过 `@ddstarter/proto` 引用生成类型，Go 模块通过 `go.work` 共享协议。仓库只维护协议源文件、生成配置和依赖锁。

ConnectRPC 在同一组处理器上支持 Connect、gRPC 和 gRPC-Web。当前业务 API 可以整体部署。将来某个模块需要独立扩容时，可以沿已有服务边界拆分，再配置路由、认证和服务间调用。CLI 不会自动拆分业务服务。

## AI Agent

### 从接口到可用工具

1. **声明能力。** 在 Proto 中显式标注工具、输入输出和权限。API 根据描述符生成 JSON Schema。普通 RPC 默认不会开放给模型。
2. **按用户发现。** 后台主助手通过 MCP 的 `tools/list` 获取本轮授权工具。新增已标注且已实现的方法后，重新生成协议并部署，无需维护第二份工具注册表。
3. **按入口隔离。** [助手配置](agent_go/agents/) 指定模型、技能和工具范围。[Skills](agent_go/skills/) 描述业务步骤与何时追问。会员助手不能继承后台管理权限。

### 从对话到提交

**Chat** 用 Ant Design X 展示对话和执行记录。**Workspace** 用 A2UI 描述结果卡片，前端只渲染已注册组件。角色快照和菜单差异来自工具返回的数据。切换视图不会重跑任务。

下面以“调整角色 88 的菜单权限”为例。用户可以先查看结果，再决定是否修改。

```mermaid
sequenceDiagram
    participant C as 管理员与工作台
    participant A as 业务 API
    participant G as Agent 引擎
    C->>A: 查询角色 88 的菜单权限
    A->>G: 校验身份和权限后，签名委托任务
    G->>A: MCP 发现工具并调用 read_role
    A-->>G: 返回角色快照和版本
    G-->>A: 生成文本与 A2UI 事件
    A-->>C: 展示权限树
    C->>A: 调整勾选，申请生成草案
    A->>G: 校验并转发工作台动作
    G->>A: MCP 调用 draft_role_menus
    A-->>G: 保存草案，返回变更摘要
    G-->>C: 经 API 展示差异与有效期
    alt 本人确认并通过验证
        C->>A: ConfirmRun
        A->>G: 转发已验证的决议
        G->>A: 使用原审批标识回调提交
        A->>A: 复核权限、有效期和版本，记录审计
        A-->>G: 返回执行回执
        G-->>C: 经 API 展示最终结果
    else 拒绝或过期
        Note over C,G: 原草案不生效
    end
```

- **确认与授权分开。** 在聊天里回复“同意”不会写库。即使本人已确认，权限被撤销、版本冲突或草案过期仍会阻止提交。结果不明时先查原运行回执。
- **显示与执行分开。** 后台工作台默认开启，设置 `DDSTARTER_AGENT_A2UI=0` 并重启 API 可关闭。会员工作台独立控制，默认关闭。
- **时间与追踪。** 每轮模型请求附加北京时间，保留历史原文。Langfuse 可选，本机回环地址默认采集提示词、对话与工具调用，远程和部署环境默认只导出元数据。模型请求移除 ADK 自动添加的身份段落。只读查询在聊天中保留正文，点击入口查看工作台表格。开启正文采集时，ui_action 记录动作名、实际工具参数、公开结果与最终回复，写入结果未知时仅记录输出状态。每次卡片写入生成一个 a2ui.publish 子跨度，记录工具名、帧数和提交状态。开启正文采集时，输入为工具名和卡片公开数据，输出为按提交顺序排列的三帧 JSON 指令，写入失败仅输出失败标记。正文统一脱敏并限制长度。业务操作审计由 API 记录。

[新增业务工具](docs/Agent架构与实施方案.md#新增业务工具) · [权限设计](docs/ConnectRPC权限设计.md) · [助手部署与追踪](docs/M3后台助手使用说明.md)

## 运行截图

以下截图来自生成项目的实际运行界面，使用隔离测试库和合成会话。手机截图为 390 × 844 的浏览器触屏模拟。

| 登录 | 系统管理 |
| --- | --- |
| [![登录页的主题、语言和图片验证码](docs/images/signin.png)](docs/images/signin.png) | [![菜单管理的树形表格与操作入口](docs/images/menu.png)](docs/images/menu.png) |

| 桌面对话 | 手机对话 |
| --- | --- |
| [![查询角色后生成创建草案，用户已拒绝](docs/images/chat.png)](docs/images/chat.png) | <img src="docs/images/phone.png" width="230" alt="手机端展示同一会话与拒绝结果"> |

## 快速开始

以下命令使用 GitHub 正式标签。准备 Git、Python 3.9+、Go 1.27.5、Node.js 24、pnpm 10.11.0 和 Docker Compose。请在准备存放项目的父目录执行。

```sh
git clone --branch v0.1.1 https://github.com/douyacun/ddstarter.git
(cd ddstarter/cli && go build -trimpath -o bin/ddstarter .)
export PATH="$PWD/ddstarter/cli/bin:$PATH"

ddstarter create demo --template-version 0.1.1 \
  --module example.org/demo --targets api,admin,agent --yes
cd demo
ddstarter start
```

要体验 AI 对话，请在启动前通过终端环境提供 `DEEPSEEK_API_KEY`。未提供时跳过助手进程，API 和后台仍可使用。首次启动默认用 Docker 准备本地服务并初始化空库。

打开启动输出中 `admin` 对应的管理后台地址，默认账号为 `admin`，随机初始密码见项目根目录的 `.env.admin`。登录后修改密码并移除该文件。可以先问助手“列出当前可用的角色”，验证只读查询。

CLI、模板和 Agent 统一使用 GitHub 版本号。可从 [v0.1.1 发行页](https://github.com/douyacun/ddstarter/releases/tag/v0.1.1) 下载 CLI，查看[安装和升级说明](docs/releases/0.1.1/README.md)。使用本地源码创建的项目，补端时继续传入原目录的 `--source`。

## 继续开发

| 我想做什么 | 从这里开始 |
| --- | --- |
| 选应用、配置数据库、增补客户端或排查启动问题 | [使用手册](docs/使用手册.md) · [CLI 参考](docs/CLI使用说明.md) |
| 新增接口、更新协议和数据库模型 | [后端开发](docs/后端模板使用说明.md) · [ConnectRPC 架构](docs/ConnectRPC架构决策与实施方案.md) |
| 管理菜单、角色和操作权限 | [后台系统](docs/后台系统使用与升级.md) · [审批流程](docs/M3后台助手使用说明.md#系统管理与审批) |
| 新增助手、技能或交互卡片 | [Agent 架构](docs/Agent架构与实施方案.md) · [A2UI 双模式](docs/A2UI与Chat及Workspace双模式方案.md) |
| 开发网站、移动端和桌面工具 | [多端指南](docs/M4多端模板使用说明.md) · [移动端构建](docs/统一移动端模板架构与实施方案.md) |
| 用 Codex 开发并检查改动 | [开发指南](docs/Codex开发指南.md) · [项目约定](AGENTS.md) · [响应式与国际化 Skills](.agents/skills/) |
| 构建镜像、部署与回退 | [Docker 部署](docs/Docker打包与部署方案.md) · [发布与回滚](docs/M5发布与回滚.md) |
