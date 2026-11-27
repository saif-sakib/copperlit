/**
 * Config.gs — every constant lives here, plus the handful of helpers that the
 * other files share. Nothing in this file talks to Codeforces or the network.
 */

const SHEETS = { DATA: 'Upsolve Tracker', DASH: 'Dashboard', SET: 'Settings' };

/** Columns of the problem table. All 14 sit in one block so a sort can never
 *  separate a row from its hidden key. */
const C = {
  PROBLEM: 1, RATING: 2, CONTEST: 3, INDEX: 4, CDATE: 5, DEADLINE: 6,
  STATUS: 7, SOLVED: 8, TIME: 9, SOURCE: 10, TAGS: 11, NOTES: 12,
  KEY: 13, PRIO: 14
};
const N_COLS = 14;

/** Kept short on purpose — a clipped header looks broken. */
const HEADERS = [
  'Problem', 'Rating', 'Contest', 'Idx', 'Held On', 'Do By',
  'Status', 'Solved On', 'Time', 'Source', 'Tags', 'Notes',
  'Key', 'P'
];

const STATUS = { TODO: 'Todo', DOING: 'In Progress', SOLVED: 'Solved', SKIPPED: 'Skipped' };
const STATUS_LIST = [STATUS.DOING, STATUS.TODO, STATUS.SOLVED, STATUS.SKIPPED];

/** Sort weight per status: what deserves your attention first. */
const STATUS_RANK = { 'In Progress': 0, 'Todo': 1, 'Skipped': 2, 'Solved': 3 };

/** Official Codeforces rating colours: [min, maxExclusive, colour, label]. */
const RATING_BANDS = [
  [0,    1200,  '#808080', 'Under 1200'],
  [1200, 1400,  '#008000', '1200 – 1399'],
  [1400, 1600,  '#03A89E', '1400 – 1599'],
  [1600, 1900,  '#0000FF', '1600 – 1899'],
  [1900, 2100,  '#AA00AA', '1900 – 2099'],
  [2100, 2400,  '#FF8C00', '2100 – 2399'],
  [2400, 3000,  '#FF0000', '2400 – 2999'],
  [3000, 99999, '#000000', '3000 and up']
];

/**
 * Every colour means exactly one thing, and colour is spent sparingly:
 * the rating band owns the problem name and rating, and nothing else competes
 * with it. Status and "Do By" are tinted at the CELL level only — a wash across
 * the whole row makes rating-coloured text unreadable, which is the whole point
 * of having it.
 */
const UI = {
  HEADER_BG: '#1F3864', HEADER_FG: '#FFFFFF',
  ROW_ALT:    '#F8F9FA',                          // barely-there banding
  OVERDUE_BG: '#FAD2CF', OVERDUE_FG: '#A50E0E',   // red    = past its day
  SOON_BG:    '#FEEFC3', SOON_FG:    '#976500',   // amber  = due within 3 days
  DOING_BG:   '#D3E3FD', DOING_FG:   '#0B57D0',   // blue   = started
  DONE_BG:    '#D3E8D6', DONE_FG:    '#0D652D',   // green  = solved
  SKIP_BG:    '#E8EAED', SKIP_FG:    '#5F6368',   // grey   = deliberately dropped
  TODO_BG:    '#FFFFFF', TODO_FG:    '#3C4043',
  MUTED:      '#9AA0A6',                          // finished / secondary text
  PANEL_BG:   '#F8F9FA', GRID:       '#DADCE0',
  ACCENT:     '#1A73E8'
};

const CF_BASE = 'https://codeforces.com';

const PROP = {
  LAST_SYNC:   'lastSyncSummary',
  HIDE_SOLVED: 'hideSolved',
  VJ_USER:     'vjudgeUser',
  VJ_PASS:     'vjudgePass',
  SHUFFLE:     'shuffleSeed'
};

// --- Settings sheet definition ---------------------------------------------
const S = {
  HANDLE:       'Codeforces handle',
  FROM:         'Track contests from',
  INDICES:      'Problem indices to track',
  INCLUDE:      'Include contests containing',
  EXCLUDE:      'Exclude contests containing',
  GOAL_DAY:     'Problems per day (drives the plan)',
  GOAL_WEEK:    'Weekly solve goal',
  PLAN_MODE:    'When new problems arrive',
  PLAN_ORDER:   'Plan order',
  AUTO_SOLVE:   'Auto-mark solved from Codeforces',
  IMPORT_TRIED: 'Import my unsolved attempts (Codeforces)',
  TRIED_MIN:    'Unsolved attempts: min rating',
  IMPORT_VJ:    'Import my unsolved attempts (Vjudge)',
  DIGEST:       'Daily email reminder',
  DIGEST_TO:    'Reminder email address',
  DIGEST_HOUR:  'Reminder hour (0-23)'
};

