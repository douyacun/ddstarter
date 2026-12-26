#!/bin/sh
# 使用 GitHub 固定标签（历史版本保留 Codeup）和已验收二进制摘要。先在临时目录构建，校验通过才切换用户入口。
set -eu
umask 077
repo=git@codeup.aliyun.com:601282d657a5c7b95a42b958/douyacun/ddstarter.git
prefix=$HOME/.local
version=0.1.1
offline=no
rollback=no
selected=no
fail() { printf '%s\n' "$*" >&2; exit 1; }
usage() { echo '用法 sh scripts/install.sh [--prefix 绝对路径] [--version 0.1.1|2.4.0|2.3.0|2.2.0|2.1.0|2.0.0|1.5.1|1.5.0|1.4.2|1.4.1|1.3.1|1.3.0|1.2.2|1.2.1 | --rollback] [--offline]'; }
while [ "$#" -gt 0 ]; do
  case "$1" in
    --prefix) [ "$#" -ge 2 ] || fail '缺少安装目录'; prefix=$2; shift;;
    --version) [ "$#" -ge 2 ] || fail '缺少版本'; version=$2; selected=yes; shift;;
    --rollback) rollback=yes; offline=yes;;
    --offline) offline=yes;;
    --help|-h) usage; exit 0;;
    *) usage >&2; exit 2;;
  esac
  shift
