# DDStarter Agent 架构与实施方案

2026-12-18 · 维护版已将项目配置和运行时合入 `agent_go/`。一个 Go 模块、一份镜像可提供多个对话入口。默认使用 Google ADK Go 和 DeepSeek，保留 [A2UI 双模式](A2UI与Chat及Workspace双模式方案.md)、[权限设计](ConnectRPC权限设计.md)及原有会话协议。启用步骤见 [后台助手使用说明](M3后台助手使用说明.md)。

**版本边界**　模板 2.2.0 配套 Agent 0.6.0。升级已有助手库前按[发行说明](releases/2.2.0/README.md)检查软删除和会话分支字段。模板 1.5.0 配套 Agent 0.5.0 和配置 v3。正式版模板 1.4.2 配套 Agent 0.4.0，继续使用旧目录和配置。请勿将 v3 配置挂载到旧镜像。

## 1. 交付方式

**模板 1.5.1 按项目交付完整引擎源码。** 选择 agent 时生成独立模块，项目自行开发、构建和部署。正式模板 1.5.0 仍按原快照分发，已有项目不会自动覆盖。

| 选择 | 收益与代价 |
|---|---|
| 每个项目复制 Agent 源码 | 可随意定制，但 ADK 升级、故障修复需要在多个分支重复维护 |
| 所有项目共用一个运行实例 | 节省实例资源，需要额外处理跨项目隔离、配额竞争和统一升级 |
| 一份引擎镜像，各项目独立运行 | 统一修复和发布，版本、模型、数据与故障独立。每个项目承担一个 Agent 部署单元 |

~~~text
agent_go/
  AGENTS.md                      CLI 按目标裁剪项目指南
  config/config.yaml             模型别名、预算、可见入口
  agents/{admin,member}.yaml     每个助手的指令、技能和工具
  skills/<名称>/SKILL.md         共享或专用技能
  main.go                        服务启动、配置检查、探针入口
  internal/
    config/  agents/             版本兼容、入口树和快照校验
    transport/                   gRPC 路由、公共参数和健康检查
    app/                         会话、任务调度、审批和恢复
    adkruntime/                  ADK 节点装配、Runner 和回调
    models/  mcps/               DeepSeek 模型适配和 MCP 客户端
    delegation/  contract/       委托签名、公共错误和摘要
    storage/  a2ui/              数据与文件存储、可信界面投影
  gen/                           生成的协议代码
  scripts/init.sql               引擎数据库初始化
~~~

生成项目携带源码、依赖锁、架构检查、测试样例、协议生成配置、建表脚本和开发指南。按受众裁剪助手与技能。启用 Docker 时同时交付 Dockerfile 和编排。配置、助手和技能分别只读挂载到 `/config`、`/agents` 和 `/skills`，模型凭证由部署环境提供。各项目独立配置数据库账号、存储目录、模型用量和委托范围。可以共用 MySQL 实例，但 Agent 不直接读写业务库。

## 2. 调用链与职责

~~~mermaid
sequenceDiagram
    participant U as Web / 移动端 / 桌面端
    participant A as api_go
    participant E as agent_go
    participant R as ADK Runner
    U->>A: CreateRun
    A->>E: gRPC 创建任务并传递可信身份
    E->>E: 持久化任务和输入引用
    E-->>A: run_id
    A-->>U: run_id
    E->>R: 后台执行
    U->>A: StreamEvents(run_id, after_sequence)
    A->>E: 订阅事件
    R->>A: MCP 调用业务工具
    A->>A: 校验委托、用户权限及数据范围
    A-->>R: 返回必要的结构化结果
    R-->>E: ADK 事件
    E-->>A: 持久化后的公开事件
    A-->>U: Connect 服务端流
~~~

| 组件 | 负责 | 边界 |
|---|---|---|
| api_go | 对外 Connect 入口、身份和授权、业务 MCP Server、数据校验、事务、确认与幂等 | 不维护第二份对话历史，不在模型执行期间持有数据库事务 |
| agent_go | 配置加载、模型选择、运行调度、会话归属、流式事件、恢复、用量 | 只依赖通用 Agent 协议，禁止引用业务模块、业务 Proto 或 DAO |
| Google ADK | Runner、LLM Agent、模型接口、Session、工具调用、Skills 和上下文处理 | 优先复用现有实现，避免重复开发 Agent 循环 |
| 项目维护者 | 指令、分析方法、业务 Skills、模型及 MCP 选择 | 金额、权限、状态变更和写入约束由业务代码执行，不能只写在提示词里 |

