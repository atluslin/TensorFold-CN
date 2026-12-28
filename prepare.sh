#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
mkdir -p work/downloads
cd work
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
tree=2bad793ef6de945f58e50a2d9ac04a915db95631
if [[ -d engine || -d xg ]]; then
  if [[ -f .ready && $(cat .ready) == "$tree" && -d xg/.git && -d engine/.git ]]; then exit 0; fi
  echo 'work 目录不完整，请先移走 work 后重试' >&2
  exit 1
fi
tmp=$(mktemp -d ./sources.XXXXXXXX)
trap 'rm -rf "$tmp"' EXIT
fetch() {
  local file=downloads/$1.tgz
  if [[ ! -f $file ]]; then
    curl -fLSs --retry 3 "https://codeload.github.com/$2" -o "$tmp/$1.tgz"
    echo "$3  $tmp/$1.tgz" | sha256sum -c -
    mv "$tmp/$1.tgz" "$file"
  fi
  echo "$3  $file" | sha256sum -c -
  mkdir -p "$tmp/$1"
  tar xzf "$file" --strip-components=1 -C "$tmp/$1"
}
fetch engine ashhart/TensorFold/tar.gz/c7c270d1652f30851310bdcef40ce1abda8afd3b 0e9c530b76380994181c2c1a3e810a8f5e79ebad1a281736287d6def5edfd0e7
fetch pinned jayleaton/muse-glimmer-30b-tensorfold/tar.gz/a6e836217d7e8c82dd849215c96e69f8b192d1aa 03c5051ea9d3b32b2b95fbb08dc184f744a245540a74c2b8096cfc75e4a95fcb
fetch x mlc-ai/xgrammar/tar.gz/refs/tags/v0.2.8 16c06f7cef8f13ae597b007cce515991725603bded6ebce5f1828e6a9c9685be
fetch dl dmlc/dlpack/tar.gz/refs/tags/v1.2 58284a3b004a48450c958a23b30274527ebaf35a061124bbd4193fffa45efbd6
mkdir -p "$tmp/x/3rdparty/dlpack"
cp -a "$tmp/dl/." "$tmp/x/3rdparty/dlpack/"
for src in engine x; do
  (cd "$tmp/$src"
   git init -q
   git config user.name Builder
   git config user.email build@example.invalid
   git add -f .
   git commit -qm base)
done
(cd "$tmp/x"; git tag v0.2.8)
(cd "$tmp/engine"
 patches=(../pinned/recipes/muse-glimmer-nvfp4/patches/*.patch)
 test "${#patches[@]}" = 159
 git am -q "${patches[@]}"
 test "$(git write-tree)" = "$tree")
mv "$tmp/engine" engine
mv "$tmp/x" xg
echo "$tree" >.ready
