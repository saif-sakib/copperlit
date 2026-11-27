// Upsolve Tracker Mobile PWA Controller (offline-first storage, LAN PC remote, GitHub Gist sync, UI)

const DB_KEY = 'upsolve_pwa_v1';
const LEGACY_LAN_KEY = 'upsolve_remote_token';
const GIST_FILE = 'upsolve-tracker-sync.json';
const TOPIC_COLORS = ['#38bdf8', '#a855f7', '#22c55e', '#f59e0b', '#ec4899', '#ef4444'];
const $ = (id) => document.getElementById(id);

const STARTER_TOPICS = [
  { id: 'topic:backend', name: 'Backend Study', category: 'Engineering', color: '#38bdf8', totalMinutes: 0, archived: false },
  { id: 'topic:sysdesign', name: 'System Design', category: 'Engineering', color: '#a855f7', totalMinutes: 0, archived: false },
  { id: 'topic:general', name: 'General Study', category: 'General', color: '#22c55e', totalMinutes: 0, archived: false },
];

function genId(prefix) {
  const a = new Uint8Array(8);
  (window.crypto || window.msCrypto).getRandomValues(a);
  return prefix + '-' + Array.from(a, (b) => b.toString(16).padStart(2, '0')).join('');
}

function todayISO() {
  const d = new Date();
  return d.getFullYear() + '-' + String(d.getMonth() + 1).padStart(2, '0') + '-' + String(d.getDate()).padStart(2, '0');
}

function cleanColor(c) {
  return /^#[0-9a-fA-F]{6}$/.test(String(c || '').trim()) ? c.trim() : '#38bdf8';
}

function safeURL(u) {
  const s = String(u || '').trim();
  return s.startsWith('https://') ? s : 'https://codeforces.com';
}

function esc(s) {
  return String(s || '').replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
}

function fmtDur(mins) {
  mins = Math.max(0, Math.round(mins || 0));
  if (mins === 0) return '0m';
  const h = Math.floor(mins / 60), r = mins % 60;
  if (h === 0) return r + 'm';
  if (r === 0) return h + 'h';
  return h + 'h ' + r + 'm';
}

function fmtClock(ms) {
  const s = Math.max(0, Math.floor(ms / 1000));
  const h = Math.floor(s / 3600), m = Math.floor((s % 3600) / 60), sec = s % 60;
  const p = (n) => (n < 10 ? '0' : '') + n;
  return h > 0 ? `${h}:${p(m)}:${p(sec)}` : `${p(m)}:${p(sec)}`;
}

function ratingCol(r) {
  if (!r) return '#8b949e';
  if (r < 1200) return '#9ca3af';
  if (r < 1400) return '#4ade80';
  if (r < 1600) return '#22d3ee';
  if (r < 1900) return '#60a5fa';
  if (r < 2100) return '#e879f9';
  if (r < 2400) return '#fb923c';
  return '#f87171';
}

function showToast(msg) {
  const el = $('toast');
  el.textContent = msg;
  el.classList.remove('hidden');
  clearTimeout(el._t);
  el._t = setTimeout(() => el.classList.add('hidden'), 3200);
}

function loadDB() {
  let d = null;
  try { d = JSON.parse(localStorage.getItem(DB_KEY) || 'null'); } catch {}
  const nowISO = new Date().toISOString();
  if (!d || typeof d !== 'object') {
    d = {
      mode: 'local',
      setupDismissed: false,
      deviceId: genId('mobile'),
      cloudToken: '',
      cloudGistId: '',
      lastCloudEtag: '',
      lastSyncedSig: '',
      clockOffsetMs: 0,
      maxTimerRev: 0,
      lastSyncError: '',
      lanToken: localStorage.getItem(LEGACY_LAN_KEY) || '',
      queueSort: 'priority',
      lastSyncAt: '',
      lastSyncSummary: '',
      snapshot: {
        schemaVersion: 1,
        updatedAt: nowISO,
        updatedBy: 'mobile',
        settings: { goalStudyMin: 120, goalDay: 2, planOrder: 'newest', shuffleSeed: '', updatedAt: '' },
        timerState: null,
        problems: [],
        studyTopics: [],
        studySessions: [],
        tombstones: [],
      },
      pendingLanQueue: { topics: [], sessions: [], problemStatuses: [], deletedSessionClientIds: [] },
      localTimer: { kind: 'topic', key: '', mode: 'up', limitMin: 30, elapsedMs: 0, startedAt: null, rev: 0, updatedAt: '', updatedBy: '' },
    };
  }
  d.snapshot = d.snapshot || {};
  d.snapshot.problems = Array.isArray(d.snapshot.problems) ? d.snapshot.problems : [];
  d.snapshot.studyTopics = Array.isArray(d.snapshot.studyTopics) ? d.snapshot.studyTopics : [];
  d.snapshot.studySessions = Array.isArray(d.snapshot.studySessions) ? d.snapshot.studySessions : [];
  d.snapshot.tombstones = Array.isArray(d.snapshot.tombstones) ? d.snapshot.tombstones : [];
  d.snapshot.settings = d.snapshot.settings || { goalStudyMin: 120, goalDay: 2, planOrder: 'newest', shuffleSeed: '', updatedAt: '' };
  d.pendingLanQueue = d.pendingLanQueue || { topics: [], sessions: [], problemStatuses: [], deletedSessionClientIds: [] };
  d.localTimer = d.localTimer || { kind: 'topic', key: '', mode: 'up', limitMin: 30, elapsedMs: 0, startedAt: null, rev: 0, updatedAt: '', updatedBy: '' };
  if (typeof d.localTimer.rev !== 'number' || Number.isNaN(d.localTimer.rev)) d.localTimer.rev = 0;
  if (typeof d.localTimer.updatedAt !== 'string') d.localTimer.updatedAt = '';
  if (typeof d.localTimer.updatedBy !== 'string') d.localTimer.updatedBy = '';
  if (!d.queueSort) d.queueSort = 'priority';
  if (!d.lastCloudEtag) d.lastCloudEtag = '';
  if (!d.lastSyncedSig) d.lastSyncedSig = '';
  if (typeof d.clockOffsetMs !== 'number' || Number.isNaN(d.clockOffsetMs)) d.clockOffsetMs = 0;
  if (typeof d.maxTimerRev !== 'number' || Number.isNaN(d.maxTimerRev)) d.maxTimerRev = 0;
  if (typeof d.lastSyncError !== 'string') d.lastSyncError = '';
  if (!d.deviceId) d.deviceId = genId('mobile');
  return d;
}

function saveDB() {
  try { localStorage.setItem(DB_KEY, JSON.stringify(db)); } catch {}
}

function ensureStarterTopicsIfLocalOnly() {
  if (db.snapshot.studyTopics.length > 0) return;
  const hasTopicTombstone = db.snapshot.tombstones.some((t) => t.entityType === 'topic');
  if (hasTopicTombstone) return;
  const nowISO = new Date().toISOString();
  db.snapshot.studyTopics = STARTER_TOPICS.map((t) => ({ ...t, createdAt: nowISO, updatedAt: nowISO }));
  saveDB();
}

let db = loadDB();
let lanState = null;
let lanLastPollAt = Date.now();
let lanOnline = false;
let activeTab = 'timer';
let queueFilter = 'active';
let queueSearch = '';
let queueLimit = 200;
let newTopicColor = '#38bdf8';
let syncInFlight = false;
let syncPendingAgain = false;
let syncPendingOpts = { silent: true, pollOnly: true };
let cloudSyncDebounce = null;
let deferredInstallPrompt = null;

function syncedNowMs() {
  return Date.now() + (Number(db.clockOffsetMs) || 0);
}

function calibrateClock(serverMs, reqStartMs, reqEndMs) {
  if (typeof serverMs !== 'number' || Number.isNaN(serverMs) || serverMs <= 0) return;
  const rtt = reqEndMs - reqStartMs;
  const cur = Number(db.clockOffsetMs) || 0;
  if (rtt < 0 || (rtt > 5000 && cur !== 0)) return;
  const mid = reqStartMs + rtt / 2;
  const rawMs = Math.round(serverMs - mid);
  if (Math.abs(rawMs) < 1500) {
    if (cur !== 0) {
      db.clockOffsetMs = 0;
      saveDB();
    }
    return;
  }
  if (cur === 0 || Math.abs(rawMs - cur) >= 2000) {
    db.clockOffsetMs = rawMs;
    saveDB();
  }
}

function activeSortConfig() {
  if (isUsingLiveLAN() && lanState) {
    return { planOrder: lanState.planOrder || 'newest', shuffleSeed: lanState.shuffleSeed || '' };
  }
  const st = db.snapshot?.settings || {};
  return { planOrder: st.planOrder || 'newest', shuffleSeed: st.shuffleSeed || '' };
}

