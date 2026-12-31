#!/bin/sh
# Builds the engine for iPhones and for the simulator.   apple/ios/core.sh
set -eu
cd "$(dirname "$0")/../.."; v="$(cat VERSION)"; flags="-s -w -X main.version=$v -X github.com/Edx-X11/Thistle-Mail/internal/engine.MicrosoftClient=${MS_CLIENT_ID:-}"
one() { # sdk, arch as Go says it, arch as Apple says it, target
  mkdir -p build/ios; sdk="$(xcrun --sdk $1 --show-sdk-path)"
  CGO_ENABLED=1 GOOS=ios GOARCH=$2 CC="$(xcrun --sdk $1 -f clang)" CGO_CFLAGS="-isysroot $sdk -target $3-apple-ios17.0$4" CGO_LDFLAGS="-isysroot $sdk -target $3-apple-ios17.0$4" \
    go build -buildmode=c-archive -trimpath -ldflags "$flags" -o build/ios/$1-$2/libtm.a ./cmd/mobile
}
one iphoneos arm64 arm64 ""; one iphonesimulator arm64 arm64 -simulator; one iphonesimulator amd64 x86_64 -simulator
mkdir -p apple/lib/iphoneos apple/lib/iphonesimulator
cp build/ios/iphoneos-arm64/libtm.* apple/lib/iphoneos/; cp build/ios/iphonesimulator-arm64/libtm.h apple/lib/iphonesimulator/
lipo -create build/ios/iphonesimulator-arm64/libtm.a build/ios/iphonesimulator-amd64/libtm.a -output apple/lib/iphonesimulator/libtm.a
