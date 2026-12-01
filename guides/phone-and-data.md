# Phone, sync, and backups

[Project overview](../README.md) · [Open Copperlit](https://saif-sakib.github.io/copperlit/)

## Use Copperlit without an account

The public web app is the same for every user. Open it once while online and choose **Start without an account**. The timer and study log work offline and are stored in that browser.

To add an icon, use **Add to Home Screen** in Copperlit for instructions, or use your browser’s install menu. If a Samsung Galaxy reports **Home screen layout is locked**, touch and hold a blank spot on your phone’s Home screen, tap **Settings**, turn off **Lock Home screen layout**, and retry. [Samsung Home screen guide](https://www.samsung.com/us/support/answer/ANS10001898/)

## Choose how to sync

| Option | What it does |
| --- | --- |
| Native Android App + Google Drive Sync (Recommended) | Offline-first Kotlin Android app paired with your private Google Drive App Data folder (`copperlit-sync.json`). Zero backend, automatic bi-directional merge with Desktop. See the [Google Drive Sync guide](google-drive-sync.md). |
| Local storage (offline-only) | Runs the focus timer and saves problems and study sessions locally in the Android app or mobile web browser without any account. |
| LAN Live PC Remote | Controls the timer and syncs problems, topics, and sessions over trusted Wi-Fi or Tailscale with the Desktop app (`TCP 18421`). Works in both the Android **Sync** tab and the mobile web PWA. |
| GitHub Gist sync (Web PWA + Desktop) | Syncs via a secret GitHub Gist when using the hosted mobile web PWA (`docs/`) alongside Desktop. |

### Native Android app & Google Drive sync

Build and install the native Android APK from `android/` with `make build-android-release` or `make install-android`, then follow the [Google Drive Sync guide](google-drive-sync.md) to sign in with your own Google account on Desktop and Android.

### LAN or Tailscale remote

Enable **LAN Live PC Remote** in the desktop app under **Settings → Phone & Cloud Sync**, then scan its QR code or enter the PC URL and 12-character pairing token in the Android **Sync** tab. Use a trusted Wi-Fi network or Tailscale. The remote uses HTTP and is off by default. If your firewall blocks it, permit TCP port `18421` from your local network, or use the port you selected in Copperlit.

### GitHub Gist cloud sync (Web PWA)

In the web PWA **Sync** tab or desktop **Phone & Cloud Sync** dialog (switching provider to **GitHub Gist**), connect a token from your own GitHub account with `gist` permission. You can use an existing secret Gist or have Copperlit create one. To pair your phone from the desktop, scan the cloud QR code and tap **Connect Cloud Sync**.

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
