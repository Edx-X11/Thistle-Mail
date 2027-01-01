# Building

The engine is Go with no dependencies beyond its standard library. The page is plain HTML, CSS and JavaScript, with nothing to compile. Each system adds a thin window around them.

```sh
go build ./cmd/thistle-mail        # the desktop and terminal program
sh packaging/linux.sh              # .deb, .rpm, Arch, Alpine, AppImage, .tar.gz
sh packaging/bsd.sh                # the BSDs, from any system
apple/mac/build.sh                 # the Mac app (on a Mac)
apple/ios/core.sh && (cd apple && MAIL_VERSION=$(cat ../VERSION) xcodegen)   # then open it in Xcode
sh android/core.sh && gradle -p android assembleRelease                     # needs the NDK
windows\build.ps1 -Arch x64        # on Windows
GO=go1.20.14 sh packaging/legacy.sh
```

| Folder | What's there |
|---|---|
| `internal/imap`, `smtp`, `mime` | Talking to mail servers, and reading and writing messages |
| `internal/engine` | Accounts, folders, sending, watching for mail, the provider list |
| `internal/store`, `keyring` | Encrypted storage and its key |
| `internal/web`, `web` | The local server and the page |
| `web/thistle` | Copied unchanged from the browser by `tools/from-thistle.sh`: chat, moods, RBIScript, feeds |
| `cmd/thistle-mail`, `cmd/mobile` | The program, and the library for phones |
| `apple`, `android`, `windows` | The windows |

## Tests

```sh
go test ./...
node tests/invites.mjs             # invitations the way other programs write them
python3 tests/hard.py              # 20,000 messages, and mail that misbehaves
python3 tests/access.py            # names for every control, contrast, tap sizes, the keyboard
python3 tests/monkey.py            # random keys while mail arrives, then compared with the server
node tests/scripts.mjs             # the ready-made scripts, and the ones in the guide
python3 tests/ui.py shots          # the whole app in a browser (needs Playwright)
go run ./tests/fakemail            # a pretend provider to try things on
go run ./tests/providers           # is every server in the list still there?
```

GitHub also runs it against Dovecot, Postfix and GreenMail, in Chromium, Firefox and WebKit, on real Windows, macOS and BSD machines, and on Android and iPhone emulators.

## Releasing

Write `docs/news/<version>.md`, then change `VERSION` on `main`. Everything is built, tested and published by itself.

**Make the Android key first, once.** Android only takes an update that's signed with the same key as the app someone has. On a Mac or Linux with Java:

```sh
curl -fsSLO https://raw.githubusercontent.com/Edx-X11/Thistle-Mail/main/android/key.sh
sh key.sh
```

It makes the key in `thistle-mail-key` in your home folder, and then either gives it to GitHub for you (with the `gh` tool signed in) or tells you which three secrets to add. Back up that folder somewhere private. If it's lost, nobody can update the Android app any more.

Until the key is there, releases leave the Android app out and say so.
