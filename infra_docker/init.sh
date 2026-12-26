#!/usr/bin/env bash
# shellcheck disable=SC2029
# 远程命令只展开已校验的路径、服务和端口，密钥单独使用标准输入。
set -euo pipefail
cd "$(dirname "$0")"
source scripts/common.sh
host=${1:-}
base=/data/$project
if [[ $# == 3 && $2 == --dir ]]; then base=$3
elif [[ $# != 1 ]]; then fail "用法 bash init.sh 主机 [--dir /绝对路径]"; fi
if [[ -f .env ]]; then
  [[ $# != 1 ]] || base=$(field .env DEPLOY_DIR)
  [[ $(field .env DEPLOY_HOST) == "$host" && $(field .env DEPLOY_DIR) == "$base" ]] || fail "目标不同，请先备份并移走本地 .env"
fi
validate "$host" "$base"
command -v rsync >/dev/null || fail "请先安装 rsync"
arch=$(ssh "$host" "set -e; for tool in bash rsync sha256sum; do command -v \$tool >/dev/null || exit 1; done; docker compose version >/dev/null; docker version --format '{{.Server.Os}}/{{.Server.Arch}}'")
[[ $arch == linux/amd64 || $arch == linux/arm64 ]] || fail "无法识别 Linux Docker 架构"
ssh "$host" "set -e; umask 077; mkdir -p '$base'; cd '$base'; test -w .; df -h .; free -h; if test -e project; then grep -Fxq '$project' project; else test -z \"\$(ls -A)\"; echo '$project' >project; fi" || fail "请检查目录权限或用 --dir 选择空目录"
stage=$(ssh "$host" "mktemp -d '$base/.setup.XXXXXXXX'")
suffix=${stage#"$base/.setup."}
[[ $stage == "$base/.setup.$suffix" && $suffix =~ ^[a-zA-Z0-9]{8}$ ]] || fail "远程临时目录无效"
cleanup_stage() { ssh -n "$host" "rm -rf -- '$stage'" || echo "暂存目录待清理 $stage" >&2; }
trap cleanup_stage EXIT
files=(project scripts/{setup,common,deploy,cleanup}.sh)
for svc in api admin agent web mysql redis; do
  [[ ! -d $svc ]] || files+=("$svc/docker-compose.yml" "$svc/.env.example")
done
rsync -aR "${files[@]}" "$host:$stage/"
key=
if [[ -d agent ]]; then
  rsync -a ../agent_go/scripts/init.sql "$host:$stage/agent/"
  if ssh "$host" "test ! -f '$base/agent/.env'"; then
    key=${DEEPSEEK_API_KEY:-}
    if [[ -z $key && -t 0 ]]; then read -rsp 'DeepSeek API Key: ' key; echo; fi
    [[ $key =~ ^[a-zA-Z0-9_.-]+$ ]] || fail "请设置 DEEPSEEK_API_KEY 后重试"
  fi
fi
ports=()
for service in api admin web; do
  [[ -d $service ]] || continue
  port=$(field "$service/.env.example" HOST_PORT)
  if [[ -t 0 ]] && ssh "$host" "test ! -f '$base/$service/.env'"; then
    read -rp "$service 回环端口 [$port] " value
    port=${value:-$port}
  fi
  [[ $port =~ ^[1-9][0-9]{0,4}$ && $port -lt 65536 ]] || fail "端口无效"
  for pair in "${ports[@]-}"; do
    [[ ${pair#*=} != "$port" ]] || fail "端口重复 $port"
  done
  ports+=("$service=$port")
done
printf '%s\n' "$key" | ssh "$host" "cd '$base' && bash '$stage/scripts/setup.sh' '$stage' ${ports[*]-}"
printf 'DEPLOY_HOST=%s\nDEPLOY_DIR=%s\nDEPLOY_PLATFORM=%s\n' "$host" "$base" "$arch" > .env.tmp
mv .env.tmp .env
echo "初始化完成，请在服务目录执行 make deploy"
