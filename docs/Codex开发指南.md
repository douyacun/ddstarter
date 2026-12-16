# 用 Codex 开发 DDStarter 项目

B20 由 CLI 生成与所选端匹配的开发指南，业务代码由 Codex 根据需求和已有实现编写。Proto 负责接口契约，GORM Gen 负责表模型。业务规则、权限和数据范围都要显式设计。

## 使用 CLI 1.3.0

B20 命令位于 CLI 1.3.0。旧版 1.2.2 没有 `verify` 和 `gen model --check`。可按[安装指南](releases/1.3.0/README.md)安装。源码开发时在 DDStarter 仓库根执行以下命令，仅改变当前终端的搜索路径。

~~~sh
(cd cli && go build -trimpath -o bin/ddstarter .)
export PATH="$PWD/cli/bin:$PATH"
ddstarter version
cd ..
ddstarter create mall --module example.com/mall --targets api,admin --yes
cd mall
ddstarter verify --dry-run
~~~

把生成项目根目录交给 Codex。先看 AGENTS.md、README.md 和 ddstarter.yaml，再按 [CLI 使用说明](CLI使用说明.md)准备 Go、协议工具和所选端的依赖。前端在各自目录执行 `pnpm install --frozen-lockfile`。同版 CLI 补端会更新未改动的指南，保留已定制的文件。既有项目不会自动迁移，按需人工合并新增章节。

## 参考任务：修改角色名称

可以把下面这段作为需求交给 Codex，先对照现有行为，已有能力只补缺失测试。

> 检查管理员修改角色名称的完整流程。仅允许有权限且能管理目标角色的用户提交。两个窗口同时编辑时，后提交的旧版本应提示刷新，不能覆盖前一个结果。修改名称不得丢失原有授权。列出改动范围，补齐实现与测试，报告验证结果和跳过项。

| 核对顺序 | 从哪里读起 | 要回答的问题 |
| --- | --- | --- |
| 契约 | [RoleService](../proto/system/v1/system.proto)、[服务注册](../api_go/internal/http.go) | 详情返回哪些字段，更新怎样携带版本，错误怎样映射？ |
| 授权 | [操作目录](../api_go/internal/access/catalog.go)、[鉴权中间件](../api_go/internal/middleware/permission.go)、[数据范围](../api_go/internal/handler/scope.go) | 能访问方法的用户能否操作这条记录？撤权后再次提交会怎样？ |
| 写入 | [入口](../api_go/internal/handler/system.go)、[角色事务](../api_go/internal/handler/rbac.go)、[版本](../api_go/internal/handler/role_version.go)、[DAO](../api_go/internal/dao/admin_role.go) | 从 UpdateRole 跟到 doUpdateRole 和 applyRoleUpdate，确认事务中的范围复核、并发冲突和失败回滚。 |
| 管理端 | [访问控制](../admin_react/src/access.ts)、[请求封装](../admin_react/src/services/system/role.ts)、[编辑表单](../admin_react/src/pages/system/Role/components/SaveForm.tsx) | 版本来自哪次详情请求，如何避免用旧表单覆盖新授权？ |
| 回归 | [协议测试](../api_go/command/connect_test.go)、[权限测试](../api_go/internal/handler/role_permissions_test.go)、[按钮测试](../admin_react/src/pages/system/Role/permissions.test.ts) | 成功、重名、越界、撤权、旧版本和失败后的原数据是否都有断言？ |

新业务复用上述检查顺序。系统模块保留了兼容 REST 路由和角色菜单同步逻辑。新服务按实际需要注册描述符、方法权限和生成目标，核对 [Buf 配置](../proto/buf.gen.yaml) 与 [CLI 生成范围](../cli/proto.go)。菜单、已有角色授权及 MCP 工具分别决定，新增接口默认不授予权限。

### 纯 RPC 维护示例

发行清单查询使用 system.v1 中的 ReleaseService，权限边界见[权限设计](ConnectRPC权限设计.md)。将服务加入现有 system.proto，保持生成范围不变。通过服务构造器注册处理器，客户端共用 transport。测试分别统计方法、兼容路由和权限编码，确认新增一个登录型方法时后两者数量不增加。真实项目使用版本库已提交的 SHA256SUMS，无需为只读发布快照新建业务表。

## 从修改到验收

1. 协议有改动时执行 `ddstarter gen proto`，审查差异。使用 `ddstarter verify --targets api,admin --against 旧协议目录` 校验兼容性。若只发现生成物过期，先核对源协议，显式重新生成并复跑。
2. 新表同步维护初始化 SQL、升级脚本和 [GORM 表清单](../api_go/command/gen_model.go)。在隔离开发库验证初始化、旧库升级和重复执行。按 [模型更新步骤](CLI使用说明.md#4-更新模型)预览、确认，再执行 `ddstarter gen model --check`。检查仅比较生成的 Go 文件，不检查全部索引和外键，也不删除移出清单的旧文件。
3. 在生成项目根执行 `ddstarter verify --targets api,admin --json`。省略目标检查全部已选应用。标准输出为结果，子进程日志走标准错误。首项失败即停止，构建可能写入本地构建目录。命令不自动安装依赖、修复生成物或部署。
4. 报告已执行项、跳过项和恢复办法。涉及权限和并发时在 api_go 另跑 `go test -race ./...`。涉及数据库时单列迁移及回退顺序。

| 目标 | verify 实际执行 |
| --- | --- |
| api | Go 测试、vet、构建 |
| admin | 类型检查、串行测试、生产构建 |
| web | 构建后执行 check |
| mobile | check 和已选平台资源构建，可用 `--targets mobile --platforms weixin` 缩小范围 |
| desktop | 前端构建、Rust 锁版测试 |

API、后台及启用会员的网站和移动端先核对协议。member 和 agent 是功能开关。独立引擎的验收在维护仓执行。签名、真机、线上发布不在 verify 范围内。

**集成测试会写入测试库。** 仅为独立空库 ddstarter_init_test、prime_role_test 分别配置 DDSTARTER_INIT_TEST_DSN、PRIME_ROLE_TEST_DSN，另用 DDSTARTER_TEST_REDIS_PORT 指向隔离 Redis。复跑前重新准备空库。缺配置时查看结果 message 和 JSON 字段 missingIntegration，退出码为零也不能推断集成测试齐全。不要把连接串写入提示词和版本库。

模板仓维护者在 cli 目录运行 `go test ./...` 和 `go vet ./...`，在仓库根运行 `cli/bin/ddstarter doctor --source .` 和 `cli/bin/ddstarter gen proto --check`。生成项目的 verify 依赖 ddstarter.yaml。
