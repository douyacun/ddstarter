# DDStarter ConnectRPC 架构决策与实施方案

2026-12-16 · M2 系统模块已迁移。当前实现及兼容边界见 [M2 使用与迁移说明](M2使用与迁移说明.md)。

管理后台升级与智能助手交互见[前端升级与 Ant Design X 接入方案](前端升级与AntDesignX接入方案.md)。

## 1. 决策摘要

DDStarter 用于反复创建独立项目。启用完整云端能力时部署两个 Go 进程，业务系统按模块组织，Agent 独立开发和部署。普通请求在业务进程内完成，Agent 不可用时，登录及后台管理仍可使用。

| 决策 | 采用的方案 |
|---|---|
| 项目生成 | [DDStarter CLI 架构与实施方案](CLI架构与实施方案.md)定义项目声明、按端生成、契约更新和增量补端流程 |
| 对外业务接口 | 用 Protobuf 定义服务和消息，由 Connect-Go 注册到 Go 标准库 `net/http`。React 使用生成的 TypeScript 客户端调用 Connect |
| 业务实现 | `api_go` 内按业务模块组织。RPC 和 MCP 入口共用 Service、授权和事务逻辑 |
| Agent | `agent_go` 是独立 Go Module 和进程。引擎基于 Google ADK Go，业务项目独立构建和部署。API 通过 gRPC 调用其会话、运行和流式输出接口。Agent 通过 MCP 调用业务工具 |
| 桌面工具 | [Tauri 2 桌面模板](Tauri桌面工具模板架构与实施方案.md)，默认离线运行，按需接入会员、Agent 和独立处理程序 |
| 网站 | [Next.js + Tailwind CSS + shadcn/ui 网站模板](网站模板架构与实施方案.md)，公开站点与会员工作区按需生成，复用 Member 和 Agent 契约 |
| 统一移动端 | `mobile_uniapp` 共用 uni-app、Vue 3 和 TypeScript，微信小程序、Android 和 iOS 可独立选择、构建与发布 |
| 数据持久化 | 保留 MySQL、GORM Gen、Redis。数据库 Model 与协议消息分离，取消重复的通用 Entity 和 DTO |
| 特殊 HTTP 入口 | 图片验证码、文件传输、Webhook、健康检查和 MCP 按各自协议保留 HTTP 路由 |
| 服务拆分 | 需要独立扩容、发布或隔离故障时，按业务模块迁移到 gRPC。默认不引入独立网关、注册中心或消息队列 |

### 当前基线

系统模块以 `proto/` 为契约来源。`proto/gen/go/` 和 `proto/gen/ts/` 分别存放 Go 与 TS 生成代码。React 使用 Connect-Web，系统 RPC 使用 `internal/handler` 的应用逻辑。已移除重复 Entity，保留 GORM 模型。

各端生成代码随项目独立构建。系统、助手及会员按不同主体和入口鉴权。当前目录和发布边界见[M4 多端模板使用说明](M4多端模板使用说明.md)。

## 2. 请求如何流转

~~~mermaid
flowchart LR
    Web[React 管理后台] -->|Connect| RPC
    Desktop[Tauri 桌面工具] -.可选会员 RPC.-> RPC
    Site[Next.js 网站] -->|Connect| RPC
    Mobile[微信小程序 / Android / iOS] -->|Connect JSON| RPC
    subgraph API[api_go]
        RPC[业务 RPC 入口] --> Service[业务 Service]
        MCP[MCP Server] --> Service
        Service --> DAO[DAO]
        Chat[Agent 会话入口]
    end
    Web -->|Connect 服务端流| Chat
    Site -->|Connect 服务端流| Chat
    Mobile -->|任务查询或经验证的流式订阅| Chat
    Desktop -.可选云端任务.-> Chat
    Chat -->|gRPC| Agent[agent_go]
    Agent -->|MCP Streamable HTTP| MCP
    Agent --> Runtime[模型、Skills、会话与执行记录]
    DAO --> DB[(业务数据库)]
~~~