function parseIncomingParams() {
  const url = new URL(window.location.href);
  const qTok = url.searchParams.get('token');
  let changedURL = false;
  if (qTok) {
    db.lanToken = qTok.trim().toUpperCase();
    db.mode = 'lan';
    db.setupDismissed = true;
    localStorage.setItem(LEGACY_LAN_KEY, db.lanToken);
    url.searchParams.delete('token');
    changedURL = true;
  }
  if (window.location.hash.startsWith('#cloud=')) {
    try {
      let b64 = window.location.hash.slice(7).replace(/-/g, '+').replace(/_/g, '/');
      while (b64.length % 4) b64 += '=';
      const bin = atob(b64);
      const bytes = new Uint8Array(bin.length);
      for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i);
      const json = new TextDecoder().decode(bytes);
      const payload = JSON.parse(json);
      if (payload && payload.t && payload.g) {
        db.cloudToken = String(payload.t).trim();
        db.cloudGistId = String(payload.g).trim();
        db.mode = 'cloud';
        db.setupDismissed = true;
        url.hash = '';
        changedURL = true;
      }
    } catch {}
  }
  if (changedURL) {
    window.history.replaceState({}, '', url.pathname + url.search);
  }
  if (db.cloudToken && db.cloudGistId && !qTok && db.mode === 'local') {
    db.mode = 'cloud';
    db.setupDismissed = true;
  }
  saveDB();
}

function isLANOriginCapable() {
  return Boolean(db.lanToken) && window.location.protocol !== 'https:';
}

function pendingQueueCount() {
  const q = db.pendingLanQueue;
  return (q.topics?.length || 0) + (q.sessions?.length || 0) + (q.problemStatuses?.length || 0) + (q.deletedSessionClientIds?.length || 0);
}

// --- GitHub Gist Client ---
async function ghFetchRaw(pathOrUrl, token, opts = {}) {
  const url = pathOrUrl.startsWith('https://') ? pathOrUrl : 'https://api.github.com' + pathOrUrl;
  const reqStartMs = Date.now();
  const res = await fetch(url, {
    ...opts,
    cache: 'no-store',
    headers: {
      'Authorization': 'Bearer ' + token,
      'Accept': 'application/vnd.github+json',
      'X-GitHub-Api-Version': '2022-11-28',
      ...(opts.body ? { 'Content-Type': 'application/json; charset=utf-8' } : {}),
      ...(opts.headers || {}),
    },
  });
  const reqEndMs = Date.now();
  if (res.status === 304) {
    const dateHdr = res.headers.get('Date');
    if (dateHdr) {
      const ms = Date.parse(dateHdr);
      if (!Number.isNaN(ms)) calibrateClock(ms + 500, reqStartMs, reqEndMs);
    }
    return { notModified: true, etag: res.headers.get('ETag') || '', data: null, reqStartMs, reqEndMs };
  }
  if (!res.ok) {
    let msg = 'GitHub HTTP ' + res.status;
    try { const e = await res.json(); if (e?.message) msg = e.message; } catch {}
    throw new Error(msg);
  }
  const dateHdr = res.headers.get('Date');
  if (dateHdr) {
    const ms = Date.parse(dateHdr);
    if (!Number.isNaN(ms)) calibrateClock(ms + 500, reqStartMs, reqEndMs);
  }
  return { notModified: false, etag: res.headers.get('ETag') || '', data: await res.json(), reqStartMs, reqEndMs };
}

async function ghRequest(pathOrUrl, token, opts = {}) {
  const res = await ghFetchRaw(pathOrUrl, token, opts);
  return res.data;
}

async function connectCloud(token, gistIdInput) {
  token = token.trim();
  let gistId = String(gistIdInput || '').trim();
  if (!token) throw new Error('GitHub PAT is required');
  await ghRequest('/gists?per_page=1', token);
  if (!gistId) {
    const list = await ghRequest('/gists?per_page=100', token);
    const found = (list || []).find((g) => !g.public && g.files?.[GIST_FILE]) || (list || []).find((g) => g.files?.[GIST_FILE]);
    if (found) gistId = found.id;
  }
  if (!gistId) {
    db.snapshot.timerState = isTouchedTimer(db.localTimer) ? normalizeTimerObj(db.localTimer) : null;
    const cRes = await ghFetchRaw('/gists', token, {
      method: 'POST',
      body: JSON.stringify({
        description: 'Upsolve Tracker Cloud Sync (Private)',
        public: false,
        files: { [GIST_FILE]: { content: JSON.stringify(normalizeSnapshot(db.snapshot), null, 2) } },
      }),
    });
    if (cRes.data?.updated_at) {
      const ms = Date.parse(cRes.data.updated_at);
      if (!Number.isNaN(ms)) calibrateClock(ms + 500, cRes.reqStartMs, cRes.reqEndMs);
    }
    gistId = cRes.data.id;
  }
  db.cloudToken = token;
  db.cloudGistId = gistId;
  db.lastCloudEtag = '';
  db.lastSyncedSig = '';
  db.lastSyncError = '';
  if (db.mode === 'local') db.mode = 'cloud';
  db.setupDismissed = true;
  saveDB();
  await syncCloudNow({ silent: false, pollOnly: false });
}

async function syncCloudNow(opts = {}) {
  const { silent = false, pollOnly = false } = opts;
  if (!db.cloudToken || !db.cloudGistId) return;
  if (syncInFlight) {
    syncPendingAgain = true;
    syncPendingOpts = {
      silent: Boolean(syncPendingOpts.silent && silent),
      pollOnly: Boolean(syncPendingOpts.pollOnly && pollOnly),
    };
    return;
  }
  if (typeof navigator !== 'undefined' && navigator.onLine === false) {
    renderAll();
    return;
  }
  syncInFlight = true;
  if (!pollOnly) updateConnPill();
  try {
    db.snapshot.timerState = isTouchedTimer(db.localTimer) ? normalizeTimerObj(db.localTimer) : null;
    const localSig = snapshotBodySig(db.snapshot);
    const headers = {};
    if (pollOnly && db.lastCloudEtag && localSig === db.lastSyncedSig) {
      headers['If-None-Match'] = db.lastCloudEtag;
    }
    const gRes = await ghFetchRaw('/gists/' + db.cloudGistId, db.cloudToken, { headers });
    if (gRes.notModified) {
      db.lastSyncError = '';
      saveDB();
      return;
    }
    const g = gRes.data;
    let finalETag = gRes.etag || '';
    const f = g?.files?.[GIST_FILE];
    let remoteSnap = { problems: [], studyTopics: [], studySessions: [], tombstones: [] };
    let remoteEmpty = true;
    if (f) {
      let rawText = f.content || '';
      if (f.truncated && f.raw_url) {
        const rawRes = await fetch(f.raw_url, { cache: 'no-store' });
        if (rawRes.ok) rawText = await rawRes.text();
      }
      if (rawText.trim()) {
        remoteSnap = JSON.parse(rawText);
        remoteEmpty = false;
      }
    }

    db.snapshot.timerState = isTouchedTimer(db.localTimer) ? normalizeTimerObj(db.localTimer) : null;
    const timerAtMerge = normalizeTimerObj(db.localTimer);

    const merged = mergeSnapshots(db.snapshot, remoteSnap, db.deviceId);
    const localChanged = snapshotBodySig(db.snapshot) !== snapshotBodySig(merged);
    const remoteNeedsPush = remoteEmpty || snapshotBodySig(remoteSnap) !== snapshotBodySig(merged);
    if (remoteNeedsPush) {
      const pRes = await ghFetchRaw('/gists/' + db.cloudGistId, db.cloudToken, {
        method: 'PATCH',
        body: JSON.stringify({
          files: { [GIST_FILE]: { content: JSON.stringify(merged, null, 2) } },
        }),
      });
      finalETag = pRes.etag || '';
      if (pRes.data?.updated_at) {
        const ms = Date.parse(pRes.data.updated_at);
        if (!Number.isNaN(ms)) calibrateClock(ms + 500, pRes.reqStartMs, pRes.reqEndMs);
      }
    }

    const currentTimerNorm = normalizeTimerObj(db.localTimer);
    const timerMutatedDuringPatch = !timersEqual(currentTimerNorm, timerAtMerge);
    if (timerMutatedDuringPatch) {
      merged.timerState = currentTimerNorm;
      syncPendingAgain = true;
      syncPendingOpts = { silent: true, pollOnly: false };
    } else if (!timersEqual(merged.timerState, db.localTimer)) {
      if (merged.timerState) {
        db.localTimer = { ...merged.timerState };
        db.maxTimerRev = Math.max(db.maxTimerRev || 0, merged.timerState.rev || 0);
      } else {
        db.localTimer = { kind: 'topic', key: '', mode: 'up', limitMin: 30, elapsedMs: 0, startedAt: null, rev: 0, updatedAt: '', updatedBy: '' };
      }
    } else if (merged.timerState?.rev) {
      db.maxTimerRev = Math.max(db.maxTimerRev || 0, merged.timerState.rev);
    }

    db.snapshot = merged;
    db.lastCloudEtag = timerMutatedDuringPatch ? '' : finalETag;
    db.lastSyncedSig = timerMutatedDuringPatch ? '' : snapshotBodySig(merged);
    db.lastSyncAt = new Date(syncedNowMs()).toISOString();
    db.lastSyncSummary = remoteNeedsPush ? 'Synced & pushed to cloud' : (localChanged ? 'Updated from cloud' : 'Cloud up to date');
    db.lastSyncError = '';
    saveDB();
    ensureDefaultTimerTarget();
    if (!silent) showToast(db.lastSyncSummary);
  } catch (err) {
    db.lastSyncError = err?.message || 'Cloud sync failed';
    saveDB();
    if (!silent) showToast('Cloud sync failed: ' + db.lastSyncError);
  } finally {
    syncInFlight = false;
    if (syncPendingAgain) {
      const nextOpts = syncPendingOpts;
      syncPendingAgain = false;
      syncPendingOpts = { silent: true, pollOnly: true };
      queueMicrotask(() => { void syncCloudNow(nextOpts); });
    }
    renderAll();
  }
}

