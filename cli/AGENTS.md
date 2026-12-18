# CLI 与模板维护

- 从命令参数、交互向导跟到配置校验与生成计划。非交互和 JSON 调用不得等待输入。校验本地模板根目录，报错说明路径与修复方法。预览不写入，执行前检查冲突，失败回滚本次改动。
- 新增或移动模板文件核对 `cli/files.txt`、选择条件、渲染和补端差异。模块指南按应用分发，二级标题由 moduleGuide 裁剪，改标题同步更新条件与测试。保留已定制的指南。
- MCP 工具契约和生成物只随 API 分发。新增契约同步核对 `proto/buf.gen.yaml` 的 Go 映射和 Connect 排除项，验证纯客户端不含工具描述符。
- 旧版单文件指南由 `cli/workflow.md.tmpl` 渲染。发布快照与摘要不可改写。模板仓维护命令不得带入业务项目。选择 agent 时按清单交付可独立构建的 agent_go，校验模块路径、测试样例、配置裁剪和旧版快照。
- 在 cli 运行 `go test ./...`、`go vet ./...`、`go build -o bin/ddstarter .`。涉及目标选择时从仓库根运行 `sh scripts/verify-combinations.sh`，另验补端、旧版离线创建和本地模板。