- **手动修改角色**。React 提交版本、角色字段和菜单选择。入口解析身份，Service 校验权限、锁定相关数据、检查版本、更新角色和菜单绑定。权限与绑定在同一事务提交后生效。
- **Agent 调用工具**。前端向 API 发起对话，API 把经过验证的任务上下文交给 Agent。Agent 按权限发现工具并调用 MCP。MCP 将工具参数转换成业务请求，调用与手工入口相同的 Service。结果按工具需要裁剪，再由 Agent 流式返回。
- **调用边界**。API 等待模型时不得持有业务事务。工具只调用确定的业务操作，避免递归启动同一任务。连接断开、显式取消和已提交写入分别处理。长任务恢复依赖运行 ID、已持久化状态及事件位置，流式连接本身不保证恢复。

## 3. 前期方案对比

### 3.1 部署与模块组织

| 备选 | 能解决什么 | 代价与结论 |
|---|---|---|
| 一个进程内嵌 Agent | 本地调用简单 | 模型执行与业务服务共享发布和故障范围，无法满足 Agent 独立维护的要求 |
| **模块化业务单体 + 独立 Agent** | 普通 CRUD 保持本地事务，Agent 独立扩容 | 默认采用。需要明确任务身份、超时、取消和工具授权 |
| 独立网关 + 核心业务服务 + Agent | 接入层和业务层可独立发布 | 每个新项目多维护一个服务，普通请求多一跳。出现实际隔离需求后再拆 |
| 每个模块一个微服务 | 各业务独立扩容 | 跨服务事务和部署成本高。用户、角色、菜单及策略先归入同一个 system 模块 |

业务数量增加时，先按模块组织代码和测试，再看独立发布频率、资源瓶颈与故障范围。单体增加实例前，要先验证验证码状态、权限变更可见性和会话是否支持多实例。

### 3.2 为什么选 ConnectRPC

| 方案 | 优点 | 对 DDStarter 的影响 |
|---|---|---|
| Hertz REST + 手写 JSON | 现有代码可直接运行，HTTP 调试直观 | 继续维护路由、Go 类型、React 请求和类型，拆分时还需要定义 RPC 契约 |
| Hertz REST + Kitex gRPC | 适合已有 REST 客户端和复杂内部服务治理 | 两套入口需要维护鉴权、错误、追踪与契约映射。迁移期可沿用 Hertz，默认不新增 Kitex |
| 原生 gRPC + gRPC-Web | 多语言 RPC 契约成熟 | 浏览器不能直接按原生 gRPC 调用。常见方案需要兼容代理或服务端支持，小程序还需单独适配 |
| **Connect-Go + net/http** | 同一组 Handler 接受 Connect、gRPC 和 gRPC-Web，普通 Connect 请求可用 JSON 调试 | 满足浏览器、移动端和服务间调用。需验证反向代理对 HTTP/2 和长流的支持 |

ConnectRPC 统一业务 RPC 入口，底层仍使用 HTTP。当前模板已移除 Hertz，验证码图片等专用 HTTP 路由由标准库承载。Kitex 支持多协议和服务治理，若以后确有 Thrift、特定治理体系或压测显示的性能需求，可按服务重新评估。当前没有证据表明更换框架会直接提升性能。

### 3.3 MCP、gRPC 与 SSE 如何取舍

| 方向 | 采用 | 取舍 |
|---|---|---|
| API 调 Agent | 稳定的 Agent Proto 契约，原生 gRPC 单次调用和服务端流 | HTTP + SSE 也能实现。统一 RPC 后，创建、查询、取消与事件类型可一起生成，无须另订一套 SSE 业务格式 |
| Agent 调业务 | MCP 的 `tools/list`、`tools/call` | 双向 gRPC 需要让 Agent 跟随每个项目更新业务客户端。MCP 允许按授权发现工具，Agent 核心不依赖业务 Proto |
| 浏览器接收 Agent 输出 | Connect 服务端流 | 前端按运行 ID 发起、消费和取消。浏览器链路与内部 gRPC 流由 API 衔接，保留背压、截止时间和取消信号 |
| MCP 传输 | Streamable HTTP | MCP 可在传输层使用 SSE。MCP 的工具发现和调用并不能替代产品自己的会话、执行历史、确认和恢复规则 |

## 4. 目录与职责

