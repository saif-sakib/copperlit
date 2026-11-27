# Upsolve Tracker — Google Sheets + Apps Script Edition (Legacy)

> **Note:** The active native Desktop App and Offline-First Mobile PWA live in `desktop/` and `docs/`. This folder preserves the original Google Sheets + Apps Script edition for users who prefer a spreadsheet workflow.

## Setup (`clasp`)

1. Install & authenticate `clasp`:
   ```bash
   npm install -g @google/clasp
   clasp login
   ```
2. Inside `legacy/google-sheets/`, copy `.clasp.json.example` to `.clasp.json` and paste your Apps Script ID (`Extensions → Apps Script → Project Settings`):
   ```bash
   cd legacy/google-sheets
   cp .clasp.json.example .clasp.json
   clasp push
   ```
   *(Or paste the `.gs` and `.html` files from `src/` manually in the Apps Script editor.)*
3. Reload your Google Sheet, run **🚀 CF Tracker → 🛠 Rebuild sheets & formatting**, set your handle on **Settings**, and click **🔄 Sync Now**.
