# Scripts

Short files in [RBIScript](https://script.etworks.xyz/) that sort new mail, add your own buttons, or check what you're about to send. Open **Scripts**, add a ready-made one or write your own, and tick **On**.

They run while Thistle Mail is open. Mail that came while it was shut is looked at when you open it.

```rbis
// @name         Newsletters
// @description  Moves newsletters into their own folder.

mail.on(:new) { |m|
    if m.newsletter and m.from != "editor@example.com" {
        m.move("Newsletters")
    }
}
```

**Run on unread mail** tries a script on what's in the inbox now. What it prints, and anything that goes wrong, shows under the editor.

## When something happens

| | |
|---|---|
| `mail.on(:new) { \|m\| ... }` | For each new message in an inbox |
| `mail.on(:open) { \|m\| ... }` | When you open a message |
| `mail.on(:send) { \|d\| ... }` | Before a message goes |
| `mail.command("Name", key: "alt+t") { \|m\| ... }` | Adds a line to **More** on a message, with a key if you like |

## A message

| Read | |
|---|---|
| `m.from`, `m.name` | Who sent it: the address in small letters, and the name |
| `m.to` | A list of addresses |
| `m.subject`, `m.preview` | The subject, and the start of the text |
| `m.text()` | The whole text |
| `m.newsletter`, `m.list` | Whether it came from a list, and which |
| `m.known` | Whether you've written to them, or had mail from them before |
| `m.attached`, `m.size` | Whether files are attached, and the size in bytes |
| `m.unread`, `m.starred` | |
| `m.folder`, `m.account` | Where it is, and which address it came to |
| `m.age`, `m.hour` | How old it is, as in `m.age > 30.days`, and the hour it came |

| Do | |
|---|---|
| `m.move("Folder")` | Makes the folder if it isn't there |
| `m.archive()`, `m.trash()`, `m.junk()` | |
| `m.read()`, `m.mark_unread()`, `m.star()`, `m.unstar()` | |
| `m.reply("text")` | Opens a reply for you to send |
| `m.open()`, `m.notify("text")` | |

## A message about to go

`d.to`, `d.subject`, `d.text`, `d.files` and `d.reply` can be read, and `d.subject` can be changed. `d.stop("why")` asks you before it goes.

## Everything else

| | |
|---|---|
| `mail.write(to: "...", subject: "...", text: "...")` | Opens a new message |
| `mail.shown` | The messages in the list now |
| `mail.unread` | How many are unread |
| `mail.toast("...")`, `mail.notify("...", "...")` | Say something |
| `mood.use("Rainy Tower")` | Puts on a mood by name. `mood.hour` and `mood.night` tell the time |
| `store.set("key", value)`, `store.get("key", or)` | Kept for this script |

## What a script can't do

Send mail, delete anything for good, open files, use the network, or see your passwords. A script that runs for more than 30 seconds on one message is left behind.
