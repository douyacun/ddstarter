# 独立 Agent 引擎

## 修改边界

- 先判断需求归属。业务策略与示例见 `agent/AGENTS.md`，业务授权与事务见 `api_go/AGENTS.md`。引擎经内部 gRPC 接收委托，经 MCP 使用明确开放的能力，不导入 API 内部包、不访问业务表。
- `agent_go/config.go` 负责组合和启动校验。保持旧配置兼容，未知引用、预算越界和受众越权启动即失败。技能文件只读。业务字段校验留在工具端，通用加载器不解析业务语义。
- `agent_go/model.go` 负责 Google ADK、上下文、模型预算和工具派发。按助手声明与服务端实际授权取交集，隔离每次调用的身份和工具。不得让模型指定操作者、会话、凭据或任意 MCP 地址。模型重试受时限、调用次数和输出预算约束。
- `agent_go/run.go` 和 `agent_go/store.go` 维护运行状态、租约和恢复。先核对持久化状态再重试，保证取消、失联、并发接管后只有有效执行者能提交终态。事件回放不得重放副作用。确认结果不明先查回执，不能以模型文本推断成功。

## A2UI 与验证

- `agent_go/ui.go` 从可信结果投影 A2UI v0.9，按受众、协议版本、目录和客户端能力筛选。模型文本不得直接生成可执行组件。管理端仅开放注册动作，SubmitUIAction 复核原运行、归属、完成状态和修订号。会员仅有 TextResult。无能力或异常时保留文本路径。
- 在本模块执行 `go test ./...`、`go vet ./...`、`go build ./...`。配置与目录先看 TestConfigComposition、TestUICatalog、TestMemberCatalog。涉及生命周期、工具或 UI 时，用独立 AGENT_TEST_DSN 核验 TestOfflineADK、TestDecisionRecovery、TestMemberIsolation、TestUIFlow 等实际执行情况。覆盖过期动作、撤权、超时、取消和重复投递。真实模型另需授权，记录跳过项。