const PLAN = { NEW_ONLY: 'Schedule only the new ones', REPLAN: 'Replan everything pending' };
const PLAN_ORDER = {
  NEWEST: 'Newest contest first',
  HARD:   'Hardest first (high → low rating)',
  EASY:   'Easiest first (low → high rating)',
  RANDOM: 'Random'
};
const PLAN_ORDERS = [PLAN_ORDER.NEWEST, PLAN_ORDER.HARD, PLAN_ORDER.EASY, PLAN_ORDER.RANDOM];
const YES_NO = ['Yes', 'No'];

const SETTINGS_DEF = [
  [S.HANDLE,       '',                                       'Everything syncs from this handle.'],
  [S.FROM,         new Date(2025, 0, 1),                     'Contests before this date are ignored.'],
  [S.INDICES,      'C, C1, C2, D, D1, D2',                   'Your upsolve zone. A/B are too easy, E+ too rare.'],
  [S.INCLUDE,      'Div. 2, Div. 1 + Div. 2, Educational',   'A contest is tracked if its name contains any of these.'],
  [S.EXCLUDE,      'Div. 3, Div. 4',                         'Checked first — beats the include list.'],
  [S.GOAL_DAY,     2,                                        'How many you plan to solve daily. Sets the pace of every "Do By" date.'],
  [S.GOAL_WEEK,    10,                                       'Used for the weekly goal bar on the Dashboard.'],
  [S.PLAN_MODE,    PLAN.NEW_ONLY,                            'Only the new ones get dates, or the whole backlog is re-dated from tomorrow.'],
  [S.PLAN_ORDER,   PLAN_ORDER.NEWEST,                        'The order "Do By" dates are handed out in. Use CF Tracker -> Plan deadlines to apply it to the backlog.'],
  [S.AUTO_SOLVE,   'Yes',                                    'Solve it on Codeforces -> the row flips to Solved on the next sync.'],
  [S.IMPORT_TRIED, 'No',                                     'Pull in problems you submitted to but never got AC on.'],
  [S.TRIED_MIN,    1400,                                     'Ignore unsolved attempts easier than this.'],
  [S.IMPORT_VJ,    'No',                                     'Needs CF Tracker -> Connect Vjudge account. Codeforces problems only.'],
  [S.DIGEST,       'No',                                     'Email you today\'s list every morning.'],
  [S.DIGEST_TO,    '',                                       'Blank = your own account address.'],
  [S.DIGEST_HOUR,  8,                                        'Local hour the daily automation runs.']
];

// --- Shared helpers ---------------------------------------------------------

function dataSheet_() {
  return SpreadsheetApp.getActiveSpreadsheet().getSheetByName(SHEETS.DATA);
}

/** Sheet reference usable inside a formula, e.g. "'Upsolve Tracker'!". */
function ref_(sheetName) {
  return "'" + sheetName + "'!";
}

/**
 * Points a formula straight at a Settings cell. The Settings sheet is the single
 * place any value is typed; everywhere else shows a live reference to it, so the
 * two can never drift apart.
 */
function settingRef_(label) {
  for (let i = 0; i < SETTINGS_DEF.length; i++) {
    if (SETTINGS_DEF[i][0] === label) return ref_(SHEETS.SET) + 'B' + (i + 2);
  }
  return ref_(SHEETS.SET) + 'B2';
}

function link_(url, text) {
  return '=HYPERLINK("' + url + '","' + String(text).replace(/"/g, '""') + '")';
}

function cfUrlFor_(key) {
  const p = String(key).split('#');
  return p.length === 2 ? CF_BASE + '/contest/' + p[0] + '/problem/' + p[1] : CF_BASE;
}

function colorForRating_(r) {
  const n = Number(r);
  if (!n) return '#5F6368';
  for (let i = 0; i < RATING_BANDS.length; i++) {
    if (n >= RATING_BANDS[i][0] && n < RATING_BANDS[i][1]) return RATING_BANDS[i][2];
  }
  return '#000000';
}

/** Local-calendar date maths — safe across daylight-saving shifts. */
function startOfDay_(d) { return new Date(d.getFullYear(), d.getMonth(), d.getDate()); }
function addDays_(d, n) { return new Date(d.getFullYear(), d.getMonth(), d.getDate() + n); }
function dayDiff_(from, to) {
  const a = Date.UTC(from.getFullYear(), from.getMonth(), from.getDate());
  const b = Date.UTC(to.getFullYear(), to.getMonth(), to.getDate());
  return Math.round((b - a) / 86400000);
}

/** getUi() throws under a time-driven trigger; the toast is enough there. */
function safeAlert_(title, message) {
  try {
    const ui = SpreadsheetApp.getUi();
    ui.alert(title, message, ui.ButtonSet.OK);
  } catch (noUi) { /* running headless */ }
}

function toast_(message, title, seconds) {
  SpreadsheetApp.getActiveSpreadsheet().toast(message, title || '', seconds || 5);
}
