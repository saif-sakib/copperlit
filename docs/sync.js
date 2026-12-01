// Pure Queue Sort + Cloud Sync Merge Logic (1-to-1 parity with Go backend)

const STATUS_RANK = { 'In Progress': 0, 'Todo': 1, 'Skipped': 2, 'Solved': 3 };

function shuffleValue(text) {
  const bytes = new TextEncoder().encode(String(text || ''));
  let h = 0x811c9dc5;
  for (let i = 0; i < bytes.length; i++) {
    h = (h ^ bytes[i]) >>> 0;
    h = Math.imul(h, 0x01000193) >>> 0;
  }
  h = (h ^ (h >>> 15)) >>> 0;
  h = Math.imul(h, 0x85ebca6b) >>> 0;
  h = (h ^ (h >>> 13)) >>> 0;
  h = Math.imul(h, 0xc2b2ae35) >>> 0;
  h = (h ^ (h >>> 16)) >>> 0;
  return h / 4294967296.0;
}

function planRank(order, seed, rating, key) {
  if (order === 'random') return shuffleValue(`${seed || ''}|${key}`);
  if (order === 'hard') return (9999 - (rating || 0)) / 10000.0;
  if (!rating || rating <= 0) return 0.9999;
  return rating / 10000.0;
}

function effectiveRating(r) {
  return (!r || r <= 0) ? 99999 : r;
}

function sortableDeadline(d) {
  return d ? String(d) : '9999-99-99';
}

function priorityScore(p, planOrder, seed) {
  const rank = (p.status in STATUS_RANK) ? STATUS_RANK[p.status] : 1;
  const base = rank * 1000000.0;
  let dayNum = 999999.0;
  if (p.deadline && /^\d{4}-\d{2}-\d{2}$/.test(p.deadline)) {
    const sec = Date.parse(p.deadline + 'T00:00:00Z') / 1000;
    if (!Number.isNaN(sec)) dayNum = Math.floor(sec / 86400);
  }
  return base + dayNum + planRank(planOrder, seed, p.rating || 0, p.key);
}

function sortProblems(list, sortBy, planOrder, seed) {
  const arr = list.slice();
  switch (sortBy) {
    case 'deadline':
      arr.sort((a, b) => {
        const da = sortableDeadline(a.deadline), dbStr = sortableDeadline(b.deadline);
        if (da !== dbStr) return da < dbStr ? -1 : 1;
        const ra = effectiveRating(a.rating), rb = effectiveRating(b.rating);
        if (ra !== rb) return ra - rb;
        return String(a.key).localeCompare(String(b.key));
      });
      return arr;
    case 'rating_asc':
      arr.sort((a, b) => {
        const ra = effectiveRating(a.rating), rb = effectiveRating(b.rating);
        if (ra !== rb) return ra - rb;
        return sortableDeadline(a.deadline).localeCompare(sortableDeadline(b.deadline));
      });
      return arr;
    case 'rating_desc':
      arr.sort((a, b) => {
        if ((a.rating || 0) !== (b.rating || 0)) return (b.rating || 0) - (a.rating || 0);
        return sortableDeadline(a.deadline).localeCompare(sortableDeadline(b.deadline));
      });
      return arr;
    case 'newest':
      arr.sort((a, b) => {
        const ca = String(a.contestDate || ''), cb = String(b.contestDate || '');
        if (ca !== cb) return cb.localeCompare(ca);
        if ((a.contestId || 0) !== (b.contestId || 0)) return (b.contestId || 0) - (a.contestId || 0);
        return String(a.index || '').localeCompare(String(b.index || ''));
      });
      return arr;
    default:
      arr.sort((a, b) => {
        const sa = priorityScore(a, planOrder, seed);
        const sb = priorityScore(b, planOrder, seed);
        if (sa !== sb) return sa - sb;
        return String(a.key).localeCompare(String(b.key));
      });
      return arr;
  }
}

function tsMs(iso) {
  if (!iso) return -1;
  const ms = Date.parse(iso);
  return Number.isNaN(ms) ? -1 : ms;
}

function sessKey(s) {
  return s.clientId ? String(s.clientId).trim() : `fb|${s.kind}|${s.refKey}|${s.studyDate}|${s.minutes}|${s.createdAt}`;
}

