# Codeforces Upsolve Tracker

A Google Sheets + Apps Script tracker for the problems you *almost* solve — Div. 2,
Div. 1 + Div. 2 and Educational rounds, positions C and D.

It pulls them from Codeforces, spreads them across the next few days at your own
pace, times you while you solve, and notices by itself when you finally get AC.

---

## Install

### The easy way (clasp) — one command per update

```bash
npm install -g @google/clasp
clasp login
cp .clasp.json.example .clasp.json     # paste your Script ID into it
clasp push
```

Get the Script ID from **Extensions → Apps Script → Project Settings**.

### By hand

In **Extensions → Apps Script**, create each file and paste it in. The `.gs` files
can go in any order — nothing depends on load order.

| Create as | From |
|---|---|
| Script files | `Config`, `Settings`, `Tracker`, `Planner`, `Codeforces`, `Vjudge`, `Sync`, `Dashboard`, `Timer`, `Automation`, `Menu` |
| HTML files | `Stopwatch`, `VjudgeLogin` |

HTML file names must match exactly — they are loaded by name.

### Then

Reload the spreadsheet and run **🚀 CF Tracker → 🛠 Rebuild sheets & formatting**,
grant the permissions, set your handle on the **Settings** sheet, and hit
**🔄 Sync Now**.

Old data is migrated automatically: statuses, notes, times and solve dates are kept,
and the whole backlog gets a fresh, workable plan.

---

## The three sheets

They open in this order, so the tracker is what you land on:

| Sheet | What it's for | Do you type here? |
|---|---|---|
| **Upsolve Tracker** | The problem table | **Yes** — status, notes, time |
| **Dashboard** | Stats, streaks, goal bars, charts, what to solve next | No — every cell is calculated |
| **Settings** | Handle, goals, pace, divisions and indices | **Yes** — the only place values are typed |

**The rule: type in Settings, read everywhere else.** A figure like *Problems per day*
shows up on both the Settings sheet and the Dashboard, but the Dashboard cell is a live
reference (`='Settings'!B7`) — change it in Settings and the Dashboard follows
immediately. The Dashboard is marked as a calculated page, so Sheets warns you before
you type over a formula.

---

## How the dates work

This is the part that matters, and it's deliberately *not* "contest date + 7 days" —
for a 2025 contest that is always in the past, which is why the old sheet was a wall
of red.

**"Do By" is the day you plan to solve that problem.** Problems are handed out from
tomorrow forwards at your daily pace, in your chosen plan order — newest contest first
by default:

```
Problems per day = 2

  Round 1042 C  →  tomorrow          Round 1041 C  →  in 2 days
  Round 1042 D  →  tomorrow          Round 1041 D  →  in 2 days
                                     ... and so on
```

Anything already **In Progress** jumps to the front — finish what you started.

Set the pace with **Problems per day** on the Settings sheet. It drives the plan,
the goal bar, and the "Backlog clears on" date.

### Choosing the order

**📅 Plan deadlines** in the menu re-dates the whole pending backlog in the order you
pick, then sorts the list to match. Your choice is saved to **Plan order** on the
Settings sheet, so later syncs keep using it.

| Menu item | Who gets the earliest dates |
|---|---|
| **Hard → easy** | The highest rating. Unrated problems go last. |
| **Easy → hard** | The lowest rating. Unrated problems go last. |
| **Random** | A new shuffle every time you click it. |
| **Newest contest first** | The newest contest, easiest problem first. |
| **Replan in the order set on Settings** | Whatever **Plan order** says, keeping the current shuffle. |

The random order only changes when you click **Random**, so a daily sync won't
reshuffle your plan. If you change **Plan order** by hand on the Settings sheet, run
**Replan in the order set on Settings** to apply it to the existing backlog.

### When new problems arrive (Settings)

| Mode | What happens |
|---|---|
| **Schedule only the new ones** *(default)* | Your existing dates stay put. New problems slot into the gaps in the days ahead. If you're six problems behind, those six stay behind. |
| **Replan everything pending** | The whole backlog — lagging problems included — is re-dated from tomorrow, so you get one clean plan. |

With *Schedule only the new ones*, new problems follow the plan order among themselves
but go after the days already booked. Anything in **📅 Plan deadlines** does a full
replan on demand, whatever this setting says. Use it whenever the backlog gets away
from you.

---

## Daily use

- **🔄 Sync Now** — the only button you need. Fetches new contests, marks anything you
  solved on Codeforces as Solved (with the real AC timestamp), refills missing ratings
  and contest names, re-plans, sorts, and refreshes the dashboard.
- **🧹 Hide / show solved rows** — collapses finished work out of the list. Nothing is
  deleted, so your streaks, hours and solve rate stay accurate. Press again to bring
  it back.

## The timer

**🚀 CF Tracker → ⏱ Timer** opens it in the sidebar.

- **Pick from a dropdown** of everything you have marked *In Progress*, with the next 5
  planned problems underneath. No need to keep the right cell selected.
  *Use selected cell* still works for anything not in the list.
- **Stopwatch mode** counts up from zero.
- **Countdown mode** starts from a limit you set (20/30/45/60 min presets, or type any
  number). At zero it beeps three times and keeps going as **overtime**, shown in red
  with a `+`. Either way, what gets saved is the real time you spent.
