#!/usr/bin/env bash

BUCKET="go-admin-prime"
BUCKET_BAK_DIR="mysql-bak"
DB_USER='root'
DB="test"
DB_PASSWORD='123456'
HOUR=$(date "+%H")
TODAY=$(date "+%Y%m%d")
LAST3DAY=$(date -d "-3day" "+%Y%m%d")
YESTERDAY=$(date -d "-1day" "+%Y%m%d")

OUTPUT=/data/backup/mysql
SQLFILE=$DB.$HOUR.sql.gz


echo "mkdir -p $OUTPUT/$TODAY/"
mkdir -p "$OUTPUT/$TODAY/"

echo "mysqldump --user='$DB_USER' --password='$DB_PASSWORD' $DB | gzip > $OUTPUT/$TODAY/$SQLFILE"
mysqldump --user="$DB_USER" --password="$DB_PASSWORD" $DB | gzip > $OUTPUT/$TODAY/$SQLFILE

echo "/usr/local/bin/ossutil cp $OUTPUT/$TODAY/$SQLFILE oss://${BUCKET}/$BUCKET_BAK_DIR/$TODAY/$SQLFILE"
/usr/local/bin/ossutil cp "$OUTPUT/$TODAY/$SQLFILE" "oss://${BUCKET}/$BUCKET_BAK_DIR/$TODAY/$SQLFILE"

# 删除
echo "rm -rf $OUTPUT/$YESTERDAY"
rm -rf $OUTPUT/$YESTERDAY

echo "echo Y|/usr/local/bin/ossutil rm oss://${BUCKET}/$BUCKET_BAK_DIR/${LAST3DAY} -r"
echo Y|/usr/local/bin/ossutil rm oss://${BUCKET}/$BUCKET_BAK_DIR/${LAST3DAY} -r

# crontab定时
# 0 * * * * /data/go-admin-prime/mysql_bak.sh >> /data/logs/mysql_bak.log 2>&1
