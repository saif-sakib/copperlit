# Sync, Web App & Backups

[Overview](../README.md) · [All Guides](README.md) · [Desktop Install](install.md) · [Android Setup](android.md) · [Open Web App](https://saif-sakib.github.io/copperlit/)

Copperlit is **offline-first**: all data lives locally on your computer or phone, and syncing is completely optional.

---

## 1. Choose Your Sync Option

| Option | Best For | How It Works |
| --- | --- | --- |
| **Google Drive Sync** *(Recommended)* | **Desktop + Native Android App** | Merges problems, study topics, sessions, and live timer state privately inside your own Google Drive `appDataFolder` (`copperlit-sync.json`). Zero Copperlit backend. See [Google Drive Sync Guide](google-drive-sync.md). |
| **GitHub Gist Sync** | **Desktop + Hosted Web PWA** | Syncs via a secret GitHub Gist using a personal GitHub token (`gist` scope). Open **Phone & Cloud** on Desktop and switch provider to **GitHub Gist**. |
| **Offline-Only (Local Storage)** | **Single-device use** | Keeps everything in local SQLite (Desktop/Android) or browser storage (Web PWA) with zero accounts. |

### Pairing the Web PWA via GitHub Gist

1. On Desktop, open **Phone & Cloud**, switch the provider to **GitHub Gist**, and paste a GitHub token with `gist` scope (Copperlit can create a secret Gist or reuse an existing one).
2. Scan the cloud QR code on your phone and tap **Connect Cloud Sync**.

> **Security note:** The pairing link embeds your GitHub token, and anyone with a secret Gist URL can read it. Share the public [Copperlit Web App](https://saif-sakib.github.io/copperlit/) link rather than your pairing link. [GitHub guide to secret Gists](https://docs.github.com/en/get-started/writing-on-github/editing-and-sharing-content-with-gists/creating-gists)

---

## 2. Use the Web App (No Account or Install Required)

Open [Copperlit Web App](https://saif-sakib.github.io/copperlit/) while online and choose **Start without an account**. Your timer and study logs work offline and stay saved in that browser.

- **Add to Home Screen:** Tap **Add to Home Screen** inside Copperlit or use your browser's install menu.
- **Samsung Galaxy tip:** If you see *Home screen layout is locked*, long-press a blank spot on the Home screen → **Settings** → turn off **Lock Home screen layout**, then retry. [Samsung Home screen guide](https://www.samsung.com/us/support/answer/ANS10001898/)

---

## 3. Back Up & Restore Your Data

All platforms support portable backups that work across devices:

- **Desktop:** Open **Settings** to export/import a full **JSON backup** (problems, study topics/sessions, routines) or **CSV** (problem queue).
- **Android:** Open **Settings → Timer Alerts & Backups** to export/import **JSON** or **CSV** files.
- **Web PWA:** Open **Sync → Local Data Backup** to export or import a JSON snapshot before clearing browser data.

---

## 4. Desktop SQLite Database Locations

Click **Open Data Folder** in Desktop **Settings** to open your exact profile directory:

| OS | Default Database Path |
| --- | --- |
| **Linux** | `~/.local/share/copperlit/tracker.db` |
| **Windows** | `%APPDATA%\copperlit\tracker.db` |
| **macOS** | `~/Library/Application Support/copperlit/tracker.db` |

Upgrading Copperlit preserves any existing database profile automatically.
