#!/usr/bin/env bash
# 共通インストーラの起動用スクリプト。
# 使い方: install.sh [<プラグイン名>] <コマンド>（--claude | --codex | --agy | stage [--claude | --codex | --agy]）
# 引数なしで起動するとヘルプを出す。
# 内部用: install|stage|ensure <引数>
set -eu
unset CDPATH  # cd が CDPATH をたどって別のディレクトリへ移らないようにする

# プラグイン開発者が変えられる定数
PLUGIN_ROOT_REL=".."  # このスクリプトのディレクトリから見た、設定ファイル（<プラグイン名>.config.toml）を置くディレクトリ

self="${BASH_SOURCE[0]}"
case "$self" in
  */*) dir="${self%/*}" ;;
  *) dir="." ;;
esac
script_dir="$(cd -- "$dir" && pwd -P)"
launcher="$script_dir/${self##*/}"
root="$(cd -- "$script_dir/$PLUGIN_ROOT_REL" && pwd -P)"
pyz="$script_dir/installer.pyz"

# $root の設定ファイル（*.config.toml）: configs に数、config に最後に見つけたパス、names に名前の並び
configs=0
config=""
names=""
for f in "$root"/*.config.toml; do
  [ -e "$f" ] || continue
  configs=$((configs + 1))
  config="$f"
  f="${f##*/}"
  names="$names ${f%.config.toml}"
done

# 引数が足りないときは、ヘルプ（使い方・コマンド・プラグイン名の一覧）を stderr に出し、何も変えずに終了コード 1 で止まる
usage() {
  {
    echo "使い方: $self [<プラグイン名>] <コマンド>"
    echo
    echo "コマンド:"
    printf '  %-8s  %s\n' --claude "Claude Code へ導入する"
    printf '  %-8s  %s\n' --codex "Codex へ導入する"
    printf '  %-8s  %s\n' --agy "Antigravity CLI へ導入する"
    printf '  %-8s  %s\n' stage "導入せずに配布物を組み立てる"
    printf '  %-8s  %s\n' '' "ホストの指定: stage --claude / stage --codex / stage --agy"
    if [ -n "$names" ]; then
      echo
      echo "プラグイン名:"
      for n in $names; do
        echo "  $n"
      done
    fi
  } >&2
  exit 1
}

name=""
[ "$#" -gt 0 ] || usage
case "$1" in
  --claude|--codex|--agy|install|stage|ensure) ;;
  *) name="$1"; shift ;;
esac
[ "$#" -gt 0 ] || usage
case "$1" in
  --claude|--codex|--agy) set -- install "$@" ;;
esac
sub="$1"
shift

# 名前を省いたときは、ただ 1 つの設定ファイルの名前を使う（あとは名前を付けたときと同じ）
if [ -z "$name" ]; then
  case "$configs" in
    0) echo "エラー: 設定ファイル（*.config.toml）が無い: $root" >&2; exit 1 ;;
    1) name="${config##*/}"; name="${name%.config.toml}" ;;
    *) usage ;;
  esac
fi

# uv が 0.3.0 以上か（0.3.0 未満は、無いものとして扱う）
uv_usable() {
  local v major minor
  command -v uv >/dev/null 2>&1 || return 1
  v="$(uv --version 2>/dev/null)" || return 1
  v="${v#uv }"
  v="${v%% *}"
  major="${v%%.*}"
  minor="${v#*.}"
  minor="${minor%%.*}"
  case "$major$minor" in
    "" | *[!0-9]*) return 1 ;;
  esac
  [ "$major" -gt 0 ] || [ "$minor" -ge 3 ]
}

# 起動役: uv があれば uv、無ければ Python 3.11 以上
if uv_usable; then
  runner=(uv run --no-project --python '>=3.11' python)
else
  runner=()
  for candidate in python3 python; do
    if command -v "$candidate" >/dev/null 2>&1 \
      && "$candidate" -c 'import sys; sys.exit(sys.version_info < (3, 11))' >/dev/null 2>&1; then
      runner=("$candidate")
      break
    fi
  done
  if [ "${#runner[@]}" -eq 0 ]; then
    {
      echo "エラー: uv、または Python 3.11 以上が必要（どちらも見つからない）"
      echo "  uv: https://docs.astral.sh/uv/"
      echo "  Python: https://www.python.org/downloads/"
    } >&2
    exit 1
  fi
fi

# <名前>.config.toml を読む（プラグインのディレクトリは、その中の root）
exec "${runner[@]}" "$pyz" "$sub" --config "$root/$name.config.toml" --launcher "$launcher" "$@"
