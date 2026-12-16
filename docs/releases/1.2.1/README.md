# DDStarter 1.2.1 发布说明

2026-12-16 · [执行批次 B16](../../执行批次规划.md) · [校验清单](SHA256SUMS)

本版通过 Codeup 发布源码和版本标签。CLI、模板和助手的归档在发布机的 `cli/bin/release-1.2.1/`，不进入 Git。远程安装渠道在 B17 接入，真实 ACR 推送与部署由 B18 验收。

| 组件 | Git 标签 | 兼容范围 |
|---|---|---|
| DDStarter | `v1.2.1` | 同一提交的完整源码、协议及文档 |
| CLI | `cli/v1.2.1` | schema 1，项目声明使用 JSON 形式的 YAML。macOS ARM64 实测，Linux AMD64 和 ARM64 交叉编译 |
| 模板 | `template/v1.2.1` | 支持 api、admin、web、mobile、desktop，按需选择 member、agent 及 Docker。ZIP 共 375 个条目 |
| 独立助手 | `agent/v0.2.1` | 复用既有 0.2.1 引擎，Linux ARM64 镜像和配套 SQL。agent.v1 协议、配置版本 1、ADK Go 2.7.0 |

## 从固定版本创建项目

在已配置 Codeup 访问权限的机器上使用 Go 1.27.5。以下命令在仓库外生成示例，避免从移动中的 master 创建项目。

~~~sh
git clone --branch v1.2.1 --depth 1 git@codeup.aliyun.com:601282d657a5c7b95a42b958/douyacun/ddstarter.git ddstarter-1.2.1
src="$PWD/ddstarter-1.2.1"
(cd "$src/cli" && CGO_ENABLED=0 go build -mod=readonly -buildvcs=false -trimpath -ldflags '-s -w' -o bin/ddstarter .)
"$src/cli/bin/ddstarter" version
"$src/cli/bin/ddstarter" create sample --source "$src" --module example.org/sample --targets api,admin --git none --yes
~~~

在发行包目录执行 `shasum -a 256 -c SHA256SUMS`，并与本标签下的可信清单比对。仅使用源码时可用 `ddstarter pack --source "$src" --output template-1.2.1.zip` 重建模板。CLI 二进制以去除调试信息的正式构建为准，模板摘要与 B15 候选包一致。

## 变更和升级

- 新项目使用 ConnectRPC 与 RBAC。管理端按项目设置标题、页脚和开发代理，去掉上游示例发布配置。保留兼容 HTTP 接口与 Casbin 回退路径。
- 补齐历史库升级 SQL，移除重复的 Knife4j 压缩副本和未引用依赖。既有项目增补继续使用创建时的 CLI 与模板。无自动跨版本迁移。
- 新业务库按[后端说明](../../后端模板使用说明.md)初始化，旧库依次核对 [M2](../../M2使用与迁移说明.md)、[M3](../../M3后台助手使用说明.md)、[M4](../../M4多端模板使用说明.md) 的增量脚本。助手使用独立库和文件卷。回退前确认旧版本可读当前数据、会话、配置和待确认任务，版本切换不回滚数据库。
- [B14、B15 验收记录](../../progress/2026-12-B14-B15-history.md)覆盖双项目独立启动和各端构建。B16 从待提交的 Git 文件重建并比对模板，执行 CLI 测试和流水线 verify，核对助手镜像内程序与源码重编译结果。没有在 B16 进行云端部署、真机签名或生产数据库变更。
