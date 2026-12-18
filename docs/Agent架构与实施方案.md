# DDStarter Agent 架构与实施方案

2026-12-17 · B29 已在维护版引入命名技能、工具注册表与运行预算。M3 使用 Google ADK Go 与 DeepSeek，统一维护 `agent_go`。M4 新增会员独立入口、无后台工具的会员助手和事件分页补发，见[M4 多端模板使用说明](M4多端模板使用说明.md)。部署和实际限制见 [M3 后台助手使用说明](M3后台助手使用说明.md)。关联[总体架构](ConnectRPC架构决策与实施方案.md)与[权限设计](ConnectRPC权限设计.md)。

B30、B31 已复用运行事件、MCP 注册表和确认回执，增加受控 UI 消息与动作。本版镜像为 0.4.0。见[运行约定与验收](progress/2026-12-B30-B31-history.md)。详见 [A2UI 双模式方案](A2UI与Chat及Workspace双模式方案.md)。

## 1. 交付方式

**引擎统一维护和发布，每个业务项目独立部署。** DDStarter 仓库维护引擎源码和通用 Agent 协议。生成项目固定镜像版本，维护自身配置、指令、Skills 与 MCP 工具。升级由各项目分别安排，升级引擎不要求所有项目同步上线。

| 选择 | 收益与代价 |
|---|---|
| 每个项目复制 Agent 源码 | 可随意定制，但 ADK 升级、故障修复需要在多个分支重复维护 |
| 所有项目共用一个运行实例 | 节省实例资源，需要额外处理跨项目隔离、配额竞争和统一升级 |
| **一份引擎镜像，各项目独立运行** | 统一修复和发布，版本、模型、数据与故障独立。每个项目承担一个 Agent 部署单元 |

~~~text
DDStarter 源码仓库                 生成的业务项目
agent_go/                         agent/config.yaml
  main.go                         agent/skills/common.md
  config.go                       agent/skills/roles.md 或 member.md
  model.go                        api_go/  业务工具及确认入口
  run.go                          deploy/agent.compose.yml
  store.go
  scripts/init.sql                由引擎维护方配套分发
proto/agent/v1/                   同版契约和 API 客户端
~~~

生成项目不复制引擎源码。配置和 Skills 默认只读挂载，模型凭证由部署环境提供。各项目独立配置数据库账号、存储目录、模型用量和委托范围。可以共用 MySQL 实例，但 Agent 不直接读写业务库。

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

B29 把配置分成模型、运行预算、技能和助手四部分。业务 API 独立注册工具，助手只引用工具名称。新增只读工具、调整技能组合或切换已验证的 DeepSeek 模型，无需修改引擎代码。完整示例见 [agent/config.yaml](../agent/config.yaml)。

~~~yaml
version: 2
models:
  flash: deepseek-flash
runtime:
  workers: 3
  timeout_seconds: 120
  max_llm_calls: 5
  max_output_tokens: 2048
  context_turns: 6
skills:
  common: common.md
  roles: roles.md
assistants:
  - name: assistant
    description: 后台助手
    model: flash
    skills: [common, roles]
    tools: [read_role, draft_role_menus]
~~~

- **加载与恢复**　[配置加载器](../agent_go/config.go)在启动时完成校验后才发布配置快照。配置原始字节及依次引用的技能内容逐个计算摘要。排队与待确认任务沿用创建时的版本，已提交决议继续核对原回执。版本 1 单文件技能保留原摘要算法。
- **模型与预算**　模型别名映射到 DeepSeek 模型标识。服务地址由引擎固定，密钥仅从环境读取。模型调用次数交给 ADK 限制，任务时间通过上下文传递，输出上限写入模型请求。完整轮次裁剪保留同轮工具调用和结果。参数范围见[运行配置](M3后台助手使用说明.md#4-运行配置与升级)。
- **技能**　从只读的 `agent/skills/` 加载 UTF-8 Markdown，按助手列表顺序拼接。共享技能提供通用约束，领域技能维护业务规则。每份和组合后的指令均限制为 16 KiB，避免把多文件组合变成无限增长的系统提示。技能不能授予权限。
- **入口**　后台助手使用 `common` 和 `roles`，会员助手使用 `common` 和 `member`。会员声明业务工具会被拒绝。CLI 根据启用入口裁剪文件和配置。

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
| 后台执行 | 首版每个项目单实例，有界并发，从持久化待执行任务中领取，执行上下文独立于 HTTP 连接。进程退出停止领取并等待在途任务；多副本前补充执行权与失效接管验证 |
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

1. 先核对手工入口的 RPC 声明、业务服务与数据范围。参考 [roleTools](../api_go/internal/handler/agent_tools.go)，为新模块编写工具定义函数，返回 `[]businessTool`。每项声明小写动词加业务对象的名称、用途、输入 JSON Schema、必需的 RPC 方法和 `toolHandler` 包装的强类型处理函数。用服务端上下文解析操作者，按业务规则校验值域并限制返回字段。
2. 在 [agent_registry.go](../api_go/internal/handler/agent_registry.go) 的 `registerTools(roleTools())` 中追加模块定义。例如已有 `orderTools()` 时改为 `registerTools(roleTools(), orderTools())`。名称与必填项在注册时校验。所有声明的 RPC 都须通过当前账号授权。未知名称、无权限、参数解析失败均不会执行业务。若在模板仓库新增文件，同步维护 `cli/files.txt`。
3. 在后台助手的 `tools` 列表中选择工具，在对应技能中说明适用场景和所需参数。测试授权、未授权、列举后撤权和重复调用。配置校验不联网，工具是否已注册、用户是否获权由运行时业务 API 决定。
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