function scheduleCloudSync(delayMs = 1500) {
  if (!db.cloudToken || !db.cloudGistId) return;
  if (typeof navigator !== 'undefined' && navigator.onLine === false) return;
  clearTimeout(cloudSyncDebounce);
  cloudSyncDebounce = setTimeout(() => { void syncCloudNow({ silent: true, pollOnly: false }); }, delayMs);
}

// --- LAN API & Offline Queue ---
async function lanFetch(path, opts = {}) {
  const controller = new AbortController();
  const t = setTimeout(() => controller.abort(), 3500);
  try {
    const res = await fetch(path, {
      ...opts,
      signal: controller.signal,
      headers: {
        'Content-Type': 'application/json',
        'X-Upsolve-Token': db.lanToken,
        ...(opts.headers || {}),
      },
    });
    if (res.status === 401) throw new Error('UNAUTHORIZED_LAN');
    const data = await res.json();
    if (!res.ok) throw new Error(data.error || ('HTTP ' + res.status));
    return data;
  } finally {
    clearTimeout(t);
  }
}

async function flushPendingLANQueue() {
  if (pendingQueueCount() === 0) return false;
  const res = await lanFetch('/api/sync/push', {
    method: 'POST',
    body: JSON.stringify(db.pendingLanQueue),
  });
  db.pendingLanQueue = { topics: [], sessions: [], problemStatuses: [], deletedSessionClientIds: [] };
  if (res?.state) cacheLANState(res.state);
  saveDB();
  showToast(`Synced ${res.appliedSessions || 0} offline sessions to PC`);
  return true;
}

function cacheLANState(st) {
  lanState = st;
  lanLastPollAt = Date.now();
  const s = db.snapshot;
  const hasCloud = Boolean(db.cloudToken && db.cloudGistId);
  if (hasCloud) {
    const tMap = new Map((s.studyTopics || []).map((t) => [t.id, t]));
    (st.studyTopics || []).forEach((t) => tMap.set(t.id, t));
    s.studyTopics = Array.from(tMap.values());

    const pMap = new Map((s.problems || []).map((p) => [p.key, p]));
    (st.problems || []).forEach((p) => pMap.set(p.key, p));
    s.problems = Array.from(pMap.values());

    if (st.stats?.recentSessions) {
      const sessMap = new Map((s.studySessions || []).map((x) => [sessKey(x), x]));
      st.stats.recentSessions.forEach((x) => sessMap.set(sessKey(x), x));
      s.studySessions = Array.from(sessMap.values());
    }
  } else {
    s.studyTopics = st.studyTopics || s.studyTopics;
    s.problems = st.problems || s.problems;
    if (st.stats?.recentSessions) s.studySessions = st.stats.recentSessions;
  }
  s.settings = s.settings || {};
  if (st.stats?.goalStudyMin) s.settings.goalStudyMin = st.stats.goalStudyMin;
  if (st.planOrder) s.settings.planOrder = st.planOrder;
  if (typeof st.shuffleSeed === 'string') s.settings.shuffleSeed = st.shuffleSeed;
  if (st.timerState) {
    const norm = normalizeTimerObj(st.timerState);
    if (norm) {
      s.timerState = norm;
      db.localTimer = { ...norm };
      db.maxTimerRev = Math.max(db.maxTimerRev || 0, norm.rev || 0);
    }
  }
  db.lastSyncAt = new Date(syncedNowMs()).toISOString();
  db.lastSyncSummary = st.lastSyncSummary || 'Connected to PC';
  saveDB();
}

async function pollLAN() {
  if (!isLANOriginCapable()) return;
  try {
    if (pendingQueueCount() > 0) {
      await flushPendingLANQueue();
    }
    const next = await lanFetch('/api/state');
    lanOnline = true;
    cacheLANState(next);
    renderAll();
  } catch (err) {
    if (err.message === 'UNAUTHORIZED_LAN') {
      lanOnline = false;
      db.mode = 'cloud';
      $('setup-err').textContent = 'PC rejected pairing token.';
    } else {
      lanOnline = false;
    }
    renderAll();
  }
}

// --- Local Offline Stats Calculator ---
function computeLocalStats() {
  const today = todayISO();
  const dToday = new Date();
  const dow = dToday.getDay() === 0 ? 7 : dToday.getDay();
  const weekStartDate = new Date(dToday.getFullYear(), dToday.getMonth(), dToday.getDate() - (dow - 1));
  const weekStart = weekStartDate.getFullYear() + '-' + String(weekStartDate.getMonth() + 1).padStart(2, '0') + '-' + String(weekStartDate.getDate()).padStart(2, '0');

  const topicMap = new Map((db.snapshot.studyTopics || []).map((t) => [t.id, t]));
  let studiedTodayMin = 0, studiedWeekMin = 0, solvedToday = 0;
  const bdMap = new Map();
  const dayStats = new Map();
  const activeDays = new Set();

  (db.snapshot.studySessions || []).forEach((s) => {
    if (!s || (s.minutes || 0) <= 0) return;
    const sd = String(s.studyDate || '');
    if (sd) {
      activeDays.add(sd);
      const ds = dayStats.get(sd) || { cf: 0, custom: 0 };
      if (s.kind === 'topic') ds.custom += s.minutes; else ds.cf += s.minutes;
      dayStats.set(sd, ds);
    }
    if (sd === today) {
      studiedTodayMin += s.minutes;
      const isTopic = s.kind === 'topic';
      const t = isTopic ? topicMap.get(s.refKey) : null;
      const bKey = isTopic ? (t?.id || s.refKey || ('custom:' + s.title)) : 'cf';
      const cur = bdMap.get(bKey) || {
        key: bKey,
        label: isTopic ? (t?.name || s.title || 'Study') : 'Codeforces',
        color: isTopic ? cleanColor(t?.color || s.color) : '#f59e0b',
        minutes: 0,
      };
      cur.minutes += s.minutes;
      bdMap.set(bKey, cur);
    }
    if (sd >= weekStart && sd <= today) studiedWeekMin += s.minutes;
  });

  (db.snapshot.problems || []).forEach((p) => {
    if (p.status === 'Solved' && p.solvedAt) {
      const d = new Date(p.solvedAt);
      if (!Number.isNaN(d.getTime())) {
        const ds = d.getFullYear() + '-' + String(d.getMonth() + 1).padStart(2, '0') + '-' + String(d.getDate()).padStart(2, '0');
        activeDays.add(ds);
        if (ds === today) solvedToday++;
      }
    }
  });

  let streak = 0;
  let cursor = new Date(dToday.getFullYear(), dToday.getMonth(), dToday.getDate());
  const isoOf = (d) => d.getFullYear() + '-' + String(d.getMonth() + 1).padStart(2, '0') + '-' + String(d.getDate()).padStart(2, '0');
  if (!activeDays.has(isoOf(cursor))) cursor.setDate(cursor.getDate() - 1);
  while (activeDays.has(isoOf(cursor))) {
    streak++;
    cursor.setDate(cursor.getDate() - 1);
  }

  const todayBreakdown = Array.from(bdMap.values())
    .sort((a, b) => b.minutes - a.minutes)
    .map((x) => ({ ...x, percent: studiedTodayMin > 0 ? Math.round((x.minutes / studiedTodayMin) * 1000) / 10 : 0 }));

  const last7 = [];
  for (let i = 6; i >= 0; i--) {
    const dt = new Date(dToday.getFullYear(), dToday.getMonth(), dToday.getDate() - i);
    const ds = isoOf(dt);
    const st = dayStats.get(ds) || { cf: 0, custom: 0 };
    last7.push({ date: ds, label: ds.slice(8), cfMinutes: st.cf, customMinutes: st.custom });
  }

  const recentSessions = (db.snapshot.studySessions || []).slice().sort((a, b) => {
    if (a.studyDate !== b.studyDate) return String(b.studyDate).localeCompare(String(a.studyDate));
    return String(b.createdAt).localeCompare(String(a.createdAt));
  }).slice(0, 15);

  return {
    goalStudyMin: db.snapshot.settings?.goalStudyMin || 120,
    goalDay: db.snapshot.settings?.goalDay || 2,
    studiedTodayMin,
    studiedWeekMin,
    studyStreak: streak,
    bestStudyStreak: Math.max(streak, lanState?.stats?.bestStudyStreak || 0),
    solvedToday,
    todayBreakdown,
    last7,
    recentSessions,
  };
}

