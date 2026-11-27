/**
 * Dashboard.gs — the read-only page you actually look at each morning.
 */

/**
 * Two aligned columns of stacked panels — left B:D, gutter E, right F:H.
 * Every number here is calculated; the Settings sheet is the only place you type.
 */
function buildDashboard_(ss) {
  const sh = ss.getSheetByName(SHEETS.DASH) || ss.insertSheet(SHEETS.DASH);
  const T = ref_(SHEETS.DATA);

  sh.getCharts().forEach(function (c) { sh.removeChart(c); });
  sh.clear();
  sh.clearConditionalFormatRules();
  sh.setHiddenGridlines(true);

  sh.getRange('B2:H2').merge().setValue('Upsolve Dashboard')
    .setFontSize(20).setFontWeight('bold').setFontColor(UI.HEADER_BG)
    .setVerticalAlignment('middle');
  sh.getRange('B3:H3').merge().setValue('Never synced yet')
    .setFontColor('#5F6368');
  sh.getRange('B4:H4').merge()
    .setValue('Everything on this page is calculated — type your settings on the Settings sheet.')
    .setFontColor(UI.MUTED).setFontStyle('italic').setFontSize(10);

  // === LEFT: where you stand (B6:C16) ======================================
  panel_(sh, 'B5:D5', 'Where you stand');
  const stats = [
    ['Pending',             '=COUNTIF(' + T + 'G2:G,"Todo")+COUNTIF(' + T + 'G2:G,"In Progress")'],
    ['In progress',         '=COUNTIF(' + T + 'G2:G,"In Progress")'],
    ['Behind schedule',     duePending_(T, '"<"&TODAY()')],
    ['Due within 3 days',   '=COUNTIFS(' + T + 'G2:G,"Todo",' + T + 'F2:F,">="&TODAY(),' + T + 'F2:F,"<="&TODAY()+3)' +
                            '+COUNTIFS(' + T + 'G2:G,"In Progress",' + T + 'F2:F,">="&TODAY(),' + T + 'F2:F,"<="&TODAY()+3)'],
    ['Solved (all time)',   '=COUNTIF(' + T + 'G2:G,"Solved")'],
    ['Solve rate',          '=IFERROR(COUNTIF(' + T + 'G2:G,"Solved")/COUNTA(' + T + 'G2:G),0)'],
    ['Current streak',      0],
    ['Best streak',         0],
    ['Hours invested',      '=IFERROR(ROUND(SUM(' + T + 'I2:I)/60,1),0)'],
    ['Avg minutes / solve', '=IFERROR(ROUND(AVERAGEIFS(' + T + 'I2:I,' + T + 'G2:G,"Solved",' + T + 'I2:I,">0"),0),0)'],
    ['Backlog clears on',   '=IF(C6=0,"—",TODAY()+ROUNDUP(C6/MAX(1,G9)))']
  ];
  sh.getRange(6, 2, stats.length, 2).setValues(stats);
  // Values span C:D so the block lines up with its B:D heading band.
  for (let i = 0; i < stats.length; i++) sh.getRange(6 + i, 3, 1, 2).merge();
  sh.getRange(6, 2, stats.length, 1).setFontWeight('bold').setFontSize(11);
  sh.getRange(6, 3, stats.length, 1).setFontSize(13).setFontWeight('bold')
    .setHorizontalAlignment('right').setFontColor(UI.HEADER_BG);
  sh.getRange(11, 3).setNumberFormat('0.0%');
  sh.getRange(12, 3, 2, 1).setNumberFormat('0" days"');
  sh.getRange(16, 3).setNumberFormat('ddd, dd mmm');
  boxed_(sh, sh.getRange(6, 2, stats.length, 3));

  // === LEFT: solve these next (B19:D25) ====================================
  panel_(sh, 'B18:D18', 'Solve these next');
  sh.getRange(19, 2, 1, 3).setValues([['Problem', 'Rating', 'Do By']])
    .setFontWeight('bold').setFontColor('#5F6368').setFontSize(10);
  sh.getRange(20, 2).setFormula(
    '=IFERROR(ARRAY_CONSTRAIN(SORT(FILTER({' + T + 'A2:A,' + T + 'B2:B,' + T + 'F2:F},' +
    '(' + T + 'G2:G="Todo")+(' + T + 'G2:G="In Progress")),3,TRUE),6,3),' +
    '"Nothing pending 🎉")');
  sh.getRange(20, 2, 6, 3).setWrapStrategy(SpreadsheetApp.WrapStrategy.CLIP);
  sh.getRange(20, 3, 6, 1).setHorizontalAlignment('right').setFontWeight('bold');
  sh.getRange(20, 4, 6, 1).setNumberFormat('ddd, dd mmm').setHorizontalAlignment('right');
  boxed_(sh, sh.getRange(19, 2, 7, 3));

  // === RIGHT: goals (F6:H10) ===============================================
  panel_(sh, 'F5:H5', 'Goals');
  const goals = [
    ['Solved today',     '=COUNTIFS(' + T + 'H2:H,">="&TODAY(),' + T + 'H2:H,"<"&TODAY()+1)'],
    ['Solved this week', '=COUNTIFS(' + T + 'H2:H,">="&TODAY()-WEEKDAY(TODAY(),2)+1)'],
    ['Solved last 30d',  '=COUNTIFS(' + T + 'H2:H,">="&TODAY()-30)'],
    ['Problems per day', '=' + settingRef_(S.GOAL_DAY)],
    ['Per week',         '=' + settingRef_(S.GOAL_WEEK)]
  ];
  sh.getRange(6, 6, goals.length, 2).setValues(goals);
  sh.getRange(6, 6, goals.length, 1).setFontWeight('bold').setFontSize(11);
  sh.getRange(6, 7, goals.length, 1).setFontWeight('bold').setHorizontalAlignment('right')
    .setFontColor(UI.HEADER_BG);
  sh.getRange(6, 8).setFormula('=SPARKLINE(G6,{"charttype","bar";"max",G9;"color1","' + UI.DONE_FG + '"})');
  sh.getRange(7, 8).setFormula('=SPARKLINE(G7,{"charttype","bar";"max",G10;"color1","' + UI.ACCENT + '"})');
  sh.getRange(9, 6, 2, 2).setFontColor(UI.MUTED).setFontSize(10);
  sh.getRange(9, 8, 2, 1).setValue('from Settings').setFontColor(UI.MUTED).setFontSize(9);
  boxed_(sh, sh.getRange(6, 6, goals.length, 3));

  // === RIGHT: progress by rating (F13:H21) =================================
  panel_(sh, 'F12:H12', 'Progress by rating');
  sh.getRange(13, 6, 1, 3).setValues([['Band', 'Pending', 'Solved']])
    .setFontWeight('bold').setFontColor('#5F6368').setFontSize(10);
  const bandRows = RATING_BANDS.map(function (b) {
    const within = T + 'B2:B,">=' + b[0] + '",' + T + 'B2:B,"<' + b[1] + '"';
    return [
      b[3],
      '=COUNTIFS(' + within + ',' + T + 'G2:G,"Todo")+COUNTIFS(' + within + ',' + T + 'G2:G,"In Progress")',
      '=COUNTIFS(' + within + ',' + T + 'G2:G,"Solved")'
    ];
  });
  sh.getRange(14, 6, bandRows.length, 3).setValues(bandRows);
  RATING_BANDS.forEach(function (b, i) {
    sh.getRange(14 + i, 6).setFontColor(b[2]).setFontWeight('bold');
  });
  sh.getRange(14, 7, bandRows.length, 2).setHorizontalAlignment('right');
  boxed_(sh, sh.getRange(13, 6, bandRows.length + 1, 3));

  // === RIGHT: colour key (F24:H29) =========================================
  panel_(sh, 'F23:H23', 'Colour key');
  const legend = [
    ['Problem name',  'coloured by Codeforces rating'],
    ['Red "Do By"',   'past the day you planned it'],
    ['Amber "Do By"', 'today, or within 3 days'],
    ['Blue status',   'started'],
    ['Green status',  'solved'],
    ['Struck out',    'solved or skipped']
  ];
  legend.forEach(function (row, i) {
    sh.getRange(24 + i, 6).setValue(row[0]);
    sh.getRange(24 + i, 7, 1, 2).merge().setValue(row[1])
      .setFontColor('#5F6368').setFontSize(10);
  });
  [UI.ACCENT, UI.OVERDUE_FG, UI.SOON_FG, UI.DOING_FG, UI.DONE_FG, UI.MUTED]
    .forEach(function (c, i) { sh.getRange(24 + i, 6).setFontColor(c).setFontWeight('bold'); });
  boxed_(sh, sh.getRange(24, 6, legend.length, 3));

  // === Hidden series behind the 14-day chart ===============================
  sh.getRange(1, 16, 1, 2).setValues([['Date', 'Solved']]);
  const helper = [];
  for (let d = 13; d >= 0; d--) {
    const r = 15 - d;
    helper.push([
      '=TODAY()-' + d,
      '=COUNTIFS(' + T + 'H2:H,">="&P' + r + ',' + T + 'H2:H,"<"&P' + r + '+1)'
    ]);
  }
  sh.getRange(2, 16, helper.length, 2).setValues(helper);
  sh.getRange(2, 16, helper.length, 1).setNumberFormat('dd MMM');
  sh.hideColumns(16, 2);

  insertCharts_(sh);

  // === Canvas ==============================================================
  sh.setColumnWidth(1, 26);
  [250, 95, 115, 26, 200, 95, 115].forEach(function (w, i) {   // B C D  E  F G H
    sh.setColumnWidth(i + 2, w);
  });
  sh.setRowHeight(2, 42);
  sh.getRange('A1:H60').setFontFamily('Arial').setVerticalAlignment('middle');
  protectDashboard_(sh);
  return sh;
}

