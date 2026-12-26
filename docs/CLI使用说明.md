# DDStarter CLI 使用说明

日常使用先按 [CLI 安装指南](releases/0.1.1/README.md) 安装 CLI。无需克隆仓库，在项目父目录直接运行 `ddstarter create mall --module example.com/mall --yes`。下文保留从本地源码开发和测试模板的操作。

容器构建与初始化见[Docker 打包与部署方案](Docker打包与部署方案.md)。创建时可选 `--deploy docker|none`。镜像、环境、状态、流水线和回退命令见 [M5 发布与回滚](M5发布与回滚.md)。

[0.1.1 发布清单](releases/0.1.1/README.md)提供固定标签、源码构建方式及 SHA-256。CLI 0.1.1 保留对正式模板 2.4.0、2.3.0、2.2.0、2.1.0、2.0.0、1.5.1、1.5.0、1.4.2、1.4.1 和 1.2.1 的支持，补端使用原始版本和摘要。

源码版 CLI 支持 api、admin、web、mobile、desktop 和可选的 agent。网站、移动端和桌面端默认带用户登录。Git 布局支持 mono、none 和 separate。多端组合、add、dev、build、pack 及远程校验见 [M4 多端模板使用说明](M4多端模板使用说明.md)。

模板 0.1.1 选择 agent 时交付完整 `agent_go/` 模块和按受众裁剪的配置。正式模板 1.5.0 保留原来的配置交付方式。按[使用手册](使用手册.md)创建或在同版项目中执行 `ddstarter add agent --yes`。外部 API 项目可用 `--module` 设置前缀，省略时默认 `example.com/项目ID`，业务 API 仍须实现兼容的委托和回调。

