# M3 本地验收记录

2026-12-16 · [执行批次](../执行批次规划.md) · [启用与回退](../M3后台助手使用说明.md)

## B05 独立引擎

- 新增 `agent.v1.AgentService` 的 11 个方法。管理端走 API 同源 Connect 服务端流，API 转内网 gRPC。助手由 API 环境配置开关控制。引擎使用独立模块、MySQL 库与文件卷，不导入 API 业务包。
- ADK Go v2.7.0、GenAI v1.75.0、MCP Go SDK v1.8.0。引擎声明最低 Go 1.26.10，本机用 Go 1.27.5。API 在 Go 1.24.13 构建。引擎用 ADK 的兼容模型接口接入 DeepSeek，配置含 Flash 和 Pro 两个别名。
- 真实 Flash 先用合成问题验证流式回复和单次用量，再用进程内只读 MCP 合成工具返回 42。结果为一次工具调用、两次模型用量、最终文本 42。真实模型未访问业务库。Pro 未进行付费调用。
- 隔离 MySQL 验证 ADK 会话、并发幂等、同会话互斥、跨用户和会话文件拒绝、断线续订、取消、中断恢复、流式文本去重、用量、回复下载引用。模拟模型 401，确认对外快照不包含供应商错误内容。模拟决议首次回执丢失，恢复时沿用原摘要和任务编号。
- 在独立业务库和 Redis 上回归登录、权限、角色版本、手工提交、工具列举后撤权、入口撤权、草案过期、跨用户确认、版本冲突、已提交决议重放。新库业务表共九张，已有库新增的两张表使用单独脚本。验证重复执行、注释及模型生成一致性。助手库建表脚本可重复执行。
- 模拟模型通过真实 ADK、MCP、业务 API 和隔离 MySQL 完成角色查询、草案、同意与去重。停止引擎时助手请求返回 HTTP 503，同一 API 的本人资料请求仍返回 200。
- Linux ARM64 静态二进制约 45 MB，镜像 `ddstarter-agent:0.1.0` 在本机启动两个容器，分别使用独立项目号、签名密钥、模拟模型凭据、配置、数据库和文件挂载。相同用户编号下跨项目信任和文件读取被拒绝。停掉首个容器后第二个仍能创建会话和文件。未上传镜像，未部署到真实项目。

## B06 管理端

- 升级至 antd 6.7.4、ProComponents 3.0.0、icons 6.3.4、antd-style 4.1.0 和 Ant Design X 2.10.0。移除 React 19 的 antd 5 补丁。基础升级先独立执行类型检查、单测和构建。助手按路由引入，模型内容只用纯文本渲染。
- Chrome 生产构建配合隔离 API、合成登录身份和模拟模型验证新建、Enter 提交、停止、切换会话后恢复、工具进度、查看变更、稍后处理和拒绝。菜单、角色和用户管理页均可加载表格。修复了重复嵌套路由、自定义 Sender 按钮使 Enter 失效和重复状态文案。
- 最终 `pnpm tsc`、`pnpm test --runInBand`（11 项）、`pnpm build` 通过。按构建产物与 source map 核对，主 JS 约 1.37 MB，gzip 约 451 KB，不含 X 模块。助手异步包约 148 KB，gzip 约 46 KB。共享 vendors 异步包约 1.33 MB，gzip 约 408 KB，也含 X 模块。以上为文件大小，实际首次访问还取决于缓存及共享包加载情况。
- 账号切换与撤权覆盖权限单测、服务端拒绝及跨用户隔离。尚未在两个真实用户之间手工换号、模拟生产网关断网或在移动真机验证软键盘。慢订阅通过独立持久游标和断开后重放验证，没有做高并发压测。

## 复验入口

各模块在自己的目录执行。所有测试只使用独立测试库，业务初始化和角色回归需要空库与独立 Redis。按 [M2 验收](2026-12-M2-history.md)配置业务测试环境。引擎测试库固定名为 `ddstarter_agent_test`，先执行助手库建表脚本，再提供 `AGENT_TEST_DSN`。

~~~sh
# api_go
GOTOOLCHAIN=go1.24.13 go test -race -count=1 ./...
GOTOOLCHAIN=go1.24.13 go vet ./...
GOTOOLCHAIN=go1.24.13 go build ./...

# agent_go
go test -race -count=1 ./...
go vet ./...
go build ./...
# 仅显式允许真实模型费用时运行。需已导出 DEEPSEEK_API_KEY
AGENT_LIVE_TEST=1 go test -count=1 -run '^TestDeepSeek$' -v

# admin_react
pnpm tsc
pnpm test --runInBand
pnpm build

# cli
go test ./...
go vet ./...
go build -o bin/ddstarter .
~~~

仓库根目录执行 `cli/bin/ddstarter doctor`、`cli/bin/ddstarter gen proto` 和 `cli/bin/ddstarter gen proto --check --against <M2协议目录>`。协议及生成物检查通过。分别在仓库外生成仅 API 和 API 加管理端的项目，验证 Go 构建、前端锁文件离线安装、类型检查、构建和协议检查。生成项目包含只读配置和部署文件，不复制完整引擎。未创建 Git 提交或推送。
