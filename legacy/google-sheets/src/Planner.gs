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
 *
 * The order those days are handed out in is the "Plan order" setting: newest
 * contest, hardest first, easiest first, or random. In Progress problems always
 * go first.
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
  const order = cfg.planOrder;
  const seed = shuffleSeed_();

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
      rating: Number(row[C.RATING - 1]) || 0,
      key: String(row[C.KEY - 1])
    });
  });

  if (!queue.length) return 0;

  queue.sort(function (a, b) {
    if (a.doing !== b.doing) return a.doing ? -1 : 1;   // finish what you started
    if (order !== PLAN_ORDER.NEWEST) {
      const diff = planRank_(order, seed, a.rating, a.key) -
                   planRank_(order, seed, b.rating, b.key);
      if (diff) return diff;
    }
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

/**
 * Where a problem falls in the plan order, as a number in [0, 1): lower goes first.
 * The planner uses it to hand out days, and the table uses it to order problems
 * sharing a day, so the list always reads in the order the dates were given out.
 * Unrated problems have no difficulty to compare, so they go last.
 */
function planRank_(order, seed, rating, key) {
  if (order === PLAN_ORDER.RANDOM) return shuffleValue_(seed + '|' + key);
  if (order === PLAN_ORDER.HARD) return (9999 - rating) / 10000;
  return (rating || 9999) / 10000;                      // easy first; also the tie-break
}

/** The random order is derived from this seed, so it only changes when you ask. */
function shuffleSeed_() {
  return PropertiesService.getDocumentProperties().getProperty(PROP.SHUFFLE) || '';
}

/**
 * Same text, same number. A plain Math.random() would reshuffle the whole backlog
 * on every sync in "Replan everything pending" mode.
 */
function shuffleValue_(text) {
  let h = 0x811c9dc5;                                   // FNV-1a
  for (let i = 0; i < text.length; i++) {
    h = Math.imul(h ^ text.charCodeAt(i), 0x01000193);
  }
  h = Math.imul(h ^ (h >>> 15), 0x85ebca6b);            // spreads out keys that differ
  h = Math.imul(h ^ (h >>> 13), 0xc2b2ae35);            // only in the last character
  return ((h ^ (h >>> 16)) >>> 0) / 4294967296;
}

/** Menu actions: pick an order, save it to Settings, re-date the whole backlog. */
function planHardestFirst() { replanInOrder_(PLAN_ORDER.HARD); }
function planEasiestFirst() { replanInOrder_(PLAN_ORDER.EASY); }
function planNewestFirst()  { replanInOrder_(PLAN_ORDER.NEWEST); }
function planRandom() {
  PropertiesService.getDocumentProperties()
    .setProperty(PROP.SHUFFLE, Utilities.getUuid());
  replanInOrder_(PLAN_ORDER.RANDOM);
}

/** Menu action: re-date the entire backlog from tomorrow in the order on Settings. */
function replanAllDeadlines() { replanInOrder_(null); }

function replanInOrder_(order) {
  const sheet = dataSheet_();
  if (!sheet) { toast_('Run "Rebuild sheets" first.', 'No tracker sheet', 6); return; }

  const lock = LockService.getDocumentLock();
  if (!lock.tryLock(1000)) { toast_('A sync is already running.', 'Busy', 5); return; }
  try {
    if (order) setSetting_(S.PLAN_ORDER, order);
    clearSettingsCache_();
    const cfg = getSettings();

    const count = planDeadlines_(sheet, cfg, true);
    if (!count) { toast_('Nothing pending to schedule.', 'All clear', 5); return; }

    sortByPriority();
    refreshDashboard();
    const perDay = Math.max(1, Math.round(cfg.goalDay));
    toast_(count + ' problems replanned over the next ' + Math.ceil(count / perDay) +
           ' days at ' + perDay + '/day. Order: ' + cfg.planOrder + '.', 'Replanned', 8);
  } finally {
    lock.releaseLock();
  }
}
