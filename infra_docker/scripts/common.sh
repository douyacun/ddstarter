#!/usr/bin/env bash
set -euo pipefail
umask 077
fail() { echo "$*" >&2; exit 1; }
field() { awk -v k="$2" 'index($0,k "=")==1 {print substr($0,length(k)+2); exit}' "$1"; }
project=$(cat project)
[[ $project =~ ^[a-z][a-z0-9-]{0,62}$ ]] || fail "项目名无效"
validate() {
  local host=$1 base=$2
  [[ $host =~ ^[a-zA-Z0-9_][a-zA-Z0-9_.@-]*$ ]] || fail "请使用 SSH 别名"
  [[ $base =~ ^(/[a-zA-Z0-9_][a-zA-Z0-9_.-]*)+$ ]] || fail "请使用无空格的绝对路径"
}

# 对比镜像层和运行参数，兼容不同 Docker 版本的索引 ID。
fingerprint() {
  docker image inspect --format '{{.Os}}/{{.Architecture}} {{json .RootFS.Layers}} {{json .Config.User}} {{json .Config.Env}} {{json .Config.Entrypoint}} {{json .Config.Cmd}} {{json .Config.WorkingDir}} {{json .Config.Labels}} {{json .Config.Healthcheck}}' "$1" | checksum | awk '{print $1}'
}
checksum() {
  if command -v sha256sum >/dev/null; then sha256sum; else shasum -a 256; fi
}
