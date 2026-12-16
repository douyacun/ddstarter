# DDStarter ConnectRPC 权限设计

2026-12-16 · M2 已实现系统权限，迁移与配置见 [M2 使用与迁移说明](M2使用与迁移说明.md)。M3 的[助手入口授权、工具复核和确认回执](M3后台助手使用说明.md)已实现。会员采用独立身份、本人文件归属和助手授权，见[M4 多端模板使用说明](M4多端模板使用说明.md)。

## 1. 决策与边界

B23 维护分支支持只面向已登录后台用户的纯 RPC。方法显式声明 `authenticated: {}`，同时省略 method 与 path，只进方法目录。仍须注册服务并走 RPCGuard、invoke、账号状态复核。适合所有已登录后台账号都能查看的发行文件元数据。涉及对象范围和敏感字段时另做授权，禁止为省略路由改用登录级权限。现有 public 和 permission 声明仍需成对的兼容方法与路径，缺项、无授权和重复方法均在注册时拒绝。

已发布模板 1.2.1 保留原有映射要求。使用维护分支时通过 `--source` 显式指定本地目录，并在增补时保持同一快照。

**系统模块采用 JWT、Proto 方法权限声明、MySQL 轻量 RBAC 和业务范围校验。** 新项目使用 RBAC，旧库先验证新旧授权一致，再分模块切换。Casbin 在回退窗口内保留。

| 要回答的问题 | 权威来源 | 使用位置 |
|---|---|---|
| 谁在操作 | 已验证的身份、账号当前状态及可信委托上下文 | HTTP 中间件、Connect 拦截器、MCP 入口 |
| 操作需要什么权限 | Proto 方法声明中的稳定业务编码。HTTP 和工具映射复用该编码 | 生成阶段检查，运行时按已注册方法查找 |
| 用户拥有哪些权限 | MySQL 中用户、有效角色、菜单及资源绑定 | 共用授权查询，前端只消费结果 |
| 能操作哪些对象、能看哪些字段 | 当前业务对象、归属、操作者范围和业务规则 | Service 在查询、写入和返回结果时执行 |
| 操作是否已完成 | 业务事务、版本与幂等记录 | 手工入口和 Agent 共用，授权通过不能替代业务确认 |

### 为什么选择轻量 RBAC

[统一授权实现](../api_go/internal/middleware/permission.go)依据服务端操作声明判定。[用户角色变更](../api_go/internal/handler/users.go)维护分组，[角色权限变更](../api_go/internal/dao/admin_role.go)重建兼容策略。RBAC 直接读取有效绑定。

| 方案 | 适用条件 | 本项目取舍 |
|---|---|---|
| MySQL 直接查 RBAC | 按角色合并有效权限，精确匹配业务操作 | 推荐。需要自行维护查询、索引、并发边界与回归测试 |
| 继续使用 Casbin | 有复杂匹配、角色继承、域策略或既有策略难以等价迁移 | 迁移期保留。无法证明等价的自定义策略先保留旧实现 |
| JWT 包含完整权限 | 可接受权限在令牌生命周期内滞后 | 不作为授权依据。角色撤销、账号停用需要及时生效 |
| OPA | 多系统共用复杂策略，需要独立发布和审计 | 暂无独立策略服务需求 |
| OpenFGA、SpiceDB | 对象共享、组织继承等关系授权 | 具体资源关系复杂后再评估，当前不新增服务 |

## 2. 声明与执行

在公共 Proto 中扩展 `google.protobuf.MethodOptions`。建议使用单个 `Access` 消息的 `oneof` 表达互斥模式。公开和登录模式使用空消息标记，权限模式携带非空编码。下表是拟定约定，尚未生成代码。

| 模式 | 适用入口 | 最低检查 |
|---|---|---|
| PUBLIC | 登录、登录公钥、图片验证码 | 显式公开，继续执行该操作自身的校验和限流 |
| AUTHENTICATED | 当前账号资料、本人改密、当前菜单、退出 | 身份有效、账号启用，只能操作本人资源 |
| PERMISSION | 用户、角色、菜单管理 | 满足登录条件，并具备指定操作权限 |

