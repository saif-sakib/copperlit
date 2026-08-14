/**
 * Timer.gs — server side of the timer sidebar (Stopwatch.html).
 */

function showStopwatch() {
  SpreadsheetApp.getUi().showSidebar(
    HtmlService.createHtmlOutputFromFile('Stopwatch').setTitle('⏱ Upsolve Timer'));
}

/** One round trip on open: the pickable rows plus any timer left running. */
function sw_boot() {
  return { list: sw_listWork(), state: sw_getState() };
}

/**
 * Everything worth timing: what you already started first, then what the plan
 * says is next. Rows you never touched are not hidden from you — an empty
 * dropdown would just be a dead end.
 */
function sw_listWork() {
  const sheet = dataSheet_();
  if (!sheet || sheet.getLastRow() < 2) return { active: [], upcoming: [] };

  const n = sheet.getLastRow() - 1;
  const rows = sheet.getRange(2, 1, n, N_COLS).getValues();
  const active = [], upcoming = [];

  rows.forEach(function (v, i) {
    if (!v[C.KEY - 1]) return;
    const status = v[C.STATUS - 1];
    if (status === STATUS.DOING) active.push(rowInfo_(v, i + 2));
    else if (status === STATUS.TODO) upcoming.push(rowInfo_(v, i + 2));
  });

  const byDue = function (a, b) { return (a.dueSort || 1e13) - (b.dueSort || 1e13); };
  active.sort(byDue);
  upcoming.sort(byDue);
  return { active: active, upcoming: upcoming.slice(0, 5) };
}

function sw_loadRow(row) {
  const sheet = dataSheet_();
  const v = sheet.getRange(row, 1, 1, N_COLS).getValues()[0];
  if (!v[C.KEY - 1]) return { error: 'That row is empty.' };
  return rowInfo_(v, row);
}

/** "Use the cell I have selected" — handy for a row that is not in the list. */
function sw_loadSelection() {
  const sheet = SpreadsheetApp.getActiveSpreadsheet().getActiveSheet();
  if (sheet.getName() !== SHEETS.DATA) {
    return { error: 'Open the "' + SHEETS.DATA + '" sheet and click a problem row.' };
  }
  const row = sheet.getActiveRange().getRow();
  if (row < 2) return { error: 'Click any problem row first.' };
  return sw_loadRow(row);
}

function rowInfo_(v, row) {
  const tz = Session.getScriptTimeZone();
  const due = v[C.DEADLINE - 1];
  const isDate = due instanceof Date;
  return {
    row: row,
    name: String(v[C.PROBLEM - 1] || 'Problem'),
    rating: v[C.RATING - 1] || '?',
    ratingColor: colorForRating_(v[C.RATING - 1]),
    status: v[C.STATUS - 1] || STATUS.TODO,
    minutes: Number(v[C.TIME - 1]) || 0,
    due: isDate ? Utilities.formatDate(due, tz, 'EEE, dd MMM') : '—',
    dueSort: isDate ? due.getTime() : null,
    overdue: isDate && startOfDay_(due) < startOfDay_(new Date()) &&
             v[C.STATUS - 1] !== STATUS.SOLVED,
    url: cfUrlFor_(String(v[C.KEY - 1]))
  };
}

/** Starting the clock marks the row as started. */
function sw_start(row) {
  const cell = dataSheet_().getRange(row, C.STATUS);
  const now = cell.getValue();
  if (!now || now === STATUS.TODO) cell.setValue(STATUS.DOING);
  return true;
}

/** Adds elapsed minutes to the row, optionally completing it. */
function sw_save(row, minutes, markSolved) {
  const sheet = dataSheet_();
  const timeCell = sheet.getRange(row, C.TIME);
  const total = (Number(timeCell.getValue()) || 0) + Math.max(0, Math.round(minutes));
  timeCell.setValue(total);

  if (markSolved) {
    sheet.getRange(row, C.STATUS).setValue(STATUS.SOLVED);
    const solvedCell = sheet.getRange(row, C.SOLVED);
    if (!solvedCell.getValue()) solvedCell.setValue(new Date());
    refreshDashboard();
  }
  sw_clearState();
  return { minutes: total, solved: !!markSolved };
}

// ---------------------------------------------------------------------------
// Running state, kept server-side so closing the panel does not lose your time
// ---------------------------------------------------------------------------

function sw_setState(state) {
  PropertiesService.getUserProperties()
    .setProperty('timerState', JSON.stringify(state || null));
  return true;
}

function sw_getState() {
  const raw = PropertiesService.getUserProperties().getProperty('timerState');
  if (!raw) return null;
  try { return JSON.parse(raw); } catch (e) { return null; }
}

function sw_clearState() {
  PropertiesService.getUserProperties().deleteProperty('timerState');
  return true;
}
