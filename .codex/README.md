# 本地开发与独审

依赖 Python 3.9+、Git、各端开发工具和已安装依赖。命令在 Git 根执行。首次检出运行 `python3 .codex/gate.py install`，或从任意应用执行 make install-hooks。新建 Git 项目由 CLI 写入本地入口。自定义钩子和 core.hooksPath 需手工串联 `python3 .codex/gate.py staged` 并传播失败码。分仓在各仓单独执行，指南内模块路径相对联合工作区，Skill 取当前仓 .agents。协议改动须恢复同级消费端、工作区文件、项目声明及本地 CLI。

1. 开工、恢复和返修先读根和模块 AGENTS.md、架构文档、对应 development Skill。运行 `python3 .codex/gate.py quick`。已信任的 Codex Hook 在补丁或 Shell 后按工作树内容触发检查。其他客户端、父目录会话或未加载 Hook 时手动执行。
2. 修改后复验反例。准备提交时仅暂存任务范围。存在无关改动时使用隔离检出，禁止清理他人文件。运行 `python3 .codex/gate.py verify`。它核对暂存内容与工作区，生成协议并运行受影响端 make verify，共享变更覆盖所有已选端。涉及后端生产 Go、SQL 或协议时配置独立空测试库 PRIME_ROLE_TEST_DSN 和已初始化的 AGENT_TEST_DSN，仅配置相关端。禁止连接业务库。真实模型、真机和浏览器分别报告。
3. 独立审查者按各端 review Skill 核对原始需求、基准、git diff --cached、反例、测试日志及跳过项。协议或权限变化逐端检查身份、撤权、事务与前后端兼容。检查规则、测试、基线和钩子自身是否被削弱。仅审查者给出验证命令打印的 JSON，保留 base、tree、modules、skipped 及分仓 workspace，填写 reviewer、checks（实际核查及证据）、risks（含未测项），findings 列未解决 P0/P1，清零后 decision 才可为 pass。P2 记录到 risks。
4. 审查记录放在命令打印的 Git 私有目录 review.json。运行 `python3 .codex/gate.py status`。未通过只报告进度和阻塞。返修后重跑验证和独审。提交钩子复核暂存区及回执，禁止绕过。此机制核对声明，不鉴别实际操作者，不能防止有本机写权限者伪造凭证或禁用钩子。