Agent 停机时仅影响相关入口，API 的登录和普通 CRUD 不依赖 Agent 在线。API 调用 Agent 使用原生 gRPC，浏览器使用 Connect。[统一移动端模板架构与实施方案](统一移动端模板架构与实施方案.md)规定微信小程序、Android 和 iOS 分别验证 StreamEvents。无法可靠接收长流时通过 GetRun 和 GetSession 读取状态和结果，回到前台先校验身份与会话归属。Agent 调用业务使用 MCP Streamable HTTP，业务工具不能递归启动同一任务。

## 3. 配置、模型与技能

[配置清单](../agent_go/config/config.yaml) 的 `entries` 按展示顺序引用助手文件名，省略 `.yaml`。默认 `admin` 对应 [assistant](../agent_go/agents/admin.yaml)，`member` 对应 [member](../agent_go/agents/member.yaml)。`name` 绑定会话和 ADK AppName。更换展示文案用 `description`，保留原名称。

### 新增一个入口

在 `agent_go/agents/reviewer.yaml` 定义审阅助手。

~~~yaml
# 后台文本审阅助手，仅处理用户提供的文本。
name: reviewer
audience: admin
description: 文本审阅助手
model: flash
instruction: 检查用户提供的文本，列出歧义并给出修改建议。
skills: [common]
~~~

将 `reviewer` 加到顶层 `entries`，在项目根执行下方校验并重启。后台新建对话时可选择该入口。已有会话保持原助手。只增加业务项目配置时无需重新构建引擎。若要把新助手作为模板默认值分发，还要更新 CLI 清单、入口裁剪与测试。

~~~sh
(cd agent_go && AGENT_CONFIG=config/config.yaml go run . check-config)
~~~

### 改为内部协作

从 `entries` 移除 `reviewer`，在 `agents/admin.yaml` 中添加以下内容。

~~~yaml
sub_agents:
  - file: reviewer
    as_tool: true
~~~

- `as_tool: true` 将审阅助手注册为工具。主助手提供任务描述，接收结果并继续回答。只给子助手传递所需内容。
- `as_tool: false` 或省略该项时，使用 ADK 原生移交，专业助手在同一会话接手。调用和移交由模型依据描述和指令选择。
- 只有根节点能经 ListAgents 列出并创建会话。Chat 和 Workspace 是同一会话的两种呈现方式。子节点必须与父节点同受众，各自声明模型、技能和工具。跨入口复用知识请共用 Skill。
- `file` 引用 `agents/` 下的文件名，省略 `.yaml`。名称使用小写字母开头的小写蛇形标识，节点名全局唯一，不能重复挂载或循环引用。配置未知字段、未注册模型、无效引用或能力冲突都会阻止启动。

### 能力与预算

