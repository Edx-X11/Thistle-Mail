# Terminal

The same program works in a terminal, on every system it runs on. It shares its accounts with the app, and both can be open at once.

```sh
thistle-mail add                 # add an account; it asks for what it needs
thistle-mail list                # newest messages, numbered
thistle-mail sending             # turn on sending, if Microsoft keeps it off
thistle-mail read 3              # read number 3 from that list
thistle-mail save 3 ~/Downloads  # save its attachments
echo "See you at eight" | thistle-mail send -s Tonight -a map.pdf euan@example.net
echo "Aye!" | thistle-mail reply 3
thistle-mail archive 4 5
thistle-mail search from:morag has:file newer:3m   # every folder but Junk and the bin
thistle-mail export archive > archive.mbox         # a whole folder in one file
thistle-mail import old.mbox archive               # and back in
thistle-mail update              # get the newest version
thistle-mail shell               # all of these at a prompt
```

`*` marks unread mail and `+` an attachment. `thistle-mail --help` lists everything, and there's a manual: `man thistle-mail`.

- **`unread`** prints one number, good for a status bar.
- **`watch`** prints a line for each new message: `thistle-mail watch | while read -r l; do notify-send Mail "$l"; done`
- **`--json`** gives JSON for other programs.
- **`-A me@example.com`** uses one account.

Mail can't play tricks on your terminal: anything that would move the cursor, change colours or type for you is taken out.

## FreeBSD, OpenBSD, NetBSD and DragonFly BSD

Unpack the `.tar.gz` for your system and run `./install.sh`, as root for everyone or as yourself for `~/.local`. `./install.sh --remove` takes it away. On a desktop, `thistle-mail` opens in your browser.

## Containers

```sh
podman run -it --rm -v thistle-mail:/mail ghcr.io/edx-x11/thistle-mail add
podman run -it --rm -v thistle-mail:/mail ghcr.io/edx-x11/thistle-mail
```

A container has no keyring, so the key is kept in the volume beside the mail. Anyone who can read the volume can read the mail.

## Where the key is

On a desktop, the key to your mail is in the system's keyring. Over SSH or on a server there usually isn't one, so it goes in a file that only your account can read. **Settings** in the app says which.