~~~text
ddstarter/
├── proto/                       # 契约与生成配置
│   ├── gen/                     # 本地生成 go、ts、mobile，Git 忽略
│   ├── common/v1/               # 已有多个消费者的公共消息
│   ├── system/v1/               # 登录、用户、角色、菜单
│   └── agent/v1/                # 通用会话、执行、事件、取消
├── api_go/
│   └── internal/
│       ├── modules/system/
│       │   ├── rpc/             # Connect 请求、响应与错误适配
│       │   ├── service/         # 授权、业务规则、事务
│       │   ├── dao/             # 查询和持久化
│       │   └── mcp/             # 明确开放的业务工具
│       ├── model/               # GORM Gen 生成
│       ├── mcp/                 # MCP 入口、身份与工具注册
│       └── agent/               # Agent 客户端与流转发
├── agent_go/                    # 独立运行时、模型、Skills、MCP Client、执行存储
├── desktop_tauri/              # 可独立生成的本地桌面工具
├── web_nextjs/                  # 可选官网、会员及 AI 工作区
├── mobile_uniapp/               # 微信小程序、Android、iOS 共用的可选移动端工程
├── admin_react/                 # 生成的 TS 契约、客户端配置与页面
├── cli/                         # 项目初始化和按目标生成
└── go.work                      # 本地联调
~~~

模板与 Agent 引擎在同一仓库维护，分别发布版本，各 Go Module 可独立构建。维护版生成项目携带完整引擎源码，在 `agent_go/` 下分别用 `config/`、`agents/`、`skills/` 维护配置、指令和技能，在 API 注册 MCP 工具。详见 [Agent 架构与实施方案](Agent架构与实施方案.md)。Agent 只引用通用 Agent 契约，不引用 `api_go/internal` 或项目业务消息。业务和 Agent 可以共用 MySQL 实例，分别管理数据和访问权限。Agent 不直接读写业务表。模板生成时记录版本、替换模块路径，排除本地配置、历史数据、构建产物和原仓库元数据。

## 5. Entity 怎样迁移到 Proto

### RPC 公共字段

系统、会员和助手的所有 RPC 使用 [公共消息](../proto/common/v1/base.proto)。字段号 255 专用于请求的 `common.v1.BaseParam base_param` 和响应的 `common.v1.BaseResp base_resp`。普通业务对象不添加这些字段。新增 RPC 一并运行 API 的 TestBaseFields。

