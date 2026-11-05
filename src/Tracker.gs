/**
 * Tracker.gs — builds, migrates, formats and sorts the problem table.
 */

function setupOrRepair() {
  const ss = SpreadsheetApp.getActiveSpreadsheet();
  clearSettingsCache_();
  buildSettingsSheet_(ss);

  let data = ss.getSheetByName(SHEETS.DATA);
  let migrated = false;
  if (!data) {
    data = ss.insertSheet(SHEETS.DATA);
    writeHeaders_(data);
  } else if (isLegacyLayout_(data)) {
    try {
      migrateLegacySheet_(data);
      migrated = true;
    } catch (e) {
      safeAlert_('Migration stopped — nothing was changed', e.message);
      return;
    }
  } else {
    writeHeaders_(data);
  }

  applyTableFormatting_(data);
  buildDashboard_(ss);

  // Only a migration justifies re-dating everything: legacy rows carry
  // contest+7 dates that are all long past. On an already-working sheet a
  // rebuild is cosmetic, so an existing plan is left exactly as it is and only
  // undated rows get a day.
  const planned = planDeadlines_(data, getSettings(), migrated);
  sortByPriority();
  refreshDashboard();
  orderSheets_(ss);

  toast_('Sheets rebuilt' + (planned ? ' · ' + planned + ' problems scheduled' : '') +
         '. Check the Settings sheet.', 'Ready', 7);
}

function isLegacyLayout_(sheet) {
  const width = Math.min(15, sheet.getMaxColumns());
  const head = sheet.getRange(1, 1, 1, width).getValues()[0];
  return head[0] === 'Problem Name' || head[13] === 'CID' || head[10] === 'Summary Stats';
}

/**
 * Old layout: A..I data, K/L summary block, N/O = CID/IDX. Status, notes,
 * times and dates are carried across; missing metadata is refilled by the
 * next sync and the deadlines are re-planned.
 */
function migrateLegacySheet_(sheet) {
  const last = sheet.getLastRow();
  const rows = [];

  if (last > 1) {
    const vals = sheet.getRange(2, 1, last - 1, 15).getValues();
    const forms = sheet.getRange(2, 1, last - 1, 15).getFormulas();
    for (let i = 0; i < vals.length; i++) {
      const cid = vals[i][13], idx = vals[i][14];
      if (!cid || !idx) continue;                        // summary / legend rows
      const r = new Array(N_COLS).fill('');
      r[C.PROBLEM - 1] = forms[i][0] || vals[i][0];
      r[C.RATING - 1]  = vals[i][1];
      r[C.CONTEST - 1] = forms[i][2] || vals[i][2];
      r[C.INDEX - 1]   = String(idx).toUpperCase();
      r[C.CDATE - 1]   = vals[i][3];
      r[C.STATUS - 1]  = vals[i][5] || STATUS.TODO;
      r[C.SOLVED - 1]  = vals[i][6];
      r[C.TIME - 1]    = vals[i][7];
      r[C.SOURCE - 1]  = 'Codeforces';
      r[C.NOTES - 1]   = vals[i][8];
      r[C.KEY - 1]     = cid + '#' + String(idx).toUpperCase();
      rows.push(r);
    }
  }

  // Never wipe a sheet we failed to read. If it has rows but none of them
  // carried a contest key, something is wrong — stop and leave it untouched.
  if (last > 1 && rows.length === 0) {
    throw new Error('The old sheet has ' + (last - 1) + ' rows but no contest ids in ' +
      'columns N/O, so nothing could be carried over. Your sheet was left exactly as ' +
      'it is. Rename it and run this again to start fresh.');
  }

  // A dated copy, kept as a safety net before anything is cleared.
  const ss = SpreadsheetApp.getActiveSpreadsheet();
  if (rows.length) {
    const stamp = Utilities.formatDate(new Date(), Session.getScriptTimeZone(), 'yyyy-MM-dd HHmm');
    sheet.copyTo(ss).setName('Backup ' + stamp);
  }

  const filter = sheet.getFilter();
  if (filter) filter.remove();
  sheet.getBandings().forEach(function (b) { b.remove(); });
  sheet.clearConditionalFormatRules();
  sheet.showColumns(1, sheet.getMaxColumns());
  sheet.getRange(1, 1, sheet.getMaxRows(), sheet.getMaxColumns())
       .clearDataValidations().clearNote();
  sheet.clear();

  writeHeaders_(sheet);
  if (rows.length) sheet.getRange(2, 1, rows.length, N_COLS).setValues(rows);
  toast_('Migrated ' + rows.length + ' rows. A dated backup sheet was kept.',
         'Migration', 8);
}