`setup`、`doctor`、`verify`、`build`、`gen proto` 和 `docker build` 均可指定 `--targets agent`。源码版同时选择 API 和助手时可用 `ddstarter start` 自动联启，详见[本地启动](使用手册.md#本地联启-ai-助手)。单独启动使用 `ddstarter dev --targets agent`。省略目标时 dev 不启动助手，其他构建和检查覆盖已选模块。生成 API 协议时同步更新引擎通用协议，单独生成引擎时不需要 API 源码。

源码版 CLI 创建时按模板清单检查完整性。已有项目可删除后台业务页面和对应服务文件，需同步清理路由及引用，并用 `pnpm tsc` 和 `pnpm build` 验证。

CLI 0.1.1 支持项目内 `info`、`doctor`、`setup`、`self upgrade|rollback` 和 Shell 补全。示例及参数说明统一见 [初始化](使用手册.md#一键初始化)和[升级、回退与补全](使用手册.md#cli-升级回退和补全)。

## Codex 开发和验证

[Codex 开发指南](Codex开发指南.md)说明如何使用 CLI 0.1.1。生成项目根目录运行 `ddstarter verify --dry-run` 预览，`ddstarter verify --json` 执行，按需指定 `--targets api,admin`。旧版 1.2.2 仍按原生命令验证。

## 1. 生成项目

执行 `ddstarter help` 查看命令索引。使用 `ddstarter help create` 或 `ddstarter create --help` 查看各参数的用途、默认值、可选值及组合限制。直接运行 `ddstarter create` 进入向导。正式版支持[方向键和空格选择](使用手册.md#交互菜单)。

从 `ddstarter/` 的父目录执行。构建只用 Go 标准库，集成验证使用 Go 1.24.13。源码版默认在当前目录创建项目，在 master 上提交「项目初始化」并安装依赖，不推送远端。创建时按提示选择本地数据服务。未配置时进入项目运行 `ddstarter setup`，再运行 `ddstarter start`。

~~~sh
export GOTOOLCHAIN=go1.24.13
(cd ddstarter/cli && go build -o bin/ddstarter .)
starter="$PWD/ddstarter/cli/bin/ddstarter"
source_dir="$PWD/ddstarter"
"$starter" version
"$starter" doctor --source "$source_dir"
"$starter" create mall --source "$source_dir" --module example.com/mall --name 商城 --dry-run
"$starter" create mall --source "$source_dir" --module example.com/mall --name 商城 --yes
cd mall
"$starter" check
~~~

交互创建可运行 `"$starter" create --source "$source_dir"`。只生成后端时追加 `--targets api`，跳过 Git 初始化时追加 `--git none`。已有同名目录会停止，即使带有 `--yes`。命令后支持 `--verbose`、`--json` 和 `--non-interactive`。退出码 0 表示命令完成，1 表示执行错误，2 表示参数或配置错误，3 表示冲突。预览返回 0 时仍未写入项目。

### B24 和 B25 交互功能

[交互菜单](使用手册.md#交互菜单)、[项目预设](使用手册.md#项目预设)和[个人配置](使用手册.md#个人配置)使用 CLI 0.1.1。用 `ddstarter config --help` 查看白名单。脚本可用 `ddstarter config list --json` 查询个人配置。个人默认值会影响未明确指定选项的创建命令，自动化环境建议使用固定项目声明或隔离 HOME。

`ddstarter add` 无目标时仅在交互终端打开菜单。脚本继续使用 `ddstarter add web --dry-run` 等显式参数，确认后用 `--yes` 写入。遇到手写文件冲突时先检查文件差异，增补不会自动覆盖业务内容。

## 2. 配置文件

项目声明使用 JSON 形式的 YAML，文件名为 `ddstarter.yaml`。仅接受下列 JSON 对象写法，不解析缩进式 YAML、锚点或注释。配置限制 64 KiB，未知字段会报错。下面内容可保存为 `crm.yaml`，在目标父目录执行 `"$starter" create --config crm.yaml --source "$source_dir" --yes`。

~~~json
{
  "schemaVersion": 1,
  "template": { "version": "local" },
  "project": { "id": "crm", "name": "客户管理", "module": "example.com/crm" },
  "targets": ["api", "admin"],
  "git": "mono"
}
~~~

命令行显式选项覆盖配置。生成的声明包含选中模板文件和启动说明模板的 SHA-256 摘要。复用声明时会核对来源摘要，切换模板或目标前应确认来源并准备对应声明。运行密钥和连接信息只放在环境变量或被忽略的本地配置中。

## 3. 启动与验证

- 在 MySQL 中准备项目专属空库，按生成目录的 README 和[后端模板使用说明](后端模板使用说明.md)填写本地配置。示例库名和 Redis 前缀取项目 ID。每个项目使用独立 JWT 密钥和初始密码，首次初始化后移除密码环境变量。
- 管理端使用 Node 24、pnpm 10，进入 `admin_react/` 执行 `pnpm install --frozen-lockfile`、`pnpm dev`。开发代理读取 `DDSTARTER_API_URL`，生产环境在同源网关转发 `/api/`。
- 两套开发服务器同时运行时为 Umi 预留额外端口。示例中 mall 用 API 8080、管理端 8000，crm 用 API 8180、管理端 8100。在 crm 后端执行 `DDSTARTER_SERVER_ADDR=127.0.0.1:8180 go run . server`，管理端执行 `PORT=8100 DDSTARTER_API_URL=http://127.0.0.1:8180 pnpm dev`。
- 项目根目录的 `check` 检查清单中的主要文件、Go 导入、模块路径、前端包名和禁入目录。它不会连接数据库，也不会替代编译、测试和登录验证。

## 4. 更新模型

在可信的生成项目根目录执行。模型来源和字段规则沿用该项目的 `api_go/command/gen_model.go`。

1. `"$starter" gen model --dry-run` 只列出已有模型路径，不访问数据库。
2. `"$starter" gen model` 在临时副本运行生成器，读取本地配置与环境变量指定的数据库，比较模型。1.2.2 仅比对内置的 13 个模型，1.5.0 还会识别加入生成清单的新模型。存在差异时输出变更和确认摘要。未安装系统 diff 时仅列文件名，应自行核对后再确认。
3. 按输出运行 `"$starter" gen model --apply <摘要>`。重新生成并核对前后文件摘要，过期确认失败。仅更新确认范围内的生成文件，遇到冲突回滚本次已写入的文件。完成后再执行一次比较和后端测试。
4. 1.5.0 可用 `"$starter" gen model --check` 连接配置的开发库，只比较不写回项目。有差异返回 3。检查不会主动删除旧文件。

## 5. 维护模板

[文件清单](../cli/files.txt)随二进制嵌入。新增模板文件时更新清单并重新构建 CLI。不要加入本地配置、私有凭据、构建目录、依赖缓存、仓库历史或其他可选端。清单内的配置示例须保持无密钥。测试在 `cli/` 执行 `go test -count=1 ./...`、`go vet ./...`。涉及模板内容改动时，在仓库外分别生成纯 API 和 API 加管理端项目，按改动范围验证构建和功能。

## 协议生成

当前源码模板将生成目录排除在 Git 和模板清单之外。默认创建及 `setup --mode deps --yes` 会在安装依赖后生成。首次检出、补端或跳过安装后，在根目录执行 setup。旧版项目保留原来各端的生成目录及比对流程。

Go 使用 `proto/go.mod` 与根目录 go.work，应用模块中的相对 replace 支持独立工具链构建。前端通过 pnpm workspace 引用私有包 `@ddstarter/proto`。后台和会员网站按服务路径导入，例如 `@ddstarter/proto/agent/v1/agent_pb`。移动端用 `import type { Calls } from '@ddstarter/proto/mobile'`。纯静态站和离线端无需代码生成。

CLI 按目标检查工具版本。缺少 Buf 或 Go 插件会通过 go install 安装到用户缓存，首次需联网及 Go 工具链。ES 插件来自后台或网站的 pnpm 锁文件。离线使用前先安装前端依赖，并将以下工具安装在 CLI 同目录或 PATH 中。

~~~sh
export GOBIN="$(dirname "$starter")"
go install github.com/bufbuild/buf/cmd/buf@v1.54.0
go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.6
go install connectrpc.com/connect/cmd/protoc-gen-connect-go@v1.18.1

"$starter" gen proto --dry-run
"$starter" gen proto
"$starter" gen proto --check
"$starter" gen proto --targets api --check
~~~

系统 RPC 在 `proto/system/v1/` 标注工具，API 和后台共享 `proto/mcp/v1/` 注解。执行 `ddstarter gen proto --targets api` 更新 Go 消息和描述符。API 注册工具时生成 JSON Schema，无需单独生成 JSON 文件。详见[新增业务工具](Agent架构与实施方案.md#新增业务工具)。

输出为 `proto/gen/go`、`proto/gen/ts` 和 `proto/gen/mobile`。选择一个端会保留同语言其他端的契约。普通生成先执行 Buf lint，只覆盖或清理带生成器标记的文件。手写文件冲突时停止。`--check` 仅比较，不能用于首次生成。

`start`、`dev` 和 `build` 按输入和产物摘要检测变化。`verify` 重新生成并执行检查。CI 使用 `gen proto --check --against 旧版协议目录` 检测兼容性。云效默认对比父提交，可通过 `DDSTARTER_PROTO_BASE` 指向已检出的基线版本，浅克隆需确保基线可用。
