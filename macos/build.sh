#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
VERSION="${1:-dev}"
NAME="${2:-${VERSION#v}}"
OUT="$ROOT/macos/dist"
APP="$OUT/TuiBrave.app"

BUNDLE_VERSION="$NAME"
if ! printf '%s' "$BUNDLE_VERSION" | grep -Eq '^[0-9]+(\.[0-9]+){0,2}$'; then
  BUNDLE_VERSION="0.0.0"
fi

rm -rf "$APP" "$OUT/dmg-stage"
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources"

export CGO_ENABLED=1
export MACOSX_DEPLOYMENT_TARGET="11.0"
export CGO_CFLAGS="-mmacosx-version-min=11.0"
export CGO_LDFLAGS="-mmacosx-version-min=11.0"

cd "$ROOT/macos"
for arch in amd64 arm64; do
  echo "Building darwin/$arch..."
  GOOS=darwin GOARCH="$arch" go build -trimpath \
    -ldflags "-s -w -X main.appVersion=$VERSION" \
    -o "$OUT/tuibrave-$arch" .
done

lipo -create "$OUT/tuibrave-amd64" "$OUT/tuibrave-arm64" -output "$APP/Contents/MacOS/TuiBrave"
chmod +x "$APP/Contents/MacOS/TuiBrave"
rm -f "$OUT/tuibrave-amd64" "$OUT/tuibrave-arm64"

cp "$ROOT/windows/logo.png" "$APP/Contents/Resources/logo.png"

ICONSET="$OUT/AppIcon.iconset"
rm -rf "$ICONSET"
mkdir -p "$ICONSET"
SRC="$ROOT/windows/logo.png"
for size in 16 32 128 256 512; do
  sips -z "$size" "$size" "$SRC" --out "$ICONSET/icon_${size}x${size}.png" >/dev/null
  sips -z $((size * 2)) $((size * 2)) "$SRC" --out "$ICONSET/icon_${size}x${size}@2x.png" >/dev/null
done
iconutil -c icns "$ICONSET" -o "$APP/Contents/Resources/AppIcon.icns"
rm -rf "$ICONSET"

cat > "$APP/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleName</key>
  <string>TuiBrave</string>
  <key>CFBundleDisplayName</key>
  <string>TuiBrave</string>
  <key>CFBundleIdentifier</key>
  <string>com.tuibrave.app</string>
  <key>CFBundleExecutable</key>
  <string>TuiBrave</string>
  <key>CFBundleIconFile</key>
  <string>AppIcon</string>
  <key>CFBundlePackageType</key>
  <string>APPL</string>
  <key>CFBundleShortVersionString</key>
  <string>${BUNDLE_VERSION}</string>
  <key>CFBundleVersion</key>
  <string>${BUNDLE_VERSION}</string>
  <key>LSMinimumSystemVersion</key>
  <string>11.0</string>
  <key>LSApplicationCategoryType</key>
  <string>public.app-category.utilities</string>
  <key>NSHighResolutionCapable</key>
  <true/>
  <key>NSPrincipalClass</key>
  <string>NSApplication</string>
</dict>
</plist>
PLIST
printf 'APPL????' > "$APP/Contents/PkgInfo"

codesign --force --deep --sign - "$APP"
codesign --verify --deep --strict "$APP"

ZIP="$OUT/TuiBrave-${NAME}-macos-universal.zip"
rm -f "$ZIP"
ditto -c -k --sequesterRsrc --keepParent "$APP" "$ZIP"

STAGE="$OUT/dmg-stage"
mkdir -p "$STAGE"
cp -R "$APP" "$STAGE/"
ln -s /Applications "$STAGE/Applications"
DMG="$OUT/TuiBrave-${NAME}-macos-universal.dmg"
rm -f "$DMG"
hdiutil create -volname "TuiBrave ${NAME}" -srcfolder "$STAGE" -ov -format UDZO "$DMG" >/dev/null
rm -rf "$STAGE"

echo "Built:"
ls -lh "$APP/Contents/MacOS/TuiBrave" "$ZIP" "$DMG"
