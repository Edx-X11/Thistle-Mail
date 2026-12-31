#!/bin/sh
# Packs one built program with its man page, icon and installer.   packaging/tar.sh system processor program [extra]
set -eu
cd "$(dirname "$0")/.."; n="thistle-mail-$(cat VERSION)-$1-$2${4:+-$4}"; d="build/tar/$n"; rm -rf "$d"; mkdir -p "$d" dist
cp "$3" "$d/thistle-mail"; cp packaging/thistle-mail.1 packaging/thistle-mail.desktop packaging/thistle-mail.svg packaging/install.sh LICENSE "$d/"
[ "${4:-}" != legacy ] || cp packaging/LEGACY.txt "$d/"
tar -C build/tar -czf "dist/$n.tar.gz" "$n"