function normalizeTimerObj(ts) {
  if (!ts || !String(ts.key || '').trim()) return null;
  const limit = Number(ts.limitMin) || 30;
  const startedAt = (typeof ts.startedAt === 'number' && !Number.isNaN(ts.startedAt)) ? ts.startedAt : null;
  let updatedAt = String(ts.updatedAt || '');
  if (!updatedAt.trim() && startedAt && startedAt > 0) {
    updatedAt = new Date(startedAt).toISOString();
  }
  return {
    kind: ts.kind === 'topic' ? 'topic' : 'problem',
    key: String(ts.key).trim(),
    elapsedMs: Math.max(0, Number(ts.elapsedMs) || 0),
    startedAt,
    mode: ts.mode === 'down' ? 'down' : 'up',
    limitMin: (limit >= 1 && limit <= 300) ? limit : 30,
    rev: Math.max(0, Math.floor(Number(ts.rev) || 0)),
    updatedAt,
    updatedBy: String(ts.updatedBy || ''),
  };
}

function isTouchedTimer(ts) {
  return Boolean(
    ts &&
    String(ts.key || '').trim() &&
    ((Number(ts.rev) || 0) > 0 ||
      String(ts.updatedAt || '').trim() !== '' ||
      (typeof ts.startedAt === 'number' && !Number.isNaN(ts.startedAt)) ||
      (Number(ts.elapsedMs) || 0) > 0)
  );
}

function timerIsNewer(candidate, baseline) {
  const nc = normalizeTimerObj(candidate);
  const nb = normalizeTimerObj(baseline);
  if (!nc) return false;
  if (!nb) return true;
  if (nc.rev !== nb.rev) return nc.rev > nb.rev;
  const tC = tsMs(nc.updatedAt), tB = tsMs(nb.updatedAt);
  if (tC !== tB) return tC > tB;
  return nc.updatedBy > nb.updatedBy;
}

function timersEqual(a, b) {
  const na = normalizeTimerObj(a), nb = normalizeTimerObj(b);
  if (!na || !nb) return na === null && nb === null;
  return na.kind === nb.kind &&
    na.key === nb.key &&
    na.elapsedMs === nb.elapsedMs &&
    na.startedAt === nb.startedAt &&
    na.mode === nb.mode &&
    na.limitMin === nb.limitMin &&
    na.rev === nb.rev &&
    na.updatedAt === nb.updatedAt &&
    na.updatedBy === nb.updatedBy;
}

function parseSnapshot(raw) {
  const snapshot = JSON.parse(raw);
  const isRecord = (value) => value !== null && typeof value === 'object' && !Array.isArray(value);
  const lists = ['problems', 'studyTopics', 'studySessions', 'tombstones'];
  const invalidList = (entries) => entries != null && (!Array.isArray(entries) || entries.some((item) => !isRecord(item)));
  if (!isRecord(snapshot) || !lists.some((key) => Object.hasOwn(snapshot, key)) ||
      lists.some((key) => invalidList(snapshot[key])) ||
      (snapshot.settings != null && !isRecord(snapshot.settings))) {
    throw new Error('Expected Copperlit backup or sync data.');
  }
  return snapshot;
}

function normalizeSnapshot(snap) {
  snap.timerState = normalizeTimerObj(snap.timerState);
  snap.problems = (snap.problems || []).slice().sort((a, b) => String(a.key).localeCompare(String(b.key)));
  snap.studyTopics = (snap.studyTopics || []).slice().sort((a, b) => String(a.id).localeCompare(String(b.id)));
  snap.studySessions = (snap.studySessions || []).map((s) => {
    const c = { ...s };
    delete c.id;
    return c;
  }).sort((a, b) => {
    if (a.studyDate !== b.studyDate) return String(a.studyDate).localeCompare(String(b.studyDate));
    if (a.createdAt !== b.createdAt) return String(a.createdAt).localeCompare(String(b.createdAt));
    return sessKey(a).localeCompare(sessKey(b));
  });
  snap.tombstones = (snap.tombstones || []).slice().sort((a, b) =>
    (a.entityType + '\x00' + a.entityKey).localeCompare(b.entityType + '\x00' + b.entityKey)
  );
  return snap;
}

function snapshotBodySig(snap) {
  const n = normalizeSnapshot({ ...snap });
  delete n.updatedAt;
  delete n.updatedBy;
  return JSON.stringify(n);
}

function mergeTombstones(local, incoming, cutoffMs = -Infinity) {
  const tombMap = new Map();
  const addTomb = (tb) => {
    if (!tb || !tb.entityType || !tb.entityKey) return;
    const ms = tsMs(tb.deletedAt);
    if (ms > 0 && ms < cutoffMs) return;
    const k = tb.entityType + '\x00' + tb.entityKey;
    const prev = tombMap.get(k);
    if (!prev || tsMs(tb.deletedAt) > tsMs(prev.deletedAt)) {
      tombMap.set(k, { entityType: tb.entityType, entityKey: tb.entityKey, deletedAt: tb.deletedAt });
    }
  };
  (local || []).forEach(addTomb);
  (incoming || []).forEach(addTomb);
  return tombMap;
}

