#!/bin/sh
# Builds everything for Linux on this machine's processor: .deb, .rpm, Arch, Alpine, AppImage and a .tar.gz.
set -eu
cd "$(dirname "$0")/.."; export VERSION="$(cat VERSION)"; out="$PWD/dist"; mkdir -p "$out" build/man
case "$(uname -m)" in x86_64) a=amd64; m=x86_64 ;; aarch64|arm64) a=arm64; m=aarch64 ;; esac
flags="-s -w -X main.version=$VERSION -X github.com/Edx-X11/Thistle-Mail/internal/engine.MicrosoftClient=${MS_CLIENT_ID:-}"
CGO_ENABLED=1 go build -trimpath -ldflags "$flags" -o build/linux/thistle-mail ./cmd/thistle-mail
CGO_ENABLED=0 go build -trimpath -ldflags "$flags" -o build/linux/static/thistle-mail ./cmd/thistle-mail # for musl, so Alpine
gzip -9nc packaging/thistle-mail.1 > build/man/thistle-mail.1.gz
need=$(objdump -T build/linux/thistle-mail | grep -o 'GLIBC_[0-9.]*' | sort -Vu | tail -1); echo "Needs $need"
[ "$(printf '%s\nGLIBC_2.35\n' "$need" | sort -V | tail -1)" = GLIBC_2.35 ] || { echo "That's too new for Ubuntu 22.04"; exit 1; }
export ARCH=$a BIN=build/linux/thistle-mail
command -v nfpm >/dev/null || go install github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.43.0
PATH="$PATH:$(go env GOPATH)/bin"
for p in deb rpm archlinux; do nfpm package -f packaging/nfpm.yaml -p $p -t "$out/"; done
BIN=build/linux/static/thistle-mail nfpm package -f packaging/nfpm.yaml -p apk -t "$out/"
sh packaging/tar.sh linux $a build/linux/thistle-mail
# AppImage. The window uses the system's own WebKit, as the packages do; without it the app opens in a browser
d=build/linux/AppDir; rm -rf $d; mkdir -p $d/usr/bin $d/usr/share/metainfo $d/usr/share/applications
cp build/linux/thistle-mail $d/usr/bin/; cp packaging/thistle-mail.desktop $d/; cp packaging/thistle-mail.desktop $d/usr/share/applications/; cp packaging/thistle-mail.svg $d/; cp packaging/icons/256.png $d/.DirIcon
cp packaging/xyz.etworks.thistle.mail.metainfo.xml $d/usr/share/metainfo/thistle-mail.appdata.xml
printf '#!/bin/sh\nexec "$(dirname "$(readlink -f "$0")")/usr/bin/thistle-mail" "$@"\n' > $d/AppRun; chmod +x $d/AppRun
t=build/appimagetool; [ -x $t ] || { curl -fsSL --retry 3 -o $t "https://github.com/AppImage/appimagetool/releases/download/continuous/appimagetool-$m.AppImage"; chmod +x $t; }
ARCH=$m $t --appimage-extract-and-run -n $d "$out/thistle-mail-$VERSION-$m.AppImage"
ls -l "$out"