| 声明 | 执行边界 |
|---|---|
| `instruction`、`skills` | 在 YAML 内声明指令，再依序拼接 `skills/<名称>/SKILL.md`。只读 UTF-8，每份及组合后均不超过 16 KiB |
| `tools` | 仅后台可用。固定连接 API 内网 MCP，允许列表与账号实际权限取交集。工具实际存在性由业务 API 在运行时确定 |
| `audience: member` | 仅允许 `common`、`member` 和 `member_` 前缀技能，整棵树禁用业务工具 |
| `runtime` | 全树共享时限和模型调用次数，按节点记录实际模型和用量。输出限制按单次模型请求生效。范围见[运行配置](M3后台助手使用说明.md#4-运行配置与升级) |

模型密钥、服务地址和委托身份由运行环境管理。仅受信任的业务工具回执能触发审批与业务卡片。界面动作额外复核入口自身的工具白名单，只有子节点拥有某工具时，不能从入口直接执行该动作。

### 进程与升级

无参数启动 `agent_go`，每个助手库只运行一个实例。RPC 服务与异步任务池共用进程。`runtime.workers` 控制并发数。启动时先获取 MySQL 命名锁，再恢复任务。实例失去锁连接即退出。

使用早期 v3 的项目需把 `agent_go/config/` 下的 `agents/`、`skills/` 上移到 `agent_go/`，保留原清单位置，同时更新 Compose 挂载并[离线校验](M3后台助手使用说明.md#4-运行配置与升级)。

v1、v2 项目可保留原挂载并先升级引擎，v1、v2 继续沿用旧摘要算法。切换 v3 前先处理在途任务，备份旧配置与挂载，保留原助手名称。将模型和预算移到总清单，拆出各节点与技能，按上面的三个目录分别挂载，校验后重启。总清单、可达节点、指令和引用技能均参与版本摘要，变更可能使旧排队任务或待确认操作失效，已提交决议继续核对回执。回退时同步恢复旧镜像、目录和挂载。此次无需修改表结构。

## 4. 生命周期与数据归属

一次 Session 包含多轮 Run。一次 Run 对应一次用户提交，允许多个模型调用、工具调用和确认过程。ADK 的 invocation ID 用于关联底层执行，不假定它与产品 run_id 永远一一对应。

| 对象 | 权威数据与关键约束 |
|---|---|
| Session | 优先使用 ADK Database Session 保存会话历史、事件和状态。按项目、用户、助手和会话核对归属，标题等展示信息按 ADK 实际能力补充 |
| Run | 引擎记录所属会话、提交去重键、输入引用、当前状态、配置版本、执行预算及终止原因。ADK 会话记录不能单独证明后台任务仍在执行 |
| Event | ADK 事件负责对话上下文。对外 RunEvent 仅保存可展示、可重放的增量和状态，使用运行内递增序号。重放记录可限期清理 |
| Tool Call | 记录调用 ID、工具名、耗时、状态及业务操作引用。业务系统持有实际提交结果，引擎不凭模型回复推断成功 |
| Confirmation | 业务系统持有待确认对象、参数摘要、目标版本、有效期和提交回执。引擎持久化用户决议和确认引用 |
| Artifact | 保存归属、版本、类型、大小和存储引用。首版使用独立持久卷，授权后上传或下载。会话中仅传引用 |
| Usage | 按实际模型调用记录供应商、模型、输入和输出 Token、耗时及调用 ID。缺失用量记为未知，重复投递不重复计费 |
| Memory | 首版仅保留会话上下文。跨会话记忆需另行定义用户授权、删除规则和隔离方式 |

**存储原则**。先验证 ADK 的 MySQL 会话实现，再决定扩展字段。默认只为 ADK 缺少的持久任务状态和可重放事件增加存储。用量优先从去重后的调用事件汇总。不得为前端再复制一套完整的消息、工具结果和确认记录。

### 运行状态

~~~mermaid
stateDiagram-v2
    [*] --> QUEUED
    QUEUED --> RUNNING
    QUEUED --> CANCELLED
    RUNNING --> WAITING_CONFIRMATION
    WAITING_CONFIRMATION --> DECIDING: 有效确认
    DECIDING --> COMPLETED: 已提交
    DECIDING --> FAILED: 明确拒绝
    WAITING_CONFIRMATION --> CANCELLED: 用户停止
    WAITING_CONFIRMATION --> REJECTED: 用户拒绝
    WAITING_CONFIRMATION --> EXPIRED: 确认过期
    RUNNING --> COMPLETED
    RUNNING --> FAILED
    RUNNING --> CANCELLED
    RUNNING --> INTERRUPTED: 进程中断
    QUEUED --> INTERRUPTED: 配置已变化
~~~

| 情况 | 处理约定 |
|---|---|
| 创建与重复提交 | 先检查会话归属和助手权限。相同用户、会话和请求键对应同一 Run，参数冲突明确拒绝。保存可恢复输入并提交后才返回 run_id |
| 同一会话并发 | 首版同一会话只允许一个未终结的 Run，包括等待确认和中断待核对。通过数据库事务或等效原子约束处理竞争。重复提交先返回原任务，其他提交提示当前任务未结束 |
| 后台执行 | 进程内任务池从持久化队列领取任务。取消请求直接通知本进程中的执行者 |
| 页面关闭、网络中断 | 只停止订阅，任务继续。重新验证归属后按序号补发。慢消费者不能阻塞 Runner 或造成无界内存增长 |
| 用户主动取消 | 持久化取消意图，停止后续调度并请求中断模型及工具。确认停止后写终态。若取消与完成竞争，只接受一次终态转换。已提交的业务动作不会随取消回滚 |
| 进程重启 | 重新领取待执行任务，保留待确认任务。对失去执行者的任务先标记中断，核对 ADK 历史、业务操作引用及确认状态。仅从已验证的安全边界继续，结果未知时禁止盲目重放写工具 |
| 终态发布 | 任务状态与对应公开终态事件一致提交。发生 ADK 落库与产品状态不一致时按执行引用核对，不能仅凭部分文本标记成功 |

断线重连解决“用户没看到哪些事件”，进程恢复解决“任务执行到了哪里”。首版不承诺任意模型调用可从中间 Token 继续，也不承诺外部工具天然只执行一次。

## 5. 通用 Agent 协议

协议位于 `proto/agent/v1/`。外部调用由 api_go 验证用户，内部客户端传递可验证、限时、限范围的身份与任务委托。客户端提供的 session_id、run_id 或文件 ID 均不能单独证明访问资格。

| RPC | 主要语义 |
|---|---|
| ListAgents | 仅返回当前用户可用的助手及公开描述 |
| CreateSession / ListSessions / GetSession | 创建、分页列出和读取本人会话，返回历史与当前运行摘要 |
| CreateRun | 提交会话、消息、附件引用和请求去重键，返回 run_id 与状态 |
| GetRun | 返回当前状态、最新序号、可展示结果或失败原因、待确认引用 |
| SubmitUIAction | 仅后台显式开启，核对原查询卡片和修订后重查或生成草案，同键重试返回已有运行 |
| StreamEvents | 服务端流，按 run_id 和 after_sequence 返回严格晚于游标的事件，完成后关闭 |
| CancelRun | 幂等申请取消，返回实际状态，重复调用不得把已完成改成已取消 |
| ConfirmRun | 接收业务系统已核验的决议引用，匹配原运行和待确认动作后继续或终止。不得直接相信客户端布尔值 |
| UploadFile / DownloadFile | 会话内 UTF-8 文本文件和回复产物，按归属与内容摘要校验 |

### 事件与恢复

以下名称表示展示语义。M3 发送完整 snapshot 和合并的 delta，工具、用量、确认、产物及终态随快照更新。公开事件用 `oneof` 表达载荷，公共字段包含 run_id、sequence 和发生时间。序号从 1 开始，游标 0 表示从头读取。

| 事件 | 允许展示的信息 |
|---|---|
| RUN_STARTED、TEXT_DELTA | 运行开始及面向用户的增量文本 |
| TOOL_STARTED、TOOL_COMPLETED | 工具显示名、执行进度、脱敏结果摘要和状态 |
| CONFIRMATION_REQUIRED | 业务系统生成的操作摘要、影响范围、有效期及确认引用 |
| ARTIFACT_CREATED、USAGE_UPDATED | 产物引用和允许公开的用量 |
| RUN_COMPLETED、RUN_FAILED、RUN_CANCELLED、RUN_INTERRUPTED | 完成结果、稳定原因或待核对状态。模型中断为本次终态，未决写入保持 deciding |

先持久化再发布，可合并相邻文本片段。使用同一游标读取历史和追赶实时事件，避免回放转实时期间丢失消息。客户端按 `(run_id, sequence)` 去重。游标超出保留期时明确返回需要重同步，客户端先获取带一致序号的结果快照，再从该序号继续。禁止向客户端透传 ADK 原始事件、内部推理、模型凭据或完整敏感工具参数。

## 6. MCP 授权与人工确认

### 新增业务工具

[角色工具契约](../proto/mcp/v1/role_tools.proto) 是工具元数据和输入输出字段的唯一来源。API 启动时读取编译进程序的描述符，生成 `inputSchema`、`outputSchema` 和只读提示。模型看不到授权方法列表。工具方法只描述 MCP 数据，不提供独立 RPC 入口，身份和运行编号来自签名委托。

| 工具 | 授权方法 | 行为 |
|---|---|---|
| `read_role` | GetRole | 返回角色编号、名称、菜单编号与版本 |
| `draft_role_menus` | GetRole 和 UpdateRole | 目标不变时返回 unchanged，有变化时返回 before、after 与 approval，确认后才提交 |

1. 在 `proto/mcp/v1/` 定义工具方法和专用消息。用 `(tool)` 声明名称、描述和全部 procedures，纯查询标记 `NO_SIDE_EFFECTS`。用 `(rule)` 声明 required、minimum、max_items 和 unique_items。菜单必须显式提供，空数组表示清空，最多 200 个互异正整数。MCP 沿用原有 JSON 整数格式和蛇形字段名。当前支持 int64、字符串、布尔、嵌套对象与 int64 数组，其他类型需先扩展[生成和校验逻辑](../api_go/internal/handler/agent_schema.go)。
2. 新文件在 [Buf 配置](../proto/buf.gen.yaml) 增加 Go 包映射，新工具服务加入 Connect 插件的 exclude_types。执行 `ddstarter gen proto --targets api`，按照 [roleTools](../api_go/internal/handler/agent_tools.go) 用 `toolHandler` 显式绑定描述符与处理函数，在[注册表](../api_go/internal/handler/agent_registry.go) 组合工具。禁止按外部名称反射调用任意 RPC。运行 `ddstarter gen proto --check --targets api`，模板新增文件记入 `cli/files.txt`。
3. 在后台节点的 `tools` 列表中选择工具，在对应技能中说明适用场景和所需参数。测试授权、未授权、列举后撤权和重复调用。配置校验不联网，工具是否已注册、用户是否获权由运行时业务 API 决定。
4. 现有写入确认只实现角色菜单变更。新增写业务需明确该业务的冻结内容、确认分发、版本与幂等回执，复用手工服务和事务。不得复用角色消息解释其他类型的写入，不能把最终提交注册为模型工具。

### 执行流程

1. 引擎只连接该助手配置的 MCP Server。可用工具受助手配置、真实用户权限和当前任务委托共同限制。工具列表、连接与凭证不能跨不同授权上下文混用。
2. `tools/list` 只展示可用工具，`tools/call` 每次重新检查授权。业务 Service 复用手工入口的 RBAC、数据范围、版本和事务。任务等待或恢复后重新校验，不能借用引擎身份扩大权限。
3. 需要确认时，业务系统冻结操作内容和目标版本，生成确认引用。引擎持久化等待状态并释放执行资源。前端展示业务系统返回的摘要，确认经 api_go 完成。ADK 工具确认机制只承担交互衔接。
4. 继续执行前核对操作者、权限、有效期、参数摘要和目标版本。任一不一致都不得按旧确认写入。重复确认复用既有决议，写操作复用同一个业务幂等键。
5. 业务调用超时先按操作引用查询提交状态。已提交则读取原结果，未知则保留中断原因并提示核对。禁止因为模型重试、客户端重连或进程重启重复提交。

**验收样例**。用户要求修改角色菜单。Agent 先读取角色和当前版本，业务系统返回待确认差异。等待期间管理员已修改该角色，则原确认失效，重新读取并展示差异。若提交成功后仅返回连接中断，重连应展示已有结果，角色版本只变化一次。

## 7. 实施顺序与验收

| 阶段 | 工作与验收 |
|---|---|
| 1. 依赖与验证 | 单独评估并审批 ADK Go、Connect 和生成工具。验证 Go 工具链、ADK MySQL 会话读写、流式事件及确认恢复。验证一个模型和一个只读 MCP 工具 |
| 2. 最小完整对话 | 从配置构建助手，完成身份、会话、后台创建、订阅、取消和重连。覆盖重复提交、同会话竞争、断线及慢订阅者 |
| 3. 工具与恢复 | 接入一个真实受控写工具。验证越权、列举后撤权、过期确认、版本冲突、重复确认、提交后断线及重启结果核对 |
| 4. 产品能力 | 验证多模型别名、Skills、上下文压缩、文件与产物隔离、用量去重及追踪脱敏。测试授权过期和模型不可用 |
| 5. 模板发布 | 同一镜像分别部署两个示例项目，只更换配置、Skills 和业务 MCP。验证账号、会话、凭证、文件、用量互不串用，单个项目升级或停机不影响另一项目 |

**版本与兼容性**。引擎使用独立发布标签，项目固定镜像版本或摘要。发布记录列出协议版本、配置格式、ADK 版本、数据库迁移和回退条件。升级前验证旧会话、等待确认任务和事件游标。只有旧版本可读取当前存储及配置时才直接回切镜像。

**工具链**。ADK v2.7.0 要求 Go 1.26.10 或以上，API 继续使用 Go 1.24.13。两个模块独立构建，按契约联调。ADK 会话保留模型历史，公开增量另行持久化。验证结果见 [M3 记录](progress/2026-12-M3-history.md)。

**后续按需扩展**。多 Agent 协作、长期记忆、向量检索、分布式队列、对象存储、可视化编排与后台动态编辑不列入首版。首版保留必要运行追踪，外部观测平台独立选配。

参考 [Google ADK Go](https://github.com/google/adk-go)、[ADK 文档](https://google.github.io/adk-docs/)、[Connect 协议](https://connectrpc.com/docs/protocol/)和 [MCP 工具规范](https://modelcontextprotocol.io/specification/latest/server/tools)。
