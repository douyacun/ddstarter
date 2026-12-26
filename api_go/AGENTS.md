# API 开发约定

## 架构与独立审查

遵循[本地门禁](../.codex/README.md)。未验证、未独审或 P0/P1 未清零不得提交或宣称通过。

- 开工、恢复和返修先读[架构规范](docs/architecture.md)，按 A01–A10 核对。新业务按模块分层，现有路径只做必要维护和接线。未经确认禁止扩展目录、扩大基线或降低门禁。
- 开发用 [api-development](../.agents/skills/api-development/SKILL.md)，每轮执行 make -C api_go arch-check。交付前从项目根执行 make -C api_go verify。
- 提交或交付前按 [api-review](../.agents/skills/api-review/SKILL.md) 由独立审查者只读复核完整差异。P0、P1 修复后重新验证并复审。分别报告功能、架构、独审和未验证项。未独审不得放行。

## 现有协议与兼容约束

- 业务接口统一使用 ConnectRPC 和 net/http。禁止重新引入 Hertz 或旧 REST 适配器。验证码图片、文件及 Webhook 等专用 HTTP 入口按各自协议维护。禁止用内部 HTTP 回退绕过授权或重复执行写操作。
- 在关键判断处说明原因和必须保持的条件，尤其是权限边界、锁顺序、事务快照、并发冲突、幂等、兼容转换及异步结果失效。不要逐行翻译代码。改行为时同步修订注释、示例和测试。
- Proto 服务和 RPC 说明业务用途、调用身份、写入副作用及调用方需处理的错误。字段说明含义、单位、取值、是否可省略及缺省行为。枚举、状态、时间、金额、版本号和跨表 ID 要能从契约判断如何使用。
- 按 [i18n](../.agents/skills/i18n/SKILL.md) 维护稳定的大写业务码和中英文提示，业务错误不依赖 HTTP 框架。使用 %w 包装错误，用 errors.Is / errors.As 识别，禁止依赖错误文本分支或直接返回内部 err.Error()。已发布错误定义保持只读，字段错误保留定位信息。
- 列表分页只使用 Page。成功响应和每帧事件必须包含 BaseResp，代理拒绝缺失公共结果的下游响应。bcrypt 只提供口令摘要生成与校验。
- 统一使用 Connect 状态和业务错误元数据。未知错误使用安全的通用提示。验证业务错误、包装错误、未知错误、实际状态和完整响应。
- Connect 和 gRPC 共用业务逻辑和鉴权。客户端提供的账号、权限或菜单可见性不能作为授权依据。敏感写入在事务内复核账号状态、操作权限和可管理范围，校验失败不得写入。
- 通过工作区使用共享协议，禁止提交协议产物。不要直接编辑 `api_go/internal/model/*.gen.go`。修改协议、表结构或生成配置后重新生成并检查差异。

## 角色管理示例

1. 从 `proto/system/v1/system.proto` 的 RoleService 查找 ListRoles、GetRole、CreateRole、UpdateRole、DeleteRole。字段编号由契约维护，响应显式选字段。菜单资源只存 RPC 完整方法名，权限编码由服务端推导，只读方法显式声明 read_only。
2. 对照 `api_go/internal/http.go` 的服务注册、`api_go/internal/access/catalog.go` 的方法声明和 `api_go/internal/middleware/permission.go` 的鉴权。当前系统目录读取 system.v1 描述符并校验授权资源。独立业务包要显式接入描述符、服务及生成目标，不能只写 Proto 或为了过检查伪造路由。新操作默认不授权。
3. 沿 `api_go/internal/handler/system.go` 的 UpdateRole 进入 `api_go/internal/handler/rbac.go` 的 systemActions.UpdateRole 和 applyRoleUpdate，对照 `api_go/internal/handler/scope.go` 的 guardRole 与 `api_go/internal/handler/role_version.go` 的版本计算。事务内重新核对操作者、目标、可分配范围及版本。不要照搬角色特有的菜单同步逻辑。
4. 查询参考 `api_go/internal/dao/admin_role.go`，检查列表和总数使用相同条件。新表同步维护 `api_go/scripts/init.sql`、独立升级脚本和 `api_go/command/gen_model.go` 的表清单。新菜单与操作绑定另核对 `api_go/scripts/seed.sql`，既有角色授权须显式决定。
5. 回归参考 `api_go/command/connect_test.go` 与 `api_go/internal/handler/role_permissions_test.go`。至少覆盖成功、重复值、无权或越范围、撤权、过期版本和失败后数据保持。权限或并发改动另在 api_go 执行 `go test -race ./...`。

模型比较只连接已明确选择的开发库。先执行 `ddstarter gen model`，检查差异后用同次返回的摘要执行 `ddstarter gen model --apply 摘要`，最后执行 `ddstarter gen model --check`。表结构和生成器输入变化后重新预览。只读检查不执行迁移，不自动删除旧模型。

## 数据库设计与迁移