// --- Effective View State (Live LAN vs Offline/Cloud Local) ---
function isUsingLiveLAN() {
  return isLANOriginCapable() && lanOnline && Boolean(lanState);
}

function ensureDefaultTimerTarget() {
  if (isUsingLiveLAN()) return;
  const lt = db.localTimer;
  if (lt.key) {
    const exists = lt.kind === 'topic'
      ? db.snapshot.studyTopics.some((t) => t.id === lt.key && !t.archived)
      : db.snapshot.problems.some((p) => p.key === lt.key);
    if (exists) return;
  }
  const firstTopic = (db.snapshot.studyTopics || []).find((t) => !t.archived);
  if (firstTopic) {
    lt.kind = 'topic'; lt.key = firstTopic.id; saveDB(); return;
  }
  const sc = activeSortConfig();
  const sorted = sortProblems(db.snapshot.problems || [], 'priority', sc.planOrder, sc.shuffleSeed);
  const firstProb = sorted.find((p) => p.status === 'In Progress' || p.status === 'Todo');
  if (firstProb) {
    lt.kind = 'problem'; lt.key = firstProb.key; saveDB();
  }
}

function touchLocalTimer() {
  const nowISO = new Date(syncedNowMs()).toISOString();
  const nextRev = Math.max(db.maxTimerRev || 0, db.localTimer.rev || 0, db.snapshot.timerState?.rev || 0) + 1;
  db.localTimer.rev = nextRev;
  db.maxTimerRev = nextRev;
  db.localTimer.updatedAt = nowISO;
  db.localTimer.updatedBy = db.deviceId;
  db.snapshot.timerState = normalizeTimerObj(db.localTimer);
  saveDB();
  scheduleCloudSync(400);
}

function getLocalTimerSnapshot() {
  ensureDefaultTimerTarget();
  const lt = db.localTimer;
  const now = syncedNowMs();
  const totalMs = (lt.elapsedMs || 0) + (lt.startedAt ? Math.max(0, now - lt.startedAt) : 0);
  const limitMs = (lt.limitMin || 30) * 60000;
  const overtime = lt.mode === 'down' && totalMs > limitMs;
  let name = 'Nothing selected', cat = '', col = '#38bdf8', rating = 0;
  if (lt.kind === 'topic') {
    const t = db.snapshot.studyTopics.find((x) => x.id === lt.key);
    if (t) { name = t.name; cat = t.category; col = cleanColor(t.color); }
  } else if (lt.key) {
    const p = db.snapshot.problems.find((x) => x.key === lt.key);
    if (p) { name = p.name; cat = 'Codeforces'; col = '#f59e0b'; rating = p.rating || 0; }
  }
  return {
    kind: lt.kind, key: lt.key, problemName: name, category: cat, color: col, problemRating: rating,
    mode: lt.mode || 'up', limitMin: lt.limitMin || 30, running: Boolean(lt.startedAt),
    totalMs, displayMs: lt.mode === 'up' ? totalMs : Math.abs(limitMs - totalMs), overtime,
  };
}

function currentTimerSnap() {
  if (isUsingLiveLAN()) {
    const s = lanState.timerSnapshot;
    const delta = s.running ? Math.max(0, Date.now() - lanLastPollAt) : 0;
    const totalMs = (s.totalMs || 0) + delta;
    const limitMs = (s.limitMin || 30) * 60000;
    const overtime = s.mode === 'down' && totalMs > limitMs;
    return { ...s, totalMs, overtime, displayMs: s.mode === 'up' ? totalMs : Math.abs(limitMs - totalMs) };
  }
  return getLocalTimerSnapshot();
}

function recordSessionLocally(sess) {
  const nowISO = new Date(syncedNowMs()).toISOString();
  const clientId = sess.clientId || genId('mob');
  const fullSess = {
    clientId,
    kind: sess.kind === 'topic' ? 'topic' : 'problem',
    refKey: sess.refKey || '',
    title: sess.title || 'Study Session',
    category: sess.category || (sess.kind === 'problem' ? 'Codeforces' : 'General'),
    color: cleanColor(sess.color || (sess.kind === 'problem' ? '#f59e0b' : '#38bdf8')),
    studyDate: sess.studyDate || todayISO(),
    minutes: Math.max(1, Math.round(sess.minutes)),
    notes: sess.notes || '',
    createdAt: nowISO,
  };
  db.snapshot.studySessions.unshift(fullSess);
  if (fullSess.refKey) {
    if (fullSess.kind === 'topic') {
      const t = db.snapshot.studyTopics.find((x) => x.id === fullSess.refKey);
      if (t) { t.totalMinutes = (t.totalMinutes || 0) + fullSess.minutes; t.updatedAt = nowISO; }
    } else {
      const p = db.snapshot.problems.find((x) => x.key === fullSess.refKey);
      if (p) {
        p.timeMinutes = (p.timeMinutes || 0) + fullSess.minutes;
        p.updatedAt = nowISO;
        if (sess.markSolved) {
          p.status = 'Solved';
          if (!p.solvedAt) p.solvedAt = nowISO;
        }
      }
    }
  }
  if (isLANOriginCapable()) {
    db.pendingLanQueue.sessions.push(fullSess);
    if (sess.markSolved && fullSess.kind === 'problem' && fullSess.refKey) {
      db.pendingLanQueue.problemStatuses.push({ key: fullSess.refKey, status: 'Solved', solvedAt: nowISO, updatedAt: nowISO });
    }
  }
  db.snapshot.updatedAt = nowISO;
  saveDB();
  scheduleCloudSync();
  return fullSess;
}

// --- Render ---
function updateConnPill() {
  const pill = $('conn-pill');
  const sub = $('hdr-sub');
  const pq = pendingQueueCount();
  if (syncInFlight) {
    pill.textContent = '↻ SYNCING';
    pill.className = 'conn-pill cloud';
  } else if (isUsingLiveLAN()) {
    pill.textContent = '● PC LIVE';
    pill.className = 'conn-pill';
    sub.textContent = 'Connected to PC';
  } else if (isLANOriginCapable() && !lanOnline) {
    pill.textContent = pq > 0 ? `◐ ${pq} QUEUED` : '◐ OFFLINE';
    pill.className = 'conn-pill warn';
    sub.textContent = 'PC unreachable — saving locally';
  } else if (db.cloudToken && db.cloudGistId) {
    const off = typeof navigator !== 'undefined' && navigator.onLine === false;
    if (!off && db.lastSyncError) {
      pill.textContent = '⚠ SYNC ERR';
      pill.className = 'conn-pill err';
      sub.textContent = db.lastSyncError;
    } else {
      pill.textContent = off ? '◐ OFFLINE' : '● CLOUD';
      pill.className = off ? 'conn-pill warn' : 'conn-pill cloud';
      sub.textContent = db.lastSyncAt ? 'Synced ' + new Date(db.lastSyncAt).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }) : 'Cloud Sync configured';
    }
  } else {
    pill.textContent = '● LOCAL';
    pill.className = 'conn-pill';
    sub.textContent = 'Offline device storage';
  }
}