function writeHeaders_(sheet) {
  sheet.getRange(1, 1, 1, N_COLS).setValues([HEADERS]);
}

/** Tracker first — it is what you open the file to look at. */
function orderSheets_(ss) {
  [SHEETS.DATA, SHEETS.DASH, SHEETS.SET].forEach(function (name, i) {
    const sh = ss.getSheetByName(name);
    if (sh) { ss.setActiveSheet(sh); ss.moveActiveSheet(i + 1); }
  });
  ss.setActiveSheet(ss.getSheetByName(SHEETS.DATA));
}

function readKeys_(sheet) {
  const last = sheet.getLastRow();
  const set = {};
  if (last < 2) return set;
  sheet.getRange(2, C.KEY, last - 1, 1).getValues().forEach(function (r) {
    if (r[0]) set[String(r[0]).trim()] = true;
  });
  return set;
}

/** The data sheet holds nothing but the table, so getLastRow is trustworthy. */
function appendRows_(sheet, rows) {
  if (!rows.length) return;
  sheet.getRange(sheet.getLastRow() + 1, 1, rows.length, N_COLS).setValues(rows);
}

// ---------------------------------------------------------------------------
// Formatting
// ---------------------------------------------------------------------------
function applyTableFormatting_(sheet) {
  const last = Math.max(sheet.getLastRow(), 2);
  const n = last - 1;

  writeHeaders_(sheet);
  // Wrapped, not clipped: a cut-off header reads as broken.
  sheet.getRange(1, 1, 1, N_COLS)
    .setFontWeight('bold').setFontColor(UI.HEADER_FG).setBackground(UI.HEADER_BG)
    .setFontSize(10).setHorizontalAlignment('center').setVerticalAlignment('middle')
    .setWrapStrategy(SpreadsheetApp.WrapStrategy.WRAP);
  sheet.setFrozenRows(1);
  sheet.setFrozenColumns(1);
  sheet.setRowHeight(1, 38);

  // Each header cell also carries a filter dropdown arrow (~22px), so a column
  // sized to its text alone still wraps. These allow for it.
  const widths = [280, 85, 200, 62, 100, 100, 105, 120, 75, 85, 150, 190, 90, 50];
  widths.forEach(function (w, i) { sheet.setColumnWidth(i + 1, w); });
  sheet.hideColumns(C.KEY, 2);

  const body = sheet.getRange(2, 1, n, N_COLS);
  body.setVerticalAlignment('middle').setFontFamily('Arial').setFontSize(10)
      .setHorizontalAlignment('center').setFontColor(UI.TODO_FG)
      // CLIP, so a long name never bleeds across its neighbours.
      .setWrapStrategy(SpreadsheetApp.WrapStrategy.CLIP);
  sheet.setRowHeights(2, n, 24);                       // room to breathe

  sheet.getRange(2, C.PROBLEM, n, 1).setHorizontalAlignment('left').setFontWeight('bold');
  sheet.getRange(2, C.RATING, n, 1).setFontWeight('bold');
  sheet.getRange(2, C.CONTEST, n, 1).setHorizontalAlignment('left')
       .setFontColor('#5F6368').setFontSize(9);
  sheet.getRange(2, C.INDEX, n, 1).setFontColor('#5F6368');
  sheet.getRange(2, C.SOURCE, n, 1).setFontColor(UI.MUTED).setFontSize(9);
  sheet.getRange(2, C.TAGS, n, 2).setHorizontalAlignment('left').setFontSize(9)
       .setFontColor(UI.MUTED);
  sheet.getRange(2, C.CDATE, n, 2).setNumberFormat('ddd, dd mmm');
  sheet.getRange(2, C.SOLVED, n, 1).setNumberFormat('dd mmm, hh:mm').setFontColor(UI.MUTED);
  sheet.getRange(2, C.TIME, n, 1).setNumberFormat('0" m"');

  sheet.getRange(2, C.STATUS, n, 1).setDataValidation(
    SpreadsheetApp.newDataValidation()
      .requireValueInList(STATUS_LIST, true).setAllowInvalid(false).build());

  rebuildFilter_(sheet, last);
  applyBanding_(sheet, last);
  applyConditionalRules_(sheet, n);
}

