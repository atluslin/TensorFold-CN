#!/bin/bash
# Test the actual Glimmer CPU image preprocessor and prefill placement without a GPU.
set -euo pipefail
cd "$(dirname "$0")/.."
src=$(realpath "${ENGINE_DIR:-work/engine}/zig/src")
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cp -R "$src/core/picture" "$tmp/"
cp "$src/families/muse_glimmer/"{media,vision_config,vision_splice}.zig "$tmp/"
cp tests/native_vision.zig "$tmp/check.zig"
cd "$tmp"
echo 'pub const picture = @import("picture/picture.zig");' >bridge.zig
zig build-exe -O ReleaseFast --dep core_bridge -Mroot=check.zig \
  --dep sys -Mcore_bridge=bridge.zig -Msys="$src/platform/sys.zig" -femit-bin=verify
./verify
