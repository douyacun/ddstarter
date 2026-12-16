#!/bin/sh
# 只使用指定的版本文件，禁止把密钥当作 shell 脚本执行。回退不改库、不删卷。
set -eu
if [ "${DDSTARTER_BUNDLE:-}" != 1 ]; then cd "$(dirname "$0")/.."; fi
action=${1:-check}
file=${2:-.env}
test -f "$file" || { echo "请指定 deploy 目录内的环境文件或绝对路径" >&2; exit 2; }
# 项目选择交给指定文件，避免沿用上一个项目导出的 Compose 参数。
unset COMPOSE_FILE COMPOSE_PROJECT_NAME
compose() { docker compose --env-file "$file" "$@"; }
compose config --quiet
case "$action" in
  check)
    # 检查所有声明的服务，不能把零容器或仅部分健康误报为部署成功。
    services=$(compose config --services)
    healthy=$(compose ps --status running --format '{{.Service}} {{.Health}}')
    for service in $services; do
      printf '%s\n' "$healthy" | grep -Fxq "$service healthy" || { echo "$service 未就绪" >&2; exit 1; }
    done
    compose ps
    ;;
  local|deploy|rollback)
    services=$(compose config --services)
    if [ "$action" = local ]; then
      # 本地镜像 ID 只由 CLI 提供，本地数据服务由 infra 独立管理。
      test "${DDSTARTER_BUNDLE:-}" = 1 || exit 2
    else
      images=$(compose config --images)
      for image in $images; do
        printf '%s\n' "$image" | grep -Eq '@sha256:[a-f0-9]{64}$' || { echo "生产部署必须固定全部镜像摘要" >&2; exit 2; }
      done
      # 全部镜像拉取成功后再换容器。强制重建使只读挂载的配置和技能同步生效。
      if printf '%s\n' "$services" | grep -Eq '^(mysql|redis|agent-db)$'; then
        echo "发行命令仅替换应用，请将数据库和缓存单独管理" >&2
        exit 2
      fi
      compose pull
    fi
    # 顺序更新，失败即停。助手进程持有数据库互斥锁，同库不能同时启动新旧实例。
    for service in agent api admin web gateway; do
      if printf '%s\n' "$services" | grep -Fxq "$service"; then
        compose up --no-deps --no-build --pull never --force-recreate -d --wait --wait-timeout 120 "$service"
      fi
    done
    ;;
  *) echo "用法 sh scripts/release.sh check|deploy|rollback [环境文件]" >&2; exit 2;;
esac
