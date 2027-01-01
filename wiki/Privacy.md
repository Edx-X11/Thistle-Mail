# Privacy

There's no Thistle Mail server, no account with us, no telemetry and no ads.

## What it connects to

| What | When |
|---|---|
| Your providers' mail servers | Always, over TLS. There's no option to go without |
| `login.microsoftonline.com` | For Outlook accounts, to sign in |
| `graph.microsoft.com` | For Outlook accounts where you pressed Turn on sending, to send |
| `oauth2.googleapis.com` | For Gmail accounts signed in on Google's page |
| `api.login.yahoo.com` | For Yahoo accounts signed in on Yahoo's page |
| DNS, and `autoconfig.` pages on your own domain | Once, when you add an address it doesn't know, to find its servers |
| Sites you follow in Feeds | When you open Feeds |
| A newsletter's own server | When you press Unsubscribe |
| Senders' picture servers | Only when you press Show pictures, or allow it for a sender or in Settings |
| WebTorrent trackers, public Nostr relays, STUN servers from Cloudflare and Google, and the people in the room | Only in Patch chat |
| Open-Meteo | Only for a mood that asks for the weather, or the chat's weather bot |
| `api.github.com` | Once a day, to ask for the newest version, unless you turn off **Update by itself** in Settings. And when you press Look now |
| `github.com` | To fetch a new version |
| Thistle's website | When you browse the mood gallery |

Feeds, unsubscribing and looking up settings can't reach your home network or your own computer.

## What's kept, and where

Everything is in one folder on your device, encrypted with AES-256-GCM. File names are scrambled.

| System | Where the key is |
|---|---|
| Windows | Tied to your Windows account (DPAPI) |
| macOS, iPhone | Keychain |
| Android | Locked by a key in the phone's Keystore |
| Linux, BSD | The desktop's keyring, through `secret-tool`. Without one, a file only you can read |

This protects a stolen or copied folder. It doesn't protect against programs running as you on an unlocked device.

Removing an account forgets its password and saved mail. Your mail stays with your provider.

## How a message is shown

Scripts, forms and frames are taken out. What's left is shown in a frame that can't run scripts, and that can't load anything you haven't allowed. The app's own page only answers to itself, with a key that's new each time it starts.

## Finding a problem

Please [report security problems privately](https://github.com/Edx-X11/Thistle-Mail/security/advisories/new).
