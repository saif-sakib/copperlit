# Phone, sync, and backups

[Project overview](../README.md) · [Open Copperlit](https://saif-sakib.github.io/copperlit/)

## Use Copperlit without an account

The public web app is the same for every user. Open it once while online and choose **Start without an account**. The timer and study log work offline and are stored in that browser.

To add an icon, use **Add to Home Screen** in Copperlit for instructions, or use your browser’s install menu. If a Samsung Galaxy reports **Home screen layout is locked**, touch and hold a blank spot on your phone’s Home screen, tap **Settings**, turn off **Lock Home screen layout**, and retry. [Samsung Home screen guide](https://www.samsung.com/us/support/answer/ANS10001898/)

## Choose how to sync

| Option | What it does |
| --- | --- |
| Local browser storage | Runs the timer and saves study logs on this device. |
| LAN Live PC Remote | Controls the timer and shows the desktop’s daily plan while the PC is reachable. Supported changes can queue in an open phone tab during a connection drop. |
| GitHub Gist sync | Syncs problems, topics, sessions, and the daily study target between devices. Changes can sync while the desktop is off. |

### LAN or Tailscale remote

Enable **LAN Live PC Remote** in the desktop app under **Settings → Phone & Cloud Sync**, then scan its QR code. Use a trusted Wi-Fi network or Tailscale. The remote uses HTTP and is off by default. If your firewall blocks it, permit TCP port `18421` from your local network, or use the port you selected in Copperlit.

### Optional cloud sync

In the mobile **Sync** tab or desktop **Phone & Cloud Sync** dialog, connect a token from your own GitHub account with `gist` permission. You can use an existing secret Gist or have Copperlit create one. To pair your phone from the desktop, scan the cloud QR code and tap **Connect Cloud Sync**.

The pairing link contains your GitHub token. Anyone with the Gist URL can read the data in a secret Gist. Use the public Copperlit link when sharing the app. [GitHub guide to secret Gists](https://docs.github.com/en/get-started/writing-on-github/editing-and-sharing-content-with-gists/creating-gists)

## Back up your data

- **Desktop** — Use **Settings** to export or import a JSON backup. It includes problems, study data, and daily routines. **Import Problems CSV** and **Export Problems CSV** are available for the problem tracker.
- **Phone** — Open **Sync → Local Data Backup** to export or import a JSON file before clearing browser storage or moving to another browser.

The desktop stores its SQLite database under the active Copperlit data folder. **Open Data Folder** in Settings shows the exact location for your profile.

| System | Default database |
| --- | --- |
| Linux | `~/.local/share/copperlit/tracker.db` |
| Windows | `%APPDATA%\copperlit\tracker.db` |
| macOS | `~/Library/Application Support/copperlit/tracker.db` |

Older desktop profiles retain their existing location after an upgrade.
