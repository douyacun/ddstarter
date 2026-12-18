# DDStarter 1.4.2 正式发行

2026-12-18 · [SHA-256 清单](SHA256SUMS) · [使用手册](../../../README.md)

Codeup 同一提交发布 `v1.4.2`、`template/v1.4.2` 和 `cli/v1.4.2`。Agent 继续使用 [0.4.0](../1.4.1/README.md)，无需迁移数据库。

- 模板包含 387 个清单文件及版本标记。根开发指南链接到所选应用，按助手、会员和移动平台裁剪章节。补端保留已定制的指南。
- 创建向导提前检查本地模板根目录。父目录下存在完整 ddstarter 模板时推荐该子目录，避免选错目录后才报 AGENTS.md 缺失。
- 发行采用 Git SSH 标签分发。安装器重建并核对 CLI，CLI 按固定摘要核验模板。发布机的 ZIP 和三平台二进制位于 cli/bin/release-1.4.2，未提交到 Git。

## 首次安装

需具备本仓库 Codeup SSH 读权限、Git、tar、Go 1.27.5 和 shasum 或 sha256sum。支持 macOS ARM64、Linux AMD64 和 Linux ARM64。用正式版本的 Go 工具链复现二进制摘要，安装器不会下载工具链或修改 shell 配置。

~~~sh
(
  set -eu
  repo=git@codeup.aliyun.com:601282d657a5c7b95a42b958/douyacun/ddstarter.git
  dir="$HOME/.local/share/ddstarter/1.4.2"
  mkdir -p "$dir"
  cd "$dir"
  git archive --remote="$repo" refs/tags/cli/v1.4.2 scripts/install.sh > installer.tar
  tar -xf installer.tar scripts/install.sh
  sha=6fb37249290fccccff59f8fcf08598019e5d2109eaf34a596b5e12fe035775ba
  if command -v sha256sum >/dev/null; then
    echo "$sha  scripts/install.sh" | sha256sum -c -
  else
    echo "$sha  scripts/install.sh" | shasum -a 256 -c -
  fi
  sh scripts/install.sh
)
export PATH="$HOME/.local/bin:$PATH"
ddstarter version
ddstarter doctor --template-version 1.4.2
~~~

已有本版源码时，在仓库根执行 `sh scripts/install.sh` 即可。默认安装到 `~/.local/bin/ddstarter`，已存在的非托管入口不会被替换。自定义绝对路径用 `--prefix`，后续切换时指定相同目录。

## 版本切换和回退

新项目默认使用模板 1.4.2。已发布模板 1.4.1 和 1.2.1 保留原始快照，补端按项目声明选择。已有项目不会自动迁移。本地源码项目应保留创建时的源版本。

使用自升级时，从清单复制本平台 ddstarter 二进制摘要赋给 CLI_SHA256。

~~~sh
ddstarter self upgrade --version 1.4.2 --sha256 "$CLI_SHA256" --yes
ddstarter doctor --template-version 1.4.2
ddstarter create demo --targets api,admin,agent --module example.org/demo --git none --offline --dry-run
~~~

自升级后可执行 `ddstarter self rollback --dry-run`，核对后用 `ddstarter self rollback --yes` 回退。通过安装器切换正式版时可用 `sh scripts/install.sh --rollback`。回退前保留能读取新版项目的 CLI。

## 验证范围

macOS ARM64 验证 CLI 测试、vet、构建、模板诊断和 107 种组合的生成、结构检查与验证计划预览。Linux AMD64 和 ARM64 为交叉编译。发布后用 `sh scripts/verify-install.sh` 验证 Codeup 标签、离线补端、缓存及回退。
