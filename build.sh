#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
test "$(zig version)" = 0.17.0 || { echo '需要 Zig 0.17.0';exit 1; }
NVCC=${NVCC:-$(command -v nvcc)}
mkdir -p out
bash prepare.sh
(cd work/engine
 builder=(zig build)
 if [ "${SPLIT:-0}" = 1 ]; then builder=(python3 ../../split-build.py);fi
 "${builder[@]}" -j"${JOBS:-5}" -Dtarget=aarch64-linux-gnu.2.39 -Dgpu=spark -Dnvcc="$NVCC" -Doptimize=ReleaseFast
 zig build grammar -Dtarget=aarch64-linux-gnu.2.39 -Dxgrammar="$(realpath ../xg)" -j2)
cp work/engine/zig-out/native/{bin/tensorfold-native,lib/libtfgrammar.so} out/
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -buildvcs=false -trimpath -ldflags='-s -w' -o out/tf-panel ./ui
bash package.sh