- **Start** marks the row *In Progress*. **Save** adds the minutes to whatever the row
  already has, so pausing and coming back tomorrow adds up instead of overwriting.
- **A running timer survives closing the panel** — it's stored server-side and picks up
  where you left off when you reopen.

## What the colours mean

Colour is spent sparingly, so the thing you actually scan for — difficulty — stays
readable. Rows are white; nothing is washed in colour.

| Where | Meaning |
|---|---|
| **Problem name + rating** | Codeforces rating band (grey → green → cyan → blue → purple → orange → red) |
| **Red "Do By"** | Past the day you planned it |
| **Amber "Do By"** | Today, or within the next 3 days |
| **Status chip** | Blue = started · Green = solved · Grey = skipped |
| **Struck out, grey name** | Solved or skipped — recedes instead of shouting |

## Settings worth knowing

- **Include contests containing** — `Div. 2, Div. 1 + Div. 2, Educational`. Div. 3 and
  Div. 4 are excluded, and the exclude list wins. Add `Global` if you want Global
  Rounds too.
- **Problem indices to track** — `C, C1, C2, D, D1, D2`.
- **Import my unsolved attempts (Codeforces)** — every problem you submitted to and
  never got AC on, above a minimum rating. Uses the official API.

## Automation

**Daily automation → Turn ON** installs a trigger that syncs each morning and, if
`Daily email reminder` is Yes, emails you today's list, what's running late, and your
current streak.

---

## Vjudge

**🚀 CF Tracker → Vjudge → Connect account** opens a small login dialog. It signs in,
verifies the credentials, and then each sync imports the problems you attempted on
Vjudge but never solved.

Two honest caveats:

- **Vjudge publishes no API.** This drives the same endpoints the website uses, so it
  can break without warning. When it does, the sync says so and carries on with
  Codeforces — it never fails the whole run.
- **Your password is stored in the script's private user properties**, not in a cell,
  so sharing the spreadsheet does not share your Vjudge account. Anyone who can open
  the Apps Script editor *as you* can still read it, so don't reuse a password you
  care about. **Disconnect account** deletes it.

Only Codeforces problems are imported — problems from other judges have no rating to
colour, chart or plan against.

If you'd rather not store a password at all, turn on **Import my unsolved attempts
(Codeforces)** instead. It covers the same need through the official API.

---

## Files

| File | Responsibility |
|---|---|
| `Config.gs` | Constants, colours, settings definitions, small shared helpers |
| `Settings.gs` | Reads and rebuilds the Settings sheet |
| `Tracker.gs` | Builds, migrates, formats and sorts the problem table |
| `Planner.gs` | Turns the backlog into a day-by-day plan |
| `Codeforces.gs` | The public CF API — retries, pagination, contest matching |
| `Vjudge.gs` | Vjudge login and submission history |
| `Sync.gs` | Orchestrates a sync |
| `Dashboard.gs` | The dashboard page, charts and streaks |
| `Timer.gs` | Server side of the stopwatch |
| `Automation.gs` | Daily trigger and reminder email |
| `Menu.gs` | The menu and the on-edit trigger |

## Your data

No menu action deletes or overwrites work you've done.

- **Sync** only ever adds rows, fills in blanks, or flips a status that Codeforces says
  is solved. It dedupes on a hidden key, so running it twice changes nothing.
- **Rebuild sheets & formatting** is cosmetic on an already-working sheet: it restyles,
  and gives a day only to problems that don't have one. Your existing plan is not moved.
  A full re-date happens only on the one-time migration from the old layout, or when you
  ask for it with **📅 Plan deadlines**.
- **Migration keeps a dated backup sheet** before it touches anything, and refuses to
  run at all if it can't read your old rows — it stops with a message rather than
  clearing a sheet it didn't understand.
- **Solved and skipped rows are never re-dated** by any planning action.
- **Saving time adds** to the minutes already on the row; it never replaces them.
- A sync holds a document lock, so two can't run over each other.

## What stays out of git

This code lives in a public repo, so nothing personal belongs in it.

| Value | Where it lives |
|---|---|
| Codeforces handle, reminder email | The **Settings** sheet |
| Vjudge password | The script's private user properties |
| Script ID | `.clasp.json`, which is gitignored |
| clasp login tokens | `~/.clasprc.json`, outside the repo |

Apps Script runs on Google's servers and can't read a local `.env` file, so the
Settings sheet does that job here. `.gitignore` still blocks `.env` files, in case one
is added for local tooling.

## Limits

- **No floating or always-on-top timer.** A browser tab cannot hold a window above other
  applications, and pop-out windows get suspended when the tab is minimised. If you want
  a timer that survives minimising, run something like
  [Pomodorolm](https://github.com/vjousse/pomodorolm) next to the sheet and type the
  minutes into the *Time* column — the tracker adds them up the same way.
- The timer panel is **desktop-only** — the Google Sheets mobile app doesn't render
  sidebars. The table and dashboard work fine on mobile; enter minutes by hand there.
- Problems you solved *during* the contest never enter the tracker — there's nothing
  to upsolve.
