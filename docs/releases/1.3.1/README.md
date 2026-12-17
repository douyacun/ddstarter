# DDStarter CLI 1.3.1 安装与分发

2026-12-17 · CLI 补丁发布 · [CLI 校验值](SHA256SUMS) · [模板与引擎清单](../1.2.1/README.md)

CLI 标签为 `cli/v1.3.1`，继续使用 `template/v1.2.1`、schema 1 和 `agent/v0.2.1`。项目总版本仍为 `v1.2.1`。通过 Codeup SSH 按标签分发源码，安装器在本机编译并校验二进制。无需预先克隆模板仓库，也不依赖公开下载站。

本版新增中文命令索引和 `ddstarter help create` 参数详解。创建向导按选中的应用询问 Go 模块、已有 API 地址、移动平台和部署配置。已安装 1.3.0 的用户请使用下方新版安装器。升级不会改写既有业务项目。参见[使用手册](../../../README.md)。

## 首次安装

需具备本仓库 Codeup SSH 读权限、Git、tar、Go 1.27.5 和 shasum 或 sha256sum。支持 macOS ARM64、Linux AMD64 和 Linux ARM64。用正式版本的 Go 工具链复现二进制摘要，安装器不会下载工具链或修改 shell 配置。

~~~sh
(
  set -eu
  repo=git@codeup.aliyun.com:601282d657a5c7b95a42b958/douyacun/ddstarter.git
  dir="$HOME/.local/share/ddstarter/1.3.1"
  mkdir -p "$dir"
  cd "$dir"
  git archive --remote="$repo" refs/tags/cli/v1.3.1 scripts/install.sh > installer.tar
  tar -xf installer.tar scripts/install.sh
  sha=7e75afb8f3fcae2565951e66dfc517763f3bc7f877179f330abc0daa92a137f9
  if command -v sha256sum >/dev/null; then
    echo "$sha  scripts/install.sh" | sha256sum -c -
  else
    echo "$sha  scripts/install.sh" | shasum -a 256 -c -
  fi
  sh scripts/install.sh
)
export PATH="$HOME/.local/bin:$PATH"
ddstarter version
ddstarter doctor --template-version 1.2.1
~~~

已有本版源码时，在仓库根执行 `sh scripts/install.sh` 即可。默认安装到 `~/.local/bin/ddstarter`，已存在的非托管入口不会被替换。自定义绝对路径用 `--prefix`，后续切换时指定相同目录。

## 创建和补端

在准备放置项目的父目录执行以下命令。交互模式可直接执行 `ddstarter create`。

~~~sh
ddstarter create mall --module example.com/mall --name 商城 --dry-run
ddstarter create mall --module example.com/mall --name 商城 --yes
cd mall
ddstarter check
ddstarter add web --offline --yes
~~~

- 默认从 Codeup 的固定模板标签读取 Git 归档，按 CLI 内置清单重建 ZIP，仅接受 SHA-256 为 `f8ad3bb680504b1b40ec2cccaf794ee63c48c4394278e42492f63e0ad021f273` 的模板。项目声明保存版本与摘要，不写入 SSH 凭据。
- 首次成功执行 doctor 或实际创建后，缓存位于 `~/.ddstarter/cache/templates/<SHA256>.zip`。预览不会填充缓存。命中时重新校验，损坏时联网重新获取同版本。指定 `--offline` 后缓存缺失或损坏直接失败，不改项目。离线仅针对模板，构建依赖需另行准备。
- 维护仓内默认读取本地模板。显式指定 `--template-version 1.2.1` 可选择发行版。CLI 版本和模板版本分别选择，当前没有模板 1.3.1。基于本地目录创建的项目补端时继续传 `--source 原目录`。自建 HTTPS 站点继续使用 [M4 的 URL 与摘要参数](../../M4多端模板使用说明.md)。
- 功能和依赖检查见 [CLI 使用说明](../../CLI使用说明.md)。本次发布不对既有项目做自动迁移，不向 ACR 推送镜像。

## 版本切换和回退

~~~sh
installer="$HOME/.local/share/ddstarter/1.3.1/scripts/install.sh"
sh "$installer" --version 1.3.0
sh "$installer" --rollback
ddstarter version
~~~

切换操作在校验成功后替换符号链接。首次安装没有上一个版本，可显式安装旧版。重复安装当前版本不会清除上次切换记录。`--rollback` 仅使用本地上一个成功安装的版本，`--offline --version 1.3.1` 可指定已安装的版本。1.2.1 的命令仍需显式传入模板来源。校验失败时保留当前入口，检查安装目录和工具链后重试。

## 验收

在本版本仓库根运行 `sh scripts/verify-install.sh`。脚本访问真实 Codeup 标签，安装到临时前缀，隔离模板缓存。验证指定版本、重复安装、离线回退、损坏版本拒绝、首次预览、模板摘要拒绝、断网创建和补端、损坏缓存拒绝及联网修复。Linux 两种架构交叉编译，运行验收限 macOS ARM64。