/** Calculated page: nudge people back to Settings instead of typing over a formula. */
function protectDashboard_(sh) {
  sh.getProtections(SpreadsheetApp.ProtectionType.SHEET)
    .forEach(function (p) { p.remove(); });
  sh.protect()
    .setDescription('Calculated page — edit the Settings sheet instead')
    .setWarningOnly(true);
}

function duePending_(T, cmp) {
  return '=COUNTIFS(' + T + 'G2:G,"Todo",' + T + 'F2:F,' + cmp + ',' + T + 'F2:F,"<>")' +
         '+COUNTIFS(' + T + 'G2:G,"In Progress",' + T + 'F2:F,' + cmp + ',' + T + 'F2:F,"<>")';
}

function panel_(sh, a1, title) {
  sh.getRange(a1).merge().setValue(title)
    .setFontWeight('bold').setFontColor(UI.HEADER_FG).setBackground(UI.HEADER_BG)
    .setHorizontalAlignment('left').setVerticalAlignment('middle');
  sh.setRowHeight(sh.getRange(a1).getRow(), 26);
}

function boxed_(sh, range) {
  range.setBorder(true, true, true, true, true, true, UI.GRID, SpreadsheetApp.BorderStyle.SOLID);
}

/** Sized to the two column bands so nothing overhangs. */
function insertCharts_(sh) {
  sh.insertChart(sh.newChart()
    .setChartType(Charts.ChartType.COLUMN)
    .addRange(sh.getRange(13, 6, RATING_BANDS.length + 1, 3))
    .setPosition(31, 2, 0, 0)
    .setOption('title', 'Pending vs solved by rating')
    .setOption('legend', { position: 'top' })
    .setOption('colors', ['#F9AB00', UI.DONE_FG])
    .setOption('isStacked', true)
    .setOption('width', 455).setOption('height', 280)
    .build());

  sh.insertChart(sh.newChart()
    .setChartType(Charts.ChartType.COLUMN)
    .addRange(sh.getRange(1, 16, 15, 2))
    .setPosition(31, 6, 0, 0)
    .setOption('title', 'Solved per day (last 14 days)')
    .setOption('legend', { position: 'none' })
    .setOption('colors', [UI.ACCENT])
    .setOption('width', 405).setOption('height', 280)
    .build());
}

