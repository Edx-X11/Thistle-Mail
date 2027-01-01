# Scripts

Short files in [RBIScript](https://script.etworks.xyz/) that sort new mail, add your own buttons, or check what you're about to send. Open **Rules and scripts**, add a ready-made one or write your own, and tick **On**.

You don't need code for the everyday cases: **New rule** on the same page has a form for them. [Rules](Using-It#rules)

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

![The script editor](https://raw.githubusercontent.com/Edx-X11/Thistle-Mail/main/docs/scripts.png)

**Run on unread mail** tries a script on what's in the inbox now. What it prints, and anything that goes wrong, shows under the editor.

## Ready-made ones

| Script | What it does |
|---|---|
| **Doorkeeper** | Mail from someone new waits in its own folder |
| **Forgot the file?** | Stops you when you mention an attachment that isn't there |
| **Mood of the hour** | One mood for work, another for the evening |
| **Newsletters** | Moves newsletters into their own folder |
| **People first** | Stars mail from the people you name |
| **Quick replies** | Buttons and keys for things you write all the time |
| **Receipts** | Files receipts and invoices as read |

They're yours once added, so change what you like.

## Your first script, step by step

1. Open **Rules and scripts** and press **New script**.
2. Change `"hello"` to a word that's in the subject of some mail you have.
3. Press **Run on unread mail**. Matching messages get a star.
4. Happy with it? Tick **On** and press **Save**.

If there's a mistake, the line it's on shows under the code while you type.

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
| `m.groups` | The groups from your contacts that the sender is in |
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
| `m.later(3.days)` | Out of the inbox until then, as with **Remind me later** |
| `m.remember()` | Puts the sender in your contacts |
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

## Recipes

Copy one, change the names and addresses, and try it on unread mail first.

**One folder for each project**

```rbis
// @name Projects
let rules = { "harborlight": "Harborlight", "invoice": "Money", "vrchat": "VRChat" }

mail.on(:new) { |m|
    for word in rules.keys() {
        if m.subject.lower().contains(word) {
            m.move(rules[word])
            break
        }
    }
}
```

**Big mail in its own place**

```rbis
// @name Big mail
mail.on(:new) { |m|
    if m.attached and m.size > 5000000 {
        m.move("Big files")
    }
}
```

**Family first, the rest this evening**

```rbis
// @name Family first
mail.on(:new) { |m|
    if m.groups.contains("Family") {
        m.star()
    } else if m.newsletter {
        m.later(8.hr)
    }
}
```

**Think before writing to everyone**

```rbis
// @name So many people
mail.on(:send) { |d|
    if d.to.len() > 10 {
        d.stop("This goes to {d.to.len()} people.")
    }
}
```

**Count what a sender sends**

```rbis
// @name Who writes most
mail.on(:new) { |m|
    let n = store.get(m.from, 0) + 1
    store.set(m.from, n)
    if n == 20 {
        mail.toast("{m.name} has written 20 times")
    }
}
```

## What a script can't do

Send mail, delete anything for good, open files, use the network, or see your passwords. A script that runs for more than 30 seconds on one message is left behind.
