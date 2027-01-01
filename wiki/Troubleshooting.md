# When something goes wrong

## Signing in

| It says | Try this |
|---|---|
| **Sign-in refused** | Most providers want an app password here, and not your usual one. Copy it again without the spaces at the ends. [Which provider wants what](Signing-In) |
| **This server doesn't let mail apps sign in with a password** | Your provider only takes sign-ins on its own page. Pick it by name instead of "Your own server" |
| **... wants you to sign in again** | The provider ended the sign-in, perhaps because you changed your password. Press **Settings, Change, Sign in again** |
| **This account can't send yet** | Microsoft has switched off outgoing mail for apps on that mailbox. Press **Turn on sending** beside it. Anything waiting in the Outbox then goes by itself. [Why](Signing-In) |
| Google signs you out every 7 days | The client ID is still in testing. Press **Publish app** in Google's console, under Audience |
| **This build has no ... client ID** | Make one, free, or use an app password where there is one. [How](Signing-In#client-ids) |
| **Check the server's name, port and security** | Copy these from your provider's help pages. 993 and 465 go with TLS, 587 and 143 with STARTTLS |
| **Proton Mail Bridge isn't running** | Start Bridge on the same computer. Press **Start it** beside the account. If Bridge has moved to another port, Thistle Mail finds it. It needs a paid Proton plan |
| **... is busy and asked for a break** | Nothing to fix. Your provider limits how often apps may ask, and another app on the same account counts too. Thistle Mail waits as long as it was told and carries on by itself |
| **...has a different certificate** | You reinstalled Bridge. Remove the account and add it again |

**Turn on IMAP first.** Outlook.com, Zoho, GMX and WEB.DE keep it off until you switch it on in their settings.

## Mail

**A message didn't go.** It's in the **Outbox** with the reason beside it.

**"This may have been sent."** The connection dropped at the last moment. Look in Sent before you try again, or they may get it twice.

**New mail comes late.** Most servers tell Thistle Mail at once while it's open. A few don't, and get asked now and then. The round arrow above the list asks right away.

**A script did nothing.** Open it under **Rules and scripts**: what it printed and what went wrong is under the code. Scripts only run while the app is open.

**You were writing and the app closed.** Open it again. It kept your message and offers to go on with it. If you don't, it goes in Drafts.

**A message looks broken.** Pictures may be off: press **Show pictures**. Scripts and forms in mail are always taken out.

## The app

| What you see | Why, and what to do |
|---|---|
| **Windows protected your PC** | The app isn't signed with a paid certificate. Press **More info**, then **Run anyway** |
| **macOS won't open it** | The same reason. Go to **System Settings, Privacy & Security** and press **Open Anyway** |
| **Android asks about unknown apps** | Allow your browser to install apps. It's a setting for that one app |
| **Your phone's web viewer is too old** | Update **Android System WebView** in the Play Store |
| It opens in a browser on Linux | WebKitGTK 4.1 isn't installed. On Debian and Ubuntu: `sudo apt install libwebkit2gtk-4.1-0` |
| The AppImage won't start | Give it permission: `chmod +x thistle-mail-*.AppImage` |
| **Open Thistle Mail from its icon** | You opened an old address or a second browser. The page only works with the key it's given at each start |
| A mood has no sound at first | Browsers and phones only play sound after you've pressed something |

## Still stuck?

[Open an issue](https://github.com/Edx-X11/Thistle-Mail/issues) and say which system and version you have, which provider, and what it said. Leave out your address, passwords and anything from your mail. Found a security problem? [Tell me privately](https://github.com/Edx-X11/Thistle-Mail/security/advisories/new) instead.
