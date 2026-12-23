# DDStarter ConnectRPC 权限设计

2026-12-17 · B28 已统一系统权限，迁移与配置见 [M2 使用与迁移说明](M2使用与迁移说明.md)。M3 的[助手入口授权、工具复核和确认回执](M3后台助手使用说明.md)已实现。会员采用独立身份、本人文件归属和助手授权，见[M4 多端模板使用说明](M4多端模板使用说明.md)。

## 1. 决策与边界

系统 RPC 必须显式声明 public、authenticated 或 permission。仅 permission 方法可绑定菜单，表达式为完整 RPC 名，例如 `/system.v1.RoleService/GetRole`。只读方法添加 `read_only: true`，其余按写操作审计和分类。公开和仅登录方法仍须注册并经过服务端检查。

已发布模板 1.2.1 保留原有映射要求。模板 1.4.1 已支持纯 RPC 和轻量 RBAC。

**系统模块采用 JWT、Proto 方法权限声明、MySQL 轻量 RBAC 和业务范围校验。** 所有系统入口使用同一套授权判定。撤销最后一条有效绑定后，下一次请求立即失去对应权限。

| 要回答的问题 | 权威来源 | 使用位置 |
|---|---|---|
| 谁在操作 | 已验证的身份、账号当前状态及可信委托上下文 | HTTP 中间件、Connect 拦截器、MCP 入口 |
| 操作需要什么权限 | Proto 方法声明中的稳定业务编码。HTTP 和工具映射复用该编码 | 生成阶段检查，运行时按已注册方法查找 |
| 用户拥有哪些权限 | MySQL 中用户、有效角色、菜单及资源绑定 | 共用授权查询，前端只消费结果 |
| 能操作哪些对象、能看哪些字段 | 当前业务对象、归属、操作者范围和业务规则 | Service 在查询、写入和返回结果时执行 |
| 操作是否已完成 | 业务事务、版本与幂等记录 | 手工入口和 Agent 共用，授权通过不能替代业务确认 |

### 为什么选择轻量 RBAC

[统一授权实现](../api_go/internal/middleware/permission.go)依据服务端操作声明判定。[用户角色变更](../api_go/internal/handler/users.go)维护账号与角色关系，[角色和菜单变更](../api_go/internal/handler/rbac.go)在写事务内复核权限并更新绑定。提交后直接读取 MySQL，无额外策略表和实例刷新。

| 方案 | 适用条件 | 本项目取舍 |
|---|---|---|
| MySQL 直接查 RBAC | 按角色合并有效权限，精确匹配业务操作 | 已采用。需要自行维护查询、索引、并发边界与回归测试 |
| Casbin | 有复杂匹配、角色继承、域策略或既有策略难以等价迁移 | B28 已移除。当前权限以精确编码和角色并集表达 |
| JWT 包含完整权限 | 可接受权限在令牌生命周期内滞后 | 不作为授权依据。角色撤销、账号停用需要及时生效 |
| OPA | 多系统共用复杂策略，需要独立发布和审计 | 暂无独立策略服务需求 |
| OpenFGA、SpiceDB | 对象共享、组织继承等关系授权 | 具体资源关系复杂后再评估，当前不新增服务 |

## 2. 声明与执行

在公共 Proto 中扩展 `google.protobuf.MethodOptions`。建议使用单个 `Access` 消息的 `oneof` 表达互斥模式。公开和登录模式使用空消息标记，权限模式携带非空编码。下表对应已生成的访问声明。

| 模式 | 适用入口 | 最低检查 |
|---|---|---|
| PUBLIC | 登录、登录公钥、图片验证码 | 显式公开，继续执行该操作自身的校验和限流 |
| AUTHENTICATED | 当前账号资料、本人改密、当前菜单、退出 | 身份有效、账号启用，只能操作本人资源 |
| PERMISSION | 用户、角色、菜单管理 | 满足登录条件，并具备指定操作权限 |

生成或启动时校验所有已注册方法，包括流式方法。声明缺失、模式未知、编码为空或映射冲突均应报告具体方法并阻止错误版本发布。运行时找不到声明时拒绝，禁止沿用路径通配符隐式放行。内部 RPC 的网络可达范围另行限制。

