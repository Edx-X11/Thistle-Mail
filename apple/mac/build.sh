#!/bin/sh
# Builds "Thistle Mail.app" and a .dmg. Needs Xcode's command line tools and Go.   apple/mac/build.sh [output folder]
set -eu
cd "$(dirname "$0")/../.."; out="${1:-dist}"; v="$(cat VERSION)"; app="build/mac/Thistle Mail.app"; m="$app/Contents/MacOS"; min=13.0
rm -rf build/mac; mkdir -p "$m" "$app/Contents/Resources" "$out"
flags="-s -w -X main.version=$v -X github.com/Edx-X11/Thistle-Mail/internal/engine.MicrosoftClient=${MS_CLIENT_ID:-}"
for a in arm64 amd64; do
  t=$([ $a = arm64 ] && echo arm64 || echo x86_64)
  CGO_ENABLED=0 GOOS=darwin GOARCH=$a go build -trimpath -ldflags "$flags" -o build/mac/core-$a ./cmd/thistle-mail
  swiftc -O -swift-version 5 -target $t-apple-macos$min apple/shared/Page.swift apple/mac/main.swift -o build/mac/window-$a
done
lipo -create build/mac/core-arm64 build/mac/core-amd64 -output "$m/thistle-mail"
lipo -create build/mac/window-arm64 build/mac/window-amd64 -output "$m/ThistleMail"
sed "s/VERSION/$v/g; s/MINIMUM/$min/" apple/mac/Info.plist > "$app/Contents/Info.plist"; cp packaging/thistle-mail.icns "$app/Contents/Resources/"
codesign --force --sign - "$m/thistle-mail"; codesign --force --sign - "$app"; codesign --verify --deep --strict "$app"
mkdir build/mac/dmg; cp -R "$app" build/mac/dmg/; ln -s /Applications build/mac/dmg/Applications
for try in 1 2 3; do hdiutil create -volname "Thistle Mail" -srcfolder build/mac/dmg -ov -format UDZO "$out/thistle-mail-$v-macos.dmg" && break; [ $try = 3 ] && exit 1; sleep 5; done