生成或启动时校验所有已注册方法，包括流式方法。声明缺失、模式未知、编码为空或映射冲突均应报告具体方法并阻止错误版本发布。运行时找不到声明时拒绝，禁止沿用路径通配符隐式放行。内部 RPC 的网络可达范围另行限制。

~~~protobuf
// 公共选项同时声明兼容路由和权限。
rpc UpdateRole(UpdateRoleRequest) returns (UpdateRoleResponse) {
  option (common.v1.access) = { permission: "system.role.update" method: "PUT" path: "/api/v1/roles/:id" };
}
~~~

1. Connect 拦截器按服务端完整方法名读取声明，例如 `/system.v1.RoleService/UpdateRole`。普通调用和服务端流均覆盖，原生 gRPC 与 Connect 使用同一判定。兼容 REST 入口按已注册路由模板和方法映射，禁止从请求参数接收所需权限。
2. 验证 JWT 和账号状态，构造可信操作者。旧系统启用的超级管理员沿用 `is_admin`，只跳过普通角色授权查询，不跳过身份、委托范围、数据边界和业务不变量。角色名称或角色编码为 admin 不自动获得超级管理员身份。
3. Service 统一执行授权。入口和 Service 使用同一检查方法，已验证的同请求、同操作者、同操作和同范围结果可复用。直接调用 Service 也必须执行检查。跨进程需重新验证身份和委托，不能信任客户端提交的操作者 ID。
4. 资源列表在查询和统计总数前应用数据范围，详情和写入校验目标归属。角色编辑还要检查可授予的权限范围，防止仅凭编辑资格扩大自身或他人授权。涉及权限或归属并发变化的敏感写入，在事务内复核相关状态。
5. 记录请求 ID、真实操作者、入口、操作编码、目标、判定和稳定原因码。日志不写令牌、密码或完整敏感请求。

## 3. 表结构与判定规则

沿用现有关系，不新增独立权限表。已给 `admin_menu_resource` 增加 `permission` 字段，迁移期保留 `method` 和 `path`。新增字段默认空字符串，仅用于识别未迁移行，空值不授予任何权限。编码按小写分段、精确匹配，禁止通配符。字段排序规则与生成端的大小写约定保持一致。

~~~text
admin_user → admin_user_role → admin_role
                                 ↓
                          admin_role_menu
                                 ↓
                            admin_menu → admin_menu_resource.permission
~~~

普通用户的判断条件是账号、角色和对应菜单或按钮均为启用状态，且至少有一条有效绑定指向目标编码。多个角色和多条资源取并集。下列查询说明判定语义，参数来自可信身份和服务端操作声明，仅在字段迁移后适用。

~~~sql
SELECT EXISTS (
    SELECT 1
    FROM admin_user u
    JOIN admin_user_role ur ON ur.user_id = u.id
    JOIN admin_role r ON r.id = ur.role_id
    JOIN admin_role_menu rm ON rm.role_id = r.id
    JOIN admin_menu m ON m.id = rm.menu_id
    JOIN admin_menu_resource mr ON mr.menu_id = m.id
    WHERE u.id = ? AND u.status = 1 AND r.status = 1
      AND m.status = 1 AND mr.permission = ?
);
~~~

- 同一权限允许绑定多个节点。最终可按实际数据评估 `(menu_id, permission)` 唯一约束，不能对 permission 单列去重。兼容期多个旧路径可能映射同一操作，先保留原行以支持回切。
- 先用执行计划核对 `admin_user_role(user_id, role_id)`、现有角色菜单联合索引和资源查询索引。授权查询读可见已提交变更的权威库，数据库异常按不可用处理，禁止放行。
- 首版不加 Redis 或进程级权限缓存。后续若压测证实瓶颈，先定义撤权、账号停用、多实例失效和版本核对，再评估缓存。不得跨请求复用长期有效的权限快照。
- 若出现大量独立于菜单的授权对象，再评估独立权限与角色权限表。首版无需为未来能力创建虚拟菜单或额外关系。

