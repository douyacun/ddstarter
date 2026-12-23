# 用 Codex 开发 DDStarter 项目

B20 由 CLI 生成与所选端匹配的开发指南，业务代码由 Codex 根据需求和已有实现编写。Proto 负责接口契约，GORM Gen 负责表模型。业务规则、权限和数据范围都要显式设计。

## 从业务项目反哺模板

在同一工作区并排放置业务项目和 `ddstarter/`。工作区根 `AGENTS.md` 负责提醒，`.agents/skills/ddstarter-feedback/SKILL.md` 负责评估与移植。单独打开业务项目时，按项目根指南的相对位置读取工作区文件即可。Skill 仅供工作区开发，不随生成项目分发，不依赖全局配置。

- 只评估时可说「用 $ddstarter-feedback 检查本次修复，列出适合反哺的部分」。比较创建时模板、业务项目和当前模板，说明复现证据及项目专属差异。
- 确认执行时可说「将这次修复的通用部分反哺 DDStarter，保留业务规则」。按根因修改模板，在新生成的项目验证，汇报未移植项和升级影响。提交、推送、发布分别依用户授权。

本地创建用 `--source` 指向更新后的模板目录。已有项目不会自动改写指南，旧项目可手动补充反哺入口。独立工作区没有该 Skill 时，项目自身的开发和验证照常进行。

## 大屏与手机界面

下列 Skill 由 DDStarter 模板维护，CLI 按所选应用复制到项目根目录的 `.agents/skills/`。生成后由各项目独立维护，无需在上级工作区重复安装。

选择 API 或管理后台时，CLI 同步交付 [i18n](../.agents/skills/i18n/SKILL.md)。API 的公开错误由 `api_go/internal/i18n` 维护，运行 `go test ./internal/...` 校验。客户端通过 `Accept-Language` 指定偏好，默认简体中文。调用方根据 Connect 状态和 `X-Error-Code` 处理错误，提示仅用于展示。菜单按完整编码显示译名，编辑和保存使用原始名称。

修改界面时同时维护简体中文和英文，在 admin_react 运行 `pnpm i18n:check`。测试和构建也会自动检查词条、占位符、路由引用与中文硬编码。动态文案、输入保留和长英文布局需在大屏及手机手动验证。聊天与卡片词条随 Agent 分发。

选择管理后台或网站时，CLI 随项目交付 [responsive-ui](../.agents/skills/responsive-ui/SKILL.md)。项目根和对应模块的 AGENTS.md 要求界面开发前读取该 Skill。它约束 Codex 开发流程，不参与业务助手运行。纯 API 项目不带此 Skill。

例如让 Codex「按 $responsive-ui 改造用户列表，验证大屏和手机上的筛选、行详情及删除取消」。后台复用 `src/pages/system/MobileTable.tsx` 的搜索、操作和详情，桌面保留原表格。后台默认在 768px 切换布局，验证 767px 和 768px 两侧。已有项目需同步 Skill 与指南，界面代码按差异合并。

## 使用本地分层模板

[CLI 和模板 1.5.0](releases/1.5.0/README.md) 默认提供分层指南。已发布的 [1.4.1](releases/1.4.1/README.md) 仍生成单文件指南。以下命令从 DDStarter 仓库根运行，仅改变当前终端的搜索路径。

~~~sh
(cd cli && go build -trimpath -o bin/ddstarter .)
export PATH="$PWD/cli/bin:$PATH"
ddstarter version
source_dir="$PWD"
cd ..
ddstarter create mall --source "$source_dir" --module example.com/mall --targets api,admin,agent --yes
cd mall
ddstarter verify --dry-run
~~~

把生成项目根目录交给 Codex。先看 AGENTS.md、README.md 和 ddstarter.yaml，再按 [CLI 使用说明](CLI使用说明.md)准备 Go、协议工具和所选端的依赖。前端在各自目录执行 `pnpm install --frozen-lockfile`。同版 CLI 补端会更新未改动的指南，保留已定制的文件。既有项目不会自动迁移，按需人工合并新增章节。

## 按职责选择指南

