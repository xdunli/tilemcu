#!/usr/bin/env bash
# Build Linux release packages (tar.gz + .deb) for amd64 and arm64.
# Usage: VERSION=0.0.2 bash installer/build-linux.sh [out_dir]
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
VERSION="${VERSION:-0.0.2}"
OUT_DIR="${1:-${OUT_DIR:-$ROOT/dist}}"
VERSION="${VERSION#v}"

if [[ ! "$VERSION" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  echo "版本号格式应为 主版本.次版本.修订号，例如 0.0.1（收到：$VERSION）" >&2
  exit 1
fi

for tool in go tar gzip dpkg-deb; do
  if ! command -v "$tool" >/dev/null 2>&1; then
    echo "缺少构建工具：$tool" >&2
    exit 1
  fi
done

mkdir -p "$OUT_DIR"
OUT_DIR="$(cd "$OUT_DIR" && pwd)"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT

cd "$ROOT"

write_desktop() {
  cp "$ROOT/installer/tilemcu.desktop" "$1"
}

write_portable_installer() {
  cat > "$1" <<'EOF'
#!/bin/sh
# Add TileMCU to the current user's application menu.
set -eu
HERE="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
DATA_DIR="${XDG_DATA_HOME:-$HOME/.local/share}"
mkdir -p "$DATA_DIR/applications" "$DATA_DIR/icons/hicolor/512x512/apps"
sed "s|^Exec=tilemcu|Exec=\"$HERE/tilemcu\"|" "$HERE/tilemcu.desktop" \
  > "$DATA_DIR/applications/tilemcu.desktop"
cp "$HERE/tilemcu.png" "$DATA_DIR/icons/hicolor/512x512/apps/tilemcu.png"
echo "TileMCU 已添加到应用菜单，可直接运行 $HERE/tilemcu"
EOF
  chmod +x "$1"
}

build_one() {
  local arch="$1"
  local label="$2"
  local debarch="$3"
  echo "==> Building TileMCU ${VERSION} for linux/${arch}"

  local bin="$WORK/tilemcu-linux-${arch}"
  GOOS=linux GOARCH="$arch" CGO_ENABLED=0 go build \
    -trimpath -ldflags "-s -w -X main.appVersion=${VERSION}" -o "$bin" .

  # Portable tar.gz
  local portable="$WORK/portable-${arch}"
  local appdir="$portable/TileMCU"
  mkdir -p "$appdir/i18n"
  install -m 0755 "$bin" "$appdir/tilemcu"
  if compgen -G "$ROOT/i18n/*.json" >/dev/null; then
    cp "$ROOT"/i18n/*.json "$appdir/i18n/"
  else
    rmdir "$appdir/i18n" 2>/dev/null || true
  fi
  cp "$ROOT/README.md" "$ROOT/LICENSE" "$appdir/"
  cp "$ROOT/assets/icon.png" "$appdir/tilemcu.png"
  write_desktop "$appdir/tilemcu.desktop"
  write_portable_installer "$appdir/install-desktop.sh"
  local tarball="$OUT_DIR/TileMCU-${VERSION}-linux-${label}.tar.gz"
  tar -C "$portable" --owner=0 --group=0 --numeric-owner -czf "$tarball" TileMCU
  echo "    $tarball"

  # Debian package
  local debroot="$WORK/deb-${arch}"
  mkdir -p "$debroot/DEBIAN" \
    "$debroot/usr/bin" \
    "$debroot/usr/lib/tilemcu/i18n" \
    "$debroot/usr/share/applications" \
    "$debroot/usr/share/icons/hicolor/512x512/apps" \
    "$debroot/usr/share/doc/tilemcu"
  install -m 0755 "$bin" "$debroot/usr/lib/tilemcu/tilemcu"
  if compgen -G "$ROOT/i18n/*.json" >/dev/null; then
    cp "$ROOT"/i18n/*.json "$debroot/usr/lib/tilemcu/i18n/"
  else
    rmdir "$debroot/usr/lib/tilemcu/i18n" 2>/dev/null || true
  fi
  ln -s ../lib/tilemcu/tilemcu "$debroot/usr/bin/tilemcu"
  write_desktop "$debroot/usr/share/applications/tilemcu.desktop"
  cp "$ROOT/assets/icon.png" "$debroot/usr/share/icons/hicolor/512x512/apps/tilemcu.png"
  cp "$ROOT/README.md" "$ROOT/LICENSE" "$debroot/usr/share/doc/tilemcu/"
  local installed_kb
  installed_kb="$(du -sk "$debroot/usr" | cut -f1)"
  cat > "$debroot/DEBIAN/control" <<EOF
Package: tilemcu
Version: ${VERSION}
Section: electronics
Priority: optional
Architecture: ${debarch}
Maintainer: xdunli <noreply@tilemcu.com>
Installed-Size: ${installed_kb}
Depends: libgtk-3-0 | libgtk-3-0t64, libglib2.0-0 | libglib2.0-0t64, libcairo2, libepoxy0, libgl1
Description: TileMCU graphical MCU development environment
 TileMCU 是一款面向单片机的图形化开发环境，提供积木式工程搭建、
 代码生成、芯片引脚图与多平台工程导出。
EOF
  local deb="$OUT_DIR/TileMCU_${VERSION}_${debarch}.deb"
  dpkg-deb --root-owner-group -Zxz --build "$debroot" "$deb" >/dev/null
  echo "    $deb"
}

build_one amd64 x64 amd64
build_one arm64 arm64 arm64

echo "Linux 安装包已生成到：$OUT_DIR"
ls -lh "$OUT_DIR"/TileMCU-*-linux-*.tar.gz "$OUT_DIR"/TileMCU_*.deb