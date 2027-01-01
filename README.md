<p align="center"><img src="docs/icon.png" alt="Thistle Mail icon" width="96"></p>

<h1 align="center">Thistle Mail</h1>

<p align="center"><b>All your mail in one place, with no server in between.</b><br>
From the maker of the <a href="https://edx-x11.github.io/Thistle/">Thistle</a> browser. Themed with <a href="https://github.com/Edx-X11/E_DX-Rose">E_DX Rose</a>, scripted in <a href="https://script.etworks.xyz/">RBIScript</a>.</p>

<p align="center"><img src="docs/reading.png" alt="A message open beside the inbox" width="760"></p>

<p align="center"><a href="https://github.com/Edx-X11/Thistle-Mail/releases"><b>Download</b></a> · <a href="https://edx-x11.github.io/Thistle-Mail/">Website</a> · <a href="https://github.com/Edx-X11/Thistle-Mail/wiki">Guide</a></p>

<p align="center"><img src="docs/rainy-tower.png" alt="The Rainy Tower mood" height="260"> <img src="docs/phone.png" alt="On a phone" height="260"></p>

## What's in it

- **Your providers, straight from your device.** Gmail, Outlook, iCloud, Yahoo, AOL, Proton (through Bridge), Hushmail, Zoho, Fastmail, GMX and [dozens more](wiki/Providers.md), or your own server. There's no Thistle Mail server and no account with us.
- **Private reading.** Pictures from the web stay off until you ask, hidden trackers are taken out, tracking codes come off links, and you're warned when a link lies about where it goes.
- **Sealed messages.** Lock a message and its files with a password you share another way. [How, and what it doesn't hide](wiki/Sealed-Messages.md)
- **The Patch.** Thistle's peer-to-peer, IRC-style chat, in the same rooms as people in the browser. Invite someone by email.
- **Moods.** Thistle's own: a look, a picture and a sound, written in RBIScript or made from a form. Each account can have its own.
- **Rules, with or without code.** Make one from a form, or write RBIScript for your own buttons and keys, or to have a message checked before it goes. Seven scripts are ready to use. [Rules](wiki/Using-It.md#rules), [scripts](wiki/Scripts.md)
- **A quieter inbox.** Block a sender, or see who fills a folder and archive, delete or unsubscribe in one go. [How](wiki/Using-It.md#clearing-out-by-sender)
- **Feeds** beside your mail, by RSS, Atom and JSON Feed.
- **Search that understands you.** `from:morag has:file newer:3m`, in one folder or all of them. [What you can type](wiki/Searching.md)
- **Invitations.** See when and where in your own time zone, say yes or no, or ask people to something yourself. [How](wiki/Invitations.md)
- **Contacts and groups**, kept on your device, with vCard in and out.
- **Yours to take along.** Whole folders in and out as `.mbox`, and your setup in one locked file. [Moving](wiki/Moving.md)
- **The everyday things.** Conversations, undo send, send later, remind me later, a nudge when nobody replies, swipes on a phone, drafts, signatures, one-click unsubscribing, and keys for everything.
- **A terminal version** in the same program, for servers, BSDs and scripts: `thistle-mail list`, `read 3`, `send`. [All the commands](wiki/Terminal.md)
- **Encrypted on your device.** Mail and passwords are kept under AES-256-GCM, with the key in your system's own keyring.

## A closer look

| | |
|---|---|
| <img src="docs/compose.png" alt="Writing a message"> | <img src="docs/warning.png" alt="Warnings above a message from a fake bank"> |
| **Writing.** Addresses fill themselves in, files drop on, and Undo waits 8 seconds | **Warnings** when a sender can't be confirmed or a link lies |
| <img src="docs/scripts.png" alt="The Scripts page"> | <img src="docs/chat.png" alt="A Patch room"> |
| **Scripts.** Seven ready-made ones, or your own | **The Patch.** The same rooms as in the browser |
| <img src="docs/moods.png" alt="The Moods page"> | <img src="docs/feeds.png" alt="The Feeds page"> |
| **Moods**, one for each account | **Feeds** beside your mail |
| <img src="docs/invitation.png" alt="An invitation above a message"> | <img src="docs/contacts.png" alt="The Contacts page"> |
| **Invitations** you can answer | **Contacts** and groups, on your device |

## Start in three steps

1. **[Download](https://github.com/Edx-X11/Thistle-Mail/releases)** the file for your system and open it. [Which file, and what to press](wiki/Getting-Started.md)
2. **Type your address.** Thistle Mail finds the servers and says how your provider wants you to sign in.
3. **Sign in**, on your provider's own page or with an app password. [How each one works](wiki/Signing-In.md)

## A rule in five lines

```rbis
mail.on(:new) { |m|
    if m.newsletter and m.from != "editor@example.com" {
        m.move("Newsletters")
    }
}
```

## Where it runs

| System | Download | Its window |
|---|---|---|
| Windows 10 and 11 | Installer or zip, x64 and ARM | WebView2 |
| macOS 13+ | .dmg for Apple silicon and Intel | WebKit |
| Linux | .deb, .rpm, Arch, Alpine, AppImage or .tar.gz, x64 and ARM | WebKitGTK, or your browser without it |
| FreeBSD, OpenBSD, NetBSD, DragonFly BSD | .tar.gz with an installer | Your browser, and the terminal |
| Android 8+ | .apk | WebView (kept up to date by the Play Store) |
| iPhone and iPad, iOS 17+ | Unsigned .ipa, to sign yourself | WebKit |
| Older computers | [Thistle Mail Legacy](#thistle-mail-legacy) | Your browser |
| Containers | `ghcr.io/edx-x11/thistle-mail` | The terminal |

Everything is on the [releases page](https://github.com/Edx-X11/Thistle-Mail/releases). Apple needs a paid developer account before the iPhone app can go on the App Store.

## Thistle Mail Legacy

The same app for Windows 7, 8 and 8.1, macOS 10.13 to 12, 32-bit PCs and older Linux. It opens in your browser; [Thistle Legacy](https://edx-x11.github.io/Thistle/#legacy) suits it well.

**It isn't supported past March 2027 (end of life).** It may still get a security update now and then, but don't count on it. If your computer can run a main build, use that instead.

## Good to know

- **Gmail** signs you in on Google's own page, or with an app password.
- **iCloud, Yahoo, AOL and others want an app password**, not your usual one. The app links to the page that makes it.
- **Outlook** signs you in on Microsoft's own page.
- Google and Microsoft need a client ID, which is free to make, if your build doesn't have one. [How](wiki/Signing-In.md)
- **Proton Mail** works on computers through Proton Mail Bridge, which needs a paid Proton plan. Thistle Mail finds it, starts it and fills in the rest. **Tuta** and **HEY** only allow their own apps, so Thistle Mail keeps a shortcut to their sites.
- **With no server, some things only happen while the app is open:** rules, and messages set to go later. Android checks for new mail in the background, and iPhones do when iOS allows it.

## How it's put together

```mermaid
flowchart LR
  subgraph You["Your device"]
    W["Window"] <--> E["Engine, in Go"]
    T["Terminal"] <--> E
    E <--> D[("Encrypted folder")]
  end
  E <-->|"IMAP and SMTP over TLS"| P["Your providers"]
  W <-.->|"Patch chat"| O["People in the room"]
```

[How it works](wiki/How-It-Works.md), step by step.

## The guide

| Start here | Every day | Make it yours | Under the bonnet |
|---|---|---|---|
| [Getting started](wiki/Getting-Started.md) | [Using it](wiki/Using-It.md) | [Moods](wiki/Moods.md) | [How it works](wiki/How-It-Works.md) |
| [Signing in](wiki/Signing-In.md) | [Settings](wiki/Settings.md) | [Scripts](wiki/Scripts.md) | [Privacy](wiki/Privacy.md) |
| [Providers](wiki/Providers.md) | [Searching](wiki/Searching.md), [Contacts](wiki/Contacts.md), [Invitations](wiki/Invitations.md) | [Terminal](wiki/Terminal.md) | [Building](wiki/Building.md) |
| [Moving](wiki/Moving.md), [when something goes wrong](wiki/Troubleshooting.md) | [Sealed messages](wiki/Sealed-Messages.md), [The Patch](wiki/The-Patch.md), [Feeds](wiki/Feeds.md) | | [Helping out](CONTRIBUTING.md) |

## Build it

You need [Go](https://go.dev/) 1.24 or newer. There are no other dependencies.

```sh
go build ./cmd/thistle-mail && ./thistle-mail
```

For the phone apps, installers and tests, see [Building](wiki/Building.md).

## Licence

[MPL 2.0](LICENSE), like Thistle. Files marked MIT may also be used under MIT. The provider names belong to their owners, and none of them made or endorses this. Made by [Maddie/Matta (E_DX)](https://maddie.etworks.xyz/) for RBIndustries.
