/**
 * Automation.gs — the daily trigger and the morning reminder email.
 */

function dailyRoutine() {
  syncNow();
  if (getSettings().digest) sendDigest();
}

function installAutomation() {
  removeAutomation();
  const cfg = getSettings();
  ScriptApp.newTrigger('dailyRoutine').timeBased()
    .atHour(cfg.digestHour).nearMinute(0).everyDays(1).create();
  toast_('Daily sync scheduled for around ' + cfg.digestHour + ':00.', 'Automation ON', 6);
}

function removeAutomation() {
  ScriptApp.getProjectTriggers().forEach(function (t) {
    if (t.getHandlerFunction() === 'dailyRoutine') ScriptApp.deleteTrigger(t);
  });
}

function sendDigest() {
  const cfg = getSettings();
  const sheet = dataSheet_();
  if (!sheet || sheet.getLastRow() < 2) return;

  const tz = Session.getScriptTimeZone();
  const rows = sheet.getRange(2, 1, sheet.getLastRow() - 1, N_COLS).getValues();
  const today = startOfDay_(new Date());

  const late = [], now = [], soon = [];
  rows.forEach(function (r) {
    const st = r[C.STATUS - 1];
    if (st === STATUS.SOLVED || st === STATUS.SKIPPED || !r[C.KEY - 1]) return;
    const due = r[C.DEADLINE - 1];
    if (!(due instanceof Date)) return;

    const offset = dayDiff_(today, due);
    const item = {
      name: r[C.PROBLEM - 1],
      rating: r[C.RATING - 1],
      color: colorForRating_(r[C.RATING - 1]),
      when: Utilities.formatDate(due, tz, 'EEE, dd MMM'),
      url: cfUrlFor_(String(r[C.KEY - 1]))
    };
    if (offset < 0) late.push(item);
    else if (offset === 0) now.push(item);
    else if (offset <= 3) soon.push(item);
  });

  if (!late.length && !now.length && !soon.length) {
    toast_('Nothing due — no email sent.', 'Reminder', 5);
    return;
  }

  const streak = computeStreaks_();
  const url = SpreadsheetApp.getActiveSpreadsheet().getUrl();
  const section = function (title, items, color) {
    if (!items.length) return '';
    return '<h3 style="color:' + color + ';margin:18px 0 6px;font-size:15px">' +
      title + ' (' + items.length + ')</h3><ul style="padding-left:18px;margin:0">' +
      items.map(function (i) {
        return '<li style="margin:5px 0"><a href="' + i.url +
          '" style="color:' + UI.ACCENT + ';text-decoration:none">' + i.name + '</a>' +
          ' <span style="color:' + i.color + ';font-weight:bold">' + (i.rating || '?') + '</span>' +
          ' <span style="color:#5F6368">· ' + i.when + '</span></li>';
      }).join('') + '</ul>';
  };

  const html =
    '<div style="font-family:Arial,sans-serif;max-width:560px">' +
    '<h2 style="color:' + UI.HEADER_BG + ';margin-bottom:2px">Your upsolve plan</h2>' +
    '<p style="color:#5F6368;margin-top:0">Streak: <b>' + streak.current + ' days</b>' +
    ' · pace ' + cfg.goalDay + '/day</p>' +
    section('Today', now, UI.SOON_FG) +
    section('Running late', late, UI.OVERDUE_FG) +
    section('Coming up', soon, '#5F6368') +
    '<p style="margin-top:22px"><a href="' + url + '" style="background:' + UI.ACCENT +
    ';color:#fff;padding:10px 16px;border-radius:4px;text-decoration:none">Open tracker</a></p></div>';

  MailApp.sendEmail({
    to: cfg.digestTo || Session.getEffectiveUser().getEmail(),
    subject: '⚔️ ' + (now.length + late.length) + ' problems on today\'s plan',
    htmlBody: html
  });
  toast_('Reminder sent.', 'Email', 5);
}
