#!/usr/bin/env bash
# 服务器入口。仅替换当前服务，互斥锁覆盖初始化、切换和回退。
set -euo pipefail
source scripts/common.sh
service=$1
action=$2
case $service in api|admin|web|agent) ;; *) fail '未知服务' ;; esac
[[ -f $service/.env && -f $service/docker-compose.yml ]] || fail '请先初始化'
cd "$service"
unset IMAGE REVISION COMPOSE_FILE COMPOSE_PROJECT_NAME
case $action in
  check) docker info >/dev/null; mkdir -p releases; df -h .; exit ;;
  logs) exec docker compose logs --tail 150 -f ;;
  status) exec docker compose ps -a ;;
  restart|deploy|rollback) ;;
  *) fail '未知操作' ;;
esac
mkdir .lock || fail "存在运行中或中断的部署，请检查 $service/.lock"
trap 'rmdir .lock' EXIT
if [[ $action == restart ]]; then docker compose restart; docker compose up -d --wait --no-recreate; exit; fi
current=$(field .env REVISION)
valid() { [[ $1 =~ ^[0-9]{8}-[0-9]{6}-[a-z0-9]+-[0-9]+$ ]]; }
verify() {
  local rev=$1
  valid "$rev" || fail "版本无效"
  (
    cd "releases/$rev"
    sha256sum -c SHA256SUMS
    [[ $(cat image-tag) == "$project-$service:$rev" ]] || fail "服务不匹配"
    if ! docker image inspect "$project-$service:$rev" >/dev/null 2>&1; then
      docker load -i image.tar.gz
    fi
    [[ $(fingerprint "$project-$service:$rev") == "$(cat image-fingerprint)" ]] || fail '镜像指纹不符'
  )
}
if [[ $action == rollback ]]; then
  [[ -s previous ]] || fail "暂无可回滚版本"
  next=$(cat previous)
else
  next=$3
fi
[[ -z $current ]] || verify "$current"
verify "$next"
export IMAGE="$project-$service:$next" REVISION="$next"
docker compose config -q
if [[ $service == api && -z $current ]]; then
  count=$(docker exec "$project-mysql" sh -c 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysql -N -B app -e "SHOW TABLES"' | wc -l)
  if ((count == 0)); then
    echo "确认初始化 $project 的空业务库 app？输入 yes 继续" >&2
    if ! read -r answer || [[ $answer != yes ]]; then fail "已取消初始化"; fi
    if [[ ! -f initial-admin ]]; then od -An -N24 -tx1 /dev/urandom | tr -d ' \n' > initial-admin; fi
    DDSTARTER_ADMIN_PASSWORD=$(cat initial-admin)
    export DDSTARTER_ADMIN_PASSWORD
    docker compose run --rm --no-deps -T -e DDSTARTER_ADMIN_PASSWORD -e DDSTARTER_LOG_LEVEL=error api init_db
    unset DDSTARTER_ADMIN_PASSWORD
    echo "账号 admin，初始密码见服务器 $PWD/initial-admin，修改后请删除该文件"
  fi
fi
activate() {
  local rev=$1
  IMAGE="$project-$service:$rev" REVISION="$rev" docker compose up --no-deps --no-build --pull never --force-recreate -d --wait --wait-timeout 120 "$service"
}
# 启动前写好候选配置，磁盘不足时不替换当前容器。
sed '/^IMAGE=/d; /^REVISION=/d' .env > .env.next
printf 'IMAGE=%s\nREVISION=%s\n' "$IMAGE" "$REVISION" >> .env.next
if ! activate "$next"; then
  if [[ -n $current ]]; then
    activate "$current" || fail "回滚也失败，请人工检查"
    fail "发布失败，已恢复 $current"
  fi
  docker compose stop "$service" || true
  fail '首次发布失败，暂无可回滚版本'
fi
if [[ -n $current ]]; then echo "$current" > previous; fi
echo "$IMAGE" > current-image
mv .env.next .env
touch "releases/$next/success"
echo "已就绪 $IMAGE"
bash ../scripts/cleanup.sh "$service" "$next" "$current" || echo "请检查历史版本清理" >&2
