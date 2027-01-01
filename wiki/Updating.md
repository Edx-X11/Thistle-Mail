# Updating

Thistle Mail asks GitHub once a day whether there's a newer version. If there is, it fetches it, checks it, and puts it in when you close the app. Press **Restart now** to have it at once. Your mail, accounts and settings stay.

| How you got it | What happens |
|---|---|
| Windows, with the installer | Updates itself |
| Mac, from the `.dmg` | Updates itself, once it's in Applications |
| Linux, the `.AppImage` | Updates itself |
| Linux and the BSDs, the `.tar.gz` with `install.sh` | Updates itself, if your account may write where it's installed |
| Android | Fetches it, then you press **Install**. Android asks the first time. It waits for Wi-Fi |
| `.deb`, `.rpm`, Arch, Alpine | Tells you. These belong to your system's package manager |
| Windows `.zip`, iPhone, Legacy, or built yourself | Tells you, or does nothing for a build of your own |

In a terminal: `thistle-mail update`

**To turn it off:** Settings, About, **Update by itself**. **Look now** still works.

## Is it safe?

- It only takes downloads from this project's GitHub releases, over an encrypted connection.
- Each one has to match the checksum published with that release, or it's thrown away.
- It never goes back to an older version.
- On Linux, the BSDs and Mac, the new version has to start on your computer before it replaces the old one.
- Android only takes an update signed with the same key as the app you have.

The checksums are on GitHub too. So this protects you from a broken or swapped download, but not from someone who has taken over the GitHub account.

## It didn't work

It tells you a version is out instead of trying the same one again. Get it from the [releases page](https://github.com/Edx-X11/Thistle-Mail/releases/latest) and install it over the old one.
