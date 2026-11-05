/**
 * Settings.gs — the Settings sheet is the only place you configure anything.
 * Rebuilding it preserves whatever values are already there.
 */

let _settingsCache = null;

function getSettings() {
  if (_settingsCache) return _settingsCache;
  const ss = SpreadsheetApp.getActiveSpreadsheet();
  const sh = ss.getSheetByName(SHEETS.SET) || buildSettingsSheet_(ss);
  const map = readSettingValues_(sh);

  function val(label, dflt) {
    const v = map[label.toLowerCase()];
    return (v === '' || v === null || v === undefined) ? dflt : v;
  }
  function list(label, dflt) {
    return String(val(label, dflt)).split(',')
      .map(function (s) { return s.trim(); })
      .filter(function (s) { return s.length > 0; });
  }
  function bool(label, dflt) {
    return String(val(label, dflt)).trim().toLowerCase() === 'yes';
  }
  function num(label, dflt) {
    const n = Number(val(label, dflt));
    return isNaN(n) ? dflt : n;
  }

  const from = val(S.FROM, new Date(2025, 0, 1));
  const fromDate = (from instanceof Date) ? from : new Date(from);
  const order = String(val(S.PLAN_ORDER, PLAN_ORDER.NEWEST));

  _settingsCache = {
    handle:      String(val(S.HANDLE, '')).trim(),
    fromSeconds: Math.floor(fromDate.getTime() / 1000),
    indices:     list(S.INDICES, 'C, D').map(function (s) { return s.toUpperCase(); }),
    include:     list(S.INCLUDE, 'Div. 2'),
    exclude:     list(S.EXCLUDE, ''),
    goalDay:     Math.max(1, num(S.GOAL_DAY, 2)),
    goalWeek:    num(S.GOAL_WEEK, 10),
    replanAll:   String(val(S.PLAN_MODE, PLAN.NEW_ONLY)) === PLAN.REPLAN,
    planOrder:   PLAN_ORDERS.indexOf(order) !== -1 ? order : PLAN_ORDER.NEWEST,
    autoSolve:   bool(S.AUTO_SOLVE, 'Yes'),
    importTried: bool(S.IMPORT_TRIED, 'No'),
    triedMin:    num(S.TRIED_MIN, 1400),
    importVj:    bool(S.IMPORT_VJ, 'No'),
    digest:      bool(S.DIGEST, 'No'),
    digestTo:    String(val(S.DIGEST_TO, '')).trim(),
    digestHour:  Math.min(23, Math.max(0, num(S.DIGEST_HOUR, 8)))
  };
  return _settingsCache;
}

function clearSettingsCache_() { _settingsCache = null; }

/** Writes one value by its label, adding the row first on an older Settings sheet. */
function setSetting_(label, value) {
  const ss = SpreadsheetApp.getActiveSpreadsheet();
  let sh = ss.getSheetByName(SHEETS.SET) || buildSettingsSheet_(ss);
  if (!(label.toLowerCase() in readSettingValues_(sh))) sh = buildSettingsSheet_(ss);

  const labels = sh.getRange(2, 1, sh.getLastRow() - 1, 1).getValues();
  for (let i = 0; i < labels.length; i++) {
    if (String(labels[i][0]).trim().toLowerCase() === label.toLowerCase()) {
      sh.getRange(i + 2, 2).setValue(value);
      break;
    }
  }
  clearSettingsCache_();
}

function readSettingValues_(sheet) {
  const last = sheet.getLastRow();
  const map = {};
  if (last < 2) return map;
  sheet.getRange(2, 1, last - 1, 2).getValues().forEach(function (r) {
    if (r[0]) map[String(r[0]).trim().toLowerCase()] = r[1];
  });
  return map;
}

/** Rewrites the sheet from SETTINGS_DEF, keeping any value you already set. */
function buildSettingsSheet_(ss) {
  const sh = ss.getSheetByName(SHEETS.SET) || ss.insertSheet(SHEETS.SET);
  const previous = readSettingValues_(sh);

  sh.clear();
  // clear() leaves dropdowns behind. When a new setting moves the rows down, an
  // old Yes/No rule would reject the value now sitting under it.
  sh.getRange(1, 1, sh.getMaxRows(), sh.getMaxColumns()).clearDataValidations();
  sh.getRange(1, 1, 1, 3).setValues([['Setting', 'Value', 'What it does']])
    .setFontWeight('bold').setFontColor(UI.HEADER_FG).setBackground(UI.HEADER_BG);

  const rows = SETTINGS_DEF.map(function (def) {
    const kept = previous[def[0].toLowerCase()];
    const value = (kept === '' || kept === null || kept === undefined) ? def[1] : kept;
    return [def[0], value, def[2]];
  });
  sh.getRange(2, 1, rows.length, 3).setValues(rows);
  sh.getRange(2, 1, rows.length, 1).setFontWeight('bold');
  sh.getRange(2, 3, rows.length, 1).setFontColor('#5F6368').setFontSize(10);
  sh.getRange(2, 2, rows.length, 1).setBackground('#FFFDE7').setHorizontalAlignment('left');

  const rowOf = function (label) {
    for (let i = 0; i < SETTINGS_DEF.length; i++) if (SETTINGS_DEF[i][0] === label) return i + 2;
    return -1;
  };
  const dropdown = function (values) {
    return SpreadsheetApp.newDataValidation()
      .requireValueInList(values, true).setAllowInvalid(false).build();
  };
  [S.AUTO_SOLVE, S.IMPORT_TRIED, S.IMPORT_VJ, S.DIGEST].forEach(function (k) {
    sh.getRange(rowOf(k), 2).setDataValidation(dropdown(YES_NO));
  });
  sh.getRange(rowOf(S.PLAN_MODE), 2).setDataValidation(dropdown([PLAN.NEW_ONLY, PLAN.REPLAN]));
  sh.getRange(rowOf(S.PLAN_ORDER), 2).setDataValidation(dropdown(PLAN_ORDERS));
  sh.getRange(rowOf(S.FROM), 2).setNumberFormat('yyyy-mm-dd');

  sh.setColumnWidth(1, 270);
  sh.setColumnWidth(2, 230);
  sh.setColumnWidth(3, 470);
  sh.setFrozenRows(1);
  sh.getRange(1, 1, rows.length + 1, 3)
    .setBorder(true, true, true, true, true, true, UI.GRID, SpreadsheetApp.BorderStyle.SOLID);

  sh.getRange(rows.length + 3, 1)
    .setValue('Change anything above, then run 🚀 CF Tracker → Sync Now.')
    .setFontStyle('italic').setFontColor('#5F6368');

  sh.getRange(rows.length + 4, 1).setValue(vjudgeStatusLine_())
    .setFontStyle('italic').setFontColor('#5F6368');
  return sh;
}
