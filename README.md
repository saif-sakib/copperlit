# Copperlit

A lightweight daily planner and focus timer for study and coding practice.

## Use on a phone or in a browser

Open Copperlit while online and choose **Start without an account**. Your timer and study log are saved in your browser. Add a Home screen icon for quick access. [Open Copperlit](https://saif-sakib.github.io/copperlit/)

## Desktop App (Recommended)

The desktop app adds the daily plan, Codeforces tracking, a floating timer, and local backups. Builds target Windows x64 and ARM64, Linux x86-64, and Apple Silicon Macs. Use the installation guide to choose a download or build from source. [GitHub Releases](https://github.com/Saif-Sakib/copperlit/releases) · [Installation guide](guides/install.md)

## What you can track

- **Today** supports recurring study targets, solve-count goals, tracked problems, and checklist tasks. Enable a busy-day plan for a smaller target, or start a short focus block.
- **Timer** records stopwatch or countdown sessions for a study topic or problem. On desktop, the floating timer and supported system trays let you control it while working in another app.
- **Tracker** imports Codeforces attempts, preserves manual deadlines and notes during sync, and schedules unfinished problems at your daily pace. **Do By** is your planned solve date. Automatic scheduling starts tomorrow and puts **In Progress** problems first.
- **Dashboard** shows study time, activity streaks, topic breakdowns, recent sessions, and problem-solving trends.
- **Phone sync** supports an optional GitHub Gist for cross-device study data and a Wi-Fi remote for your desktop timer and daily plan. [Phone, sync, and backup guide](guides/phone-and-data.md)

## Development

The desktop app uses Go, Wails, SQLite, Preact, and TypeScript. GitHub Pages serves the mobile app from `docs/`. [Build, test, and release guide](guides/development.md)

## License

MIT License — see [LICENSE](LICENSE).
