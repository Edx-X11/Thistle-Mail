# Outlook, Hotmail and Microsoft 365

Microsoft no longer lets mail apps sign in with a password. Every app needs a **client ID**, a public number that tells Microsoft which app is asking. It isn't a secret.

If the app asks you for one, this build doesn't have its own. You can make one in a few minutes. It's free, but Microsoft wants an Azure account behind it.

1. Open [Microsoft Entra, App registrations](https://entra.microsoft.com/#view/Microsoft_AAD_RegisteredApps/ApplicationsListBlade) and sign in.
2. Press **New registration**. Name it `Thistle Mail`.
3. Under supported accounts, choose **any organisation and personal Microsoft accounts**.
4. Leave the redirect address empty and press **Register**.
5. Open **Authentication**, turn on **Allow public client flows**, and save.
6. On **Overview**, copy the **Application (client) ID** and paste it into Thistle Mail.

Then in Outlook.com, open **Settings, Mail, Forwarding and IMAP** and let devices and apps use IMAP.

Thistle Mail shows a short code to type on Microsoft's own page. It never sees your Microsoft password, only a token that you can take back at any time in your Microsoft account.

Work and school accounts can need an administrator's yes, and some organisations turn IMAP off.

## For whoever publishes a build

Set the repository variable `MS_CLIENT_ID` (Settings, Secrets and variables, Actions, Variables) to that ID, and every build has it from then on.