/** Alternating white / near-white. Anything stronger fights the rating colours. */
function applyBanding_(sheet, last) {
  sheet.getBandings().forEach(function (b) { b.remove(); });
  const range = sheet.getRange(1, 1, last, C.NOTES);
  range.applyRowBanding(SpreadsheetApp.BandingTheme.LIGHT_GREY, true, false);
  const banding = range.getBandings()[0];
  if (banding) {
    banding.setHeaderRowColor(UI.HEADER_BG)
           .setFirstRowColor('#FFFFFF')
           .setSecondRowColor(UI.ROW_ALT);
  }
}

/** Recreating the filter drops its criteria, so the hide-solved state is reapplied. */
function rebuildFilter_(sheet, last) {
  const existing = sheet.getFilter();
  if (existing) existing.remove();
  const filter = sheet.getRange(1, 1, last, C.NOTES).createFilter();
  if (PropertiesService.getDocumentProperties().getProperty(PROP.HIDE_SOLVED) === 'yes') {
    filter.setColumnFilterCriteria(C.STATUS, SpreadsheetApp.newFilterCriteria()
      .setHiddenValues([STATUS.SOLVED, STATUS.SKIPPED]).build());
  }
}

/** Menu action: collapse the finished work out of the way, or bring it back. */
function toggleHideSolved() {
  const props = PropertiesService.getDocumentProperties();
  const hiding = props.getProperty(PROP.HIDE_SOLVED) !== 'yes';
  props.setProperty(PROP.HIDE_SOLVED, hiding ? 'yes' : 'no');

  const sheet = dataSheet_();
  rebuildFilter_(sheet, Math.max(sheet.getLastRow(), 2));
  toast_(hiding
    ? 'Solved and skipped rows hidden. Your stats and streaks still count them.'
    : 'Showing every row again.', hiding ? 'Cleaned up' : 'Showing all', 6);
}

/**
 * The colour budget, in priority order:
 *   problem name + rating  -> the Codeforces rating band (the signal you scan for)
 *   status cell            -> a chip, four states
 *   "Do By" cell           -> red if late, amber if near
 * Nothing else is coloured. Finished rows mute themselves out of the way rather
 * than shouting in green.
 */
function applyConditionalRules_(sheet, n) {
  sheet.clearConditionalFormatRules();
  const rules = [];
  const nameRange = [sheet.getRange(2, C.PROBLEM, n, 1)];
  const ratingRange = [sheet.getRange(2, C.RATING, n, 1)];
  const statusRange = [sheet.getRange(2, C.STATUS, n, 1)];
  const dueRange = [sheet.getRange(2, C.DEADLINE, n, 1)];

  const rule = function () { return SpreadsheetApp.newConditionalFormatRule(); };
  const unsolved = '$G2<>"Solved",$G2<>"Skipped"';

  // Earlier rules win on conflicting attributes, so "finished" beats the rating
  // colour on the name — done work should recede, not compete.
  rules.push(rule().whenFormulaSatisfied('=$G2="Solved"')
    .setFontColor(UI.MUTED).setStrikethrough(true).setBold(false)
    .setRanges(nameRange).build());
  rules.push(rule().whenFormulaSatisfied('=$G2="Skipped"')
    .setFontColor(UI.MUTED).setItalic(true).setBold(false)
    .setRanges(nameRange).build());

  // Rating band owns the name and the number.
  RATING_BANDS.forEach(function (b) {
    const test = '=AND($B2<>"",$B2>=' + b[0] + ',$B2<' + b[1] + ')';
    rules.push(rule().whenFormulaSatisfied(test)
      .setFontColor(b[2]).setBold(true).setRanges(nameRange).build());
    rules.push(rule().whenFormulaSatisfied(test)
      .setFontColor(b[2]).setBold(true).setRanges(ratingRange).build());
  });

  // Status chips. Todo gets no background so the row banding shows through —
  // an untouched problem is the default state and should not look like a chip.
  rules.push(chip_(STATUS.DOING, UI.DOING_BG, UI.DOING_FG, statusRange));
  rules.push(chip_(STATUS.SOLVED, UI.DONE_BG, UI.DONE_FG, statusRange));
  rules.push(chip_(STATUS.SKIPPED, UI.SKIP_BG, UI.SKIP_FG, statusRange));
  rules.push(rule().whenTextEqualTo(STATUS.TODO)
    .setFontColor(UI.TODO_FG).setRanges(statusRange).build());

  // "Do By": the only urgency signal on the row, so it has to carry.
  rules.push(rule().whenFormulaSatisfied('=AND(' + unsolved + ',$F2<>"",$F2<TODAY())')
    .setBackground(UI.OVERDUE_BG).setFontColor(UI.OVERDUE_FG).setBold(true)
    .setRanges(dueRange).build());
  rules.push(rule().whenFormulaSatisfied('=AND(' + unsolved + ',$F2<>"",$F2=TODAY())')
    .setBackground(UI.SOON_BG).setFontColor(UI.SOON_FG).setBold(true)
    .setRanges(dueRange).build());
  rules.push(rule().whenFormulaSatisfied('=AND(' + unsolved + ',$F2<>"",$F2<=TODAY()+3)')
    .setFontColor(UI.SOON_FG).setBold(true).setRanges(dueRange).build());
  rules.push(rule().whenFormulaSatisfied('=OR($G2="Solved",$G2="Skipped")')
    .setFontColor(UI.MUTED).setRanges(dueRange).build());

  sheet.setConditionalFormatRules(rules);
}