/** The goal figures are live references to Settings, so only the streaks need writing. */
function refreshDashboard() {
  const ss = SpreadsheetApp.getActiveSpreadsheet();
  const sh = ss.getSheetByName(SHEETS.DASH) || buildDashboard_(ss);

  const streak = computeStreaks_();
  sh.getRange(12, 3).setValue(streak.current);
  sh.getRange(13, 3).setValue(streak.best);
  stampDashboard_();
}

function stampDashboard_() {
  const sh = SpreadsheetApp.getActiveSpreadsheet().getSheetByName(SHEETS.DASH);
  if (!sh) return;
  const last = PropertiesService.getDocumentProperties().getProperty(PROP.LAST_SYNC);
  sh.getRange('B3').setValue(last
    ? 'Last sync: ' + last
    : 'Never synced — run 🚀 CF Tracker → Sync Now')
    .setWrapStrategy(SpreadsheetApp.WrapStrategy.CLIP);
}

/** Consecutive days with at least one solve. Today not being done yet is fine. */
function computeStreaks_() {
  const sheet = dataSheet_();
  if (!sheet || sheet.getLastRow() < 2) return { current: 0, best: 0 };

  const tz = Session.getScriptTimeZone();
  const days = {};
  sheet.getRange(2, C.SOLVED, sheet.getLastRow() - 1, 1).getValues().forEach(function (r) {
    if (r[0] instanceof Date) days[Utilities.formatDate(r[0], tz, 'yyyy-MM-dd')] = true;
  });

  const keys = Object.keys(days).sort();
  if (!keys.length) return { current: 0, best: 0 };

  const DAY = 86400000;
  const asUtc = function (s) {
    const p = s.split('-');
    return Date.UTC(+p[0], +p[1] - 1, +p[2]);
  };

  let best = 1, run = 1;
  for (let i = 1; i < keys.length; i++) {
    run = (asUtc(keys[i]) - asUtc(keys[i - 1]) === DAY) ? run + 1 : 1;
    if (run > best) best = run;
  }

  const todayStr = Utilities.formatDate(new Date(), tz, 'yyyy-MM-dd');
  let cursor = asUtc(todayStr);
  if (!days[todayStr]) cursor -= DAY;              // grace: today is not over yet
  let current = 0;
  // Step in UTC and read back in UTC — the keys are already local calendar days.
  while (days[Utilities.formatDate(new Date(cursor), 'UTC', 'yyyy-MM-dd')]) {
    current++;
    cursor -= DAY;
  }
  return { current: current, best: best };
}
