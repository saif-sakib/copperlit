/**
 * Sync.gs — one button. Fetch new problems, notice what you solved, fill in
 * missing metadata, re-plan the days, refresh the dashboard.
 */

function syncNow() {
  const ss = SpreadsheetApp.getActiveSpreadsheet();
  clearSettingsCache_();
  const cfg = getSettings();

  if (!cfg.handle) {
    toast_('Set your Codeforces handle on the Settings sheet first.', 'Missing handle', 8);
    return;
  }

  let sheet = dataSheet_();
  if (!sheet || isLegacyLayout_(sheet)) {
    setupOrRepair();
    sheet = dataSheet_();
    // If the rebuild bailed out, the hidden key column is still empty — going on
    // would read no keys and append a duplicate of every problem.
    if (!sheet || isLegacyLayout_(sheet)) {
      toast_('Sync cancelled — the sheet still needs converting.', 'Stopped', 8);
      return;
    }
  }

  const lock = LockService.getDocumentLock();
  if (!lock.tryLock(1000)) { toast_('A sync is already running.', 'Busy', 5); return; }

  const report = [];
  try {
    toast_('Talking to Codeforces…', 'Sync', 4);

    const contests = cfGet_('/api/contest.list');
    const problemset = cfGet_('/api/problemset.problems');
    const subs = cfSubmissions_(cfg.handle);

    const contestById = {};
    contests.forEach(function (c) { contestById[c.id] = c; });

    const problemByKey = {};
    problemset.problems.forEach(function (p) {
      if (p.contestId && p.index) {
        problemByKey[p.contestId + '#' + String(p.index).toUpperCase()] = p;
      }
    });

    // Earliest AC per problem, plus everything ever submitted to.
    const acAt = {}, attempted = {};
    subs.forEach(function (s) {
      if (!s.problem || !s.problem.contestId || !s.problem.index) return;
      const k = s.problem.contestId + '#' + String(s.problem.index).toUpperCase();
      attempted[k] = true;
      if (s.verdict === 'OK' && (!acAt[k] || s.creationTimeSeconds < acAt[k])) {
        acAt[k] = s.creationTimeSeconds;
      }
    });

    const existing = readKeys_(sheet);

    const added = appendNewProblems_(sheet, cfg, contests, problemByKey, acAt, existing);
    if (added) report.push(added + ' new');

    if (cfg.importTried) {
      const tried = appendAttempted_(sheet, cfg, problemByKey, contestById, acAt, attempted, existing);
      if (tried) report.push(tried + ' unsolved attempts');
    }

    if (cfg.importVj) {
      try {
        const vj = appendVjudge_(sheet, problemByKey, contestById, acAt, existing);
        if (vj) report.push(vj + ' from Vjudge');
      } catch (e) {
        report.push('Vjudge skipped (' + e.message + ')');
      }
    }

    const fixed = refreshMetadata_(sheet, problemByKey, contestById);
    if (fixed) report.push(fixed + ' rows refreshed');

    if (cfg.autoSolve) {
      const solved = markSolvedFromCF_(sheet, acAt);
      if (solved) report.push(solved + ' auto-solved');
    }

    const planned = planDeadlines_(sheet, cfg, cfg.replanAll);
    if (planned) report.push(planned + ' scheduled');

    applyTableFormatting_(sheet);
    sortByPriority();
    refreshDashboard();

    const msg = report.length ? report.join(' · ') : 'Everything already up to date';
    PropertiesService.getDocumentProperties().setProperty(PROP.LAST_SYNC,
      Utilities.formatDate(new Date(), Session.getScriptTimeZone(), 'yyyy-MM-dd HH:mm') +
      '  —  ' + msg);
    stampDashboard_();
    toast_(msg, 'Sync complete', 8);
  } catch (err) {
    toast_(err.message, 'Sync failed', 12);
    safeAlert_('Sync failed', err.message);
  } finally {
    lock.releaseLock();
  }
}

// ---------------------------------------------------------------------------
// Row builders
// ---------------------------------------------------------------------------

/** Deadline is left blank on purpose — Planner.gs hands out the days. */
function buildRow_(opts) {
  const r = new Array(N_COLS).fill('');
  r[C.PROBLEM - 1] = link_(CF_BASE + '/contest/' + opts.cid + '/problem/' + opts.idx, opts.name);
  r[C.RATING - 1]  = opts.rating || '';
  r[C.CONTEST - 1] = link_(CF_BASE + '/contest/' + opts.cid, opts.contestName);
  r[C.INDEX - 1]   = opts.idx;
  r[C.CDATE - 1]   = opts.contestDate || '';
  r[C.STATUS - 1]  = STATUS.TODO;
  r[C.SOURCE - 1]  = opts.source;
  r[C.TAGS - 1]    = opts.tags || '';
  r[C.KEY - 1]     = opts.cid + '#' + opts.idx;
  return r;
}

function rowFromProblem_(key, problem, contestById, source) {
  const cid = key.split('#')[0];
  const c = contestById[cid];
  return buildRow_({
    cid: cid,
    idx: String(problem.index).toUpperCase(),
    name: problem.name,
    rating: problem.rating,
    contestName: c ? c.name : ('Contest ' + cid),
    contestDate: c ? new Date(c.startTimeSeconds * 1000) : '',
    source: source,
    tags: (problem.tags || []).join(', ')
  });
}