function renderClock() {
  const snap = currentTimerSnap();
  const clockEl = $('t-clock');
  clockEl.textContent = (snap.overtime ? '+' : '') + fmtClock(snap.displayMs);
  clockEl.className = 'clock' + (snap.overtime ? ' over' : snap.running ? ' running' : '');

  const limitMs = (snap.limitMin || 30) * 60000;
  const pct = snap.mode === 'down'
    ? (snap.overtime ? 1 : Math.min(1, Math.max(0, 1 - snap.displayMs / Math.max(1, limitMs))))
    : ((snap.displayMs % 3600000) / 3600000);
  const circ = 2 * Math.PI * 90;
  const ring = $('ring-fg');
  ring.setAttribute('stroke-dashoffset', String(circ * (1 - pct)));
  ring.setAttribute('stroke', snap.overtime ? '#ef4444' : snap.running ? '#22c55e' : snap.totalMs > 0 ? '#f59e0b' : cleanColor(snap.color));

  const badge = $('t-badge');
  if (snap.overtime) { badge.textContent = '● OVERTIME'; badge.className = 'badge over'; }
  else if (snap.running) { badge.textContent = '● RUNNING'; badge.className = 'badge running'; }
  else if (snap.totalMs > 0) { badge.textContent = '⏸ PAUSED'; badge.className = 'badge paused'; }
  else { badge.textContent = '○ READY'; badge.className = 'badge'; }
}

function renderAll() {
  if (!db.setupDismissed) {
    $('setup-screen').classList.remove('hidden');
    $('main-app').classList.add('hidden');
    return;
  }
  $('setup-screen').classList.add('hidden');
  $('main-app').classList.remove('hidden');

  updateConnPill();
  const snap = currentTimerSnap();
  const liveStats = isUsingLiveLAN() ? lanState.stats : null;
  const localSt = computeLocalStats();
  const stats = liveStats ? {
    ...localSt,
    goalStudyMin: liveStats.goalStudyMin || localSt.goalStudyMin,
    goalDay: liveStats.goalDay || localSt.goalDay,
    studiedTodayMin: liveStats.studiedTodayMin,
    studiedWeekMin: liveStats.studiedWeekMin,
    studyStreak: liveStats.studyStreak,
    bestStudyStreak: liveStats.bestStudyStreak,
    solvedToday: liveStats.solvedToday,
    todayBreakdown: liveStats.todayBreakdown || [],
    recentSessions: liveStats.recentSessions || [],
    last7: (liveStats.last14Days || []).slice(-7),
  } : localSt;

  const topics = (isUsingLiveLAN() ? lanState.studyTopics : db.snapshot.studyTopics).filter((t) => !t.archived);
  const probs = isUsingLiveLAN() ? lanState.problems : db.snapshot.problems;

  // Timer controls
  $('t-dot').style.background = snap.kind === 'topic' ? cleanColor(snap.color) : '#f59e0b';
  $('t-name').textContent = snap.key ? snap.problemName : 'Nothing selected';
  $('t-cat').textContent = snap.key ? (snap.kind === 'topic' ? snap.category : (snap.problemRating || 'CF')) : '';
  $('mode-up').className = snap.mode === 'up' ? 'active' : '';
  $('mode-down').className = snap.mode === 'down' ? 'active' : '';
  $('presets-row').classList.toggle('hidden', snap.mode !== 'down');
  document.querySelectorAll('.preset').forEach((b) => b.classList.toggle('primary', Number(b.dataset.min) === snap.limitMin));
  $('btn-toggle').textContent = snap.running ? '⏸ Pause' : snap.totalMs > 0 ? '▶ Resume' : '▶ Start';
  $('btn-toggle').disabled = !snap.key;
  $('btn-reset').disabled = !snap.key;
  $('btn-save').disabled = !snap.key;
  $('btn-save').textContent = snap.kind === 'topic' ? '✓ Save Session' : 'Save Time';
  $('btn-save-solved').classList.toggle('hidden', snap.kind === 'topic');
  $('btn-save-solved').disabled = !snap.key;

  // Topics list
  const tEl = $('topics-list');
  tEl.innerHTML = '';
  if (topics.length === 0) {
    tEl.innerHTML = '<div style="color:var(--muted); font-size:13px; text-align:center; padding:8px 0;">No topics yet — tap + New Topic.</div>';
  } else {
    topics.forEach((t) => {
      const div = document.createElement('div');
      div.className = 'row' + (snap.kind === 'topic' && snap.key === t.id ? ' active' : '');
      div.style.cursor = 'pointer';
      div.innerHTML = `
        <span class="dot" style="background:${cleanColor(t.color)}"></span>
        <div style="flex:1; min-width:0;">
          <div style="font-weight:700; white-space:nowrap; overflow:hidden; text-overflow:ellipsis;">${esc(t.name)}</div>
          <div style="font-size:11px; color:var(--muted);">${esc(t.category)} · ${fmtDur(t.totalMinutes)}</div>
        </div>
        <span style="font-size:12px; color:var(--accent); font-weight:700;">Select</span>
      `;
      div.onclick = async () => {
        if (isUsingLiveLAN()) {
          try { await lanFetch('/api/timer/select', { method: 'POST', body: JSON.stringify({ kind: 'topic', key: t.id }) }); await pollLAN(); }
          catch (e) { showToast(e.message); }
        } else {
          if (db.localTimer.startedAt && db.localTimer.key !== t.id) return showToast('Pause or reset active timer first');
          db.localTimer.kind = 'topic'; db.localTimer.key = t.id; db.localTimer.elapsedMs = 0; db.localTimer.startedAt = null;
          touchLocalTimer(); renderAll();
        }
        showToast('Loaded ' + t.name);
      };
      tEl.appendChild(div);
    });
  }

  // Today KPIs
  const goalMin = Math.max(15, stats.goalStudyMin || 120);
  $('k-today').textContent = fmtDur(stats.studiedTodayMin);
  $('k-today-bar').style.width = Math.min(100, Math.round((stats.studiedTodayMin / goalMin) * 100)) + '%';
  $('k-today-foot').textContent = `Goal ${fmtDur(goalMin)}/d · Week ${fmtDur(stats.studiedWeekMin)}`;
  $('k-streak').textContent = `🔥 ${stats.studyStreak}d`;
  $('k-streak-foot').textContent = `Best ${stats.bestStudyStreak}d · CF Today: ${stats.solvedToday}/${stats.goalDay}`;

  // Quick log target dropdown
  const sc = activeSortConfig();
  const qlSel = $('ql-target');
  const prevSel = qlSel.value;
  const activeProbs = sortProblems(
    probs.filter((p) => p.status === 'Todo' || p.status === 'In Progress'),
    'priority',
    sc.planOrder,
    sc.shuffleSeed
  ).slice(0, 20);
  qlSel.innerHTML = topics.map((t) => `<option value="topic|${esc(t.id)}">${esc(t.name)} (${esc(t.category)})</option>`).join('') +
    activeProbs.map((p) => `<option value="problem|${esc(p.key)}">[CF ${p.rating || '?'}] ${esc(p.name)}</option>`).join('') +
    '<option value="__custom__">+ Custom subject…</option>';
  if (prevSel && [...qlSel.options].some((o) => o.value === prevSel)) qlSel.value = prevSel;
  $('ql-custom').classList.toggle('hidden', qlSel.value !== '__custom__');
  if (!$('ql-date').value) $('ql-date').value = todayISO();

  // Breakdown
  const bd = $('breakdown-list');
  bd.innerHTML = '';
  if (!stats.todayBreakdown.length) {
    bd.innerHTML = '<div style="color:var(--muted); font-size:13px; text-align:center; padding:8px 0;">No study logged today yet.</div>';
  } else {
    stats.todayBreakdown.forEach((it) => {
      const d = document.createElement('div');
      d.style.marginBottom = '10px';
      d.innerHTML = `
        <div style="display:flex; justify-content:space-between; font-size:13px; margin-bottom:4px;">
          <span><span class="dot" style="display:inline-block; background:${cleanColor(it.color)}; margin-right:6px;"></span><strong>${esc(it.label)}</strong></span>
          <span style="font-family:var(--mono); font-weight:700;">${fmtDur(it.minutes)} (${Math.round(it.percent)}%)</span>
        </div>
        <div class="bar"><div style="width:${Math.max(4, it.percent)}%; background:${cleanColor(it.color)}"></div></div>
      `;
      bd.appendChild(d);
    });
  }

  // 7-day chart
  const b7 = $('bars-7d');
  b7.innerHTML = '';
  const max7 = Math.max(60, ...stats.last7.map((d) => (d.cfMinutes || 0) + (d.customMinutes || 0)));
  stats.last7.forEach((d) => {
    const cfPct = Math.round(((d.cfMinutes || 0) / max7) * 100);
    const cuPct = Math.round(((d.customMinutes || 0) / max7) * 100);
    const col = document.createElement('div');
    col.className = 'b7-col';
    col.innerHTML = `
      <div class="b7-stack" title="${esc(d.date)}: ${fmtDur((d.cfMinutes||0)+(d.customMinutes||0))}">
        ${d.cfMinutes ? `<div style="height:${Math.max(4, cfPct)}%; background:#f59e0b;"></div>` : ''}
        ${d.customMinutes ? `<div style="height:${Math.max(4, cuPct)}%; background:#38bdf8;"></div>` : ''}
      </div>
      <div class="b7-lbl">${esc((d.label || d.date.slice(8)).slice(0, 2))}</div>
    `;
    b7.appendChild(col);
  });

  // Recent sessions
  const sl = $('sessions-list');
  sl.innerHTML = '';
  if (!stats.recentSessions.length) {
    sl.innerHTML = '<div style="color:var(--muted); font-size:13px; text-align:center; padding:8px 0;">No recent sessions.</div>';
  } else {
    stats.recentSessions.slice(0, 12).forEach((s) => {
      const row = document.createElement('div');
      row.className = 'row';
      row.innerHTML = `
        <span class="dot" style="background:${cleanColor(s.color)}"></span>
        <div style="flex:1; min-width:0;">
          <div style="font-weight:700; font-size:13px; white-space:nowrap; overflow:hidden; text-overflow:ellipsis;">${esc(s.title)}</div>
          <div style="font-size:11px; color:var(--muted);">${esc(s.studyDate)} · ${esc(s.category)}${s.notes ? ' · ' + esc(s.notes) : ''}</div>
        </div>
        <span style="font-family:var(--mono); font-weight:700; font-size:13px;">${fmtDur(s.minutes)}</span>
        <button class="btn xs" title="Delete session">✕</button>
      `;
      row.querySelector('button').onclick = () => deleteSession(s);
      sl.appendChild(row);
    });
  }

  // Queue
  if ($('q-sort').value !== db.queueSort) $('q-sort').value = db.queueSort || 'priority';
  const q = queueSearch.trim().toLowerCase();
  const filteredProbs = sortProblems(
    probs.filter((p) => {
      if (queueFilter === 'active' && p.status !== 'Todo' && p.status !== 'In Progress') return false;
      if (queueFilter === 'solved' && p.status !== 'Solved') return false;
      if (q && !String(p.name || '').toLowerCase().includes(q) && !String(p.key || '').toLowerCase().includes(q)) return false;
      return true;
    }),
    db.queueSort || 'priority',
    sc.planOrder,
    sc.shuffleSeed
  );
  $('q-count').textContent = String(filteredProbs.length);
  const ql = $('queue-list');
  ql.innerHTML = '';
  if (filteredProbs.length === 0) {
    ql.innerHTML = '<div style="color:var(--muted); font-size:13px; text-align:center; padding:12px 0;">No matching problems.</div>';
  } else {
    filteredProbs.slice(0, queueLimit).forEach((p) => {
      const stClass = p.status === 'In Progress' ? 'InProgress' : esc(p.status);
      const row = document.createElement('div');
      row.className = 'row' + (snap.kind !== 'topic' && snap.key === p.key ? ' active' : '');
      row.innerHTML = `
        <span style="font-family:var(--mono); font-weight:800; min-width:38px; color:${ratingCol(p.rating)}">${p.rating || '?'}</span>
        <div style="flex:1; min-width:0;">
          <div style="font-weight:700; color:${ratingCol(p.rating)}; white-space:nowrap; overflow:hidden; text-overflow:ellipsis;">${esc(p.name)}</div>
          <div style="display:flex; gap:6px; align-items:center; margin-top:3px; flex-wrap:wrap;">
            <button type="button" class="chip ${stClass} st-cycle">${esc(p.status)}</button>
            <span style="font-size:11px; color:var(--muted);">${p.deadline ? 'Do ' + esc(p.deadline) : esc(p.key)}</span>
          </div>
        </div>
        <a class="btn sm" style="text-decoration:none;" href="${esc(safeURL(p.problemUrl))}" target="_blank" rel="noopener">↗</a>
        <button type="button" class="btn primary sm p-load">▶</button>
      `;
      row.querySelector('.st-cycle').onclick = () => cycleProblemStatus(p);
      row.querySelector('.p-load').onclick = () => loadProblemInTimer(p);
      ql.appendChild(row);
    });
    if (filteredProbs.length > queueLimit) {
      const moreBtn = document.createElement('button');
      moreBtn.type = 'button';
      moreBtn.className = 'btn sm';
      moreBtn.style.width = '100%';
      moreBtn.textContent = `Show all (${filteredProbs.length})`;
      moreBtn.onclick = () => { queueLimit = filteredProbs.length; renderAll(); };
      ql.appendChild(moreBtn);
    }
  }

  // Sync tab
  $('sync-status-text').innerHTML = `
    <div><strong>Active Mode:</strong> ${isUsingLiveLAN() ? 'LAN Live PC' : (db.cloudToken && db.cloudGistId ? 'Offline-First + Private GitHub Gist Cloud' : 'Local Offline Storage')}</div>
    <div style="color:var(--muted); margin-top:3px;"><strong>Last Sync:</strong> ${esc(db.lastSyncSummary || 'Not synced yet')} ${db.lastSyncAt ? '(' + esc(new Date(db.lastSyncAt).toLocaleString()) + ')' : ''}</div>
    ${db.lastSyncError ? `<div style="color:var(--red); margin-top:4px;"><strong>Error:</strong> ${esc(db.lastSyncError)}</div>` : ''}
  `;
  const pq = pendingQueueCount();
  $('sync-pending-info').textContent = pq > 0 ? `${pq} offline change(s) queued to push when PC reconnects.` : '';

  const hasCloud = Boolean(db.cloudToken && db.cloudGistId);
  $('cloud-cfg-connected').classList.toggle('hidden', !hasCloud);
  $('cloud-cfg-form').classList.toggle('hidden', hasCloud);
  if (hasCloud) {
    $('cloud-gist-link').href = 'https://gist.github.com/' + encodeURIComponent(db.cloudGistId);
    $('cloud-gist-link').textContent = db.cloudGistId.slice(0, 12) + '…';
  }
  if (document.activeElement !== $('cfg-goal-min')) {
    $('cfg-goal-min').value = String(db.snapshot.settings?.goalStudyMin || 120);
  }
  $('lan-cfg-card').classList.toggle('hidden', window.location.protocol === 'https:');
  if (document.activeElement !== $('cfg-lan-token')) {
    $('cfg-lan-token').value = db.lanToken || '';
  }

  renderClock();
}