done
case "$prefix" in /*) ;; *) fail '安装目录必须是绝对路径';; esac
if [ "$rollback" = yes ] && [ "$selected" = yes ]; then fail '回退与指定版本不能同时使用'; fi
case "$(uname -s)-$(uname -m)" in
  Darwin-arm64) platform=darwin-arm64;;
  Linux-x86_64) platform=linux-amd64;;
  Linux-aarch64|Linux-arm64) platform=linux-arm64;;
  *) fail '该平台没有已验证的 CLI 摘要';;
esac

root=$prefix/lib/ddstarter
entry=$prefix/bin/ddstarter
mkdir -p "$root" "$prefix/bin"
mkdir "$root/lock" 2>/dev/null || fail "请检查安装目录权限或是否有其他安装任务 $root/lock"
work=
cleanup() {
  if [ -n "$work" ]; then rm -rf "$work"; fi
  rm -f "$prefix/bin/.ddstarter-$$"
  rmdir "$root/lock"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM
work=$(mktemp -d "$root/.install.XXXXXXXX")
if [ "$rollback" = yes ]; then
  [ -f "$root/previous" ] || fail '尚无上一个成功安装的版本'
  version=$(cat "$root/previous")
fi

# 摘要随安装入口固定，不能拿同一次下载的未核验内容替代。
case "$version/$platform" in
  0.1.1/darwin-arm64) expected=24afd9c401dcc3c48f78f890881cbc392b8d89a33d583be26c772ff1718b3084;;
  0.1.1/linux-amd64) expected=3b5c856fd588c7ff9d8dcd3b84bdfb3b9f2a27ececd911ed228b7e1ef5d08151;;
  0.1.1/linux-arm64) expected=d054ab139769ecc06b69b8ca0bae7e34bf66e6c1663d6afe3338149a881073d9;;
  1.2.1/darwin-arm64) expected=a61fda8f872a61d00222be370d848aca0f1430bcf7dc5b1d872f730004ac5bf6;;
  1.2.1/linux-amd64) expected=fac251a4c14f9b8dfb992db77e7fb0169040177c1c68e96d1b7580c6616cb6d9;;
  1.2.1/linux-arm64) expected=1719cc7887ee68d95ce3566280b900d6d965c3d8dec044a8cdbe6220cfd829ad;;
  1.2.2/darwin-arm64) expected=f8c576d197f7b0779efe82e8b7bdf7064bae4b136892db7ddced1cf23260d8cd;;
  1.2.2/linux-amd64) expected=f782cde3d67925b3745ee23710a0fc615f8c2a4ec222403752f602b08d9f3d8f;;
  1.2.2/linux-arm64) expected=5441836f8baa817b73849c6d53ba5620d5ec551494ada21d7731514fd9882104;;
  1.3.0/darwin-arm64) expected=586c4a8277a26651e4777fb85fec8133b90b1f0c0508fe297a462e4d5868ac94;;
  1.3.0/linux-amd64) expected=04055b9237de55ae67e213121d42ffea7a88db98592176083054a75e2a1ce4d1;;
  1.3.0/linux-arm64) expected=1622ab908e989f4c42f58478ea85eee00ce5382ae3abdb09dd239b93eaf605d0;;
  1.3.1/darwin-arm64) expected=e6092aa1568f4719a31382add434a0e3f60c9141ccb632c473f632c339d85f43;;
  1.3.1/linux-amd64) expected=b238dab8bc5b695c479a25be4258ffca1c67dd179ad7536bbab76b5d61d800c3;;
  1.3.1/linux-arm64) expected=b12312b7d05859cf999cfa69e5ce03e155606db096ac8c598db8b8cedc3f62c2;;
  2.4.0/darwin-arm64) expected=e2168968cfcd60f2e028625c80ffaf32ea0a9d0a007028e00a394a4370c46a98;;
  2.4.0/linux-amd64) expected=88953396be7879d5cb8b7cc816b2ad08b2f6b245ec277010f0df07ed85c5a073;;
  2.4.0/linux-arm64) expected=8fac50714b936b68cce1d654ab628c659d9fe8f94f95758e8a986c99d4b0533b;;
  2.3.0/darwin-arm64) expected=30c1e3c4ef114845e9f794765dff24a81d4f59f108bb2684aa9e54d403b75687;;
  2.3.0/linux-amd64) expected=2f40d1748de30459040bfc2876e4a33e14615553101e0b8f490ccf6b434763a0;;
  2.3.0/linux-arm64) expected=84271ab973732f5fc4dd52500b220597e449284ccc7ca2751b2673f4f3e242b2;;
  2.2.0/darwin-arm64) expected=7f37d909cd235f5ff52e6628c8aada9e02e08a2b4b66aa7046abc753b24f5fce;;
  2.2.0/linux-amd64) expected=1c798e8bdab1fcad8db6f10927bb6fe6505b48fca4d377f6d214aad9167878c7;;
  2.2.0/linux-arm64) expected=f3ce2789d25671e808b4dce236045c21cdfc4629f541077c96c9073f820be0d9;;
  2.1.0/darwin-arm64) expected=c28318dce6fb5b0d5421bc615ce1f374e25a6897349ec86b64579e797323224a;;
  2.1.0/linux-amd64) expected=d3fa7aa28695b263c944fc91abe8915c058a0d206a00202124903d7be9d4ca95;;
  2.1.0/linux-arm64) expected=9aa563b4abcb6a1a8c296723383b0734d7dc1451da2400114e518ad437fa4662;;
  2.0.0/darwin-arm64) expected=c21f262f0f002f9666b5572756227a638e5a2fc200bc94cd261e8f20b46017ef;;
  2.0.0/linux-amd64) expected=893f9867781c68768c4371517691c1d82465b642b718cd5be0955dda5a46f8ed;;
  2.0.0/linux-arm64) expected=cf1fb28c16c7c29cf7f41eec8ac3341d7f812f3dc1419460490e0c5b0686d65b;;
  1.5.1/darwin-arm64) expected=4816f37b07b881f165eb6121e65798886bbf028981836bc959d33580f7672436;;
  1.5.1/linux-amd64) expected=e37014882a71985c884431e37bc16718e213b1a5963ff71a484dc6b75601fd80;;
  1.5.1/linux-arm64) expected=76db4876159cf56e3fc9644c4a91225b7f22d18300ce2dc23fd425c3ec5d78cb;;
  1.5.0/darwin-arm64) expected=0c7121c8403503cf9723ab3284651057a2513706650b469bc3a26e8855e73915;;
  1.5.0/linux-amd64) expected=aba4e9862002e4ca1c06bba92ea7e55f9a4295cfa09f4b166ed96d80b5d75f92;;
  1.5.0/linux-arm64) expected=49d6ee776dff457a54572d01deef71d3d632d2cdaf4c4caa44de3c26072ba2f1;;
  1.4.2/darwin-arm64) expected=4f2d6648f2f3c4b12774cb7c6f467031b44b74f91399933c784f4388a5b68ab3;;
  1.4.2/linux-amd64) expected=250aa4ad6c0617f551e7d1394f7da6e50cd61e7b9dea824e9d1f00ad03c39a53;;
  1.4.2/linux-arm64) expected=c66cedc7cd0d82d8767862d4b946248d7b38dc21247e23891fecbc9b044c62b9;;
  1.4.1/darwin-arm64) expected=00a138e4eb9188c1cbe7a6c7e23bcb760cd58edbd6addb960c588bb3edf79ee7;;
  1.4.1/linux-amd64) expected=93e89623e38596fcc651b5762b354a370d1dedac0b924bdbc0d67536322f61e3;;
  1.4.1/linux-arm64) expected=ca529387ff68c67c17093fae1562ced9dee34cfa3ebb0a7891fddc23511e9335;;
  *) fail '所选版本不在发行清单中';;
esac
digest() {
  if command -v sha256sum >/dev/null 2>&1; then sha256sum "$1" | awk '{print $1}'
  else shasum -a 256 "$1" | awk '{print $1}'; fi
}
current=
if [ -L "$entry" ]; then
  target=$(readlink "$entry")
  case "$target" in
    "$root"/1.2.1/ddstarter|"$root"/1.2.2/ddstarter|"$root"/1.3.0/ddstarter|"$root"/1.3.1/ddstarter|"$root"/1.4.1/ddstarter|"$root"/1.4.2/ddstarter|"$root"/1.5.0/ddstarter|"$root"/1.5.1/ddstarter|"$root"/2.0.0/ddstarter|"$root"/2.1.0/ddstarter|"$root"/2.2.0/ddstarter|"$root"/2.3.0/ddstarter|"$root"/2.4.0/ddstarter|"$root"/0.1.1/ddstarter) current=$(basename "$(dirname "$target")");;
    *) fail "保留非本安装器管理的链接 $entry";;
  esac
elif [ -e "$entry" ]; then
  fail "已有同名程序，请选择其他 --prefix $entry"
fi

bin=$root/$version/ddstarter
if [ -e "$bin" ] || [ -L "$bin" ]; then
  [ -f "$bin" ] && [ ! -L "$bin" ] && [ -x "$bin" ] && [ "$(digest "$bin")" = "$expected" ] || fail "已安装版本校验失败，请核对 $bin"
else
  [ "$offline" = no ] || fail '离线模式下未找到指定版本'
  # 只取标准库 CLI 源码。关闭工作区、依赖下载和 VCS 注入，确保跨目录构建仍能复现发行摘要。
  export GOWORK=off GOENV=off GOFLAGS='' GOTOOLCHAIN=local CGO_ENABLED=0 GOPROXY=off
  [ "$(go env GOVERSION)" = go1.27.5 ] || fail '按正式发行参数构建需要本机 Go 1.27.5'
  if [ "$version" = 0.1.1 ]; then
    git init -q --bare "$work/repo"
    git -C "$work/repo" fetch -q --no-tags --depth=1 https://github.com/douyacun/ddstarter.git "refs/tags/v$version"
    git -C "$work/repo" archive --format=tar FETCH_HEAD cli >"$work/cli.tar"
  else
    git archive --remote="$repo" --format=tar "refs/tags/cli/v$version" cli >"$work/cli.tar" || fail '无法下载 CLI，请核对 Codeup SSH 读权限和版本标签'
  fi
  tar -xf "$work/cli.tar" -C "$work" cli
  (cd "$work/cli" && go build -mod=readonly -buildvcs=false -trimpath -ldflags '-s -w' -o "$work/ddstarter" .)
  [ "$(digest "$work/ddstarter")" = "$expected" ] || fail 'CLI 的 SHA-256 与发布清单不符，未切换版本'
  mkdir -p "$root/$version"
  mv "$work/ddstarter" "$bin"
fi

# 从独立空目录运行版本检查，避免当前项目的声明干扰安装。重复安装不覆盖上一次回退记录。
(cd "$work" && "$bin" version)
if [ "$current" != "$version" ]; then
  ln -s "$bin" "$prefix/bin/.ddstarter-$$"
  if [ -n "$current" ]; then
    printf '%s\n' "$current" >"$work/previous"
    mv -f "$work/previous" "$root/previous"
  fi
  mv -f "$prefix/bin/.ddstarter-$$" "$entry"
fi
echo "已启用 $entry"
case ":${PATH:-}:" in *:"$prefix/bin":*) ;; *) echo "请将 $prefix/bin 加入 PATH";; esac
