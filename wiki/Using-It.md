# Using Thistle Mail

How everything on screen works, from reading to writing. New here? Start with [Getting started](Getting-Started).

## The window

On a computer there are three parts: mailboxes on the left, messages in the middle, and the one you're reading on the right. On a phone you see one at a time, with **Mail**, **Chat**, **Feeds** and **Scripts** along the bottom. The rest is behind the menu button at the top left.

**All inboxes** puts every account in one list. Pick an account's own folder to see only that one.

![The inbox with a message open](https://raw.githubusercontent.com/Edx-X11/Thistle-Mail/main/docs/reading.png)

## Reading

Replies are grouped into one conversation, with your own answers from Sent among them. If you'd rather see each message by itself, turn off **Settings, Group replies together**.

The search box asks your provider's server, so it finds old mail that isn't saved on your device. It knows things like `from:morag has:file`. [What you can type](Searching)

**Unread** hides what you've read.

**More** on a message lets you mark it unread, print it or save it as a file. Buttons that your [scripts](Scripts) add are in there too.

### Attachments

- **Pictures** show a preview. Press one to see it large, and use the arrow keys for the next.
- **A message attached to a message** opens in the app, with its own attachments.
- **`winmail.dat`**, which Outlook sometimes sends, is unpacked into the files that are in it.
- Anything else is saved to your Downloads.

### What the notes above a message mean

| Note | Why it's there | What to do |
|---|---|---|
| "Your provider couldn't confirm this really came from..." | The sender's domain asks for a check called DMARC, and this message failed it | Treat it as fake until you know better |
| "A link that says ... really goes to ..." | The words of a link show one address and it opens another | Don't press it |
| "Replies go to a different address" | The sender wants answers sent somewhere else | Check the address before you reply |
| "Pictures from the web are off" | Loading a picture can tell the sender when and roughly where you read it | **Show pictures** for this message, or **Always for this sender** |
| "Hidden trackers removed" | Tiny invisible pictures were there to report back | Nothing, they're gone |
| "This message is encrypted with OpenPGP" or S/MIME | Thistle Mail doesn't have your key and can't open these | Save it under **More** and open it in a program that does |
| "A newsletter or mailing list" | It says so itself | **Unsubscribe**, in one press when they allow it |
| A card that says **Invitation** | Someone asked you to an event | Answer it there. [More](Invitations) |
| "An invitation to chat" | Someone asked you into a [Patch](The-Patch) room | **Open the room**, if you know them |

No note doesn't prove that a message is safe. It only means none of these checks found anything.

## Sorting

Open a message, or pick several with **X**, then archive them, delete them or send them to Junk. **Undo** shows for a few seconds after each of these. Hold **Shift** to pick everything between two of them, or press **All**.

**Remind me later** under **More** takes a message out of the inbox until a time you choose, and then it comes back at the top. Messages that are waiting are under **Later** in the list of mailboxes. Your provider doesn't know about this, so on other devices the message stays in the inbox.

**New folder** is at the end of an account's folders.

**Delete** moves mail to your provider's **Bin**. Deleting it from Bin, Junk or Drafts is for good, and it asks you first.

### Rules

**Rules and scripts** in the menu sorts new mail for you. Press **New rule**, say what to look for and what should happen, and save it. To start from a message you already have, open it and choose **Make a rule for mail like this** under **More**.

![Making a rule](https://raw.githubusercontent.com/Edx-X11/Thistle-Mail/main/docs/rule.png)

Tick **Use it on what's in the inbox now, too** to tidy up what's already there. Each rule is a small script underneath, and you can turn it into [one of your own](Scripts) when you want more than the form offers.

Rules work while Thistle Mail is open. Mail that came while it was closed is sorted when you next open it.

### Blocking someone

Open a message from them and choose **Block this sender** under **More**. Their mail goes to Junk from then on, and you aren't told about it. You can block everyone at a domain too, except at the big free ones such as gmail.com. To let someone back in, go to **Rules and scripts, Blocked senders**.

This happens on your device, so on other devices their mail still shows until Thistle Mail has moved it.

### Clearing out by sender

Press the three dots above a list and choose **Clear out by sender**. You see who fills the folder, by number of messages, space, unread mail or how long they've been quiet. From there you can archive or delete everything from one sender, unsubscribe, or block them. Starred messages always stay.

![Who fills the inbox](https://raw.githubusercontent.com/Edx-X11/Thistle-Mail/main/docs/senders.png)

It counts the newest 10,000 messages in the folder.

### On a touch screen

Swipe a message to the right to archive it, or to the left to delete it. Choose something else for each direction under **Settings**.

### Whole folders

The three dots above the list hold what you can do with a whole folder: mark everything as read, save all of it as one file, bring in mail from a file, empty the bin or Junk, and rename or remove folders you made. Removing a folder moves its messages to the bin.

![What a folder's menu offers](https://raw.githubusercontent.com/Edx-X11/Thistle-Mail/main/docs/folder.png)

## Writing

![Writing a message](https://raw.githubusercontent.com/Edx-X11/Thistle-Mail/main/docs/compose.png)

- **Addresses** fill themselves in from your [contacts](Contacts), and a group's name puts in everyone. That list stays on your device.
- **Attach** files with the button, by dropping them on the window, or by pasting them. They can come to 25 MB in all. Your provider may allow less.
- **Bold**, *italic*, lists and **links** are at the bottom.
- **Undo** shows for 8 seconds after you press Send. Change that under **Settings, Time to undo**, from none to 30 seconds.
- **Drafts** are saved in your provider's Drafts folder, so you can finish them somewhere else.

Under **More** there's:

- **Seal with a password**, which locks the words and files. [How it works](Sealed-Messages)
- **Invite to a Patch room**, which gives them a button that opens the chat.
- **Ask people to something**, which adds a date they can say yes or no to. [Invitations](Invitations)
- **Saved texts**, for things you write often. Save what you've written, and put it in again next time.
- **Send later**, at a time you choose. Thistle Mail has to be open then, because no server of ours keeps it for you. If it's closed, the message goes when you next open it.
- **Remind me if nobody replies**, after as many days as you say. Thistle Mail looks for an answer first and only speaks up when there isn't one. What you're waiting for is under **Later**.
- **Save draft**.

Something that couldn't be sent waits in the **Outbox** with the reason beside it. If the connection drops at the very last moment, Thistle Mail doesn't try again by itself, because the message may already have gone. Look in Sent first.

## Several accounts

Each account has its own name, signature, colour and [mood](Moods). Change them under **Settings, Accounts, Change**. **From** in the writing window picks which one you send as.

**More addresses for one account?** If you have aliases, such as one from iCloud, a Gmail address with a plus, or your own domain, list them under **Other addresses you send from**. They show up in **From**, and a reply goes out from the address the message came to. Your provider has to know them too, or it will refuse them or change them back.

## Notices

Thistle Mail tells you about new mail while it's open. Android also checks in the background, about every 15 minutes at best, and iPhones do when iOS allows it. To keep names and subjects off a locked screen, turn off **Settings, Show who and what it's about**.

## Without a connection

Messages you've opened before can still be read, and on computers so can the newest 50 in each inbox. Change that under **Settings, Have the newest messages ready**. Anything you send waits in the Outbox until you're back online.
