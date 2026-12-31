# Settings

Everything on the Settings page, and what it's set to at first.

![The Settings page](https://raw.githubusercontent.com/Edx-X11/Thistle-Mail/main/docs/settings.png)

| Setting | At first | What it does |
|---|---|---|
| **Accounts, Change** | | Name, signature, colour, signing in again, and removing the account |
| **Theme** | Same as the device | E_DX Rose is the dark one, Rose Dawn the light one. A [mood](Moods) goes on top |
| **Text size** | Normal | Large, Larger or Largest |
| **Group replies together** | On | Shows a conversation as one line |
| **Show pictures from the web** | Off | On, every sender can see when you open their mail |
| **Take tracking codes off links** | On | Removes the parts of a link that only say who clicked |
| **Pictures always shown for...** | Nobody | The senders you allowed. **Forget them** starts over |
| **Time to undo** | 8 seconds | How long a message waits after you press Send |
| **Tell me about new mail** | On | Notices from your system |
| **Show who and what it's about** | On | Off, a notice only says there's new mail |
| **Clear saved messages** | | Removes the mail saved on this device. It stays with your provider |

**On this device** also says where the key to your mail is kept. [What that means](Privacy)

## Where the files are

| System | Folder |
|---|---|
| Windows | `%AppData%\Thistle Mail` |
| macOS | `~/Library/Application Support/Thistle Mail` |
| Linux and the BSDs | `~/.config/Thistle Mail` |

`thistle-mail --folder X` uses another one, and so does the variable `THISTLE_MAIL_FOLDER`. Copying the folder to another computer doesn't bring your mail along, because the key stays in the first one's keyring. Add your accounts there again instead: your mail comes back from your providers.
