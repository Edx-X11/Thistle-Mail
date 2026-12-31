# Getting started

## Install

Get the file for your system from the [releases page](https://github.com/Edx-X11/Thistle-Mail/releases).

| System | File | How |
|---|---|---|
| Windows 10, 11 | `windows-x64-setup.exe` | Open it. If Windows says it protected your PC, press **More info**, then **Run anyway** |
| macOS 13+ | `macos.dmg` | Drag Thistle Mail to Applications and open it. If it's stopped, go to **System Settings**, **Privacy & Security**, **Open Anyway** |
| Debian, Ubuntu, Mint | `.deb` | `sudo apt install ./thistle-mail_*.deb` |
| Fedora, openSUSE, Rocky | `.rpm` | `sudo dnf install ./thistle-mail-*.rpm` or `sudo zypper install ./thistle-mail-*.rpm` |
| Arch, CachyOS, Manjaro | `.pkg.tar.zst` | `sudo pacman -U thistle-mail-*.pkg.tar.zst`, or build it with `packaging/PKGBUILD` |
| Alpine | `.apk` | `sudo apk add --allow-untrusted thistle-mail_*.apk` |
| Any other Linux | `.AppImage` or `.tar.gz` | `chmod +x` the AppImage and open it, or unpack the tar and run `./install.sh` |
| FreeBSD and other BSDs | `.tar.gz` | Unpack it and run `./install.sh` |
| Android 8+ | `android.apk` | Allow your browser to install apps when it asks |
| iPhone, iPad | `ios-unsigned.ipa` | Sign it with your own Apple ID in a tool such as Sideloadly or AltStore |

On Linux the app has its own window when GTK 3 and WebKitGTK 4.1 are installed. Without them it opens in your browser.

## Add an account

Type your address and Thistle Mail works out the rest. Many providers want an **app password**: a password made for one app, which you can take back without changing your real one. The app links to the page that makes it.

If it says the servers are a guess, check them against your provider's help pages before you sign in.

## Keys

| Key | Does | Key | Does |
|---|---|---|---|
| J, K | Next, previous | E | Archive |
| R, A | Reply, reply to all | # | Delete |
| F | Forward | ! | Junk |
| C | Write | S | Star |
| / | Search | X | Pick |
| U | Back to the list | Shift+U | Mark unread |
| L | Remind me later | Shift+click | Pick everything between |
| Ctrl+Enter | Send | ? | Show all keys |

## Links in email addresses

To have email links open Thistle Mail: on Windows, choose it for MAILTO under **Default apps**. On a Mac, choose it in Apple Mail's settings under **Default email reader**. On Linux, run `xdg-settings set default-url-scheme-handler mailto thistle-mail.desktop`.