根 [AGENTS.md](../AGENTS.md) 只写跨模块规则。生成项目从根文件的模块链接进入，按选择保留相关章节。下表的链接指向模板源码。

| 需求 | 先读 | 验证重点 |
|---|---|---|
| 契约、权限、表或 MCP 工具 | [API](../api_go/AGENTS.md) | 操作授权、资源范围、事务与迁移 |
| 管理页面和助手卡片 | [管理后台](../admin_react/AGENTS.md) | 角色按钮、Chat 与 Workspace、确认和文本回退 |
| 助手指令、示例和能力组合 | [项目助手](../agent_go/AGENTS.md) | 选择 agent，可对接已有 API。分别选择管理或会员技能 |
| 面向用户的页面 | [网站](../web_nextjs/AGENTS.md)、[移动端](../mobile_uniapp/AGENTS.md)、[桌面端](../desktop_tauri/AGENTS.md) | 静态与会员模式、平台包、会话隔离 |
| 模型接入、预算、恢复 | [独立引擎](../agent_go/AGENTS.md) | 源码版项目在独立模块维护，禁止导入业务 API 内部包 |
| 项目创建、补端、发布 | [CLI](../cli/AGENTS.md) | 仅模板仓维护，校验清单、裁剪和旧版兼容 |

只选后台并对接外部 API 时，后台可以生成助手界面，项目内没有助手配置。定制过的指南在补端时整份保留，请对照新增模块核对链接与可选章节。

## 参考任务：调整角色菜单

**只有表达方式变化时**，例如用户说“把刚才那项去掉”，先看 roles 技能对上下文和歧义的约定。目标不明确就追问，禁止用字符串匹配猜测目标。沿用已有工具，不增加服务或表。

