#!/bin/sh
# 发布后用真实 GitHub 及旧版 Codeup 只读标签验证。所有版本入口、模板缓存和项目都放在临时目录。
set -eu
repo=git@codeup.aliyun.com:601282d657a5c7b95a42b958/douyacun/ddstarter.git
base=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d "${TMPDIR:-/tmp}/ddstarter-verify.XXXXXXXX")
trap 'rm -rf "$tmp"' EXIT
trap 'exit 1' HUP INT TERM
cd "$tmp"
git init -q --bare snapshot
git -C snapshot fetch -q --no-tags --depth=1 https://github.com/douyacun/ddstarter.git refs/tags/v0.1.1
git -C snapshot archive FETCH_HEAD scripts/install.sh >installer.tar
tar -xf installer.tar scripts/install.sh
cmp scripts/install.sh "$base/scripts/install.sh"
prefix="$tmp/test prefix"
install_cli() { sh scripts/install.sh --prefix "$prefix" "$@"; }
reject() {
  if "$@"; then echo '本应拒绝的操作成功了' >&2; exit 1; fi
}
# 先做无缓存安装，再切换两个真实版本，确认重复安装不会覆盖回退记录。
install_cli
cli="$prefix/bin/ddstarter"
"$cli" version | grep -F 'ddstarter 0.1.1 '
# 确认安装入口指向新版，并且两种帮助调用均不触发交互或模板下载。
"$cli" help create >help.txt
"$cli" create --help >create-help.txt
cmp help.txt create-help.txt
grep -Fq -- '--platforms' help.txt
grep -Fq -- '--template-version' help.txt
reject install_cli --version 9.9.9
install_cli --version 1.4.1
install_cli --offline --version 1.4.1
"$cli" version | grep -F 'ddstarter 1.4.1 '
install_cli --rollback
"$cli" version | grep -F 'ddstarter 0.1.1 '
printf 'bad' >>"$prefix/lib/ddstarter/1.4.1/ddstarter"
reject install_cli --rollback
"$cli" version | grep -F 'ddstarter 0.1.1 '

# 首次预览不写缓存。实际生成后切断 Git 网络，校验缓存创建、补端和摘要拒绝。
export HOME="$tmp/home"
mkdir "$HOME"
sha=$(awk '$2=="template-0.1.1.zip"{print $1}' "$base/docs/releases/0.1.1/SHA256SUMS")
cache=$HOME/.ddstarter/cache/templates/$sha.zip
reject "$cli" doctor --offline
reject "$cli" create nope --targets web --api-url https://api.example.org --template-version 9.9.9 --yes
reject "$cli" create nope --targets web --api-url https://api.example.org --sha256 "$(printf '%064d' 0)" --yes
test ! -e nope
"$cli" create sample --module example.org/sample --git none --dry-run --json >preview.json
test ! -e sample
test ! -e "$cache"
"$cli" create sample --module example.org/sample --git none --template-version 0.1.1 --skip-deps --yes
test -f sample/api_go/AGENTS.md
test -f sample/go.work
test -f sample/pnpm-workspace.yaml
test ! -e sample/proto/gen
test ! -e sample/api_go/gen
test -f sample/api_go/internal/handler/agent_bindings.go
test -f sample/proto/mcp/v1/role_tools.proto
test -f sample/admin_react/AGENTS.md
test -f sample/.agents/skills/i18n/SKILL.md
test -f sample/.agents/skills/responsive-ui/SKILL.md
test -f sample/api_go/internal/i18n/locales/en-US.json
test -f "$cache"
grep -Fq "$sha" sample/ddstarter.yaml
(
  export GIT_SSH_COMMAND=false
  (cd sample && "$cli" add web,agent --offline --yes && test -f agent_go/go.mod && test -f agent_go/internal/app/engine.go && test -f agent_go/internal/observability/export.go && "$cli" check && "$cli" verify --dry-run --json)
  "$cli" create cached --skip-deps --targets web --api-url https://api.example.org --git none --yes
  echo invalid >"$cache"
  reject "$cli" create broken --targets web --api-url https://api.example.org --offline --git none --yes
  test ! -e broken
)
"$cli" doctor --targets api
"$cli" doctor --targets api --offline
"$cli" doctor --template-version 2.3.0
"$cli" create shared --offline --template-version 2.3.0 --module example.org/shared --git none --yes
(cd shared && "$cli" add agent --offline --yes && test -f agent_go/internal/app/engine.go && test ! -e agent_go/internal/observability && "$cli" check)
"$cli" doctor --template-version 2.2.0
"$cli" create chat --offline --template-version 2.2.0 --module example.org/chat --git none --yes
test -f chat/api_go/gen/system/v1/system.pb.go
(cd chat && "$cli" add agent --offline --yes && "$cli" check)
"$cli" doctor --template-version 2.1.0
"$cli" create startbase --targets api --offline --template-version 2.1.0 --module example.org/startbase --git none --yes
(cd startbase && "$cli" add admin --offline --yes && "$cli" check)
"$cli" doctor --template-version 2.0.0
"$cli" create rpcbase --targets api --offline --template-version 2.0.0 --module example.org/rpcbase --git none --yes
(cd rpcbase && "$cli" add admin --offline --yes && "$cli" check)
"$cli" doctor --template-version 1.5.1
"$cli" create prevapi --targets api --offline --template-version 1.5.1 --module example.org/prevapi --git none --yes
test -f prevapi/api_go/internal/handler/rest.go
test ! -e sample/api_go/internal/handler/rest.go
test -f sample/api_go/scripts/20261218_02_菜单资源改用RPC.sql
"$cli" doctor --template-version 1.5.0
"$cli" create configonly --targets api,admin,agent --offline --template-version 1.5.0 --module example.org/configonly --git none --yes
test -f configonly/agent_go/config/config.yaml
test ! -e configonly/agent_go/go.mod
(cd configonly && "$cli" add web --offline --yes && "$cli" check)
"$cli" doctor --template-version 1.4.1
"$cli" create prior --offline --template-version 1.4.1 --module example.org/prior --git none --yes
test ! -e prior/api_go/AGENTS.md
"$cli" doctor --template-version 1.4.2
"$cli" create layered --targets api,admin,agent --offline --template-version 1.4.2 --module example.org/layered --git none --yes
test -f layered/agent/config.yaml
(cd layered && "$cli" add web --offline --yes && "$cli" check)
(cd prior && "$cli" add web --offline --yes && "$cli" check)
"$cli" doctor --template-version 1.2.1
"$cli" create legacy --offline --template-version 1.2.1 --module example.org/legacy --git none --yes
(cd legacy && "$cli" add web --offline --yes && "$cli" check)
echo '通过 GitHub 安装、回退和模板缓存验证'
