# Searching

Type in the box above the list and press Enter. Thistle Mail asks your provider's server, so it finds old mail that isn't saved on your device. It looks in the mailbox you're in, and **Look in every folder** at the end of the list does the rest, all but Junk and the bin.

![What you can type](https://raw.githubusercontent.com/Edx-X11/Thistle-Mail/main/docs/tips.png)

The **?** in the box shows this list and fills in what you press.

| Type | To find |
|---|---|
| `subway ticket` | Mail with both words, anywhere |
| `"summer ticket"` | Exactly these words |
| `from:morag` | Who it came from. `to:` and `cc:` work too |
| `subject:invoice` | Only in the subject. For more than one word: `subject:"your invoice"` |
| `has:file` | With something attached |
| `is:unread` | Also `is:read`, `is:starred` and `is:answered` |
| `after:2026-05-01` | Sent that day or later. `before:2026` and `before:2026-05` work too |
| `newer:2w` | From the last two weeks. `older:30d` is the opposite. Use d, w, m (months) or y |
| `bigger:5mb` | Also `smaller:100kb` |
| `-newsletter` | Without this. The minus works before any of them, as in `-is:read` |

Put as many together as you like: `from:morag has:file newer:3m`.

You get the newest 200 matches. For `has:file` Thistle Mail looks through the newest 1,000 matches in each folder, because servers can't search for files themselves. Some servers only find whole words.

Microsoft's servers (Outlook, Hotmail, Microsoft 365) refuse any search with a letter such as é, ö or я in it. Thistle Mail lets them look for the other words, then checks the newest 500 messages in each folder itself: names, subject and the start of the text. It says so when there was more to look through. A date or a sender helps it reach further back, as in `föhr from:morag before:2025`.