function mergeStudySessions(primary, secondary, tombstones) {
  const sessions = new Map();
  for (const source of [primary, secondary]) {
    for (const session of source || []) {
      if (!session || (session.minutes || 0) <= 0) continue;
      const key = sessKey(session);
      if (tombstones.has('session\x00' + key) || sessions.has(key)) continue;
      const copy = { ...session };
      delete copy.id;
      sessions.set(key, copy);
    }
  }
  return Array.from(sessions.values());
}

function clearLegacyLanSettings(db) {
  if (db.mode === 'lan' || db.lanToken) {
    db.setupDismissed = true;
    if (!db.cloudToken || !db.cloudGistId) {
      db.lastSyncAt = '';
      db.lastSyncSummary = '';
      db.lastSyncError = '';
    }
  }
  // Offline edits were written to the local snapshot before being queued for the PC.
  delete db.mode;
  delete db.lanToken;
  delete db.lanTimerPending;
  delete db.pendingLanQueue;
}

function mergeSnapshots(localSnap, remoteSnap, deviceId) {
  const nowISO = new Date().toISOString();
  const cutoffMs = Date.now() - 180 * 86400 * 1000;
  const tombMap = mergeTombstones(localSnap.tombstones, remoteSnap.tombstones, cutoffMs);

  const localProbSess = new Map(), localTopicSess = new Map();
  const remoteProbSess = new Map(), remoteTopicSess = new Map();

  const addSum = (pMap, tMap, s) => {
    if (!s || (s.minutes || 0) <= 0 || !s.refKey) return;
    const target = s.kind === 'topic' ? tMap : pMap;
    target.set(s.refKey, (target.get(s.refKey) || 0) + s.minutes);
  };
  (localSnap.studySessions || []).forEach((s) => addSum(localProbSess, localTopicSess, s));
  (remoteSnap.studySessions || []).forEach((s) => addSum(remoteProbSess, remoteTopicSess, s));

  const mergedSessions = mergeStudySessions(localSnap.studySessions, remoteSnap.studySessions, tombMap);
  const mergedProbSess = new Map(), mergedTopicSess = new Map();
  mergedSessions.forEach((s) => addSum(mergedProbSess, mergedTopicSess, s));

  // Topics
  const lTopics = new Map((localSnap.studyTopics || []).filter((t) => t && t.id).map((t) => [t.id, t]));
  const rTopics = new Map((remoteSnap.studyTopics || []).filter((t) => t && t.id).map((t) => [t.id, t]));
  const allTopicIds = new Set([...lTopics.keys(), ...rTopics.keys()]);
  const mergedTopics = [];
  for (const id of allTopicIds) {
    const lt = lTopics.get(id);
    const rt = rTopics.get(id);
    const newestMs = Math.max(lt ? tsMs(lt.updatedAt) : -1, rt ? tsMs(rt.updatedAt) : -1);
    const tbK = 'topic\x00' + id;
    if (tombMap.has(tbK)) {
      if (tsMs(tombMap.get(tbK).deletedAt) > newestMs) continue;
      tombMap.delete(tbK);
    }
    let winner, base;
    if (lt && rt) {
      if (tsMs(rt.updatedAt) > tsMs(lt.updatedAt)) {
        winner = { ...rt };
        base = Math.max(0, (rt.totalMinutes || 0) - (remoteTopicSess.get(id) || 0));
      } else {
        winner = { ...lt };
        base = Math.max(0, (lt.totalMinutes || 0) - (localTopicSess.get(id) || 0));
      }
    } else if (lt) {
      winner = { ...lt };
      base = Math.max(0, (lt.totalMinutes || 0) - (localTopicSess.get(id) || 0));
    } else {
      winner = { ...rt };
      base = Math.max(0, (rt.totalMinutes || 0) - (remoteTopicSess.get(id) || 0));
    }
    winner.totalMinutes = base + (mergedTopicSess.get(id) || 0);
    mergedTopics.push(winner);
  }

  // Problems
  const lProbs = new Map((localSnap.problems || []).filter((p) => p && p.key).map((p) => [p.key, p]));
  const rProbs = new Map((remoteSnap.problems || []).filter((p) => p && p.key).map((p) => [p.key, p]));
  const allProbKeys = new Set([...lProbs.keys(), ...rProbs.keys()]);
  const mergedProblems = [];
  for (const k of allProbKeys) {
    const lp = lProbs.get(k);
    const rp = rProbs.get(k);
    const newestMs = Math.max(lp ? tsMs(lp.updatedAt) : -1, rp ? tsMs(rp.updatedAt) : -1);
    const tbK = 'problem\x00' + k;
    if (tombMap.has(tbK)) {
      if (tsMs(tombMap.get(tbK).deletedAt) > newestMs) continue;
      tombMap.delete(tbK);
    }
    let winner, loser, base;
    if (lp && rp) {
      if (tsMs(rp.updatedAt) > tsMs(lp.updatedAt)) {
        winner = { ...rp }; loser = lp;
        base = Math.max(0, (rp.timeMinutes || 0) - (remoteProbSess.get(k) || 0));
      } else {
        winner = { ...lp }; loser = rp;
        base = Math.max(0, (lp.timeMinutes || 0) - (localProbSess.get(k) || 0));
      }
      if ((!winner.name || winner.name.startsWith('Problem ')) && loser.name) winner.name = loser.name;
      if (!winner.rating && loser.rating) winner.rating = loser.rating;
      if ((!winner.contestName || winner.contestName.startsWith('Contest ')) && loser.contestName) winner.contestName = loser.contestName;
      if (!winner.contestDate && loser.contestDate) winner.contestDate = loser.contestDate;
      if ((!winner.tags || !winner.tags.length) && loser.tags?.length) winner.tags = [...loser.tags];
      if (!winner.notes && loser.notes) winner.notes = loser.notes;
      if (!winner.deadline && loser.deadline) winner.deadline = loser.deadline;
    } else if (lp) {
      winner = { ...lp };
      base = Math.max(0, (lp.timeMinutes || 0) - (localProbSess.get(k) || 0));
    } else {
      winner = { ...rp };
      base = Math.max(0, (rp.timeMinutes || 0) - (remoteProbSess.get(k) || 0));
    }
    winner.timeMinutes = base + (mergedProbSess.get(k) || 0);
    winner.tags = Array.isArray(winner.tags) ? winner.tags : [];
    if (winner.contestId && winner.index) {
      winner.problemUrl = `https://codeforces.com/contest/${winner.contestId}/problem/${String(winner.index).toUpperCase()}`;
      winner.contestUrl = `https://codeforces.com/contest/${winner.contestId}`;
    }
    mergedProblems.push(winner);
  }

  // Settings
  let mergedSettings = { ...(localSnap.settings || {}) };
  const rs = remoteSnap.settings;
  if (rs) {
    const ls = localSnap.settings || {};
    const localEmpty = !String(ls.handle || '').trim();
    const remoteHas = Boolean(String(rs.handle || '').trim());
    if (tsMs(rs.updatedAt) > tsMs(ls.updatedAt) || (localEmpty && remoteHas)) {
      mergedSettings = { ...ls, ...rs };
      if (!mergedSettings.shuffleSeed && ls.shuffleSeed) mergedSettings.shuffleSeed = ls.shuffleSeed;
    } else if (!mergedSettings.shuffleSeed && rs.shuffleSeed) {
      mergedSettings.shuffleSeed = rs.shuffleSeed;
    }
  }

  // TimerState
  const topicExists = new Set(mergedTopics.filter((t) => !t.archived).map((t) => t.id));
  const probExists = new Set(mergedProblems.map((p) => p.key));
  const ltTS = normalizeTimerObj(localSnap.timerState);
  const rtTS = normalizeTimerObj(remoteSnap.timerState);
  let mergedTimer = null;
  if (ltTS && rtTS) {
    mergedTimer = timerIsNewer(rtTS, ltTS) ? { ...rtTS } : { ...ltTS };
  } else if (rtTS) {
    mergedTimer = { ...rtTS };
  } else if (ltTS) {
    mergedTimer = { ...ltTS };
  }
  if (mergedTimer) {
    const exists = mergedTimer.kind === 'topic' ? topicExists.has(mergedTimer.key) : probExists.has(mergedTimer.key);
    if (!exists) mergedTimer = null;
  }

  const resolvedDeviceId = deviceId || (typeof db !== 'undefined' && db && db.deviceId) || 'mobile';
  const out = {
    schemaVersion: 1,
    updatedAt: nowISO,
    updatedBy: resolvedDeviceId,
    settings: mergedSettings,
    timerState: mergedTimer,
    problems: mergedProblems,
    studyTopics: mergedTopics,
    studySessions: mergedSessions,
    tombstones: Array.from(tombMap.values()),
  };
  return normalizeSnapshot(out);
}

if (typeof module !== 'undefined' && module.exports) {
  module.exports = {
    STATUS_RANK,
    shuffleValue,
    planRank,
    effectiveRating,
    sortableDeadline,
    priorityScore,
    sortProblems,
    tsMs,
    sessKey,
    normalizeTimerObj,
    isTouchedTimer,
    timerIsNewer,
    timersEqual,
    normalizeSnapshot,
    snapshotBodySig,
    mergeSnapshots,
    clearLegacyLanSettings,
  };
}
