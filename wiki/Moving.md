# Moving

## To another computer or phone

Your mail is with your providers, so it's there as soon as you sign in. The rest you take along yourself:

1. On the old device, open **Settings** and press **Take it with you**. Choose a password for the file.
2. Get the file to the new device.
3. There, open **Settings**, press **Bring it in**, and type the password.
4. Press **Add an account**. Your accounts from the old device are at the top, with their servers filled in. Sign in to each.

The file has your settings, contacts, groups, feeds, scripts, moods and the list of your accounts. It's locked with AES-256. It doesn't have the passwords of your accounts, your own pictures and sounds for moods, or your Patch chat account, which has a backup of its own.

It's also a good thing to keep somewhere safe.

## To another mail provider

1. Add both accounts.
2. Open a folder in the old one, press the three dots above the list, and **Save all of it as a file**.
3. Open the folder in the new account where it should go, press the three dots, and **Bring in mail from a file**.

Dates, stars, and what you've read come along. If it stops halfway, bring the same file in again: messages that are there already are left out.

## From another program

Thunderbird, Apple Mail and Google Takeout save mail as `.mbox` files, and Thistle Mail reads those and single `.eml` messages. Contacts come in as [vCard](Contacts), and feeds as [OPML](Feeds).

## Leaving

The same buttons work in the other direction, so nothing keeps you here. In a terminal, `thistle-mail export archive > archive.mbox` does it too.
