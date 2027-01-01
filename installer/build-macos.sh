#!/usr/bin/env bash
# Build macOS release DMGs for Apple Silicon (arm64) and Intel (x64).
# Usage: VERSION=0.0.2 bash installer/build-macos.sh [out_dir]
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
VERSION="${VERSION:-0.0.2}"
OUT_DIR="${1:-${OUT_DIR:-$ROOT/dist}}"
VERSION="${VERSION#v}"

if [[ ! "$VERSION" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  echo "版本号格式应为 主版本.次版本.修订号，例如 0.0.1（收到：$VERSION）" >&2
  exit 1
fi

for tool in go hdiutil iconutil sips codesign; do
  if ! command -v "$tool" >/dev/null 2>&1; then
    echo "缺少构建工具：$tool（需要在 macOS 上运行）" >&2
    exit 1
  fi
done

mkdir -p "$OUT_DIR"
OUT_DIR="$(cd "$OUT_DIR" && pwd)"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT

cd "$ROOT"

make_icns() {
  local out="$1"
  local iconset="$WORK/AppIcon.iconset"
  rm -rf "$iconset"
  mkdir -p "$iconset"
  local sizes=(16 32 128 256 512)
  for size in "${sizes[@]}"; do
    sips -z "$size" "$size" "$ROOT/assets/icon.png" --out "$iconset/icon_${size}x${size}.png" >/dev/null
    local double=$((size * 2))
    sips -z "$double" "$double" "$ROOT/assets/icon.png" --out "$iconset/icon_${size}x${size}@2x.png" >/dev/null
  done
  iconutil -c icns "$iconset" -o "$out"
}

ICNS="$WORK/AppIcon.icns"
make_icns "$ICNS"

write_plist() {
  local out="$1"
  cat > "$out" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleName</key><string>TileMCU</string>
  <key>CFBundleDisplayName</key><string>TileMCU</string>
  <key>CFBundleIdentifier</key><string>com.tilemcu.app</string>
  <key>CFBundleVersion</key><string>${VERSION}</string>
  <key>CFBundleShortVersionString</key><string>${VERSION}</string>
  <key>CFBundleExecutable</key><string>tilemcu</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleIconFile</key><string>AppIcon</string>
  <key>LSMinimumSystemVersion</key><string>11.0</string>
  <key>LSApplicationCategoryType</key><string>public.app-category.developer-tools</string>
  <key>NSHighResolutionCapable</key><true/>
  <key>NSHumanReadableCopyright</key><string>Copyright (C) 2026 xdunli</string>
  <key>CFBundleDocumentTypes</key>
  <array>
    <dict>
      <key>CFBundleTypeName</key><string>TileMCU Project</string>
      <key>CFBundleTypeRole</key><string>Editor</string>
      <key>LSHandlerRank</key><string>Owner</string>
      <key>LSItemContentTypes</key>
      <array><string>com.tilemcu.project</string></array>
    </dict>
  </array>
  <key>UTExportedTypeDeclarations</key>
  <array>
    <dict>
      <key>UTTypeIdentifier</key><string>com.tilemcu.project</string>
      <key>UTTypeDescription</key><string>TileMCU Project</string>
      <key>UTTypeConformsTo</key>
      <array><string>public.data</string></array>
      <key>UTTypeTagSpecification</key>
      <dict>
        <key>public.filename-extension</key>
        <array><string>tilemcu</string></array>
      </dict>
    </dict>
  </array>
</dict>
</plist>
EOF
}

build_one() {
  local arch="$1"
  local label="$2"
  echo "==> Building TileMCU ${VERSION} for darwin/${arch}"

  local app="$WORK/TileMCU.app"
  rm -rf "$app"
  mkdir -p "$app/Contents/MacOS/i18n" "$app/Contents/Resources"
  GOOS=darwin GOARCH="$arch" CGO_ENABLED=0 go build \
    -trimpath -ldflags "-s -w -X main.appVersion=${VERSION}" -o "$app/Contents/MacOS/tilemcu" .
  if compgen -G "$ROOT/i18n/*.json" >/dev/null; then
    cp "$ROOT"/i18n/*.json "$app/Contents/MacOS/i18n/"
  else
    rmdir "$app/Contents/MacOS/i18n" 2>/dev/null || true
  fi
  cp "$ICNS" "$app/Contents/Resources/AppIcon.icns"
  cp "$ROOT/README.md" "$ROOT/LICENSE" "$app/Contents/Resources/"
  write_plist "$app/Contents/Info.plist"

  # Ad-hoc signature so the Apple Silicon binary is valid on first launch.
  codesign --force --deep --sign - "$app" >/dev/null

  local dmg_stage="$WORK/dmg-${arch}"
  rm -rf "$dmg_stage"
  mkdir -p "$dmg_stage"
  cp -R "$app" "$dmg_stage/TileMCU.app"
  ln -s /Applications "$dmg_stage/Applications"

  local dmg="$OUT_DIR/TileMCU-${VERSION}-macos-${label}.dmg"
  rm -f "$dmg"
  hdiutil create -volname "TileMCU ${VERSION}" -srcfolder "$dmg_stage" \
    -ov -format UDZO "$dmg" >/dev/null
  echo "    $dmg"
}

build_one arm64 arm64
build_one amd64 x64

echo "macOS 安装包已生成到：$OUT_DIR"
ls -lh "$OUT_DIR"/TileMCU-*-macos-*.dmg