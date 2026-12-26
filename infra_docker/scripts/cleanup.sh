#!/usr/bin/env bash
# 仅处理本服务发布过的镜像，始终保留当前、上一版及最近另一成功版。
set -euo pipefail
service=$1
project=$(cat ../project)
other=0
while read -r path; do
  rev=${path#releases/}
  rev=${rev%/success}
  [[ $rev =~ ^[0-9]{8}-[0-9]{6}-[a-z0-9]+-[0-9]+$ ]] || continue
  [[ $rev != "$2" && $rev != "$3" ]] || continue
  if [[ $other == 0 ]]; then other=1; continue; fi
  image="$project-$service:$rev"
  if docker image inspect "$image" >/dev/null 2>&1; then docker image rm "$image" || continue; fi
  rm -rf "releases/$rev"
done < <(printf '%s\n' releases/*/success | sort -r)