## 4. 存量接口映射

以下以 [seed.sql](../api_go/scripts/seed.sql) 的 17 条资源为基线。RPC 方法和编码由系统契约声明。节点 ID 仅用于核对模板种子，存量库按真实资源关系迁移，不能按示例 ID 写死。

| 旧方法与路径 | RPC 方法 | 业务权限编码 | 种子节点 ID |
|---|---|---|---|
| GET /api/v1/menus | ListMenus | system.menu.list | 3、8 |
| GET /api/v1/menus/:id | GetMenu | system.menu.read | 3 |
| POST /api/v1/menus | CreateMenu | system.menu.create | 4 |
| PUT /api/v1/menus/:id | UpdateMenu | system.menu.update | 5 |
| DELETE /api/v1/menus/:id | DeleteMenu | system.menu.delete | 6 |
| GET /api/v1/roles | ListRoles | system.role.list | 8、13 |
| GET /api/v1/roles/:id | GetRole | system.role.read | 8 |
| POST /api/v1/roles | CreateRole | system.role.create | 9 |
| PUT /api/v1/roles/:id | UpdateRole | system.role.update | 10 |
| DELETE /api/v1/roles/:id | DeleteRole | system.role.delete | 11 |
| GET /api/v1/users | ListUsers | system.user.list | 13 |
| GET /api/v1/users/:id | GetUser | system.user.read | 13 |
| POST /api/v1/users | CreateUser | system.user.create | 14 |
| PUT /api/v1/users/:id | UpdateUser | system.user.update | 15 |
| DELETE /api/v1/users/:id | DeleteUser | system.user.delete | 16 |

**17 条绑定对应 15 个操作。** 角色管理页需要读取菜单，用户管理页需要读取角色。移除节点 3 后，节点 8 仍可授予菜单列表权限，但不授予菜单详情。移除节点 8 后，节点 13 仍可授予角色列表权限，但不授予角色详情。搜索按钮没有独立资源时不得凭名字推导额外授权。

## 5. 各入口的行为

- **React 管理后台**。当前用户接口返回有效业务编码，菜单树沿用已启用节点。按钮按编码展示，不能根据列表权限推导写权限。撤权后即使界面尚未刷新，后端仍要拒绝。收到拒绝时刷新权限显示，不自动重放写请求。
- **[Next.js 网站](网站模板架构与实施方案.md)**。公开内容与会员工作区分开缓存。仅经后端验证绑定的身份可与移动端共享 Member 资源，服务端渲染和浏览器请求均需核验归属。
- **[Tauri 桌面端](Tauri桌面工具模板架构与实施方案.md)**。本地文件读写按用户选择和原生授权范围执行。云端接口校验会员身份和资源归属，云端授权不自动授予本地文件访问权。
- **统一移动端**。微信小程序、Android、iOS 各自验证登录凭证，绑定到同一 Member 后才可共享本人权益及获准资源。各端登录态独立，不继承后台菜单或管理员身份。详见[统一移动端模板架构与实施方案](统一移动端模板架构与实施方案.md)。
- **MCP**。`tools/list` 只展示当前用户与任务委托范围交集内的工具。`tools/call` 每次按当前身份和有效授权重新判断，不依赖列举结果。工具映射到业务操作，禁止自动暴露全部 RPC。复合工具逐项检查实际执行的动作，写入确认、授权和幂等分别处理。
- **Agent 与流式 RPC**。校验会话、运行记录及取消目标的归属。长流不能只依赖建连时的角色快照，继续读取受限数据、执行工具或恢复任务时重新校验。委托过期或授权撤销后停止受限操作，不能以 Agent 服务身份代替用户权限。