// --- Actions ---
function deleteSession(s) {
  const nowISO = new Date(syncedNowMs()).toISOString();
  const cid = s.clientId || sessKey(s);
  db.snapshot.studySessions = db.snapshot.studySessions.filter((x) => sessKey(x) !== cid);
  if (s.refKey && s.minutes > 0) {
    if (s.kind === 'topic') {
      const t = db.snapshot.studyTopics.find((x) => x.id === s.refKey);
      if (t) { t.totalMinutes = Math.max(0, (t.totalMinutes || 0) - s.minutes); t.updatedAt = nowISO; }
    } else {
      const p = db.snapshot.problems.find((x) => x.key === s.refKey);
      if (p) { p.timeMinutes = Math.max(0, (p.timeMinutes || 0) - s.minutes); p.updatedAt = nowISO; }
    }
  }
  if (s.clientId) {
    db.snapshot.tombstones = (db.snapshot.tombstones || []).filter((tb) => !(tb.entityType === 'session' && tb.entityKey === s.clientId));
    db.snapshot.tombstones.push({ entityType: 'session', entityKey: s.clientId, deletedAt: nowISO });
    if (isLANOriginCapable()) {
      if (lanOnline) {
        void lanFetch('/api/sync/push', { method: 'POST', body: JSON.stringify({ deletedSessionClientIds: [s.clientId] }) }).then(() => pollLAN());
      } else {
        db.pendingLanQueue.deletedSessionClientIds.push(s.clientId);
      }
    }
  }
  db.snapshot.updatedAt = nowISO;
  saveDB();
  scheduleCloudSync();
  renderAll();
  showToast('Deleted session');
}

async function cycleProblemStatus(p) {
  const order = { 'Todo': 'In Progress', 'In Progress': 'Solved', 'Solved': 'Todo', 'Skipped': 'Todo' };
  const next = order[p.status] || 'Todo';
  const nowISO = new Date(syncedNowMs()).toISOString();
  const solvedAt = next === 'Solved' ? (p.solvedAt || nowISO) : '';
  p.status = next;
  p.solvedAt = solvedAt;
  p.updatedAt = nowISO;
  const localP = db.snapshot.problems.find((x) => x.key === p.key);
  if (localP) {
    localP.status = next; localP.solvedAt = solvedAt; localP.updatedAt = nowISO;
  }
  if (isLANOriginCapable()) {
    db.pendingLanQueue.problemStatuses = (db.pendingLanQueue.problemStatuses || []).filter((x) => x.key !== p.key);
    db.pendingLanQueue.problemStatuses.push({ key: p.key, status: next, solvedAt, updatedAt: nowISO });
    if (lanOnline) {
      try { await flushPendingLANQueue(); await pollLAN(); } catch {}
    }
  }
  saveDB();
  scheduleCloudSync();
  renderAll();
  showToast(`${p.name} → ${next}`);
}

