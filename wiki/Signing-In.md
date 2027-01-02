# Signing in

| Provider | How you sign in |
| --- | --- |
| **Outlook, Hotmail, Microsoft 365** | On Microsoft's own page, with a short code |
| **Gmail** | On Google's own page, or with an app password |
| **Yahoo** | With an app password. On Yahoo's own page too, in builds Yahoo has approved |
| **iCloud** | With an app-specific password. Apple gives other mail apps no other way |
| **Zoho** | With your password, or an app password if you use two-factor sign-in |
| **AOL, Fastmail and most others** | With an app password |

An **app password** is a password made for one app. It leaves your real one alone, and you can take it back whenever you like. Thistle Mail shows the steps with a button for each page. Copy the password there and press **Paste** here. For Gmail and iCloud it notices if you've put in your usual password by mistake, and doesn't send it.

When you sign in on your provider's own page, Thistle Mail never sees your password. It gets a token, which you can take back in your account's settings with that provider.

**How does Proton Mail work?** Proton only lets other apps in through [Proton Mail Bridge](https://proton.me/mail/bridge), its own app for computers, which needs a paid Proton plan. Pick Proton in Thistle Mail and it looks for Bridge, starts it for you, and fills in where to connect. You copy one password from Bridge. On the free plan, and on phones, you get a shortcut to Proton's site. On Android it opens Proton's app if you have it.

**Why does Outlook sometimes ask twice?** On many new Outlook.com mailboxes, Microsoft lets other apps read mail but has switched off sending. There's no setting to change that. Thistle Mail adds the account anyway and offers **Turn on sending**. That's a second code on Microsoft's page, which lets it send through Microsoft Graph instead. Messages can then be about 3 MB at most, attachments included. At work or school, an administrator may have to agree.

**Why no Zoho button?** Zoho's incoming server takes that kind of sign-in, but its outgoing server doesn't, so you could read mail and never send any.

**Why no Google button on an iPhone?** iOS puts Thistle Mail to sleep while Safari is open, so Google's answer can't get back to it. An app password works.

## Client IDs

Microsoft and Google want to know which app is asking, so every app needs a **client ID**. If Thistle Mail asks you for one, this build doesn't have its own. You can make one yourself.

### Microsoft

It's free, but Microsoft wants an Azure account behind it.

1. Open [Microsoft Entra, App registrations](https://entra.microsoft.com/#view/Microsoft_AAD_RegisteredApps/ApplicationsListBlade) and sign in.
2. Press **New registration**. Name it `Thistle Mail`.
3. Under supported accounts, choose **any organisation and personal Microsoft accounts**.
4. Leave the redirect address empty and press **Register**.
5. Open **Authentication**, turn on **Allow public client flows**, and save.
6. On **Overview**, copy the **Application (client) ID** and paste it into Thistle Mail.

Then in Outlook.com, open **Settings, Mail, Forwarding and IMAP** and let devices and apps use IMAP. Work and school accounts can need an administrator's yes, and some organisations turn IMAP off.

### Google

It's free. If you only want your own Gmail, an app password is quicker.

1. Open the [Google Cloud console](https://console.cloud.google.com/auth/overview) and make a project called `Thistle Mail`.
2. Fill in the app's name and your address, and choose **External**.
3. Under **Data access**, add the scope `https://mail.google.com/`.
4. Under **Clients**, make a client of the type **Desktop app**. Copy its **client ID** and **client secret** into Thistle Mail.
5. Under **Audience**, press **Publish app**. If it stays in testing, Google signs you out every 7 days.

Until Google has checked the app, it shows a warning that the app isn't verified, and lets in 100 people at most.

### Yahoo

Yahoo only opens its mail to apps it has approved. Ask with [Yahoo's form](https://senders.yahooinc.com/developer/developer-access/). It ends in an agreement to sign, so it's for whoever publishes a build and not for one person's mail.

## For whoever publishes a build

On GitHub, open the repository's **Settings, Secrets and variables, Actions**. Every build has these from then on:

| Name | Where | What |
| --- | --- | --- |
| `MS_CLIENT_ID` | Variables | Microsoft's client ID |
| `GOOGLE_CLIENT_ID` | Variables | Google's client ID |
| `GOOGLE_CLIENT_SECRET` | Secrets | Google's client secret |
| `YAHOO_CLIENT_ID` | Variables | Yahoo's client ID |
| `YAHOO_CLIENT_SECRET` | Secrets | Yahoo's client secret |

The secrets end up inside the apps people download, where anyone can dig them out. Google expects that of desktop apps and doesn't treat theirs as a secret. Never reuse one that protects something else.