- 新表使用 MySQL 8+、InnoDB、snake_case 命名。表和字段写中文 COMMENT，说明业务含义。状态列列全取值，关联列注明引用表和列，金额注明单位与精度，时间注明时区约定和精度，特殊默认值注明含义。
- 明确主键或联合唯一键、可空性、默认值和取值范围。关联 ID 的类型、位宽及符号与目标列一致。普通文本使用 utf8mb4，参与比较或连接的列核对排序规则。权限编码沿用 ascii_bin 精确匹配，空编码不授权。
- 业务唯一性由数据库约束保障，写入端处理并发冲突。关联表按业务关系防重复。普通索引不能当作唯一约束。软删除先明确唯一值能否复用，例如角色的启用与停用记录都占用编码，删除后才释放。
- 明确关联数据删除、停用和恢复的行为。没有物理外键时，在事务内验证关联目标及状态，处理并发删除和孤立绑定。按真实查询、排序和锁定条件设计索引，重要查询用 EXPLAIN 验证。
- 涉及多表的业务写入共用事务和连接，明确锁顺序、提交点、回滚及提交后副作用。用参数绑定传值。GORM 写入零值时检查默认值和更新列，测试显式停用不会意外变为启用。
- 结构变更同步维护 `api_go/scripts/init.sql`、必要的 `seed.sql`、存量库迁移和生成模型。不得修改已发布迁移来替代后续升级。新增约束前检查重复、空值、孤立记录和排序规则冲突，报告冲突并提供处理方案，不静默删改历史数据。
- 迁移提供执行前检查、可重跑或中断恢复方式、验收查询和回退步骤。MySQL DDL 可能隐式提交，须单独评估锁表和备份恢复。禁止在服务启动时自动执行破坏性变更，禁止用空库初始化代替升级。
- 存量库每项变更在 api_go/scripts/ 单独交付一个 YYYYMMDD_中文用途.sql。同日多项按顺序加序号。中文文件头注明用途、环境、版本前提、备份、核验、失败恢复和回退。新库基线与一次性升级脚本分开，发布和启动不得自动执行升级，已有运维命令保留兼容。
- 业务时间统一按北京时间（UTC+08:00）解释，显式设置数据库会话和驱动时区。时间戳协议保持既有单位，存量数据先核对原时区。MySQL 语义须在真实 MySQL 验证，不能用 SQLite 替代。
- 业务 DDL 的表、列中文 COMMENT 覆盖率必须为 100%。说明枚举、单位、时区、引用、JSON 结构、摘要算法及哨兵值。索引、外键、CHECK 和触发器名称体现目的。交付前扫描 CREATE TABLE、ADD/MODIFY COLUMN，核验实际库及模型，并执行 git diff --check。

## 按改动范围验证

- 后端在 `api_go/` 执行 `go test ./...`、`go vet ./...` 和 `go build ./...`。并发或权限改动补充竞态、撤权、越权和失败回归。数据库集成测试必须使用独立测试库，未配置连接时标明跳过项。
- 协议变更在仓库根目录执行 `ddstarter gen proto` 和 `ddstarter gen proto --check`。有上一发布版时用 `--against` 检查兼容性。数据库变更分别验证新库初始化、旧库升级、重复执行和模型一致性。

## 管理助手

- 在 `proto/system/v1/system.proto` 的系统 RPC 声明 `common.v1.access`。适合对话调用时添加 `mcp.v1.tool` 的名称和用途。系统方法自动绑定自身权限，`procedures` 只追加必须同时具备的查询等权限。公开方法禁止开放给助手。未标注工具的操作不参与发现。
- 只读由 `access.read_only` 决定。允许模型填写的字段逐个加 `(mcp.v1.rule)`，允许返回的字段逐个加 `(mcp.v1.output) = true`，嵌套消息同样处理。禁止暴露公共请求头、操作者、会话摘要或凭据。重复字段和未声明参数必须拒绝。
- 在 `api_go/internal/handler` 为 `systemActions` 实现与 RPC 同名的业务方法，签名为 `(context.Context, *pb.XRequest) (*pb.XResponse, error)`，Connect 入口通过 `invoke` 调用同一方法。启动时 `agent_bindings.go` 校验签名并自动注册。不要再维护通用 MCP 服务、手写 Schema、工具绑定表或后台 Agent 工具名列表。角色菜单快捷操作保留独立契约和处理逻辑。
- 写操作只创建草案，默认二次验证。业务方法必须在事务内复核权限、对象范围和版本，使用 BeginWrite、CommitWrite、RollbackWrite 保持回执、审计和业务写入原子性。需要原值对照时补充 adminSnapshot。审计只记录工具、操作者、目标、运行编号和结果。
- 添加测试覆盖发现、输入和输出边界、越权、撤权、过期、重复提交及回执丢失。独立空库 `prime_role_test` 和隔离 Redis 分别设置 `PRIME_ROLE_TEST_DSN`、`DDSTARTER_TEST_REDIS_PORT`。

## 会员助手

会员入口独立校验身份和会话归属，禁止转发后台工具或管理上下文。覆盖换号、旧会话回放和越权调用。
