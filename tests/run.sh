#!/bin/bash
# Linux amd64, Go, Python Playwright with Chromium. Ports 8090/8091 must be free.
set -eu
cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
trap 'if [ -n "${pid:-}" ];then kill "$pid" || true;wait "$pid" || true;fi;rm -rf "$tmp"' EXIT
CGO_ENABLED=0 GOARCH=${ARCH:-amd64} go build -buildvcs=false -o "$tmp/panel" ./ui
install -m755 tests/mock.py "$tmp/tensorfold-native"
python3 tests/fixture.py "$tmp"
HOME="$tmp" ${EMU:-} "$tmp/panel" &
pid=$!
sleep 1
(cd "$tmp";python3 "$OLDPWD/tests/gui.py")
TMPHOME="$tmp" python3 tests/lan.py
