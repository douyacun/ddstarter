#!/usr/bin/env bash

set -euo pipefail

# 使用本机 MySQL 客户端配置提供凭证，避免命令行和定时任务日志记录密码。
BUCKET="${DDSTARTER_BACKUP_BUCKET:?请设置备份存储桶}"

DB="${DDSTARTER_MYSQL_DB_NAME:?请指定数据库}"
[[ "$DB" =~ ^[a-zA-Z0-9_]+$ ]] || exit 1
BUCKET_BAK_DIR="mysql-bak/$DB"
HOUR=$(date "+%H")
TODAY=$(date "+%Y%m%d")
LAST3DAY=$(date -d "-3day" "+%Y%m%d")
YESTERDAY=$(date -d "-1day" "+%Y%m%d")

OUTPUT="/data/backup/mysql/$DB"
SQLFILE=$DB.$HOUR.sql.gz


echo "mkdir -p $OUTPUT/$TODAY/"
mkdir -p "$OUTPUT/$TODAY/"

mysqldump --defaults-extra-file="${DDSTARTER_BACKUP_CNF:?请提供 MySQL 客户端配置文件路径}" "$DB" | gzip > "$OUTPUT/$TODAY/$SQLFILE"

echo "/usr/local/bin/ossutil cp $OUTPUT/$TODAY/$SQLFILE oss://${BUCKET}/$BUCKET_BAK_DIR/$TODAY/$SQLFILE"
/usr/local/bin/ossutil cp "$OUTPUT/$TODAY/$SQLFILE" "oss://${BUCKET}/$BUCKET_BAK_DIR/$TODAY/$SQLFILE"

# 删除
echo "清理 $OUTPUT/$YESTERDAY"
rm -rf "$OUTPUT/$YESTERDAY"

echo "echo Y|/usr/local/bin/ossutil rm oss://${BUCKET}/$BUCKET_BAK_DIR/${LAST3DAY} -r"
echo Y | /usr/local/bin/ossutil rm "oss://${BUCKET}/$BUCKET_BAK_DIR/${LAST3DAY}" -r

# crontab定时
# 0 * * * * /data/ddstarter/mysql_bak.sh >> /data/logs/mysql_bak.log 2>&1
