#!/bin/sh
# Builds for the BSDs from any machine with Go.
set -eu
cd "$(dirname "$0")/.."; v="$(cat VERSION)"
for t in freebsd/amd64 freebsd/arm64 openbsd/amd64 openbsd/arm64 netbsd/amd64 netbsd/arm64 dragonfly/amd64; do
  s=${t%/*} a=${t#*/}
  CGO_ENABLED=0 GOOS=$s GOARCH=$a go build -trimpath -ldflags "-s -w -X main.version=$v -X github.com/Edx-X11/Thistle-Mail/internal/engine.MicrosoftClient=${MS_CLIENT_ID:-}" -o "build/bsd/$s-$a" ./cmd/thistle-mail
  sh packaging/tar.sh $s $a "build/bsd/$s-$a"
done