**需要新增能力时**，先列出可读字段、操作人和可管理范围。参照 [GetRole](../proto/system/v1/system.proto) 在 RPC 声明权限和工具，逐字段限定输入输出，复用同名业务方法。后台默认按权限自动发现，Skill 仅补充使用方式和反例。按[新增业务工具](Agent架构与实施方案.md#新增业务工具)生成协议并验证撤权、审批及审计。引擎处理预算、调用与恢复。只有出现新的可靠结果类型时才评估扩充 A2UI 目录及各端渲染。

| 输入或事件 | 期望行为 |
|---|---|
| 查询角色 42 的菜单 | 只调用 read_role，结果按实际读取内容展示 |
| 明确调整角色 42 的菜单 | 获取当前版本，用完整的新菜单列表生成草案，等待本人确认 |
| 确认前改口或管理员撤权 | 改口重新生成草案，撤权后拒绝提交。不能复用过期版本 |
| 确认后网络中断 | 先核对回执，结果未明时不重复写入 |
| 会员提出同样要求 | 不暴露管理工具和数据，界面只支持会员文本结果 |

按本次改动选择相关用例进行编码和评审。

## 参考任务：修改角色名称

可以把下面这段作为需求交给 Codex，先对照现有行为，已有能力只补缺失测试。

> 检查管理员修改角色名称的完整流程。仅允许有权限且能管理目标角色的用户提交。两个窗口同时编辑时，后提交的旧版本应提示刷新，不能覆盖前一个结果。修改名称不得丢失原有授权。列出改动范围，补齐实现与测试，报告验证结果和跳过项。

| 核对顺序 | 从哪里读起 | 要回答的问题 |
| --- | --- | --- |
| 契约 | [RoleService](../proto/system/v1/system.proto)、[服务注册](../api_go/internal/http.go) | 详情返回哪些字段，更新怎样携带版本，错误怎样映射？ |
| 授权 | [操作目录](../api_go/internal/access/catalog.go)、[鉴权中间件](../api_go/internal/middleware/permission.go)、[数据范围](../api_go/internal/handler/scope.go) | 能访问方法的用户能否操作这条记录？撤权后再次提交会怎样？ |
| 写入 | [入口](../api_go/internal/handler/system.go)、[角色事务](../api_go/internal/handler/rbac.go)、[版本](../api_go/internal/handler/role_version.go)、[DAO](../api_go/internal/dao/admin_role.go) | 从 UpdateRole 跟到 systemActions.UpdateRole 和 applyRoleUpdate，确认事务中的范围复核、并发冲突和失败回滚。 |
| 管理端 | [访问控制](../admin_react/src/access.ts)、[请求封装](../admin_react/src/services/system/role.ts)、[编辑表单](../admin_react/src/pages/system/Role/components/SaveForm.tsx) | 版本来自哪次详情请求，如何避免用旧表单覆盖新授权？ |
| 回归 | [协议测试](../api_go/command/connect_test.go)、[权限测试](../api_go/internal/handler/role_permissions_test.go)、[按钮测试](../admin_react/src/pages/system/Role/permissions.test.ts) | 成功、重名、越界、撤权、旧版本和失败后的原数据是否都有断言？ |

新业务复用上述检查顺序。系统模块使用 ConnectRPC，菜单资源按 RPC 全名绑定，列表使用 Page，成功响应必须提供 BaseResp。新服务按实际需要注册描述符、方法权限和生成目标，核对 [Buf 配置](../proto/buf.gen.yaml) 与 [CLI 生成范围](../cli/proto.go)。菜单、已有角色授权及 MCP 工具分别决定，新增接口默认不授予权限。

### 纯 RPC 维护示例

发行清单查询使用 system.v1 中的 ReleaseService，权限边界见[权限设计](ConnectRPC权限设计.md)。将服务加入现有 system.proto，保持生成范围不变。通过服务构造器注册处理器，客户端共用 transport。测试分别统计方法和权限编码，确认新增一个登录型方法时权限编码数量不增加。真实项目使用版本库已提交的 SHA256SUMS，无需为只读发布快照新建业务表。

## 从修改到验收

1. 协议有改动时执行 `ddstarter gen proto`，审查差异。使用 `ddstarter verify --targets api,admin --against 旧协议目录` 校验兼容性。只提交源协议和生成配置，禁止提交 proto/gen。
2. 新表同步维护初始化 SQL、升级脚本和 [GORM 表清单](../api_go/command/gen_model.go)。在隔离开发库验证初始化、旧库升级和重复执行。按 [模型更新步骤](CLI使用说明.md#4-更新模型)预览、确认，再执行 `ddstarter gen model --check`。检查仅比较生成的 Go 文件，不检查全部索引和外键，也不删除移出清单的旧文件。
3. 在生成项目根执行 `ddstarter verify --targets api,admin --json`。省略目标检查全部已选应用。标准输出为结果，子进程日志走标准错误。首项失败即停止，构建可能写入本地构建目录。共享协议项目会重新生成所选端的协议代码。应用依赖需提前安装，命令不会部署。
4. 报告已执行项、跳过项和恢复办法。涉及权限和并发时在 api_go 另跑 `go test -race ./...`。涉及数据库时单列迁移及回退顺序。

| 目标 | verify 实际执行 |
| --- | --- |
| api | Go 测试、vet、构建 |
| admin | 类型检查、串行测试、生产构建 |
| web | 构建后执行 check |
| mobile | check 和已选平台资源构建，可用 `--targets mobile --platforms weixin` 缩小范围 |
| desktop | 前端构建、Rust 锁版测试 |

API、后台及启用会员的网站和移动端先核对协议。源码版项目用 `ddstarter verify --targets agent` 验证独立引擎，集成测试另需独立 AGENT_TEST_DSN。签名、真机、线上发布不在 verify 范围内。

**集成测试会写入测试库。** 仅为独立空库 ddstarter_init_test、prime_role_test 分别配置 DDSTARTER_INIT_TEST_DSN、PRIME_ROLE_TEST_DSN，另用 DDSTARTER_TEST_REDIS_PORT 指向隔离 Redis。复跑前重新准备空库。缺配置时查看结果 message 和 JSON 字段 missingIntegration，退出码为零也不能推断集成测试齐全。不要把连接串写入提示词和版本库。

模板仓维护者在 cli 目录运行 `go test ./...` 和 `go vet ./...`，在仓库根运行 `cli/bin/ddstarter doctor --source .` 和 `cli/bin/ddstarter gen proto --check`。生成项目的 verify 依赖 ddstarter.yaml。
