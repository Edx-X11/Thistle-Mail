#!/bin/sh
# Installs Thistle Mail from this folder, for you alone or (as root) for everyone.
#   ./install.sh            into ~/.local, or /usr/local when you're root
#   ./install.sh --remove   takes it away again. Your mail and settings stay.
set -eu
cd "$(dirname "$0")"
if [ "$(id -u)" = 0 ]; then to="${PREFIX:-/usr/local}"; else to="${PREFIX:-$HOME/.local}"; fi
case "$(uname -s)" in *BSD|DragonFly) man="$to/man/man1"; [ "$(id -u)" = 0 ] || man="$to/share/man/man1" ;; *) man="$to/share/man/man1" ;; esac
if [ "${1:-}" = --remove ]; then
  rm -f "$to/bin/thistle-mail" "$man/thistle-mail.1" "$to/share/applications/thistle-mail.desktop" "$to/share/icons/hicolor/scalable/apps/thistle-mail.svg"; echo "Removed."; exit 0
fi
mkdir -p "$to/bin" "$man" "$to/share/applications" "$to/share/icons/hicolor/scalable/apps"
cp thistle-mail "$to/bin/thistle-mail.new"; chmod 755 "$to/bin/thistle-mail.new"; mv -f "$to/bin/thistle-mail.new" "$to/bin/thistle-mail"
cp thistle-mail.1 "$man/"; cp thistle-mail.svg "$to/share/icons/hicolor/scalable/apps/"
sed "s|^Exec=thistle-mail|Exec=$to/bin/thistle-mail|" thistle-mail.desktop > "$to/share/applications/thistle-mail.desktop"
if command -v update-desktop-database >/dev/null 2>&1; then update-desktop-database "$to/share/applications" 2>/dev/null || true; fi
echo "Installed in $to/bin. Start it with: thistle-mail"
case ":$PATH:" in *":$to/bin:"*) ;; *) echo "That folder isn't on your PATH yet, so add it to use the command." ;; esac
