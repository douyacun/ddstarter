#!/bin/sh
# 在空目录按位枚举五种应用与两种功能。独立计算合法组合，避免把创建失败当成不支持。
set -eu
base=$(cd "$(dirname "$0")/.." && pwd)
cli=${1:-$base/cli/bin/ddstarter}
case "$cli" in /*) ;; *) cli=$PWD/$cli;; esac
work=$(mktemp -d "${TMPDIR:-/tmp}/ddstarter-matrix.XXXXXXXX")
trap 'rm -rf "$work"' EXIT
trap 'exit 1' HUP INT TERM
cd "$work"
count=0
mask=1
while [ "$mask" -lt 128 ]; do
  bits=$mask
  mask=$((mask+1))
  # 低五位是应用。会员需要 API 或用户端，助手需要会员或后台。
  [ $((bits & 31)) -ne 0 ] || continue
  [ $((bits & 32)) -eq 0 ] || [ $((bits & 29)) -ne 0 ] || continue
  [ $((bits & 64)) -eq 0 ] || [ $((bits & 34)) -ne 0 ] || continue
  names=
  bit=1
  for name in api admin web mobile desktop member agent; do
    if [ $((bits & bit)) -ne 0 ]; then names=${names:+$names,}$name; fi
    bit=$((bit*2))
  done
  set -- --source "$base" --targets "$names" --module example.org/sample --git none --skip-deps --yes
  if [ $((bits & 8)) -ne 0 ]; then set -- "$@" --platforms weixin,android,ios; fi
  if [ $((bits & 1)) -eq 0 ]; then set -- "$@" --api-url https://api.example.org; fi
  echo "验证 $names"
  "$cli" create sample "$@" >/dev/null
  (cd sample && "$cli" verify --dry-run --json >/dev/null)
  rm -rf sample
  count=$((count+1))
done
echo "已通过 $count 种组合的项目生成、结构检查和验证计划预览"
