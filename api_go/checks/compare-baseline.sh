#!/bin/sh
# 模型摘要另由生成来源复审。历史依赖只允许减少，不能把额度转给另一个文件。
set -eu
awk '
FILENAME == ARGV[1] { n=$1; $1=""; old[$0]+=n; next }
$3 != "A09" {
 n=$1; $1=""; old[$0]-=n
 if (old[$0]<0) { print "A10 禁止扩大架构基线" $0; bad=1 }
}
END {exit bad}
' "$1" "$2"