| 情况 | Connect 结果 | 处理要求 |
|---|---|---|
| 未登录、凭证失效或账号已停用 | Unauthenticated | 结束受保护请求，客户端重新认证 |
| 身份有效但缺少操作或数据范围权限 | PermissionDenied | 拒绝，避免泄露受限对象内容 |
| 权限存储不可用 | Unavailable | 不放行，区分依赖故障与真实拒绝 |
| 角色版本冲突 | Aborted，业务原因 ROLE_VERSION_CONFLICT | 重新读取后编辑，旧 REST 保留 409 |
| 迁移期已提交但 Casbin 刷新失败 | 成功且 policy_refresh_pending 为真 | 进入策略恢复流程，禁止重复创建 |

兼容期 REST 保留已有响应包装及业务码，MCP 使用工具协议表达相同业务原因。不得笼统地把所有失败转成登录失效。

## 6. 迁移、切换与回退

1. **盘点**。核对注册路由、跳过路径、存量菜单资源、角色和账号分组、自定义 Casbin 策略及直接授权。固定有效用户与操作矩阵。路径通配符、孤立策略及映射歧义单列，禁止静默丢弃或扩大权限。
2. **增量回填**。在保留旧字段的前提下回填权限编码，分别准备空库种子和可重复执行的存量迁移。资源编辑在同一事务中保持旧字段和新编码一致。新旧模型无法等价表达的变更须先解决兼容性。
3. **并行核对**。Casbin 继续执行正式判定，轻量 RBAC 只对照，不重复执行业务。按同一授权版本比较允许和拒绝结果，分别记录新增授权、丢失授权及原因。未解释差异清零后再切换。
4. **切换与回退窗口**。按业务模块同时切换 REST、RPC、MCP 使用的授权实现。保留用户角色分组同步、角色策略事务重建及提交后刷新。若需回切，先核对旧策略与当前关系一致并刷新所有实例，再恢复旧判定。回切不重复执行已提交的请求。
5. **退役**。所有实例和入口均使用新判定、存量差异解决、回退窗口结束后，再移除 Casbin 适配器、策略同步、刷新逻辑及相关依赖。同步更新空库初始化、测试和启动文档。旧表、列和备份按独立数据库变更处理，不在应用启动时删除。

## 7. 验收清单

| 验证场景 | 预期结果 |
|---|---|
| 未声明方法、未知模式、空编码、同一路由映射冲突 | 生成或启动检查报告方法，运行时拒绝 |
| 公开登录、本人资料、普通用户、超级管理员、停用账号 | 三类模式边界清晰，停用账号不能依靠原登录状态继续访问 |
| 多角色并集、共享列表权限、禁用角色或菜单、撤销最后一条绑定 | 剩余有效来源继续授权，最后一条撤销提交后新请求拒绝 |
| 角色复制、修改、并发覆盖、编码重复、事务回滚 | 保留原版本冲突和唯一性约束，失败写入不形成部分授权 |
| RPC、旧 REST、MCP 调用同一操作 | 业务判定一致，Agent 额外受委托范围、工具开放范围及确认约束 |
| 工具列举后撤权、流式运行中撤权、跨用户读取会话 | 下次受保护操作被拒绝，不泄露其他用户的数据 |
| 数据库异常、旧策略刷新失败、多实例回切 | 故障不放行，已提交写入不重试，回切前完成一致性核对 |
| 新库与升级库 | 17 条模板绑定、15 个操作逐一覆盖，自定义资源单独比对，不按总数代替授权结果验证 |

实施时复用[角色权限集成测试](../api_go/internal/handler/role_permissions_test.go)、[初始化测试](../api_go/command/init_db_test.go)和[登录测试](../api_go/command/login_test.go)，逐步补充协议映射、撤权、差异比较与回切测试。

设计参考：[Connect 拦截器](https://connectrpc.com/docs/go/interceptors/)、[Protobuf 自定义选项](https://protobuf.dev/programming-guides/proto2/#customoptions)、[OWASP 授权指南](https://cheatsheetseries.owasp.org/cheatsheets/Authorization_Cheat_Sheet.html)。
