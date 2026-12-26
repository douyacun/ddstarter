#!/usr/bin/env bash
# shellcheck disable=SC2029
# SSH 参数由本机验证后传入，不将 .env 作为 shell 脚本执行。
# 各端 Makefile 的本地入口，共用打包和传输逻辑。
set -euo pipefail
app=${PWD##*/}
case $app in
  api_go) service=api ;;
  admin_react) service="admin" ;;
  agent_go) service=agent ;;
  web_nextjs) service=web ;;
  *) echo "请从应用目录运行" >&2; exit 1 ;;
esac
cd ../infra_docker
source scripts/common.sh
action=$1
[[ -d $service && -f ../$app/Dockerfile ]] || fail "缺少部署文件"
if [[ -f .env ]]; then
  host=$(field .env DEPLOY_HOST)
  base=$(field .env DEPLOY_DIR)
  platform=$(field .env DEPLOY_PLATFORM)
else
  host=unconfigured
  base=/data/$project
  platform=linux/amd64
  [[ $action == build || $action == preview ]] || fail "请先执行 infra_docker/init.sh"
fi
validate "$host" "$base"
[[ $platform == linux/amd64 || $platform == linux/arm64 ]] || fail "目标架构无效"
remote="cd '$base' && grep -Fxq '$project' project && bash scripts/deploy.sh '$service'"
case $action in
  preview) echo "$project/$service → $host:$base/$service ($platform)，只更新此服务"; exit ;;
  status|logs|restart|rollback) exec ssh "$host" "$remote $action" ;;
  deploy) ssh -n "$host" "$remote check" ;;
  build) ;;
  *) fail "未知操作" ;;
esac
revision() {
  local hash
  if hash=$(git -C "../$1" rev-parse --verify HEAD 2>/dev/null); then
    [[ -z $(git -C "../$1" status --porcelain -- .) ]] || hash="$hash-dirty"
    echo "$hash"
  else echo unversioned; fi
}
commit=$(revision "$app")
version="$(date -u +%Y%m%d-%H%M%S)-${commit:0:12}-$$"
image="$project-$service:$version"
args=(--platform "$platform" --load -t "$image" -f "../$app/Dockerfile")
if [[ $service == web ]]; then
  if grep -Eq '"member":[[:space:]]*true' ../web_nextjs/project.json; then
    args+=(--target ssr)
  else
    args+=(--target static)
  fi
fi
docker buildx build "${args[@]}" ..
[[ $(docker image inspect --format '{{.Os}}/{{.Architecture}}' "$image") == "$platform" ]] || fail "构建架构不符"
echo "$image"
[[ $action == deploy ]] || exit 0
out=$(mktemp -d)
trap 'rm -rf "$out"' EXIT
docker image save "$image" | gzip > "$out/image.tar.gz"
fingerprint "$image" > "$out/image-fingerprint"
printf '%s\n' "$image" > "$out/image-tag"
printf '%s=%s\nproto=%s\nplatform=%s\n' "$service" "$commit" "$(revision proto)" "$platform" > "$out/source-revisions"
if [[ $service == agent ]]; then
  (cd ../agent_go
   for file in config/config.yaml agents/*.yaml skills/*/SKILL.md; do
     [[ -f $file && ! -L $file && ! -L ${file%/*} && ! -L ${file%%/*} ]] || exit 1
     mkdir -p "$out/${file%/*}"
     cp "$file" "$out/$file"
   done)
  # 容器内 65532 用户需要读取各挂载目录，外层发布目录仍为私有。
  chmod -R u=rwX,go=rX "$out/config" "$out/agents" "$out/skills"
fi
(cd "$out"
 files=(image.tar.gz image-fingerprint image-tag source-revisions)
 if [[ $service == agent ]]; then files+=(config/config.yaml agents/*.yaml skills/*/SKILL.md); fi
 if command -v sha256sum >/dev/null; then
   sha256sum "${files[@]}" > SHA256SUMS
 else
   shasum -a 256 "${files[@]}" > SHA256SUMS
 fi)
dest="$base/$service/releases/$version"
ssh -n "$host" "mkdir -m 700 '$dest'"
rsync -a "$out/" "$host:$dest/"
ssh "$host" "$remote deploy '$version'"
# 本机也可以用作 SSH 目标，运行中的镜像不得清理。
if [[ -z $(docker ps -aq --filter "ancestor=$image") ]]; then
  docker image rm "$image" >/dev/null || echo '本地镜像待清理' >&2
fi