~~~protobuf
// 权限由服务端声明，资源标识取自 RPC 描述符。
rpc UpdateRole(UpdateRoleRequest) returns (UpdateRoleResponse) {
  option (common.v1.access) = { permission: "system.role.update" };
}
~~~

1. Connect 拦截器按服务端完整方法名读取声明，例如 `/system.v1.RoleService/UpdateRole`。普通调用和服务端流均覆盖，原生 gRPC 与 Connect 使用同一判定。禁止从请求参数接收所需权限。
2. 验证 JWT、服务端会话和账号状态，构造可信操作者。旧系统启用的超级管理员沿用 `is_admin`，只跳过普通角色授权查询，不跳过身份、委托范围、数据边界和业务不变量。角色名称或角色编码为 admin 不自动获得超级管理员身份。
3. Service 统一执行授权。入口和 Service 使用同一检查方法，已验证的同请求、同操作者、同操作和同范围结果可复用。直接调用 Service 也必须执行检查。跨进程需重新验证身份和委托，不能信任客户端提交的操作者 ID。
4. 资源列表在查询和统计总数前应用数据范围，详情和写入校验目标归属。角色编辑还要检查可授予的权限范围，防止仅凭编辑资格扩大自身或他人授权。涉及权限或归属并发变化的敏感写入，在事务内复核相关状态。
5. 记录请求 ID、真实操作者、入口、操作编码、目标、判定和稳定原因码。日志不写令牌、密码或完整敏感请求。

## 3. 表结构与判定规则