function chip_(text, bg, fg, ranges) {
  return SpreadsheetApp.newConditionalFormatRule()
    .whenTextEqualTo(text).setBackground(bg).setFontColor(fg).setBold(true)
    .setRanges(ranges).build();
}

// ---------------------------------------------------------------------------
// Sorting — always moves all 14 columns, so keys stay glued to their row
// ---------------------------------------------------------------------------
function sortRange_(specs, label) {
  const sheet = dataSheet_();
  const last = sheet.getLastRow();
  if (last < 3) return;
  sheet.getRange(2, 1, last - 1, N_COLS).sort(specs);
  // A sort moves rows under the filter, so "hide solved" is reapplied to the new order.
  if (PropertiesService.getDocumentProperties().getProperty(PROP.HIDE_SOLVED) === 'yes') {
    rebuildFilter_(sheet, last);
  }
  if (label) toast_(label, 'Sorted', 4);
}

function sortByPriority() {
  const sheet = dataSheet_();
  const last = sheet.getLastRow();
  if (last < 3) return;
  const n = last - 1;

  // Real priority: what you started > what is due soonest > dropped > done.
  // Problems sharing a day then follow the plan order; that is the fraction.
  const rows = sheet.getRange(2, 1, n, N_COLS).getValues();
  const order = getSettings().planOrder;
  const seed = shuffleSeed_();
  const prio = rows.map(function (r) {
    const rank = STATUS_RANK[r[C.STATUS - 1]];
    const base = (rank === undefined ? 1 : rank) * 1000000;
    const due = r[C.DEADLINE - 1];
    const d = due instanceof Date ? Math.floor(due.getTime() / 86400000) : 999999;
    return [base + d + planRank_(order, seed, Number(r[C.RATING - 1]) || 0, String(r[C.KEY - 1]))];
  });
  sheet.getRange(2, C.PRIO, n, 1).setValues(prio);
  sortRange_([{ column: C.PRIO, ascending: true }],
             'Top of the list is what to solve next.');
}

function sortByDeadline() {
  sortRange_([{ column: C.DEADLINE, ascending: true }, { column: C.RATING, ascending: true }],
             'Sorted by the day you plan to solve them.');
}
function sortByRating() {
  sortRange_([{ column: C.RATING, ascending: true }, { column: C.DEADLINE, ascending: true }],
             'Sorted easy → hard.');
}
function sortByRatingDesc() {
  sortRange_([{ column: C.RATING, ascending: false }, { column: C.DEADLINE, ascending: true }],
             'Sorted hard → easy.');
}
function sortByNewest() {
  sortRange_([{ column: C.CDATE, ascending: false }, { column: C.INDEX, ascending: true }],
             'Newest contest first.');
}
