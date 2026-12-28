#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
install -Dm644 packaging/control "$dir/DEBIAN/control"
install -Dm755 packaging/tf-gx10 "$dir/usr/bin/tf-gx10"
install -Dm644 packaging/tf-gx10.service "$dir/usr/lib/systemd/user/tf-gx10.service"
install -Dm644 packaging/tf-gx10.desktop "$dir/usr/share/applications/tf-gx10.desktop"
install -Dm644 packaging/tf-gx10.svg "$dir/usr/share/icons/hicolor/scalable/apps/tf-gx10.svg"
install -Dm755 out/tensorfold-native "$dir/opt/tf-gx10/bin/tensorfold-native"
install -Dm755 out/tf-panel "$dir/opt/tf-gx10/bin/tf-panel"
install -Dm755 out/libtfgrammar.so "$dir/opt/tf-gx10/lib/libtfgrammar.so"
mkdir -p "$dir/usr/share/doc/tf-gx10"
cp -r licenses README.md "$dir/usr/share/doc/tf-gx10/"
(cd "$dir" && find opt usr -type f -print0|sort -z|xargs -0 md5sum > DEBIAN/md5sums)
dpkg-deb -Zxz -z5 --threads-max=2 --root-owner-group --build "$dir" tf-gx10_1.3.1-1_arm64.deb