`admin_menu_resource.path` 保存 RPC 完整方法名，服务端精确匹配后写入 `permission`。已移除 method 列。未知方法、通配符、公开和仅登录方法均拒绝绑定，包括管理员提交的请求。权限编码按小写分段、精确匹配，空值不授予权限。升级步骤见 [菜单资源迁移](后台系统使用与升级.md#菜单资源迁移)。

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

- 同一权限允许绑定多个节点。最终可按实际数据评估 `(menu_id, permission)` 唯一约束，不能对 permission 单列去重。多个菜单可能授予同一操作，需保留各自的有效来源。
- 先用执行计划核对 `admin_user_role(user_id, role_id)`、现有角色菜单联合索引和资源查询索引。授权查询读可见已提交变更的权威库，数据库异常按不可用处理，禁止放行。
- 首版不加 Redis 或进程级权限缓存。后续若压测证实瓶颈，先定义撤权、账号停用、多实例失效和版本核对，再评估缓存。不得跨请求复用长期有效的权限快照。
- 若出现大量独立于菜单的授权对象，再评估独立权限与角色权限表。首版无需为未来能力创建虚拟菜单或额外关系。

## 4. 旧库迁移对照

下表只用于核对旧库的 17 条绑定。当前 [seed.sql](../api_go/scripts/seed.sql) 直接使用 RPC 全名。RPC 方法和编码由系统契约声明。节点 ID 仅用于核对模板种子，存量库按真实资源关系迁移，不能按示例 ID 写死。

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

**原有 17 条绑定对应 15 个操作，维护版新增 11 条绑定，合计 28 条绑定和 26 个操作。** 详见[后台系统使用与升级](后台系统使用与升级.md)。 角色管理页需要读取菜单，用户管理页需要读取角色。移除节点 3 后，节点 8 仍可授予菜单列表权限，但不授予菜单详情。移除节点 8 后，节点 13 仍可授予角色列表权限，但不授予角色详情。搜索按钮没有独立资源时不得凭名字推导额外授权。

## 5. 各入口的行为

- **React 管理后台**。当前用户接口返回有效业务编码，菜单树沿用已启用节点。按钮按编码展示，不能根据列表权限推导写权限。撤权后即使界面尚未刷新，后端仍要拒绝。收到拒绝时刷新权限显示，不自动重放写请求。
- **[Next.js 网站](网站模板架构与实施方案.md)**。公开内容与会员工作区分开缓存。仅经后端验证绑定的身份可与移动端共享 Member 资源，服务端渲染和浏览器请求均需核验归属。
- **[Tauri 桌面端](Tauri桌面工具模板架构与实施方案.md)**。本地文件读写按用户选择和原生授权范围执行。云端接口校验会员身份和资源归属，云端授权不自动授予本地文件访问权。
- **统一移动端**。微信小程序、Android、iOS 各自验证登录凭证，绑定到同一 Member 后才可共享本人权益及获准资源。各端登录态独立，不继承后台菜单或管理员身份。详见[统一移动端模板架构与实施方案](统一移动端模板架构与实施方案.md)。
- **MCP**。`tools/list` 只展示当前用户与任务委托范围交集内的工具。`tools/call` 每次按当前身份和有效授权重新判断，不依赖列举结果。工具映射到业务操作，禁止自动暴露全部 RPC。系统方法通过 `mcp.v1.tool` 显式开放，自身权限和追加的 procedures 必须全部满足。复合工具逐项检查实际执行的动作。
- **助手审批**。API 校验本人、运行编号、草案摘要和期限，按风险二次验证。Redis 短暂保存绑定会话的审批凭据，禁止转发给模型或引擎。写入时再次检查有效会话、权限和目标状态。审计仅保留工具名、操作者、目标、运行编号和结果，详见[系统管理与审批](M3后台助手使用说明.md#系统管理与审批)。
- **Agent 与流式 RPC**。校验会话、运行记录及取消目标的归属。长流不能只依赖建连时的角色快照，继续读取受限数据、执行工具或恢复任务时重新校验。委托过期或授权撤销后停止受限操作，不能以 Agent 服务身份代替用户权限。

| 情况 | Connect 结果 | 处理要求 |
|---|---|---|
| 未登录、凭证失效或账号已停用 | Unauthenticated | 结束受保护请求，客户端重新认证 |
| 身份有效但缺少操作或数据范围权限 | PermissionDenied | 拒绝，避免泄露受限对象内容 |
| 权限存储不可用 | Unavailable | 不放行，区分依赖故障与真实拒绝 |
| 角色版本冲突 | Aborted，业务原因 ROLE_VERSION_CONFLICT | 重新读取后编辑 |

MCP 使用工具协议表达相同业务原因。不得笼统地把所有失败转成登录失效。

## 6. 存量升级与回退

新库只初始化业务表。旧库按 [M2 使用与迁移说明](M2使用与迁移说明.md#旧库升级)核对所有实例的配置、资源映射和实际账号权限。原策略表保留在原库，新服务不读取、不写入、不删除。自定义规则必须先确认能否用现有绑定和业务范围表达。

旧客户端的 `policy_refresh_pending` 字段已弃用，保留编号和默认值 false。客户端以请求结果判断成功，响应丢失时先核对实际数据，避免重复提交。旧策略表会在首次授权变更后过时，不可直接切回旧判定。

## 7. 验收清单

| 验证场景 | 预期结果 |
|---|---|
| 未声明方法、未知模式、空编码、重复注册 RPC | 生成或启动检查报告方法，运行时拒绝 |
| 公开登录、本人资料、普通用户、超级管理员、停用账号 | 三类模式边界清晰，停用账号不能依靠原登录状态继续访问 |
| 多角色并集、共享列表权限、禁用角色或菜单、撤销最后一条绑定 | 剩余有效来源继续授权，最后一条撤销提交后新请求拒绝 |
| 角色复制、修改、并发覆盖、编码重复、事务回滚 | 保留原版本冲突和唯一性约束，失败写入不形成部分授权 |
| RPC、MCP 调用同一操作 | 业务判定一致，Agent 额外受委托范围、工具开放范围及确认约束 |
| 工具列举后撤权、流式运行中撤权、跨用户读取会话 | 下次受保护操作被拒绝，不泄露其他用户的数据 |
| 数据库异常、撤权与事务提交 | 故障不放行，已提交写入不重试，不同入口均读取已提交的有效绑定 |
| 新库与升级库 | 28 条模板绑定、26 个操作逐一覆盖，自定义资源单独比对，不按总数代替授权结果验证 |

回归见[角色权限集成测试](../api_go/internal/handler/role_permissions_test.go)、[初始化测试](../api_go/command/init_db_test.go)和[登录测试](../api_go/command/login_test.go)和[跨入口撤权与权限码回填测试](../api_go/command/connect_test.go)。

设计参考：[Connect 拦截器](https://connectrpc.com/docs/go/interceptors/)、[Protobuf 自定义选项](https://protobuf.dev/programming-guides/proto2/#customoptions)、[OWASP 授权指南](https://cheatsheetseries.owasp.org/cheatsheets/Authorization_Cheat_Sheet.html)。
