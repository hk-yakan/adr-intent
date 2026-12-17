#!/usr/bin/env bash
set -euo pipefail
dest=$1
os=${2:-$(uname -s)}
arch=$(uname -m)
case "$arch" in arm64) arch=aarch64;; esac
case "$os" in Darwin) target="$arch-apple-darwin"; ext=dylib;export CURL_SSL_BACKEND=secure-transport;; Linux|linux) target="$arch-unknown-linux-gnu";ext=so;; *) exit 1;; esac
if [[ $(uname -s) == Darwin ]]; then export CURL_SSL_BACKEND=secure-transport; fi
cache="${ADR_DOWNLOAD_CACHE:-$PWD/dist/adr-intent-dual/downloads}"
checks="$PWD/tests/adrintent/dual/secretspec.sha256"
mkdir -p "$dest/bin" "$cache"
for f in "libsecretspec-$target.$ext" "secretspec-$target.tar.xz"; do
  line=$(awk -v f="$f" '$2==f' "$checks")
  [[ -n $line ]] || exit 1
  if [[ ! -f "$cache/$f" ]]; then
    tmp=$(mktemp "$cache/asset.XXXXXXXX")
    url="https://github.com/cachix/secretspec/releases/download/v0.20.0/$f"
    printf '%s\n' "$f を取得します。" >&2
    curl -q --http1.1 -fLsS --connect-timeout 15 --max-time 120 \
      --retry 5 --retry-all-errors --retry-max-time 90 \
      --proto '=https' --proto-redir '=https' "$url" -o "$tmp" || {
      rc=$?
      printf '%s\n' "$f の取得に失敗しました (curl $rc)。検証済みファイルは $cache に保持されます。" >&2
      exit "$rc"
    }
    echo "${line%% *}  $tmp" | shasum -a 256 -c -
    mv "$tmp" "$cache/$f"
  fi
  (cd "$cache"; echo "$line" | shasum -a 256 -c -)
done
cp "$cache/libsecretspec-$target.$ext" "$dest/bin/libsecretspec.$ext"
tar -xOf "$cache/secretspec-$target.tar.xz" "secretspec-$target/secretspec" > "$dest/bin/secretspec"
chmod 755 "$dest/bin/secretspec"
tar -xOf "$cache/secretspec-$target.tar.xz" "secretspec-$target/LICENSE" > "$dest/bin/LICENSE-secretspec"
cp secretspec.toml "$dest/secretspec.toml"
cp tests/adrintent/dual/secretspec.sha256 "$dest/bin/secretspec.sha256"
