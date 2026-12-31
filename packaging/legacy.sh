#!/bin/sh
# Builds Thistle Mail Legacy with Go 1.20, the last one whose programs run on Windows 7 and macOS 10.13.
# Set GO to that version's go program.   GO=go1.20.14 packaging/legacy.sh
set -eu
cd "$(dirname "$0")/.."; GO="${GO:-go}"; v="$(cat VERSION)"; root="$PWD"; w=build/legacy/src; mkdir -p dist
"$GO" version | grep -q 'go1\.20\.' || { echo "This needs Go 1.20"; exit 1; }
rm -rf build/legacy; mkdir -p $w; cp -R go.mod VERSION cmd internal web $w/; (cd $w && sed 's/^go .*/go 1.20/' go.mod > m && mv m go.mod)
flags="-s -w -X main.version=$v-legacy -X github.com/Edx-X11/Thistle-Mail/internal/engine.MicrosoftClient=${MS_CLIENT_ID:-}"
one() { (cd $w && CGO_ENABLED=0 GOOS=$1 GOARCH=$2 GOTOOLCHAIN=local "$root/build/go" build -trimpath -ldflags "$flags ${4:-}" -o "$root/build/legacy/$3" ./cmd/thistle-mail); }
printf '#!/bin/sh\nexec "%s" "$@"\n' "$(command -v "$GO")" > build/go; chmod +x build/go
for a in 386 amd64; do
  d="build/legacy/windows-$a/Thistle Mail Legacy"; n=$([ $a = 386 ] && echo x86 || echo x64); mkdir -p "$d"
  one windows $a "windows-$a/Thistle Mail Legacy/thistle-mail.exe"; one windows $a "windows-$a/Thistle Mail Legacy/Thistle Mail.exe" "-H windowsgui"
  cp packaging/LEGACY.txt LICENSE "$d/"; (cd "build/legacy/windows-$a" && zip -qr "$root/dist/thistle-mail-$v-windows-$n-legacy.zip" .)
done
one linux 386 linux-386; sh packaging/tar.sh linux 386 build/legacy/linux-386 legacy
one linux amd64 linux-amd64; sh packaging/tar.sh linux amd64 build/legacy/linux-amd64 legacy
one freebsd 386 freebsd-386; sh packaging/tar.sh freebsd 386 build/legacy/freebsd-386 legacy
# a Mac app that opens your browser
one darwin amd64 darwin-amd64; m="build/legacy/mac/Thistle Mail Legacy.app/Contents"; mkdir -p "$m/MacOS" "$m/Resources"
cp build/legacy/darwin-amd64 "$m/MacOS/ThistleMail"; cp packaging/thistle-mail.icns "$m/Resources/"
sed "s/VERSION/$v/g; s/MINIMUM/10.13/; s/>Thistle Mail</>Thistle Mail Legacy</g; s/xyz.etworks.thistle.mail</xyz.etworks.thistle.mail.legacy</" apple/mac/Info.plist > "$m/Info.plist"
cp packaging/LEGACY.txt build/legacy/mac/; (cd build/legacy/mac && zip -qry "$root/dist/thistle-mail-$v-macos-legacy.zip" .)