async function loadProblemInTimer(p) {
  if (isUsingLiveLAN()) {
    try {
      await lanFetch('/api/timer/select', { method: 'POST', body: JSON.stringify({ kind: 'problem', key: p.key }) });
      switchTab('timer');
      await pollLAN();
      showToast('Loaded ' + p.name);
    } catch (e) { showToast(e.message); }
  } else {
    if (db.localTimer.startedAt && db.localTimer.key !== p.key) return showToast('Pause or reset active timer first');
    db.localTimer.kind = 'problem'; db.localTimer.key = p.key; db.localTimer.elapsedMs = 0; db.localTimer.startedAt = null;
    touchLocalTimer(); switchTab('timer'); renderAll();
    showToast('Loaded ' + p.name);
  }
}

function switchTab(tab) {
  activeTab = tab;
  ['timer', 'today', 'queue', 'sync'].forEach((t) => $('tab-' + t).classList.toggle('hidden', t !== tab));
  document.querySelectorAll('.nav-btn').forEach((b) => b.classList.toggle('active', b.dataset.tab === tab));
}

// Color swatches
const swatchesEl = $('nt-colors');
TOPIC_COLORS.forEach((col, i) => {
  const btn = document.createElement('button');
  btn.type = 'button';
  btn.className = 'swatch' + (i === 0 ? ' active' : '');
  btn.style.background = col;
  btn.onclick = () => {
    newTopicColor = col;
    swatchesEl.querySelectorAll('.swatch').forEach((s) => s.classList.remove('active'));
    btn.classList.add('active');
  };
  swatchesEl.appendChild(btn);
});

// Event bindings
document.querySelectorAll('.nav-btn').forEach((b) => { b.onclick = () => switchTab(b.dataset.tab); });
$('setup-tab-cloud').onclick = () => {
  $('setup-tab-cloud').classList.add('active'); $('setup-tab-lan').classList.remove('active');
  $('setup-cloud-pane').classList.remove('hidden'); $('setup-lan-pane').classList.add('hidden');
};
$('setup-tab-lan').onclick = () => {
  $('setup-tab-lan').classList.add('active'); $('setup-tab-cloud').classList.remove('active');
  $('setup-lan-pane').classList.remove('hidden'); $('setup-cloud-pane').classList.add('hidden');
};

$('setup-cloud-btn').onclick = async () => {
  $('setup-err').textContent = '';
  $('setup-cloud-btn').disabled = true;
  try {
    await connectCloud($('setup-gh-token').value, $('setup-gh-gist').value);
    renderAll();
  } catch (e) { $('setup-err').textContent = e.message; }
  finally { $('setup-cloud-btn').disabled = false; }
};

$('setup-offline-btn').onclick = () => {
  db.mode = 'local';
  db.setupDismissed = true;
  ensureStarterTopicsIfLocalOnly();
  saveDB();
  renderAll();
};

$('setup-lan-btn').onclick = () => {
  const tok = $('setup-lan-token').value.trim().toUpperCase();
  if (!tok) return;
  db.lanToken = tok;
  db.mode = 'lan';
  db.setupDismissed = true;
  localStorage.setItem(LEGACY_LAN_KEY, tok);
  saveDB();
  renderAll();
  void pollLAN();
};

$('mode-up').onclick = async () => {
  if (isUsingLiveLAN()) { await lanFetch('/api/timer/mode', { method: 'POST', body: '{"mode":"up"}' }); await pollLAN(); }
  else { db.localTimer.mode = 'up'; touchLocalTimer(); renderAll(); }
};
$('mode-down').onclick = async () => {
  if (isUsingLiveLAN()) { await lanFetch('/api/timer/mode', { method: 'POST', body: '{"mode":"down"}' }); await pollLAN(); }
  else { db.localTimer.mode = 'down'; touchLocalTimer(); renderAll(); }
};
document.querySelectorAll('.preset').forEach((b) => {
  b.onclick = async () => {
    const min = Number(b.dataset.min);
    if (isUsingLiveLAN()) { await lanFetch('/api/timer/limit', { method: 'POST', body: JSON.stringify({ limitMin: min }) }); await pollLAN(); }
    else { db.localTimer.limitMin = min; touchLocalTimer(); renderAll(); }
  };
});

$('btn-toggle').onclick = async () => {
  if (isUsingLiveLAN()) {
    try { await lanFetch('/api/timer/toggle', { method: 'POST' }); await pollLAN(); } catch (e) { showToast(e.message); }
  } else {
    const lt = db.localTimer;
    if (!lt.key) return showToast('Select a topic or problem first');
    const nowMs = syncedNowMs();
    if (lt.startedAt) {
      lt.elapsedMs = (lt.elapsedMs || 0) + Math.max(0, nowMs - lt.startedAt);
      lt.startedAt = null;
    } else {
      lt.startedAt = nowMs;
      if (lt.kind !== 'topic') {
        const p = db.snapshot.problems.find((x) => x.key === lt.key);
        if (p && (!p.status || p.status === 'Todo')) {
          const nowISO = new Date(nowMs).toISOString();
          p.status = 'In Progress';
          p.updatedAt = nowISO;
          if (isLANOriginCapable()) {
            db.pendingLanQueue.problemStatuses = (db.pendingLanQueue.problemStatuses || []).filter((x) => x.key !== p.key);
            db.pendingLanQueue.problemStatuses.push({ key: p.key, status: 'In Progress', solvedAt: '', updatedAt: nowISO });
          }
        }
      }
    }
    touchLocalTimer(); renderAll();
  }
};

$('btn-reset').onclick = async () => {
  if (isUsingLiveLAN()) {
    try { await lanFetch('/api/timer/reset', { method: 'POST' }); await pollLAN(); } catch (e) { showToast(e.message); }
  } else {
    db.localTimer.elapsedMs = 0; db.localTimer.startedAt = null;
    touchLocalTimer(); renderAll();
  }
};

async function saveCurrentTimer(markSolved) {
  if (isUsingLiveLAN()) {
    try {
      const res = await lanFetch('/api/timer/save', { method: 'POST', body: JSON.stringify({ markSolved }) });
      showToast(res.markedSolved ? `Solved! ${res.title}` : `Saved +${res.minutesSaved}m (${res.title})`);
      await pollLAN();
    } catch (e) { showToast(e.message); }
    return;
  }
  const snap = getLocalTimerSnapshot();
  if (!snap.key) return;
  if (snap.totalMs < 30000 && !(markSolved && snap.kind !== 'topic')) {
    return showToast('Timer needs at least 30s before saving');
  }
  const mins = Math.max(snap.totalMs >= 30000 ? 1 : 0, Math.round(snap.totalMs / 60000));
  db.localTimer.elapsedMs = 0;
  db.localTimer.startedAt = null;
  if (mins > 0) {
    recordSessionLocally({
      kind: snap.kind, refKey: snap.key, title: snap.problemName,
      category: snap.category, color: snap.color, studyDate: todayISO(), minutes: mins, markSolved,
    });
  } else if (markSolved && snap.kind !== 'topic') {
    const p = db.snapshot.problems.find((x) => x.key === snap.key);
    if (p) await cycleProblemStatus({ ...p, status: 'In Progress' });
  }
  touchLocalTimer(); renderAll();
  showToast(markSolved ? `Solved! ${snap.problemName}` : `Saved +${mins}m (${snap.problemName})`);
}
$('btn-save').onclick = () => void saveCurrentTimer(false);
$('btn-save-solved').onclick = () => void saveCurrentTimer(true);

$('btn-new-topic-toggle').onclick = () => $('new-topic-box').classList.toggle('hidden');
$('nt-submit').onclick = async () => {
  const name = $('nt-name').value.trim();
  if (!name) return;
  const category = $('nt-cat').value.trim() || 'General';
  if (isUsingLiveLAN()) {
    try {
      const t = await lanFetch('/api/topics', { method: 'POST', body: JSON.stringify({ name, category, color: newTopicColor }) });
      await lanFetch('/api/timer/select', { method: 'POST', body: JSON.stringify({ kind: 'topic', key: t.id }) });
      $('nt-name').value = ''; $('new-topic-box').classList.add('hidden');
      await pollLAN();
      showToast('Created & selected ' + t.name);
    } catch (e) { showToast(e.message); }
  } else {
    const nowISO = new Date().toISOString();
    const slug = name.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '').slice(0, 20) || 'custom';
    const t = {
      id: `topic:${slug}-${Date.now().toString(36)}`, name, category, color: newTopicColor,
      totalMinutes: 0, archived: false, createdAt: nowISO, updatedAt: nowISO,
    };
    db.snapshot.studyTopics.unshift(t);
    if (isLANOriginCapable()) db.pendingLanQueue.topics.push(t);
    if (!db.localTimer.startedAt) {
      db.localTimer.kind = 'topic'; db.localTimer.key = t.id; db.localTimer.elapsedMs = 0;
      touchLocalTimer();
    } else {
      saveDB(); scheduleCloudSync();
    }
    $('nt-name').value = ''; $('new-topic-box').classList.add('hidden');
    renderAll();
    showToast('Created ' + t.name);
  }
};

