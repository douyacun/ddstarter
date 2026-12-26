# DDStarter v0.1.1

[GitHub Release](https://github.com/douyacun/ddstarter/releases/tag/v0.1.1) · [SHA-256 校验清单](SHA256SUMS)

CLI、模板与 Agent 源码统一使用 GitHub 标签 v0.1.1。项目声明仍用 schema 1。此前 GitHub v0.1.0 对应旧渠道 CLI 和模板 2.4.0、Agent 0.8.0，历史项目补端仍按原版本与摘要读取。

## 升级前必读

- 四端新增本地开发和独审门禁。新建 Git 项目会安装提交检查，已有检出手工启用，详见[门禁说明](../../../.codex/README.md)。需 Python 3.9+。
- 支持独立服务 Docker 部署，完善 CLI 初始化、服务选择和助手工作台。Langfuse 默认关闭，启用前核对[追踪内容及隐私配置](../../M3后台助手使用说明.md#时间与可选追踪)。
- 更新 CLI 不迁移业务代码或数据库。旧助手库按[助手说明](../../M3后台助手使用说明.md)核对既有升级脚本，禁止直接覆盖现有库。

## 首次安装

可从发行页下载对应平台的二进制，核对 SHA256SUMS 后设置执行权限。源码安装使用 Git、tar、Go 1.27.5 和 shasum 或 sha256sum。

~~~sh
git clone --depth 1 --branch v0.1.1 https://github.com/douyacun/ddstarter.git
cd ddstarter
sh scripts/install.sh
export PATH="$HOME/.local/bin:$PATH"
ddstarter version
ddstarter doctor --template-version 0.1.1
~~~

## 版本切换和回退

首次从 Codeup 切换到 GitHub 版本请使用本版安装器，旧 CLI 会把 0.1.1 识别为降级。已有自定义链接时用独立的 `--prefix`。安装器管理的旧正式版本可运行 `sh scripts/install.sh --rollback` 回退。旧版模板首次下载仍需要 Codeup SSH 权限。
