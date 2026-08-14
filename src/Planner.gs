/**
 * Planner.gs — turns a pile of problems into a day-by-day plan.
 *
 * A deadline here is not "contest date + 7 days" (which, for a 2025 contest, is
 * always in the past and paints the whole sheet red). It is the day YOU plan to
 * solve that problem, handed out from tomorrow forwards at your daily pace:
 *
 *   daily goal = 2  ->  newest two problems: tomorrow
 *                       next two:            the day after
 *                       ...and so on
 *
 * Two modes, chosen on the Settings sheet:
 *   "Schedule only the new ones"  - existing dates are left alone; new problems
 *                                   fill the gaps in the days ahead.
 *   "Replan everything pending"   - the whole backlog, lagging problems included,
 *                                   is re-dated from tomorrow.
 */

/**
 * @param {Sheet} sheet      the problem table
 * @param {Object} cfg       settings
 * @param {boolean} replanAll  re-date every pending row, not just the undated ones
 * @return {number} how many rows were given a new day
 */
function planDeadlines_(sheet, cfg, replanAll) {
  const last = sheet.getLastRow();
  if (last < 2) return 0;
  const n = last - 1;

  const rows = sheet.getRange(2, 1, n, N_COLS).getValues();
  const perDay = Math.max(1, Math.round(cfg.goalDay));
  const today = startOfDay_(new Date());

  const used = {};        // day offset from today -> problems already parked there
  const queue = [];

  rows.forEach(function (row, i) {
    if (!row[C.KEY - 1]) return;
    const st = row[C.STATUS - 1];
    if (st !== STATUS.TODO && st !== STATUS.DOING) return;   // done / dropped: not my business

    const when = row[C.DEADLINE - 1];
    if (!replanAll && when instanceof Date) {
      const off = dayDiff_(today, when);
      if (off >= 1) used[off] = (used[off] || 0) + 1;        // that day is partly booked
      return;                                                // keep the date it already has
    }
    queue.push({
      row: i,
      doing: st === STATUS.DOING,
      contestMs: row[C.CDATE - 1] instanceof Date ? row[C.CDATE - 1].getTime() : 0,
      rating: Number(row[C.RATING - 1]) || 0
    });
  });

  if (!queue.length) return 0;

  queue.sort(function (a, b) {
    if (a.doing !== b.doing) return a.doing ? -1 : 1;   // finish what you started
    if (b.contestMs !== a.contestMs) return b.contestMs - a.contestMs;  // newest contest first
    return a.rating - b.rating;                         // then gentlest first
  });

  let offset = 1;                                       // tomorrow
  const deadlines = rows.map(function (r) { return [r[C.DEADLINE - 1]]; });
  queue.forEach(function (item) {
    while ((used[offset] || 0) >= perDay) offset++;
    used[offset] = (used[offset] || 0) + 1;
    deadlines[item.row][0] = addDays_(today, offset);
  });

  sheet.getRange(2, C.DEADLINE, n, 1).setValues(deadlines);
  return queue.length;
}

/** Menu action: re-date the entire backlog from tomorrow, whatever the setting says. */
function replanAllDeadlines() {
  clearSettingsCache_();
  const cfg = getSettings();
  const sheet = dataSheet_();
  if (!sheet) { toast_('Run "Rebuild sheets" first.', 'No tracker sheet', 6); return; }

  const count = planDeadlines_(sheet, cfg, true);
  if (!count) { toast_('Nothing pending to schedule.', 'All clear', 5); return; }

  sortByPriority();
  refreshDashboard();
  const days = Math.ceil(count / cfg.goalDay);
  toast_(count + ' problems replanned over the next ' + days + ' days at ' +
         cfg.goalDay + '/day.', 'Replanned', 8);
}