$('btn-quick-log-toggle').onclick = () => $('quick-log-box').classList.toggle('hidden');
$('ql-target').onchange = () => $('ql-custom').classList.toggle('hidden', $('ql-target').value !== '__custom__');
document.querySelectorAll('.ql-chip').forEach((b) => { b.onclick = () => { $('ql-min').value = b.dataset.m; }; });
$('ql-submit').onclick = async () => {
  const sel = $('ql-target').value;
  const mins = Number($('ql-min').value) || 0;
  const studyDate = $('ql-date').value || todayISO();
  const notes = $('ql-notes').value.trim();
  if (mins <= 0) return showToast('Enter minutes > 0');

  let kind = 'topic', refKey = '', title = $('ql-custom').value.trim(), category = 'Study', color = '#38bdf8';
  if (sel !== '__custom__' && sel.includes('|')) {
    const idx = sel.indexOf('|');
    kind = sel.slice(0, idx);
    refKey = sel.slice(idx + 1);
    if (kind === 'topic') {
      const t = db.snapshot.studyTopics.find((x) => x.id === refKey);
      if (t) { title = t.name; category = t.category; color = t.color; }
    } else {
      const p = db.snapshot.problems.find((x) => x.key === refKey);
      if (p) { title = p.name; category = 'Codeforces'; color = '#f59e0b'; }
    }
  }
  if (!title && !refKey) return showToast('Enter a subject name');

  if (isUsingLiveLAN()) {
    try {
      const sess = await lanFetch('/api/sessions', {
        method: 'POST',
        body: JSON.stringify({ clientId: genId('mob'), kind, refKey, title, category, color, studyDate, minutes: mins, notes }),
      });
      $('ql-notes').value = ''; $('ql-custom').value = ''; $('quick-log-box').classList.add('hidden');
      showToast(`Logged ${fmtDur(sess.minutes)} on ${sess.title}`);
      await pollLAN();
    } catch (e) { showToast(e.message); }
  } else {
    const sess = recordSessionLocally({ kind, refKey, title, category, color, studyDate, minutes: mins, notes });
    $('ql-notes').value = ''; $('ql-custom').value = ''; $('quick-log-box').classList.add('hidden');
    renderAll();
    showToast(`Logged ${fmtDur(sess.minutes)} on ${sess.title}`);
  }
};

$('q-search').oninput = (e) => { queueSearch = e.target.value; queueLimit = 200; renderAll(); };
$('q-sort').onchange = (e) => {
  db.queueSort = e.target.value || 'priority';
  queueLimit = 200;
  saveDB();
  renderAll();
};
document.querySelectorAll('.q-filter').forEach((b) => {
  b.onclick = () => {
    queueFilter = b.dataset.f;
    queueLimit = 200;
    document.querySelectorAll('.q-filter').forEach((x) => x.classList.toggle('active', x.dataset.f === queueFilter));
    renderAll();
  };
});

async function runManualSync() {
  $('hdr-sync-btn').disabled = true;
  $('btn-sync-now').disabled = true;
  try {
    if (isLANOriginCapable()) {
      await pollLAN();
      if (lanOnline) {
        const res = await lanFetch('/api/sync', { method: 'POST' });
        showToast(res.summary || 'PC Synced');
        await pollLAN();
      }
    }
    if (db.cloudToken && db.cloudGistId) {
      await syncCloudNow({ silent: false, pollOnly: false });
    }
  } catch (e) { showToast(e.message); }
  finally {
    $('hdr-sync-btn').disabled = false;
    $('btn-sync-now').disabled = false;
  }
}
$('hdr-sync-btn').onclick = runManualSync;
$('btn-sync-now').onclick = runManualSync;

$('btn-cloud-connect').onclick = async () => {
  $('btn-cloud-connect').disabled = true;
  try {
    await connectCloud($('cfg-gh-token').value, $('cfg-gh-gist').value);
    $('cfg-gh-token').value = '';
    renderAll();
  } catch (e) { showToast(e.message); }
  finally { $('btn-cloud-connect').disabled = false; }
};

$('btn-cloud-disconnect').onclick = () => {
  db.cloudToken = '';
  db.cloudGistId = '';
  db.lastCloudEtag = '';
  db.lastSyncedSig = '';
  db.lastSyncError = '';
  if (db.mode === 'cloud') db.mode = isLANOriginCapable() ? 'lan' : 'local';
  saveDB();
  renderAll();
  showToast('Cloud Sync disconnected (local data kept)');
};

$('btn-save-goal').onclick = () => {
  const m = Math.max(15, Math.min(960, Number($('cfg-goal-min').value) || 120));
  db.snapshot.settings = db.snapshot.settings || {};
  db.snapshot.settings.goalStudyMin = m;
  db.snapshot.settings.updatedAt = new Date(syncedNowMs()).toISOString();
  saveDB();
  scheduleCloudSync();
  renderAll();
  showToast(`Daily study goal set to ${fmtDur(m)}`);
};

$('btn-save-lan').onclick = () => {
  const tok = $('cfg-lan-token').value.trim().toUpperCase();
  if (!tok) return;
  db.lanToken = tok;
  localStorage.setItem(LEGACY_LAN_KEY, tok);
  saveDB();
  void pollLAN();
  showToast('Updated LAN token');
};

$('btn-export-json').onclick = () => {
  const blob = new Blob([JSON.stringify(normalizeSnapshot(db.snapshot), null, 2)], { type: 'application/json' });
  const a = document.createElement('a');
  a.href = URL.createObjectURL(blob);
  a.download = `upsolve-mobile-backup-${todayISO()}.json`;
  a.click();
};
$('btn-import-json').onclick = () => $('import-file').click();
$('import-file').onchange = async (e) => {
  const file = e.target.files?.[0];
  if (!file) return;
  try {
    const parsed = JSON.parse(await file.text());
    db.snapshot = mergeSnapshots(db.snapshot, parsed, db.deviceId);
    saveDB();
    scheduleCloudSync();
    renderAll();
    showToast('Imported & merged JSON backup');
  } catch (err) { showToast('Invalid JSON: ' + err.message); }
  e.target.value = '';
};

// PWA Install & Service Worker
if ('serviceWorker' in navigator && (window.location.protocol === 'https:' || window.location.hostname === 'localhost' || window.location.hostname === '127.0.0.1')) {
  window.addEventListener('load', () => {
    navigator.serviceWorker.register('./sw.js').catch(() => {});
  });
}
window.addEventListener('beforeinstallprompt', (e) => {
  e.preventDefault();
  deferredInstallPrompt = e;
  $('install-banner').classList.remove('hidden');
});
$('install-btn').onclick = async () => {
  if (!deferredInstallPrompt) return;
  deferredInstallPrompt.prompt();
  await deferredInstallPrompt.userChoice;
  deferredInstallPrompt = null;
  $('install-banner').classList.add('hidden');
};
$('install-dismiss').onclick = () => $('install-banner').classList.add('hidden');

// Auto sync hooks
window.addEventListener('online', () => {
  updateConnPill();
  if (db.cloudToken && db.cloudGistId) void syncCloudNow({ silent: true, pollOnly: true });
  if (isLANOriginCapable()) void pollLAN();
});
window.addEventListener('offline', updateConnPill);
document.addEventListener('visibilitychange', () => {
  if (!document.hidden && db.cloudToken && db.cloudGistId) {
    void syncCloudNow({ silent: true, pollOnly: true });
  }
});

// Init
parseIncomingParams();
if (!db.setupDismissed && window.location.protocol !== 'https:' && isLANOriginCapable()) {
  db.setupDismissed = true;
}
if (db.setupDismissed && db.mode === 'local') ensureStarterTopicsIfLocalOnly();
renderAll();

setInterval(renderClock, 250);
setInterval(() => {
  if (isLANOriginCapable()) void pollLAN();
}, 1500);
setInterval(() => {
  if (!document.hidden && db.cloudToken && db.cloudGistId && !isUsingLiveLAN()) {
    void syncCloudNow({ silent: true, pollOnly: true });
  }
}, 5000);
if (isLANOriginCapable()) void pollLAN();
if (db.cloudToken && db.cloudGistId) void syncCloudNow({ silent: true, pollOnly: false });
