#!/bin/sh
# 各运行池检出同一提交。发布清单一次生成，后续只读取该流水线的版本。
set -eu
cd "$(dirname "$0")/../.."
action=${1:-verify}
case "$action" in
  verify|publish)
    generator=ddstarter
    if [ -d cli ]; then
      (cd cli && go test -race ./... && go vet ./... && go build -o bin/ddstarter .)
      generator=cli/bin/ddstarter
    fi
    for client in admin_react web_nextjs; do
      if [ -d "$client" ]; then (cd "$client" && pnpm install --frozen-lockfile); fi
    done
    if [ -f proto/buf.yaml ]; then
      if [ -n "$(git ls-files -- proto/gen/)" ]; then
        echo '请从 Git 移除 proto/gen 下的生成代码' >&2
        exit 2
      fi
      "$generator" gen proto
      # 默认对比父提交。首次引入协议无基线，浅克隆需显式提供基线或补全历史。
      ref=${DDSTARTER_PROTO_BASE:-HEAD^}
      if git rev-parse --verify "$ref^{commit}" >/dev/null 2>&1; then
        if git cat-file -e "$ref:proto/buf.yaml" 2>/dev/null; then
          baseline=$(mktemp -d)
          trap 'rm -rf "$baseline"' EXIT
          git archive "$ref" proto >"$baseline/base.tar"
          tar -xf "$baseline/base.tar" -C "$baseline"
          "$generator" gen proto --check --against "$baseline/proto"
        fi
      elif [ -n "${DDSTARTER_PROTO_BASE:-}" ] || [ "$(git rev-parse --is-shallow-repository)" = true ]; then
        echo '缺少协议基线提交，请补全 Git 历史或提供 DDSTARTER_PROTO_BASE' >&2
        exit 2
      fi
    fi
    if [ -d admin_react ]; then (cd admin_react && pnpm tsc && pnpm test --runInBand); fi
    if [ -d web_nextjs ]; then (cd web_nextjs && node prepare.mjs && pnpm check); fi
    if [ -d api_go ]; then
      (cd api_go && export GOWORK=off GOTOOLCHAIN=go1.24.13 && go test -race ./... && go vet ./...)
    fi
    if [ -f agent_go/go.mod ]; then
      (cd agent_go && export GOWORK=off && go test -race ./... && go vet ./...)
    fi
    if [ "$action" = verify ]; then exit 0; fi
    ;;
  test|canary|prod) ;;
  *) echo '用法 sh deploy/scripts/flow.sh verify|publish|test|canary|prod' >&2; exit 2;;
esac

# 临时检出目录不能充当跨阶段版本库，也不能保存上个成功版本。
persistent() {
  case "$1" in /*) test -d "$1" || exit 2;; *) echo '请指定已挂载的绝对目录' >&2; exit 2;; esac
}
persistent "${DDSTARTER_RELEASE_DIR:?缺少共享版本目录}"
revision=$(git rev-parse --verify HEAD)
test "$revision" = "${CI_COMMIT_SHA:?缺少代码源提交}" || exit 2
test "${CI_COMMIT_REF_NAME:?缺少代码源分支}" = master || exit 2
version="$revision-${PIPELINE_ID:?缺少流水线编号}-${BUILD_NUMBER:?缺少运行编号}"
echo "目标 $action 版本 $version"
if [ "$action" = publish ]; then
  git diff --quiet HEAD -- || { echo '构建检查改变了受控文件' >&2; exit 2; }
  ddstarter docker push --targets "${DDSTARTER_TARGETS:-}" --registry "${DDSTARTER_REGISTRY:?缺少 ACR 地址和命名空间}" --version "$version" --yes
else
  persistent "${DDSTARTER_ENV_DIR:?缺少主机环境目录}"
  persistent "${DDSTARTER_STATE_DIR:?缺少持久状态目录}"
  export DDSTARTER_EXPECT_REVISION="$revision"
  ddstarter deploy --env "$action" --version "$version" --yes
  ddstarter status --env "$action"
fi
