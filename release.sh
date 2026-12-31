#!/bin/bash
# 在 macOS 上构建独立的应用和安装包。仅用本地签名，未公证。
set -euo pipefail
cd "$(dirname "$0")"
target=${1:-all}
case "$target" in app|mac|windows|all) ;; *) echo "Usage: bash release.sh [app|mac|windows|all]" >&2; exit 2;; esac
version=$(/usr/libexec/PlistBuddy -c 'Print CFBundleShortVersionString' Info.plist)
mkdir -p build dist
app=''
if [[ "$target" != windows ]]; then
  # 只有单独构建 app 才保留可启动的副本，避免系统搜索列出安装包的中间产物。
  if [[ "$target" == app ]]; then
    app='dist/MouseFerry.app'
  else
    stage=$(mktemp -d "${TMPDIR:-/tmp}/MouseFerry.XXXXXX")
    trap 'rm -rf -- "$stage"' EXIT
    app="$stage/MouseFerry.app"
  fi
fi
swift -module-cache-path "$PWD/build/SwiftCache" resources.swift "$target" "$app"

if [[ -n "$app" ]]; then
  icons=build/MouseFerry.iconset
  mkdir -p "$icons" "$app/Contents/MacOS" "$app/Contents/Resources"
  for size in 16 32 128 256 512; do
    sips -z "$size" "$size" build/mark.png --out "$icons/icon_${size}x${size}.png" >/dev/null
    sips -z "$((2*size))" "$((2*size))" build/mark.png --out "$icons/icon_${size}x${size}@2x.png" >/dev/null
  done
  iconutil -c icns "$icons" -o "$app/Contents/Resources/MouseFerry.icns"
  cp Info.plist "$app/Contents/"
  cp LICENSE THIRD_PARTY_NOTICES.txt "$app/Contents/Resources/"
  export MACOSX_DEPLOYMENT_TARGET=13.0
  for arch in arm64 amd64; do
    CGO_ENABLED=1 GOOS=darwin GOARCH=$arch go build -buildvcs=false -trimpath -ldflags="-s -w -X main.buildVersion=$version" -o "build/mac-$arch" .
  done
  lipo -create build/mac-arm64 build/mac-amd64 -output "$app/Contents/MacOS/MouseFerry"
  codesign --force --sign - --timestamp=none "$app"
  codesign --verify --deep --strict "$app"
  if [[ "$target" != app ]]; then
    ln -s /Applications "$stage/Applications"
    hdiutil create -ov -volname MouseFerry -fs HFS+ -srcfolder "$stage" -format UDZO dist/MouseFerry-macOS.dmg
    hdiutil verify dist/MouseFerry-macOS.dmg

  fi
fi

if [[ "$target" == windows || "$target" == all ]]; then
  sips -z 256 256 -s format ico build/mark.png --out build/mark.ico >/dev/null
  GO_WINRES=${GO_WINRES:-"$(go env GOPATH)/bin/go-winres"}
  "$GO_WINRES" simply --arch amd64,arm64 --manifest gui --product-name MouseFerry \
    --file-description "MouseFerry LAN mouse and keyboard sharing" --original-filename MouseFerry.exe \
    --product-version "$version" --file-version "$version" --icon build/mark.png
  for arch in amd64 arm64; do
    CGO_ENABLED=0 GOOS=windows GOARCH=$arch go build -trimpath -buildvcs=false \
      -ldflags="-H windowsgui -s -w -X main.buildVersion=$version" -o "build/win-$arch.exe" .
  done
  makensis -WX -V2 -INPUTCHARSET UTF8 -DVERSION="$version" installer.nsi
fi
if [[ "$target" == all ]]; then
  (cd dist && shasum -a 256 MouseFerry-macOS.dmg MouseFerry-Windows-Setup.exe > SHA256SUMS.txt)
fi
