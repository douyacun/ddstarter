#!/usr/bin/env bash
# 在服务器项目根执行。只接收暂存区模板，不从开发环境复制密钥。
set -euo pipefail
stage=$1; shift
source "$stage/scripts/common.sh"
read -r model
mkdir .setup-lock || fail "初始化正在执行，请检查 .setup-lock"
trap 'rmdir .setup-lock' EXIT
secret() { od -An -N32 -tx1 /dev/urandom | tr -d ' \n'; }
for pair in "$@"; do
  svc=${pair%=*}
  if [[ ! -e $svc/.env ]]; then
    port=${pair#*=}
    if (: >/dev/tcp/127.0.0.1/"$port") 2>/dev/null; then fail "回环端口 $port 已占用"; fi
    sed "s/^HOST_PORT=.*/HOST_PORT=${pair#*=}/" "$stage/$svc/.env.example" > "$stage/$svc/ports"
    mv "$stage/$svc/ports" "$stage/$svc/.env.example"
  fi
done
mkdir -p scripts
for f in "$stage"/scripts/{common,deploy,cleanup}.sh; do
  dest=scripts/${f##*/}
  if [[ -e $dest ]]; then cmp -s "$f" "$dest" || fail "请手动核对已有脚本 $dest"
  else cp "$f" "$dest"; fi
done
docker network inspect "$project-network" >/dev/null 2>&1 || docker network create "$project-network"
for svc in mysql redis api agent admin web; do
  [[ -d $stage/$svc ]] || continue
  mkdir -p "$svc"
  [[ -e $svc/docker-compose.yml ]] || cp "$stage/$svc/docker-compose.yml" "$svc/"
  [[ ! -e $svc/.env ]] || continue
  [[ ! -e $svc/data && ! -e $svc/releases ]] || fail "$svc 已有数据但缺少配置，先恢复 .env"
  cp "$stage/$svc/.env.example" "$svc/.env.new"
  chmod 600 "$svc/.env.new"
  case $svc in
    mysql) echo "MYSQL_ROOT_PASSWORD=$(secret)" > mysql/.env.new ;;
    redis) echo "REDIS_PASSWORD=$(secret)" > redis/.env.new ;;
    api)
      grep -v '=$' "$stage/api/.env.example" >api/.env.new
      {
        echo "DDSTARTER_MYSQL_PASSWORD=$(secret)"
        echo "DDSTARTER_REDIS_PASSWORD=$(field redis/.env REDIS_PASSWORD)"
        echo "DDSTARTER_MIDDLEWARE_JWT_KEY=$(secret)"
      } >>api/.env.new ;;
    agent)
      [[ -n $model ]] || fail '缺少模型密钥'
      grep -v '=$' "$stage/agent/.env.example" >agent/.env.new
      {
        echo "AGENT_DSN=assistant:$(secret)@tcp($project-mysql:3306)/assistant?parseTime=true"
        echo "DDSTARTER_AGENT_KEY=$(secret)"
        echo "DEEPSEEK_API_KEY=$model"
      } >>agent/.env.new ;;
  esac
  mv "$svc/.env.new" "$svc/.env"
done
if [[ -f api/.env && -f agent/.env ]] && ! grep -q '^DDSTARTER_AGENT_KEY=' api/.env; then
  {
    echo "DDSTARTER_AGENT_KEY=$(field agent/.env DDSTARTER_AGENT_KEY)"
    echo "DDSTARTER_AGENT_PROJECT=$project"
    echo "DDSTARTER_AGENT_URL=http://$project-agent:9081"
    echo 'DDSTARTER_AGENT_A2UI=1'
    echo "DDSTARTER_MEMBER_AI=@MEMBER_AI@"
  } >>api/.env
fi
for svc in mysql redis; do
  [[ -d $svc ]] || continue
  (cd "$svc" && docker compose up -d --no-recreate --wait --wait-timeout 150)
done
sql() {
  docker exec -i "$project-mysql" sh -c 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" exec mysql -N -B --default-character-set=utf8mb4 "$@"' sh "$@"
}
# 仅为本项目新库授权。已存在的账号不改密码。
provision() {
  local name=$1 password=$2
  [[ $password =~ ^[a-f0-9]{64}$ ]] || fail "请核对数据库凭据"
  sql <<SQL
CREATE DATABASE IF NOT EXISTS $name CHARACTER SET utf8mb4;
CREATE USER IF NOT EXISTS '$name'@'%' IDENTIFIED BY '$password';
GRANT ALL ON $name.* TO '$name'@'%';
SQL
}
if [[ -f api/.env && ! -e api/.provisioned ]]; then
  provision app "$(field api/.env DDSTARTER_MYSQL_PASSWORD)"
  touch api/.provisioned
fi
if [[ -f agent/.env && ! -e agent/.provisioned ]]; then
  dsn=$(field agent/.env AGENT_DSN)
  password=${dsn#assistant:}
  provision assistant "${password%%@*}"
  [[ $(sql -e "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema='assistant'") == 0 ]] || fail "助手库非空，请核对表结构，禁止重复初始化"
  sql assistant <"$stage/agent/init.sql"
  touch agent/.provisioned
fi
echo "数据服务已就绪"