- 请求可省略 `base_param`。其中的 `request_id` 只用于关联请求与响应，不能用于鉴权。Agent 顶层 `request_id` 仍是业务幂等键。重试可换关联标识，业务幂等键保持不变。
- 成功时服务端填入 200 并回传关联标识，服务端流的每一帧遵循相同约定。已有下游结果保留。失败沿用 Connect 错误及业务详情，不能依赖错误响应携带正常消息体。缺失 BaseResp 视为协议错误，API 不替下游补成功，客户端不接受缺失或无效的成功码。
- ProtoJSON 示例为请求 `{"baseParam":{"requestId":"trace-42"}}`，成功结果包含 `{"baseResp":{"code":"200","requestId":"trace-42"}}`。code 为 int64，用十进制字符串传输。0 表示未设置。
- 先升级独立引擎，再切换 API 与各端，避免旧引擎缺少公共结果。Web 登录代理只剥离令牌，保留 baseResp。
- 相对模板 1.5.1 有 7 个字段删除。Access 移除 method、path，MenuResource 移除 method，ListRolesRequest 和 ListUsersRequest 各移除 current、page_size。已保留字段名和编号。Buf 的 FILE 检查将报告这七项，属于破坏性变更。更新各端生成代码，分页改用 Page，升级前完成[菜单资源迁移](后台系统使用与升级.md#菜单资源迁移)。

### 业务消息设计

| 方案 | 问题或收益 | 决策 |
|---|---|---|
| 创建、更新、详情共用 Entity | 角色创建混入版本和统计字段，用户响应类型带有密码，DAO 还承担时间格式化 | 逐个用例迁移后删除旧类型 |
| 手写 DTO，再转换 Proto | 业务实现较独立，但相同字段和转换长期重复 | 仅在业务语义与协议明显不同时保留专用结构 |
| **Proto 请求和响应直接作为应用层输入输出** | Go 和 TS 共用契约，未来提取 RPC 时可复用 | Service 可以使用生成消息，HTTP 细节、Connect 包装、数据库事务留在各自边界 |

以角色管理为首个迁移样例，拆分 `CreateRole`、`UpdateRole`、`GetRole`、`ListRoles`、`DeleteRole`。各方法有独立请求和响应。创建不接受服务器生成的 ID，更新必须带详情版本，列表不携带完整授权树，详情包含菜单、版本和账号统计。用户查询响应从定义上排除密码及摘要。

- **Service** 接受 Go Context、可信操作者和业务消息，返回业务消息及业务错误。操作者由可信入口提供，跨进程后重新验证。生成的 Connect Handler 和 Client 在边界做适配，不要求本地实现依赖 `connect.Request`。
- **DAO** 接收持久化所需的 Model 或查询条件。字段映射、密码处理和时间展示从 DAO 移出。复杂查询可以有专用投影，具有独立行为的业务对象按需保留。
- **客户端迁移**。系统业务统一使用 ConnectRPC，管理端使用生成的消息类型，升级前替换旧 REST 调用。
- **字段语义**。ProtoJSON 默认 lowerCamelCase，64 位整数在 JSON 中使用十进制字符串。React 生成类型可能使用 bigint，ID 在表单边界统一转字符串，禁止经 JS Number 丢失精度。区分状态 0 与未传时用 optional。部分更新需区分菜单未传和显式清空，可用带存在性的消息包装或字段掩码，不能只依赖 repeated。
- **版本兼容**。字段编号不得复用，移除字段保留编号及名称。JSON 字段改名也会影响消费者。对照上个已发布版本检查二进制和 JSON 兼容性，破坏性变更按版本并行迁移。

## 6. 权限、错误与写入一致性

详细设计见 [ConnectRPC 权限设计](ConnectRPC权限设计.md)，其中列出全部存量资源映射、权限方案对比、切换条件和验收矩阵。

- **授权实现**。Proto 方法声明公开、登录或指定权限三种互斥模式。JWT 确认身份，轻量 RBAC 直接读取 MySQL 的有效角色、菜单和资源绑定。首版不引入权限缓存。
- **统一执行**。RPC 和 MCP 复用稳定业务编码，Service 校验数据范围与业务规则。MCP 额外受当前任务委托和确认范围限制。
- **统一判定**。B28 起，Connect、gRPC 和 MCP 工具复用轻量 RBAC。菜单资源只使用 RPC 完整方法名，业务层另行校验对象范围。
- **写入一致性**。保留角色行锁、版本检查、编码唯一约束及事务。角色版本冲突返回 Aborted 和 `ROLE_VERSION_CONFLICT`。响应丢失时先核对提交结果。

## 7. 多端协议生成与移动端包体控制

移动端共用业务页面和协议，平台差异集中在登录、文件、推送、支付、生命周期与传输适配。详见[统一移动端模板架构与实施方案](统一移动端模板架构与实施方案.md)。

仓库集中维护所有定义，构建时按客户端选择服务、方法和传递依赖。仓库总大小不能用于推断小程序包体积。

| 目标 | 生成和打包策略 |
|---|---|
| Go API | 生成业务消息、服务端及所需客户端。模块内本地调用，不经网络回环 |
| React 管理后台与 Next.js 网站 | 从同一 Proto 按端生成所需 TS 消息与服务定义，分别管理 Admin 和 Member 的身份上下文 |
| Tauri 桌面工具 | 本地版不生成云端客户端，联网版由 Rust 按需接入 Member 和 Agent 契约 |
| 统一移动端 | 仅生成所需的 ProtoJSON 类型和轻量调用函数，普通请求走 `uni.request`，微信专属能力按需使用 `wx.request`。不引入完整 JS Protobuf 运行库 |
| Agent | 只生成通用 Agent 协议，业务能力由 MCP 发现 |

三端普通调用使用 POST、`Content-Type: application/json`、`Connect-Protocol-Version: 1` 及完整 RPC 路径。类型声明编译后消除，实际请求函数、默认值处理和公共封装仍占体积。生成器需验证字段名称、缺省值、枚举、64 位整数与错误响应，不能直接把二进制消息的 TS 类型当 JSON 类型。

微信小程序的首页和登录所需调用留在主包，其他方法随所属分包生成。禁止由主包统一导入所有服务。以微信开发者工具的生产构建分析为准，分别记录主包与每个分包的大小及公共依赖变化，按各包不超过 2 MB 验收。没有真实构建数据前不宣称达标。

Android 和 iOS 分别评估安装包体积、启动耗时和内存占用。三端逐一验证 AI 长流分块、帧解析、取消和断线恢复。普通 JSON 封装仅覆盖单次响应，无法可靠接收流时使用任务查询。

## 8. 迁移顺序与验收

历史实施记录见 [DDStarter 执行批次规划](执行批次规划.md)。下表列出协议迁移顺序，CLI 的本地生成和双项目验收提前在现有模板上开展，迁移后重复验证。

| 顺序 | 最小完整工作 | 通过条件 |
|---|---|---|
| 1. 固定基线与工具链 | 保存现有登录、角色、菜单、用户及错误契约样例。评估 Buf、Go Protobuf、Connect-Go、TS 生成插件和客户端依赖 | 依赖审批完成后锁定版本。干净检出能重复生成，Go 与 TS 可构建，协议兼容检查可复现 |
| 2. 角色纵向迁移 | 从角色详情和更新开始，打通 Proto、Service、Connect、React，继续完成列表、新增、删除。Connect 和 gRPC 复用业务实现 | 两种协议读写结果一致，旧版本冲突、重复编码、越权、空菜单和撤权均有回归 |
| 3. 系统模块迁移 | 迁移登录、当前用户、用户管理、菜单、权限及日志追踪。保留验证码等 HTTP 入口 | 管理端登录、退出、分页、权限树和修改密码通过。普通账号权限不扩大，响应无敏感字段 |
| 4. Agent 与 MCP | 独立 Agent 进程，先接一个只读工具和一个需授权的写操作。验证单次调用和服务端流 | 手动与工具执行结果一致。取消、超时、重复投递及未授权调用可验证，Agent 停机不影响普通 API |
| 5. 模板生成与发布 | 同版本生成两个独立项目，检查模块路径、密钥、数据库和 Redis 前缀隔离。移动端按目标检查微信分包、App 签名安装和真机恢复 | 新项目可在没有原工作区的环境独立构建和启动。升级前确认旧 REST 客户端已迁移 |

迁移期间按模块切换入口，保留可回切的旧客户端和服务版本。回切只改变后续流量，不能重复提交结果未知的写请求。旧版不能读取新数据时先解决数据兼容性，再切换。当前 API 可使用 Go 1.24.13 或 1.27.5，Docker 构建保留固定版本。

## 9. 将来怎样拆成分布式服务

以订单模块为例，仅在真实项目出现独立扩容、发布或故障隔离需求时执行。

1. 先列出模块拥有的表、跨模块 DAO 访问、事务和授权依赖。当前 `cli.Session(ctx)` 可在本地传递事务，无法跨进程延续。强一致操作优先保留在同一服务。
2. 在真实跨模块调用处提取小接口，保留本地实现。远程适配器复用同一 Proto，负责身份传递、截止时间、错误和结果转换。
3. 独立部署服务，验证网络、HTTP/2、权限和数据归属。对照只读结果，写入保持唯一权威执行方。需要跨服务一致性时再按业务确定幂等和补偿方式。
4. 通过依赖注入切换本地或远程实现，分批观察错误率、延迟与业务结果。远程超时不得自动回退本地重写。确认数据和旧版本兼容后才能回切。

配置只负责选择已经实现并验证的调用方式。首次拆分仍要完成服务部署和数据验证。默认模板不为每个 DAO 创建接口，不提前建设分布式事务或通用服务提取工具。

## 10. 规范依据

- [Connect 协议](https://connectrpc.com/docs/protocol/)与 [Connect-Go 实现](https://github.com/connectrpc/connect-go)说明普通 JSON 调用、服务端流、协议兼容和标准 HTTP 集成。
- [浏览器传输选择](https://connectrpc.com/docs/web/choosing-a-protocol/)与 [gRPC-Web](https://github.com/grpc/grpc-web)说明浏览器客户端和代理的差异。
- [ProtoJSON 映射](https://protobuf.dev/programming-guides/json/)与[字段存在性](https://protobuf.dev/programming-guides/field_presence/)用于检查前端兼容。
- [MCP 工具](https://modelcontextprotocol.io/specification/latest/server/tools)与[传输规范](https://modelcontextprotocol.io/specification/latest/basic/transports)用于约定工具发现、调用和传输。
- [微信小程序分包说明](https://developers.weixin.qq.com/miniprogram/dev/framework/subpackages/basic.html)用于发布前复核包体限制。
