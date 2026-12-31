# Contacts

People you write to turn up in **Contacts** by themselves, and their addresses fill in as you type. The list stays on this device, encrypted like your mail. It isn't sent to your provider or taken from it.

![The Contacts page](https://raw.githubusercontent.com/Edx-X11/Thistle-Mail/main/docs/contacts.png)

- **Add someone** by hand, with a phone number or a note.
- **Mail from them** finds everything they sent you.
- **Remove** takes someone out, and they stay out even if you write to them again. Add them by hand to bring them back.

## Groups

Press **New group**, give it a name, and put in addresses, one on each line. Type the group's name in an address line and everyone goes in. Everyone can see who else got the message, unless you use **Bcc**.

Scripts can use groups too: `m.groups.contains("Family")`. [How](Scripts)

## Bringing your address book

Most phones, Google Contacts, iCloud and Outlook can save contacts as a **vCard** (`.vcf`) file. Press **Bring in a vCard file** and pick it. Google's labels become groups. **Save as vCard** makes a file for any other program.
