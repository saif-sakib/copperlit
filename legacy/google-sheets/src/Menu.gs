/**
 * Menu.gs — the menu and the live-edit trigger. Nothing else belongs here.
 */

function onOpen() {
  const ui = SpreadsheetApp.getUi();
  ui.createMenu('🚀 CF Tracker')
    .addItem('🔄 Sync Now', 'syncNow')
    .addItem('⏱ Timer', 'showStopwatch')
    .addSeparator()
    .addSubMenu(ui.createMenu('📅 Plan deadlines')
      .addItem('Hard → easy (highest rating first)', 'planHardestFirst')
      .addItem('Easy → hard (lowest rating first)', 'planEasiestFirst')
      .addItem('Random (new shuffle each time)', 'planRandom')
      .addItem('Newest contest first', 'planNewestFirst')
      .addSeparator()
      .addItem('Replan in the order set on Settings', 'replanAllDeadlines'))
    .addItem('🧹 Hide / show solved rows', 'toggleHideSolved')
    .addSubMenu(ui.createMenu('Sort')
      .addItem('By priority (what to do next)', 'sortByPriority')
      .addItem('By the day I plan to solve it', 'sortByDeadline')
      .addItem('By rating (easy → hard)', 'sortByRating')
      .addItem('By rating (hard → easy)', 'sortByRatingDesc')
      .addItem('By newest contest', 'sortByNewest'))
    .addItem('📊 Refresh Dashboard', 'refreshDashboard')
    .addSeparator()
    .addSubMenu(ui.createMenu('Vjudge')
      .addItem('Connect account', 'showVjudgeLogin')
      .addItem('Disconnect account', 'vjudgeDisconnect'))
    .addSubMenu(ui.createMenu('Daily automation')
      .addItem('Turn ON', 'installAutomation')
      .addItem('Turn OFF', 'removeAutomation')
      .addItem('Send reminder email now', 'sendDigest'))
    .addSeparator()
    .addItem('🛠 Rebuild sheets & formatting', 'setupOrRepair')
    .addToUi();
}

/** Keeps the completion timestamp in step with the status you pick. */
function onEdit(e) {
  if (!e || !e.range) return;
  const sheet = e.range.getSheet();
  if (sheet.getName() !== SHEETS.DATA) return;
  if (e.range.getColumn() !== C.STATUS || e.range.getRow() < 2) return;

  const solvedCell = sheet.getRange(e.range.getRow(), C.SOLVED);
  const value = String(e.range.getValue() || '');

  if (value === STATUS.SOLVED) {
    if (!solvedCell.getValue()) {
      solvedCell.setValue(new Date()).setNumberFormat('yyyy-mm-dd hh:mm');
    }
  } else if (e.oldValue === STATUS.SOLVED) {
    // Only clears a date that went with a Solved status — never a manual one.
    solvedCell.clearContent();
  }
}