function appendNewProblems_(sheet, cfg, contests, problemByKey, acAt, existing) {
  const targets = contests.filter(function (c) {
    return c.phase === 'FINISHED' &&
           c.startTimeSeconds >= cfg.fromSeconds &&
           contestMatches_(c.name, cfg);
  }).sort(function (a, b) { return a.startTimeSeconds - b.startTimeSeconds; });

  const rows = [];
  targets.forEach(function (c) {
    const cDate = new Date(c.startTimeSeconds * 1000);
    cfg.indices.forEach(function (idx) {
      const key = c.id + '#' + idx;
      const p = problemByKey[key];
      if (!p || acAt[key] || existing[key]) return;   // missing, already solved, or tracked
      existing[key] = true;
      rows.push(buildRow_({
        cid: c.id, idx: idx, name: p.name, rating: p.rating,
        contestName: c.name, contestDate: cDate,
        source: 'Codeforces', tags: (p.tags || []).join(', ')
      }));
    });
  });

  appendRows_(sheet, rows);
  return rows.length;
}

/** Problems you submitted to on Codeforces and never got AC on. */
function appendAttempted_(sheet, cfg, problemByKey, contestById, acAt, attempted, existing) {
  const rows = [];
  Object.keys(attempted).forEach(function (key) {
    if (acAt[key] || existing[key]) return;
    const p = problemByKey[key];
    if (!p || !p.rating || p.rating < cfg.triedMin) return;
    existing[key] = true;
    rows.push(rowFromProblem_(key, p, contestById, 'Attempted'));
  });
  appendRows_(sheet, rows);
  return rows.length;
}

/** Same idea, read from your signed-in Vjudge account. */
function appendVjudge_(sheet, problemByKey, contestById, acAt, existing) {
  const attempts = vjudgeAttempts_();
  const rows = [];
  Object.keys(attempts.tried).forEach(function (key) {
    if (attempts.solved[key] || acAt[key] || existing[key]) return;
    const p = problemByKey[key];
    if (!p) return;
    existing[key] = true;
    rows.push(rowFromProblem_(key, p, contestById, 'Vjudge'));
  });
  appendRows_(sheet, rows);
  return rows.length;
}

// ---------------------------------------------------------------------------
// Keeping existing rows honest
// ---------------------------------------------------------------------------

/** Fills in rating / contest name / tags / contest date wherever they are missing. */
function refreshMetadata_(sheet, problemByKey, contestById) {
  const last = sheet.getLastRow();
  if (last < 2) return 0;
  const n = last - 1;

  const keys = sheet.getRange(2, C.KEY, n, 1).getValues();
  const ratings = sheet.getRange(2, C.RATING, n, 1).getValues();
  const tags = sheet.getRange(2, C.TAGS, n, 1).getValues();
  const cdates = sheet.getRange(2, C.CDATE, n, 1).getValues();

  // Formulas come back blank for plain-text cells, so merge with the values —
  // writing the raw formula array would blank out any non-formula contest cell.
  const contestF = sheet.getRange(2, C.CONTEST, n, 1).getFormulas();
  const contestV = sheet.getRange(2, C.CONTEST, n, 1).getValues();
  const contest = contestF.map(function (r, i) { return [r[0] || contestV[i][0]]; });

  let changed = 0;
  for (let i = 0; i < n; i++) {
    const key = String(keys[i][0] || '').trim();
    if (!key) continue;
    const p = problemByKey[key];
    if (!p) continue;
    const cid = key.split('#')[0];
    const c = contestById[cid];
    let touched = false;

    if (!ratings[i][0] && p.rating) { ratings[i][0] = p.rating; touched = true; }
    if (!tags[i][0] && p.tags && p.tags.length) { tags[i][0] = p.tags.join(', '); touched = true; }
    if (c && String(contest[i][0]).indexOf(c.name) === -1) {
      contest[i][0] = link_(CF_BASE + '/contest/' + cid, c.name); touched = true;
    }
    if (c && !cdates[i][0]) { cdates[i][0] = new Date(c.startTimeSeconds * 1000); touched = true; }
    if (touched) changed++;
  }

  if (changed) {
    sheet.getRange(2, C.RATING, n, 1).setValues(ratings);
    sheet.getRange(2, C.TAGS, n, 1).setValues(tags);
    sheet.getRange(2, C.CONTEST, n, 1).setValues(contest);
    sheet.getRange(2, C.CDATE, n, 1).setValues(cdates);
  }
  return changed;
}

/** Solve it on Codeforces, the sheet catches up — with the real AC timestamp. */
function markSolvedFromCF_(sheet, acAt) {
  const last = sheet.getLastRow();
  if (last < 2) return 0;
  const n = last - 1;

  const keys = sheet.getRange(2, C.KEY, n, 1).getValues();
  const statuses = sheet.getRange(2, C.STATUS, n, 1).getValues();
  const solvedOn = sheet.getRange(2, C.SOLVED, n, 1).getValues();

  let count = 0;
  for (let i = 0; i < n; i++) {
    const key = String(keys[i][0] || '').trim();
    if (!key || !acAt[key]) continue;
    if (statuses[i][0] === STATUS.SOLVED && solvedOn[i][0]) continue;
    statuses[i][0] = STATUS.SOLVED;
    solvedOn[i][0] = new Date(acAt[key] * 1000);
    count++;
  }
  if (count) {
    sheet.getRange(2, C.STATUS, n, 1).setValues(statuses);
    sheet.getRange(2, C.SOLVED, n, 1).setValues(solvedOn);
  }
  return count;
}
