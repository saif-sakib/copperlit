// Copperlit PWA Controller (offline-first storage, LAN PC remote, GitHub Gist sync, UI)

// Stable identifiers let installed phone apps and paired desktops share data across updates.
const DB_KEY = 'upsolve_pwa_v1';
const LEGACY_LAN_KEY = 'upsolve_remote_token';
const GIST_FILE = 'upsolve-tracker-sync.json';
const TOPIC_COLORS = [
  ['Blue', '#38bdf8'], ['Purple', '#a855f7'], ['Green', '#22c55e'],
  ['Amber', '#f59e0b'], ['Pink', '#ec4899'], ['Red', '#ef4444'],
];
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

function fmtHoursShort(mins) {
  mins = Math.max(0, Math.round(mins || 0));
  if (mins === 0) return '';
  if (mins < 60) return mins + 'm';
  const h = mins / 60;
  return (Number.isInteger(h) ? h : h.toFixed(1)) + 'h';
}

function fmtDueShort(iso) {
  if (!iso) return '';
  const parts = String(iso).split('-').map(Number);
  if (parts.length !== 3 || parts.some(Number.isNaN)) return String(iso);
  return new Date(parts[0], parts[1] - 1, parts[2]).toLocaleDateString(undefined, { month: 'short', day: 'numeric' });
}

function dueState(iso, status) {
  if (!iso || status === 'Solved' || status === 'Skipped') return '';
  const t = todayISO();
  if (iso < t) return 'overdue';
  if (iso === t) return 'today';
  return '';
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

let mobileAudioCtx = null;
function getMobileAudioContext() {
  try {
    const Ctx = window.AudioContext || window.webkitAudioContext;
    if (!Ctx) return null;
    if (!mobileAudioCtx) mobileAudioCtx = new Ctx();
    return mobileAudioCtx;
  } catch {
    return null;
  }
}

function unlockMobileAudio() {
  const ac = getMobileAudioContext();
  if (!ac) return;
  try {
    if (ac.state === 'suspended') void ac.resume().catch(() => {});
  } catch {}
}

function scheduleMobileTone(ac, freq, offsetSec, durationSec, peakGain, type) {
  const osc = ac.createOscillator();
  const gain = ac.createGain();
  osc.type = type;
  const start = ac.currentTime + offsetSec;
  osc.frequency.setValueAtTime(freq, start);
  osc.connect(gain);
  gain.connect(ac.destination);
  gain.gain.setValueAtTime(0.0001, start);
  gain.gain.exponentialRampToValueAtTime(Math.max(0.0002, peakGain), start + 0.012);
  gain.gain.exponentialRampToValueAtTime(0.0001, start + durationSec);
  osc.start(start);
  osc.stop(start + durationSec + 0.02);
}

function runMobileAudio(fn) {
  const ac = getMobileAudioContext();
  if (!ac) return;
  const invoke = () => {
    try { fn(ac); } catch {}
  };
  try {
    if (ac.state === 'suspended') void ac.resume().then(invoke).catch(() => {});
    else invoke();
  } catch {}
}

function playMobileFanfare(grand) {
  runMobileAudio((ac) => {
    if (grand) {
      scheduleMobileTone(ac, 523.25, 0.0, 0.18, 0.15, 'triangle');
      scheduleMobileTone(ac, 659.25, 0.08, 0.18, 0.15, 'triangle');
      scheduleMobileTone(ac, 783.99, 0.16, 0.18, 0.16, 'triangle');
      scheduleMobileTone(ac, 987.77, 0.24, 0.2, 0.16, 'triangle');
      scheduleMobileTone(ac, 261.63, 0.34, 0.82, 0.1, 'sine');
      scheduleMobileTone(ac, 392.0, 0.34, 0.82, 0.09, 'sine');
      scheduleMobileTone(ac, 1046.5, 0.34, 0.9, 0.21, 'triangle');
      scheduleMobileTone(ac, 1318.51, 0.36, 0.86, 0.1, 'sine');
      scheduleMobileTone(ac, 1567.98, 0.38, 0.88, 0.08, 'sine');
      scheduleMobileTone(ac, 2093.0, 0.48, 0.72, 0.045, 'sine');
    } else {
      scheduleMobileTone(ac, 523.25, 0.0, 0.24, 0.16, 'triangle');
      scheduleMobileTone(ac, 659.25, 0.09, 0.24, 0.16, 'triangle');
      scheduleMobileTone(ac, 783.99, 0.18, 0.26, 0.17, 'triangle');
      scheduleMobileTone(ac, 1046.5, 0.28, 0.58, 0.21, 'triangle');
      scheduleMobileTone(ac, 1318.51, 0.31, 0.5, 0.08, 'sine');
      scheduleMobileTone(ac, 1567.98, 0.35, 0.52, 0.06, 'sine');
    }
  });
}

function playMobileOvertimeChime() {
  if (db.soundEnabled === false) return;
  runMobileAudio((ac) => {
    scheduleMobileTone(ac, 329.63, 0.0, 0.5, 0.11, 'sine');
    scheduleMobileTone(ac, 659.25, 0.0, 0.34, 0.18, 'triangle');
    scheduleMobileTone(ac, 830.61, 0.11, 0.34, 0.18, 'triangle');
    scheduleMobileTone(ac, 987.77, 0.22, 0.38, 0.19, 'triangle');
    scheduleMobileTone(ac, 1318.51, 0.25, 0.36, 0.08, 'sine');
    scheduleMobileTone(ac, 659.25, 0.56, 0.66, 0.11, 'sine');
    scheduleMobileTone(ac, 987.77, 0.56, 0.66, 0.18, 'triangle');
    scheduleMobileTone(ac, 1318.51, 0.56, 0.66, 0.11, 'sine');
  });
}

const MOBILE_CUE_NOTES = {
  start: [[659.25, 0.0, 0.11, 0.11, 'sine'], [880.0, 0.07, 0.16, 0.12, 'sine']],
  pause: [[880.0, 0.0, 0.11, 0.1, 'sine'], [659.25, 0.07, 0.16, 0.1, 'sine']],
  reset: [[587.33, 0.0, 0.09, 0.085, 'sine'], [493.88, 0.06, 0.12, 0.085, 'sine']],
  save: [[783.99, 0.0, 0.13, 0.12, 'triangle'], [1046.5, 0.09, 0.22, 0.13, 'sine']],
  status: [[739.99, 0.0, 0.095, 0.085, 'sine']],
  task: [[880.0, 0.0, 0.12, 0.12, 'triangle'], [1174.66, 0.08, 0.22, 0.13, 'sine']],
};

function playMobileCue(cue) {
  if (db.soundEnabled === false) return;
  const notes = MOBILE_CUE_NOTES[cue];
  if (!notes) return;
  runMobileAudio((ac) => {
    for (const [freq, offset, dur, gain, wave] of notes) {
      scheduleMobileTone(ac, freq, offset, dur, gain, wave);
    }
  });
}

let confettiAnimId = 0;
function launchMobileConfetti(grand) {
  if (window.matchMedia?.('(prefers-reduced-motion: reduce)').matches) return;
  const canvas = $('celebrate-canvas');
  const ctx = canvas?.getContext?.('2d');
  if (!canvas || !ctx) return;

  if (confettiAnimId) cancelAnimationFrame(confettiAnimId);
  const dpr = Math.min(2, window.devicePixelRatio || 1);
  const w = window.innerWidth || 390;
  const h = window.innerHeight || 844;
  canvas.width = Math.floor(w * dpr);
  canvas.height = Math.floor(h * dpr);
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
  canvas.classList.remove('hidden');

  const colors = ['#22c55e', '#4ade80', '#facc15', '#f59e0b', '#38bdf8', '#a855f7', '#ec4899'];
  const particles = [];
  const count = grand ? 64 : 44;
  for (let i = 0; i < count; i++) {
    const left = i % 2 === 0;
    const angle = left ? -Math.PI * (0.26 + Math.random() * 0.2) : -Math.PI * (0.54 + Math.random() * 0.2);
    const speed = h * (0.7 + Math.random() * 0.45);
    particles.push({
      x: left ? w * (0.08 + Math.random() * 0.14) : w * (0.78 + Math.random() * 0.14),
      y: h + 8,
      vx: Math.cos(angle) * speed,
      vy: Math.sin(angle) * speed,
      size: 6 + Math.random() * 4,
      color: colors[i % colors.length],
      rot: Math.random() * Math.PI * 2,
      vRot: (Math.random() - 0.5) * 14,
      age: 0,
      maxLife: 1.8 + Math.random() * 0.9,
    });
  }

  let last = performance.now();
  const step = (ts) => {
    const dt = Math.min(0.05, Math.max(0.001, (ts - last) / 1000));
    last = ts;
    ctx.clearRect(0, 0, w, h);
    let any = false;
    for (let i = particles.length - 1; i >= 0; i--) {
      const p = particles[i];
      p.age += dt;
      if (p.age >= p.maxLife || p.y > h + 30) {
        particles.splice(i, 1);
        continue;
      }
      any = true;
      p.vx *= 0.985;
      p.vy = p.vy * 0.985 + 560 * dt;
      p.x += p.vx * dt;
      p.y += p.vy * dt;
      p.rot += p.vRot * dt;
      const ratio = p.age / p.maxLife;
      ctx.save();
      ctx.globalAlpha = ratio > 0.72 ? Math.max(0, 1 - (ratio - 0.72) / 0.28) : 1;
      ctx.translate(p.x, p.y);
      ctx.rotate(p.rot);
      ctx.fillStyle = p.color;
      ctx.fillRect(-p.size * 0.5, -p.size * 0.3, p.size, p.size * 0.6);
      ctx.restore();
    }
    if (any) {
      confettiAnimId = requestAnimationFrame(step);
    } else {
      confettiAnimId = 0;
      ctx.clearRect(0, 0, w, h);
      canvas.classList.add('hidden');
    }
  };
  confettiAnimId = requestAnimationFrame(step);
}

function computeMobileSolveProgress() {
  const live = isUsingLiveLAN() ? lanState : null;
  const probs = live?.problems || db.snapshot.problems || [];
  const solvedAllTime = live?.stats?.solvedAllTime ?? probs.filter((p) => p.status === 'Solved').length;
  const localStats = live?.stats ? null : computeLocalStats();
  const solvedToday = live?.stats?.solvedToday ?? localStats.solvedToday;
  const goalDay = Math.max(1, live?.stats?.goalDay ?? db.snapshot.settings?.goalDay ?? 2);
  return { solvedToday, goalDay, solvedAllTime };
}

function celebrateSolvedMobile(problems, minutesSaved = 0, forcePreview = false) {
  if (!problems?.length || (!forcePreview && db.celebrationsEnabled === false)) return;
  const prog = computeMobileSolveProgress();
  const maxRating = Math.max(0, ...problems.map((p) => Number(p.rating) || 0));
  const goalMet = prog.solvedToday >= prog.goalDay && (prog.solvedToday - problems.length) < prog.goalDay;
  const milestone = [1, 5, 10, 25, 50, 100, 150, 200, 250, 300, 500, 1000].includes(prog.solvedAllTime);
  const grand = goalMet || problems.length > 1 || maxRating >= 1900 || milestone;

  if (db.soundEnabled !== false) playMobileFanfare(grand);
  if (typeof navigator !== 'undefined' && navigator.vibrate) {
    try { navigator.vibrate([30, 40, 60]); } catch {}
  }
  launchMobileConfetti(grand);

  const banner = $('celebrate-banner');
  if (!banner) return;
  const icon = goalMet ? '🏆' : milestone ? '🌟' : maxRating >= 1900 ? '⚡' : '🎉';
  const headline = goalMet
    ? 'Daily Goal Crushed!'
    : milestone
      ? (prog.solvedAllTime === 1 ? 'First Problem Solved!' : `${prog.solvedAllTime} Problems Solved!`)
      : problems.length > 1
        ? `${problems.length} Problems Solved!`
        : 'Accepted! Nicely done!';
  const subtitle = minutesSaved > 0
    ? `+${fmtDur(minutesSaved)} focused work logged.`
    : goalMet
      ? `${prog.solvedToday}/${prog.goalDay} solved today — pace locked in!`
      : 'Momentum builds one AC at a time.';
  const lead = problems[0];
  const extra = problems.length > 1 ? ` +${problems.length - 1} more` : '';

  banner.className = 'celebrate-banner' + (grand ? ' grand' : '');
  banner.innerHTML = `
    <div class="celebrate-top">
      <div class="celebrate-ico" aria-hidden="true">${icon}</div>
      <div style="flex:1; min-width:0;">
        <div class="celebrate-title">${esc(headline)}</div>
        <div class="celebrate-sub">${esc(subtitle)}</div>
      </div>
    </div>
    <div class="celebrate-prob">
      <span class="celebrate-prob-name" style="color:${ratingCol(lead.rating)}">${esc(lead.name || lead.key)}${esc(extra)}</span>
      <span style="font-family:var(--mono); font-size:12px; color:${ratingCol(lead.rating)}">${Number(lead.rating) || ''}</span>
    </div>
    <div class="celebrate-pills">
      <span class="celebrate-pill ${prog.solvedToday >= prog.goalDay ? 'ok' : ''}">✓ Today ${prog.solvedToday}/${prog.goalDay}</span>
      <span class="celebrate-pill">★ ${prog.solvedAllTime} solved</span>
    </div>
  `;
  banner.onclick = () => banner.classList.add('hidden');
  clearTimeout(banner._t);
  banner._t = setTimeout(() => banner.classList.add('hidden'), grand ? 5200 : 4200);
}

function readStorage(key) {
  try { return localStorage.getItem(key); } catch { return null; }
}

function emptyTimer() {
  return { kind: 'topic', key: '', mode: 'up', limitMin: 30, elapsedMs: 0, startedAt: null, rev: 0, updatedAt: '', updatedBy: '' };
}

function loadDB() {
  let d = null;
  try { d = JSON.parse(readStorage(DB_KEY) || 'null'); } catch {}
  const nowISO = new Date().toISOString();
  if (!d || typeof d !== 'object' || Array.isArray(d)) {
    d = {
      mode: 'local',
      setupDismissed: false,
      deviceId: genId('mobile'),
      cloudToken: '',
      cloudGistId: '',
      lastCloudEtag: '',
      clockOffsetMs: 0,
      maxTimerRev: 0,
      lastSyncError: '',
      lanToken: readStorage(LEGACY_LAN_KEY) || '',
      queueSort: 'priority',
      lastSyncAt: '',
      lastSyncSummary: '',
      soundEnabled: true,
      celebrationsEnabled: true,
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
      localTimer: emptyTimer(),
    };
  }
  d.snapshot = d.snapshot || {};
  d.snapshot.problems = Array.isArray(d.snapshot.problems) ? d.snapshot.problems : [];
  d.snapshot.studyTopics = Array.isArray(d.snapshot.studyTopics) ? d.snapshot.studyTopics : [];
  d.snapshot.studySessions = Array.isArray(d.snapshot.studySessions) ? d.snapshot.studySessions : [];
  d.snapshot.tombstones = Array.isArray(d.snapshot.tombstones) ? d.snapshot.tombstones : [];
  d.snapshot.settings = d.snapshot.settings || { goalStudyMin: 120, goalDay: 2, planOrder: 'newest', shuffleSeed: '', updatedAt: '' };
  d.pendingLanQueue = d.pendingLanQueue || { topics: [], sessions: [], problemStatuses: [], deletedSessionClientIds: [] };
  d.localTimer = d.localTimer || emptyTimer();
  if (typeof d.localTimer.rev !== 'number' || Number.isNaN(d.localTimer.rev)) d.localTimer.rev = 0;
  if (typeof d.localTimer.updatedAt !== 'string') d.localTimer.updatedAt = '';
  if (typeof d.localTimer.updatedBy !== 'string') d.localTimer.updatedBy = '';
  if (!d.queueSort) d.queueSort = 'priority';
  if (!d.lastCloudEtag) d.lastCloudEtag = '';
  delete d.lastSyncedSig;
  if (typeof d.clockOffsetMs !== 'number' || Number.isNaN(d.clockOffsetMs)) d.clockOffsetMs = 0;
  if (typeof d.maxTimerRev !== 'number' || Number.isNaN(d.maxTimerRev)) d.maxTimerRev = 0;
  if (typeof d.lastSyncError !== 'string') d.lastSyncError = '';
  if (typeof d.celebrationsEnabled !== 'boolean') d.celebrationsEnabled = true;
  if (typeof d.soundEnabled !== 'boolean') d.soundEnabled = d.celebrationsEnabled !== false;
  if (!d.deviceId) d.deviceId = genId('mobile');
  return d;
}

function saveDB() {
  try {
    localStorage.setItem(DB_KEY, JSON.stringify(db));
    storageError = '';
  } catch {
    storageError = 'Device storage could not save your latest changes. Export a backup from Sync.';
  }
}

function ensureStarterTopicsIfLocalOnly() {
  if (db.snapshot.studyTopics.length > 0) return;
  const hasTopicTombstone = db.snapshot.tombstones.some((t) => t.entityType === 'topic');
  if (hasTopicTombstone) return;
  const nowISO = new Date().toISOString();
  db.snapshot.studyTopics = STARTER_TOPICS.map((t) => ({ ...t, createdAt: nowISO, updatedAt: nowISO }));
  saveDB();
}

let storageError = '';
let db = loadDB();
let lanState = null;
let lanLastPollAt = performance.now();
let lanOnline = false;
let lanPoll = null;
let lanPollAgain = false;
let lanPollTimeout;
let phoneRoutineKey = '';
let phoneRoutineRequest = '';
let clockTimeout;
const OVERTIME_REMINDER_MS = 30 * 60000;
let overtimeAlarmTimeout = 0;
let overtimeNotifiedSig = '';
let overtimeAlertBucket = 0;
let cloudDirty = true;
let activeTab = 'timer';
let queueFilter = 'active';
let queueSearch = '';
const QUEUE_PAGE_SIZE = 50;
let queuePage = 0;
let newTopicColor = '#38bdf8';
let syncInFlight = false;
let syncPendingAgain = false;
let syncPendingOpts = { silent: true, pollOnly: true };
let cloudSyncDebounce = null;
let deferredInstallPrompt = null;
let confirmSessionKey = '';
let confirmSessionTimer = 0;
let confirmDisconnect = false;
let confirmDisconnectTimer = 0;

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
    if (url.protocol === 'http:') {
      db.lanToken = qTok.trim().toUpperCase();
      db.mode = 'lan';
      db.setupDismissed = true;
    }
    url.searchParams.delete('token');
    changedURL = true;
  }
  if (url.hash.startsWith('#cloud=')) {
    const encoded = url.hash.slice(7);
    url.hash = '';
    changedURL = true;
    try {
      if (!window.isSecureContext) throw new Error('Cloud pairing requires a secure connection');
      let b64 = encoded.replace(/-/g, '+').replace(/_/g, '/');
      while (b64.length % 4) b64 += '=';
      const bin = atob(b64);
      const bytes = new Uint8Array(bin.length);
      for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i);
      const json = new TextDecoder().decode(bytes);
      const payload = JSON.parse(json);
      if (typeof payload?.t === 'string' && typeof payload?.g === 'string' && payload.t.trim() && payload.g.trim()) {
        if (db.cloudToken && db.cloudGistId) {
          if (db.cloudToken !== payload.t || db.cloudGistId !== payload.g) {
            showToast('Disconnect the current Gist before pairing a different one.');
          }
        } else {
          const form = db.setupDismissed ? 'cfg' : 'setup';
          if (db.setupDismissed) switchTab('sync');
          else $('setup-cloud-pane').open = true;
          $(form + '-gh-token').value = payload.t.trim();
          $(form + '-gh-gist').value = payload.g.trim();
        }
      }
    } catch {}
  }
  if (changedURL) {
    window.history.replaceState({}, '', url.pathname + url.search + url.hash);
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

async function readGistSnapshot(gist) {
  if (gist?.public !== false) throw new Error('Choose a secret GitHub Gist for sync.');
  const file = gist.files?.[GIST_FILE];
  let raw = file?.content || '';
  if (file?.truncated) {
    if (!file.raw_url) throw new Error('GitHub did not provide the full Gist.');
    const response = await fetch(file.raw_url, { cache: 'no-store', credentials: 'omit' });
    if (!response.ok) throw new Error('Could not download the full GitHub Gist.');
    raw = await response.text();
  }
  return raw.trim() ? parseSnapshot(raw) : null;
}

async function connectCloud(token, gistIdInput) {
  token = token.trim();
  let gistId = String(gistIdInput || '').trim();
  if (!token) throw new Error('GitHub PAT is required');
  await ghRequest('/gists?per_page=1', token);
  if (!gistId) {
    const list = await ghRequest('/gists?per_page=100', token);
    const found = (list || []).find((g) => !g.public && g.files?.[GIST_FILE]);
    if (found) gistId = found.id;
  }
  if (gistId) {
    await readGistSnapshot(await ghRequest('/gists/' + encodeURIComponent(gistId), token));
  } else {
    db.snapshot.timerState = isTouchedTimer(db.localTimer) ? normalizeTimerObj(db.localTimer) : null;
    const cRes = await ghFetchRaw('/gists', token, {
      method: 'POST',
      body: JSON.stringify({
        description: 'Copperlit Cloud Sync',
        public: false,
        files: { [GIST_FILE]: { content: JSON.stringify(normalizeSnapshot(db.snapshot), null, 2) } },
      }),
    });
    if (cRes.data?.updated_at) {
      const ms = Date.parse(cRes.data.updated_at);
      if (!Number.isNaN(ms)) calibrateClock(ms + 500, cRes.reqStartMs, cRes.reqEndMs);
    }
    gistId = cRes.data?.id;
    if (!gistId) throw new Error('GitHub did not return a Gist ID.');
  }
  db.cloudToken = token;
  db.cloudGistId = gistId;
  db.lastCloudEtag = '';
  db.lastSyncError = '';
  if (db.mode === 'local') db.mode = 'cloud';
  db.setupDismissed = true;
  saveDB();
  await syncCloudNow({ silent: false, pollOnly: false });
}

async function syncCloudNow(opts = {}) {
  const { silent = false, pollOnly = false } = opts;
  const token = db.cloudToken;
  const gistId = db.cloudGistId;
  if (!token || !gistId || navigator.onLine === false) return;
  if (syncInFlight) {
    syncPendingAgain = true;
    syncPendingOpts = {
      silent: syncPendingOpts.silent && silent,
      pollOnly: syncPendingOpts.pollOnly && pollOnly,
    };
    return;
  }
  const sameConnection = () => token === db.cloudToken && gistId === db.cloudGistId;
  syncInFlight = true;
  if (!pollOnly) updateConnPill();
  let redraw = !pollOnly;
  try {
    const headers = {};
    if (pollOnly && db.lastCloudEtag && !cloudDirty) headers['If-None-Match'] = db.lastCloudEtag;
    const path = '/gists/' + encodeURIComponent(gistId);
    const remote = await ghFetchRaw(path, token, { headers });
    if (!sameConnection()) return;
    if (remote.notModified) {
      if (db.lastSyncError) {
        db.lastSyncError = '';
        saveDB();
        redraw = true;
      }
      return;
    }
    const remoteSnap = await readGistSnapshot(remote.data);
    if (!sameConnection()) return;
    db.snapshot.timerState = isTouchedTimer(db.localTimer) ? normalizeTimerObj(db.localTimer) : null;
    const merged = mergeSnapshots(db.snapshot, remoteSnap || {}, db.deviceId);
    const mergedSig = snapshotBodySig(merged);
    const localChanged = snapshotBodySig(db.snapshot) !== mergedSig;
    const remoteNeedsPush = !remoteSnap || snapshotBodySig(remoteSnap) !== mergedSig;
    if (localChanged) {
      db.snapshot = merged;
      if (!timersEqual(merged.timerState, db.localTimer)) {
        db.localTimer = merged.timerState ? { ...merged.timerState } : emptyTimer();
      }
      db.maxTimerRev = Math.max(db.maxTimerRev || 0, merged.timerState?.rev || 0);
      ensureDefaultTimerTarget();
      saveDB();
      redraw = true;
    }

    // Publish the merge before awaiting the upload, so edits during PATCH stay local.
    cloudDirty = false;
    let etag = remote.etag || '';
    if (remoteNeedsPush) {
      const result = await ghFetchRaw(path, token, {
        method: 'PATCH',
        body: JSON.stringify({ files: { [GIST_FILE]: { content: JSON.stringify(merged) } } }),
      });
      if (!sameConnection()) return;
      etag = result.etag || '';
    }
    db.lastCloudEtag = etag;
    db.lastSyncAt = new Date(syncedNowMs()).toISOString();
    db.lastSyncSummary = remoteNeedsPush ? 'Synced & pushed to cloud' : (localChanged ? 'Updated from cloud' : 'Cloud up to date');
    db.lastSyncError = '';
    saveDB();
    if (!silent) showToast(db.lastSyncSummary);
  } catch (err) {
    if (!sameConnection()) return;
    cloudDirty = true;
    db.lastSyncError = err?.message || 'Cloud sync failed';
    saveDB();
    redraw = true;
    if (!silent) showToast('Cloud sync failed: ' + db.lastSyncError);
  } finally {
    syncInFlight = false;
    if (syncPendingAgain) {
      const nextOpts = syncPendingOpts;
      syncPendingAgain = false;
      syncPendingOpts = { silent: true, pollOnly: true };
      queueMicrotask(() => { void syncCloudNow(nextOpts); });
    }
    if (redraw) renderAll();
    else updateConnPill();
  }
}

function scheduleCloudSync(delayMs = 1500) {
  cloudDirty = true;
  if (!db.cloudToken || !db.cloudGistId || navigator.onLine === false) return;
  clearTimeout(cloudSyncDebounce);
  cloudSyncDebounce = setTimeout(() => { void syncCloudNow({ silent: true, pollOnly: false }); }, delayMs);
}

// --- LAN API & Offline Queue ---
async function lanFetch(path, opts = {}) {
  const controller = new AbortController();
  const t = setTimeout(() => controller.abort(), path === '/api/sync' ? 120000 : 4500);
  try {
    const res = await fetch(path, {
      ...opts,
      signal: controller.signal,
      headers: {
        'Content-Type': 'application/json',
        'X-Copperlit-Token': db.lanToken,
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
  const queue = db.pendingLanQueue;
  const sent = Object.fromEntries(Object.entries(queue).map(([kind, entries]) => [kind, entries.slice()]));
  const res = await lanFetch('/api/sync/push', { method: 'POST', body: JSON.stringify(sent) });
  // Only acknowledge entries that were in this request. New edits stay queued.
  for (const [kind, entries] of Object.entries(sent)) {
    const acknowledged = new Set(entries);
    queue[kind] = queue[kind].filter((entry) => !acknowledged.has(entry));
  }
  saveDB();
  showToast('Offline changes synced to PC');
  return res.state;
}

function cacheLANTimer(st) {
  lanLastPollAt = performance.now();
  if (db.lanTimerPending) return;
  const norm = normalizeTimerObj(st.timerState);
  if (timersEqual(db.snapshot.timerState, norm)) return;
  db.snapshot.timerState = norm;
  db.localTimer = norm ? { ...norm } : emptyTimer();
  db.maxTimerRev = Math.max(db.maxTimerRev || 0, norm?.rev || 0);
  saveDB();
}

function cacheLANState(st) {
  lanState = st;
  const local = db.snapshot;
  const hasCloud = Boolean(db.cloudToken && db.cloudGistId);
  if (hasCloud) {
    const topics = new Map(local.studyTopics.map((topic) => [topic.id, topic]));
    st.studyTopics.forEach((topic) => topics.set(topic.id, topic));
    local.studyTopics = Array.from(topics.values());

    const problems = new Map(local.problems.map((problem) => [problem.key, problem]));
    st.problems.forEach((problem) => problems.set(problem.key, problem));
    local.problems = Array.from(problems.values());
  } else {
    local.studyTopics = st.studyTopics;
    local.problems = st.problems;
  }
  Object.assign(local, mergeLANSessionHistory(local, st));
  if (st.stats?.goalStudyMin) local.settings.goalStudyMin = st.stats.goalStudyMin;
  if (st.planOrder) local.settings.planOrder = st.planOrder;
  if (typeof st.shuffleSeed === 'string') local.settings.shuffleSeed = st.shuffleSeed;
  cacheLANTimer(st);
  db.lastSyncAt = new Date(syncedNowMs()).toISOString();
  db.lastSyncSummary = st.lastSyncSummary || 'Connected to PC';
  saveDB();
}

function timerChanged(before, after) {
  return !timersEqual(before.timerState, after.timerState) ||
    before.timerSnapshot.problemName !== after.timerSnapshot.problemName ||
    before.timerSnapshot.overtime !== after.timerSnapshot.overtime;
}

async function pollLANOnce() {
  if (!isLANOriginCapable() || navigator.onLine === false) return;
  const wasLive = isUsingLiveLAN();
  try {
    const pushed = pendingQueueCount() > 0 ? await flushPendingLANQueue() : null;
    if (pendingQueueCount() > 0) {
      lanPollAgain = true;
      return;
    }
    const live = !pushed && lanState?.dataVersion ? await lanFetch('/api/live') : null;
    lanOnline = true;
    if (live && live.dataVersion === lanState.dataVersion) {
      const changed = timerChanged(lanState, live);
      Object.assign(lanState, live);
      cacheLANTimer(live);
      if (changed || !wasLive) renderAll();
      else if (activeTab === 'today') void refreshPhoneRoutine();
      return;
    }
    cacheLANState(pushed || await lanFetch('/api/state'));
    renderAll();
  } catch (err) {
    lanOnline = false;
    if (err.message === 'UNAUTHORIZED_LAN') $('setup-err').textContent = 'PC rejected pairing token.';
    if (wasLive || err.message === 'UNAUTHORIZED_LAN') renderAll();
    else updateConnPill();
  }
}

function pollLAN(runAgain = true) {
  if (lanPoll) {
    lanPollAgain ||= runAgain;
    return lanPoll;
  }
  lanPoll = (async () => {
    do {
      lanPollAgain = false;
      await pollLANOnce();
    } while (lanPollAgain);
  })().finally(() => { lanPoll = null; });
  return lanPoll;
}

function scheduleLANPoll(delay = 0) {
  clearTimeout(lanPollTimeout);
  if (document.hidden || !isLANOriginCapable() || navigator.onLine === false) return;
  lanPollTimeout = setTimeout(async () => {
    await pollLAN(false);
    scheduleLANPoll(lanOnline ? 2000 : 10000);
  }, delay);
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

  const isoOf = (d) => d.getFullYear() + '-' + String(d.getMonth() + 1).padStart(2, '0') + '-' + String(d.getDate()).padStart(2, '0');
  (db.snapshot.problems || []).forEach((p) => {
    if (p.status === 'Solved' && p.solvedAt) {
      const d = new Date(p.solvedAt);
      if (!Number.isNaN(d.getTime())) {
        const ds = p.solvedAt.length === 10 ? p.solvedAt : isoOf(d);
        activeDays.add(ds);
        if (ds === today) solvedToday++;
      }
    }
  });

  let streak = 0;
  let cursor = new Date(dToday.getFullYear(), dToday.getMonth(), dToday.getDate());
  if (!activeDays.has(isoOf(cursor))) cursor.setDate(cursor.getDate() - 1);
  while (activeDays.has(isoOf(cursor))) {
    streak++;
    cursor.setDate(cursor.getDate() - 1);
  }

  let best = 0;
  let previousDay = -Infinity;
  let run = 0;
  for (const date of [...activeDays].sort()) {
    const day = Date.parse(date);
    if (!Number.isFinite(day)) continue;
    run = day - previousDay === 86400000 ? run + 1 : 1;
    best = Math.max(best, run);
    previousDay = day;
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
    bestStudyStreak: Math.max(best, lanState?.stats?.bestStudyStreak || 0),
    solvedToday,
    todayBreakdown,
    last7,
    recentSessions,
  };
}

// --- Effective View State (Live LAN vs Offline/Cloud Local) ---
function isUsingLiveLAN() {
  return isLANOriginCapable() && lanOnline && Boolean(lanState) && !db.lanTimerPending && pendingQueueCount() === 0;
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
  lt.elapsedMs = 0;
  lt.startedAt = null;
  lt.key = '';
  const firstTopic = db.snapshot.studyTopics.find((t) => !t.archived);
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

function selectLocalTimer(kind, key) {
  const timer = db.localTimer;
  if (timer.kind === kind && timer.key === key) return true;
  if (timer.startedAt) {
    showToast('Pause or save the running timer before switching tasks');
    return false;
  }
  Object.assign(timer, { kind, key, elapsedMs: 0, startedAt: null });
  touchLocalTimer();
  return true;
}

function touchLocalTimer() {
  db.lanTimerPending = isLANOriginCapable() && Boolean(db.localTimer.startedAt || db.localTimer.elapsedMs > 0);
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
    const delta = s.running ? Math.max(0, performance.now() - lanLastPollAt) : 0;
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

function hasAnySyncConfigured() {
  return Boolean(isLANOriginCapable() || (db.cloudToken && db.cloudGistId));
}

// --- Render ---
function updateConnPill() {
  const pill = $('conn-pill');
  const sub = $('hdr-sub');
  const pq = pendingQueueCount();
  $('hdr-sync-btn')?.classList.toggle('hidden', !hasAnySyncConfigured());
  if (storageError) {
    pill.textContent = '⚠ STORAGE';
    pill.className = 'conn-pill err';
    sub.textContent = storageError;
  } else if (syncInFlight) {
    pill.textContent = '↻ SYNCING';
    pill.className = 'conn-pill cloud';
  } else if (isUsingLiveLAN()) {
    pill.textContent = '● PC LIVE';
    pill.className = 'conn-pill';
    sub.textContent = 'Connected to PC';
  } else if (isLANOriginCapable()) {
    pill.textContent = pq > 0 ? `◐ ${pq} QUEUED` : '◐ LOCAL TIMER';
    pill.className = 'conn-pill warn';
    if (!lanOnline) {
      if (!pq) pill.textContent = '◐ OFFLINE';
      sub.textContent = 'PC unreachable — saving locally';
    } else if (db.lanTimerPending) {
      sub.textContent = 'Save or reset the local timer to return to PC controls';
    } else {
      sub.textContent = 'Sending changes to PC';
    }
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

function renderClock(snap = currentTimerSnap()) {
  clearTimeout(clockTimeout);
  if (document.hidden || !db.setupDismissed) return;
  const isRunning = Boolean(snap.key && snap.running);
  $('nav-timer-dot')?.classList.toggle('hidden', !isRunning);

  const bar = $('running-bar');
  if (bar) {
    const showBar = activeTab !== 'timer' && isRunning;
    bar.classList.toggle('hidden', !showBar);
    if (showBar) {
      $('rb-dot').style.background = snap.kind === 'topic' ? cleanColor(snap.color) : '#f59e0b';
      $('rb-name').textContent = snap.problemName || snap.key;
      const rbClock = $('rb-clock');
      rbClock.textContent = (snap.overtime ? '+' : '') + fmtClock(snap.displayMs);
      rbClock.className = 'rb-clock' + (snap.overtime ? ' over' : '');
    }
  }

  if (snap.running) {
    const delay = 1000 - (snap.totalMs % 1000);
    clockTimeout = setTimeout(renderClock, Math.max(16, delay + 4));
  }
  if (activeTab !== 'timer') return;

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

function mobileOvertimeBucket(totalMs, limitMs) {
  if (totalMs < limitMs) return 0;
  return 1 + Math.floor((totalMs - limitMs) / OVERTIME_REMINDER_MS);
}

function triggerMobileOvertimeAlert(snap, bucket, overMin) {
  playMobileOvertimeChime();
  if (db.celebrationsEnabled !== false && typeof navigator !== 'undefined' && navigator.vibrate) {
    try { navigator.vibrate([120, 80, 120]); } catch {}
  }
  if (bucket >= 2) {
    const overLabel = fmtDur(overMin);
    showToast(snap.problemName ? `${snap.problemName} — +${overLabel} in overtime` : `+${overLabel} in overtime — still running`);
  } else {
    showToast(snap.problemName ? `${snap.problemName} — now counting overtime` : 'Countdown finished — now counting overtime');
  }
}

function scheduleMobileOvertimeWatch(snap = currentTimerSnap()) {
  clearTimeout(overtimeAlarmTimeout);
  overtimeAlarmTimeout = 0;
  if (!snap.key || snap.mode !== 'down') {
    overtimeNotifiedSig = '';
    overtimeAlertBucket = 0;
    return;
  }
  const sig = `${snap.kind}:${snap.key}:${snap.limitMin}`;
  const limitMs = (snap.limitMin || 30) * 60000;
  const bucket = mobileOvertimeBucket(snap.totalMs, limitMs);

  if (sig !== overtimeNotifiedSig) {
    overtimeNotifiedSig = sig;
    overtimeAlertBucket = bucket;
    if (snap.running && !document.hidden && bucket >= 1 && ((snap.totalMs - limitMs) % OVERTIME_REMINDER_MS) < 5000) {
      triggerMobileOvertimeAlert(snap, bucket, Math.floor((snap.totalMs - limitMs) / 60000));
    }
  } else if (snap.totalMs < limitMs) {
    overtimeAlertBucket = 0;
  }

  if (!snap.running || document.hidden) return;

  if (bucket > overtimeAlertBucket) {
    overtimeAlertBucket = bucket;
    triggerMobileOvertimeAlert(snap, bucket, Math.floor((snap.totalMs - limitMs) / 60000));
  }

  const nextBucket = Math.max(1, overtimeAlertBucket + 1);
  const nextAlertTotalMs = limitMs + (nextBucket - 1) * OVERTIME_REMINDER_MS;
  const delayMs = nextAlertTotalMs - snap.totalMs;
  overtimeAlarmTimeout = setTimeout(() => {
    const cur = currentTimerSnap();
    if (!cur.running || cur.mode !== 'down' || cur.key !== snap.key) return;
    if (`${cur.kind}:${cur.key}:${cur.limitMin}` !== sig) return;
    const curBucket = mobileOvertimeBucket(cur.totalMs, limitMs);
    if (curBucket > overtimeAlertBucket) {
      overtimeAlertBucket = curBucket;
      triggerMobileOvertimeAlert(cur, curBucket, Math.floor((cur.totalMs - limitMs) / 60000));
    }
    scheduleMobileOvertimeWatch(cur);
  }, Math.max(25, Math.min(delayMs + 25, 2147483640)));
}

function renderAll() {
  if (!db.setupDismissed) {
    $('setup-screen').classList.remove('hidden');
    $('main-app').classList.add('hidden');
    clearTimeout(overtimeAlarmTimeout);
    return;
  }
  $('setup-screen').classList.add('hidden');
  $('main-app').classList.remove('hidden');

  updateConnPill();
  clearTimeout(clockTimeout);
  scheduleMobileOvertimeWatch();
  if (activeTab === 'timer') renderTimer();
  else {
    renderClock();
    if (activeTab === 'today') renderToday();
    else if (activeTab === 'queue') renderQueue();
    else renderSync();
  }
}

function renderTimer() {
  const snap = currentTimerSnap();
  const topics = (isUsingLiveLAN() ? lanState.studyTopics : db.snapshot.studyTopics).filter((t) => !t.archived);
  const hasElapsed = snap.running || snap.totalMs > 0;
  // Timer controls
  $('t-dot').style.background = snap.kind === 'topic' ? cleanColor(snap.color) : '#f59e0b';
  $('t-name').textContent = snap.key ? snap.problemName : 'Nothing selected';
  $('t-cat').textContent = snap.key ? (snap.kind === 'topic' ? snap.category : (snap.problemRating || 'CF')) : '';
  $('mode-up').className = snap.mode === 'up' ? 'active' : '';
  $('mode-down').className = snap.mode === 'down' ? 'active' : '';
  $('mode-up').setAttribute('aria-pressed', String(snap.mode === 'up'));
  $('mode-down').setAttribute('aria-pressed', String(snap.mode === 'down'));
  $('presets-row').classList.toggle('hidden', snap.mode !== 'down');
  if (document.activeElement !== $('preset-custom')) {
    $('preset-custom').value = String(snap.limitMin || 30);
  }
  document.querySelectorAll('.preset').forEach((b) => b.classList.toggle('primary', Number(b.dataset.min) === snap.limitMin));
  $('btn-toggle').textContent = snap.running ? '⏸ Pause' : snap.totalMs > 0 ? '▶ Resume' : '▶ Start';
  $('btn-toggle').disabled = !snap.key;
  $('btn-reset').disabled = !snap.key || !hasElapsed;
  $('btn-save').disabled = !snap.key || !hasElapsed;
  $('btn-save').textContent = snap.kind === 'topic' ? '✓ Save Session' : 'Save Time';
  $('btn-save-solved').classList.toggle('hidden', snap.kind === 'topic');
  $('btn-save-solved').disabled = !snap.key;

  let bankedText = '';
  if (snap.key) {
    if (snap.kind === 'topic') {
      const t = topics.find((x) => x.id === snap.key);
      bankedText = `already logged: ${fmtDur(t?.totalMinutes || 0)}`;
    } else {
      const probs = isUsingLiveLAN() ? lanState.problems : db.snapshot.problems;
      const p = (probs || []).find((x) => x.key === snap.key);
      bankedText = `already logged: ${fmtDur(p?.timeMinutes || 0)}`;
    }
  }
  $('t-logged').textContent = bankedText;

  // Topics list
  const tEl = $('topics-list');
  const focusedTopic = tEl.contains(document.activeElement) ? document.activeElement.dataset.topicId : null;
  tEl.innerHTML = '';
  if (topics.length === 0) {
    tEl.innerHTML = '<div style="color:var(--muted); font-size:13px; text-align:center; padding:8px 0;">No topics yet — tap + New Topic.</div>';
  } else {
    topics.forEach((t) => {
      const button = document.createElement('button');
      const selected = snap.kind === 'topic' && snap.key === t.id;
      button.type = 'button';
      button.dataset.topicId = t.id;
      button.className = 'row topic-row' + (selected ? ' active' : '');
      button.setAttribute('aria-pressed', String(selected));
      button.innerHTML = `
        <span class="dot" style="background:${cleanColor(t.color)}"></span>
        <span style="flex:1; min-width:0;">
          <span style="display:block; font-weight:700; white-space:nowrap; overflow:hidden; text-overflow:ellipsis;">${esc(t.name)}</span>
          <span style="display:block; font-size:11px; color:var(--muted);">${esc(t.category)} · ${fmtDur(t.totalMinutes)}</span>
        </span>
        <span aria-hidden="true" style="font-size:12px; color:${selected ? 'var(--green)' : 'var(--accent)'}; font-weight:700;">${selected ? 'Active' : 'Select'}</span>
      `;
      button.onclick = async () => {
        if (selected) return;
        if (isUsingLiveLAN()) {
          try { await lanFetch('/api/timer/select', { method: 'POST', body: JSON.stringify({ kind: 'topic', key: t.id }) }); await pollLAN(); }
          catch (e) { showToast(e.message); }
        } else {
          if (!selectLocalTimer('topic', t.id)) return;
          renderAll();
        }
        showToast('Loaded ' + t.name);
      };
      tEl.appendChild(button);
      if (focusedTopic === t.id) button.focus({ preventScroll: true });
    });
  }
  renderClock(snap);
}

function phoneRoutineVersion() {
  return isUsingLiveLAN() && typeof lanState.routineRevision === 'number'
    ? `${lanState.dataVersion}/${lanState.routineRevision}/${todayISO()}` : '';
}

async function refreshPhoneRoutine() {
  const key = phoneRoutineVersion();
  const section = $('phone-routine');
  if (!key) {
    section.classList.add('hidden');
    phoneRoutineKey = '';
    return;
  }
  if (key === phoneRoutineKey || key === phoneRoutineRequest) return;
  phoneRoutineRequest = key;
  try {
    const plan = await lanFetch('/api/routine?date=' + todayISO());
    if (phoneRoutineVersion() !== key || activeTab !== 'today') return;
    phoneRoutineKey = key;
    renderPhoneRoutine(plan);
  } catch {
    if (phoneRoutineVersion() === key) section.classList.add('hidden');
  } finally {
    if (phoneRoutineRequest === key) phoneRoutineRequest = '';
  }
}

function renderPhoneRoutine(plan) {
  const section = $('phone-routine');
  section.classList.toggle('hidden', !plan.items.length);
  const content = $('phone-routine-content');
  content.replaceChildren();
  const activeItems = plan.items.filter((item) => !item.skipped);
  const doneCount = activeItems.filter((item) => item.progress >= item.effectiveGoal).length;
  const tally = $('phone-routine-tally');
  if (tally) tally.textContent = activeItems.length > 0 ? `${doneCount}/${activeItems.length} done` : '';
  if (!plan.items.length) return;

  const run = async (path, payload, control, openTimer = false) => {
    control.disabled = true;
    try {
      await lanFetch(path, { method: 'POST', body: JSON.stringify(payload) });
      phoneRoutineKey = '';
      await pollLAN();
      if (openTimer) switchTab('timer');
      else await refreshPhoneRoutine();
      return true;
    } catch (error) {
      showToast(error.message);
      phoneRoutineKey = '';
      await refreshPhoneRoutine();
      return false;
    } finally {
      control.disabled = false;
    }
  };

  if (plan.items.some((item) => item.minimum > 0)) {
    const mode = document.createElement('label');
    mode.className = 'phone-routine-minimum';
    const check = document.createElement('input');
    check.type = 'checkbox';
    check.checked = plan.minimumDay;
    check.onchange = () => run('/api/routine/minimum', { date: plan.date, enabled: check.checked }, check);
    mode.append(check, ' Busy-day plan');
    content.append(mode);
  }

  const nextProblem = lanState.problems.find((p) => p.status === 'In Progress' || p.status === 'Todo');
  for (const item of plan.items) {
    const row = document.createElement('div');
    row.className = 'row phone-routine-row';
    const done = !item.skipped && item.progress >= item.effectiveGoal;
    const info = document.createElement('div');
    const title = document.createElement('strong');
    title.textContent = item.title;
    const progress = document.createElement('small');
    progress.textContent = item.skipped ? 'Skipped' : item.missingTarget ? 'Link unavailable' : item.kind === 'study'
      ? `${fmtDur(item.progress)} / ${fmtDur(item.effectiveGoal)}`
      : item.kind === 'solves' ? `${item.progress} / ${item.effectiveGoal} problems` : done ? 'Done' : 'To do';
    info.append(title, progress);
    row.append(info);

    if (item.kind === 'task' && !item.skipped) {
      const check = document.createElement('input');
      check.type = 'checkbox';
      check.checked = done;
      check.setAttribute('aria-label', item.title);
      check.onchange = async () => {
        unlockMobileAudio();
        const markingDone = check.checked;
        const ok = await run('/api/routine/check-in', { goalId: item.id, date: plan.date, action: markingDone ? 'done' : '' }, check);
        if (ok && markingDone) playMobileCue('task');
      };
      row.prepend(check);
    } else if (!done && !item.skipped && !item.missingTarget) {
      const key = item.kind === 'solves' ? nextProblem?.key : item.refKey;
      if (key) {
        const start = document.createElement('button');
        const minutes = item.kind === 'study' ? Math.max(1, Math.min(10, item.effectiveGoal - item.progress)) : 10;
        start.type = 'button';
        start.className = 'btn sm';
        start.textContent = `Start ${minutes}m`;
        start.onclick = () => run('/api/routine/focus', { kind: item.kind === 'study' ? 'topic' : 'problem', key, minutes }, start, true);
        row.append(start);
      }
    }
    content.append(row);
  }
}

function renderToday() {
  void refreshPhoneRoutine();
  const live = isUsingLiveLAN() ? lanState : null;
  const liveStats = live?.stats;
  const topics = (live?.studyTopics || db.snapshot.studyTopics).filter((t) => !t.archived);
  const probs = live?.problems || db.snapshot.problems;
  const stats = liveStats ? {
    goalStudyMin: liveStats.goalStudyMin,
    goalDay: liveStats.goalDay,
    studiedTodayMin: liveStats.studiedTodayMin,
    studiedWeekMin: liveStats.studiedWeekMin,
    studyStreak: liveStats.studyStreak,
    bestStudyStreak: liveStats.bestStudyStreak,
    solvedToday: liveStats.solvedToday,
    todayBreakdown: liveStats.todayBreakdown || [],
    recentSessions: liveStats.recentSessions || [],
    last7: (liveStats.last14Days || []).slice(-7),
  } : computeLocalStats();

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
    activeProbs.map((p) => `<option value="problem|${esc(p.key)}">[CF ${Number(p.rating) || '?'}] ${esc(p.name)}</option>`).join('') +
    '<option value="__custom__">+ Custom subject…</option>';
  if (prevSel && [...qlSel.options].some((o) => o.value === prevSel)) qlSel.value = prevSel;
  $('ql-custom').classList.toggle('hidden', qlSel.value !== '__custom__');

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
    const tot = (d.cfMinutes || 0) + (d.customMinutes || 0);
    const cfPct = Math.round(((d.cfMinutes || 0) / max7) * 100);
    const cuPct = Math.round(((d.customMinutes || 0) / max7) * 100);
    const valLbl = fmtHoursShort(tot);
    const col = document.createElement('div');
    col.className = 'b7-col';
    col.innerHTML = `
      <div class="b7-val">${esc(valLbl)}</div>
      <div class="b7-stack" title="${esc(d.date)}: ${fmtDur(tot)}">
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
      const sk = s.clientId || sessKey(s);
      const armed = confirmSessionKey === sk;
      const row = document.createElement('div');
      row.className = 'row';
      row.innerHTML = `
        <span class="dot" style="background:${cleanColor(s.color)}"></span>
        <div style="flex:1; min-width:0;">
          <div style="font-weight:700; font-size:13px; white-space:nowrap; overflow:hidden; text-overflow:ellipsis;">${esc(s.title)}</div>
          <div style="font-size:11px; color:var(--muted);">${esc(s.studyDate)} · ${esc(s.category)}${s.notes ? ' · ' + esc(s.notes) : ''}</div>
        </div>
        <span style="font-family:var(--mono); font-weight:700; font-size:13px;">${fmtDur(s.minutes)}</span>
        <button type="button" class="btn xs ${armed ? 'danger' : ''}" title="${armed ? 'Confirm delete' : 'Delete session'}">${armed ? 'Delete?' : '✕'}</button>
      `;
      row.querySelector('button').onclick = () => {
        if (confirmSessionKey === sk) {
          clearTimeout(confirmSessionTimer);
          confirmSessionKey = '';
          deleteSession(s);
        } else {
          confirmSessionKey = sk;
          clearTimeout(confirmSessionTimer);
          confirmSessionTimer = setTimeout(() => {
            confirmSessionKey = '';
            if (activeTab === 'today') renderToday();
          }, 3000);
          renderToday();
        }
      };
      sl.appendChild(row);
    });
  }
}

function renderQueue() {
  const probs = isUsingLiveLAN() ? lanState.problems : db.snapshot.problems;
  const snap = currentTimerSnap();
  const sc = activeSortConfig();
  // Queue
  if ($('q-sort').value !== db.queueSort) $('q-sort').value = db.queueSort || 'priority';
  $('q-search-clear')?.classList.toggle('hidden', !queueSearch);
  const q = queueSearch.trim().toLowerCase();
  const filteredProbs = sortProblems(
    probs.filter((p) => {
      if (queueFilter === 'active' && p.status !== 'Todo' && p.status !== 'In Progress') return false;
      if (queueFilter === 'solved' && p.status !== 'Solved') return false;
      if (q) {
        const hay = `${p.name || ''} ${p.key || ''} ${p.contestName || ''} ${(p.tags || []).join(' ')}`.toLowerCase();
        if (!hay.includes(q)) return false;
      }
      return true;
    }),
    db.queueSort || 'priority',
    sc.planOrder,
    sc.shuffleSeed
  );
  const pages = Math.max(1, Math.ceil(filteredProbs.length / QUEUE_PAGE_SIZE));
  queuePage = Math.min(queuePage, pages - 1);
  const start = queuePage * QUEUE_PAGE_SIZE;
  const end = Math.min(start + QUEUE_PAGE_SIZE, filteredProbs.length);
  $('q-count').textContent = String(filteredProbs.length);
  const ql = $('queue-list');
  ql.innerHTML = '';
  if (filteredProbs.length === 0) {
    ql.innerHTML = '<div style="color:var(--muted); font-size:13px; text-align:center; padding:12px 0;">No matching problems.</div>';
  } else {
    filteredProbs.slice(start, end).forEach((p) => {
      const stClass = p.status === 'In Progress' ? 'InProgress' : esc(p.status);
      const dueCls = dueState(p.deadline, p.status);
      const dueText = p.deadline ? 'Do ' + fmtDueShort(p.deadline) : (p.key || '');
      const row = document.createElement('div');
      row.className = 'row' + (snap.kind !== 'topic' && snap.key === p.key ? ' active' : '');
      row.innerHTML = `
        <span style="font-family:var(--mono); font-weight:800; min-width:38px; color:${ratingCol(p.rating)}">${Number(p.rating) || '?'}</span>
        <div style="flex:1; min-width:0;">
          <div style="font-weight:700; color:${ratingCol(p.rating)}; white-space:nowrap; overflow:hidden; text-overflow:ellipsis;">${esc(p.name)}</div>
          <div style="display:flex; gap:6px; align-items:center; margin-top:3px; flex-wrap:wrap;">
            <button type="button" class="chip ${stClass} st-cycle">${esc(p.status)}</button>
            <span class="due-tag ${dueCls}" style="font-size:11px;">${esc(dueText)}</span>
          </div>
        </div>
        <a class="btn sm" style="text-decoration:none;" href="${esc(safeURL(p.problemUrl))}" target="_blank" rel="noopener" aria-label="Open ${esc(p.name)} on Codeforces">↗</a>
        <button type="button" class="btn primary sm p-load" aria-label="Load ${esc(p.name)} in timer">▶</button>
      `;
      row.querySelector('.st-cycle').onclick = () => cycleProblemStatus(p);
      row.querySelector('.p-load').onclick = () => loadProblemInTimer(p);
      ql.appendChild(row);
    });
    if (pages > 1) {
      const pager = document.createElement('div');
      pager.className = 'queue-pages';
      pager.innerHTML = `
        <button type="button" class="btn sm" ${queuePage === 0 ? 'disabled' : ''}>Previous</button>
        <span>${start + 1}–${end} of ${filteredProbs.length}</span>
        <button type="button" class="btn sm" ${queuePage + 1 === pages ? 'disabled' : ''}>Next</button>
      `;
      const [previous, next] = pager.querySelectorAll('button');
      previous.onclick = () => { queuePage--; renderQueue(); $('q-search').scrollIntoView(); };
      next.onclick = () => { queuePage++; renderQueue(); $('q-search').scrollIntoView(); };
      ql.appendChild(pager);
    }
  }
}

function renderSync() {
  // Sync tab
  $('btn-sync-now')?.classList.toggle('hidden', !hasAnySyncConfigured());
  $('sync-status-text').innerHTML = `
    <div><strong>Active Mode:</strong> ${isUsingLiveLAN() ? 'LAN Live PC' : (db.cloudToken && db.cloudGistId ? 'GitHub Gist Sync' : 'Local Offline Storage')}</div>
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
    $('btn-cloud-disconnect').textContent = confirmDisconnect ? 'Tap again to disconnect' : 'Disconnect Cloud Sync';
  }
  if (document.activeElement !== $('cfg-goal-min')) {
    $('cfg-goal-min').value = String(db.snapshot.settings?.goalStudyMin || 120);
  }
  if ($('cfg-sound')) {
    $('cfg-sound').checked = db.soundEnabled !== false;
  }
  if ($('cfg-celebrations')) {
    $('cfg-celebrations').checked = db.celebrationsEnabled !== false;
  }
  $('lan-cfg-card').classList.toggle('hidden', window.location.protocol === 'https:');
  if (document.activeElement !== $('cfg-lan-token')) {
    $('cfg-lan-token').value = db.lanToken || '';
  }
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
      db.pendingLanQueue.deletedSessionClientIds.push(s.clientId);
    }
  }
  db.snapshot.updatedAt = nowISO;
  saveDB();
  scheduleCloudSync();
  renderAll();
  if (lanOnline) void pollLAN();
  showToast('Deleted session');
}

function setProblemStatus(p, status) {
  const nowISO = new Date(syncedNowMs()).toISOString();
  const solvedAt = status === 'Solved' ? (p.solvedAt || nowISO) : '';
  Object.assign(p, { status, solvedAt, updatedAt: nowISO });
  const local = db.snapshot.problems.find((x) => x.key === p.key);
  if (local) Object.assign(local, { status, solvedAt, updatedAt: nowISO });
  if (isLANOriginCapable()) {
    const queue = db.pendingLanQueue;
    queue.problemStatuses = queue.problemStatuses.filter((x) => x.key !== p.key);
    queue.problemStatuses.push({ key: p.key, status, solvedAt, updatedAt: nowISO });
  }
}

function cycleProblemStatus(p) {
  unlockMobileAudio();
  const order = { 'Todo': 'In Progress', 'In Progress': 'Solved', 'Solved': 'Todo', 'Skipped': 'Todo' };
  const wasSolved = p.status === 'Solved';
  const next = order[p.status] || 'Todo';
  setProblemStatus(p, next);
  saveDB();
  scheduleCloudSync();
  renderAll();
  if (lanOnline) void pollLAN();
  if (!wasSolved && next === 'Solved' && db.celebrationsEnabled !== false) {
    celebrateSolvedMobile([{ key: p.key, name: p.name, rating: p.rating, timeMinutes: p.timeMinutes }], 0);
  } else {
    if (next !== 'Solved') playMobileCue('status');
    showToast(`${p.name} → ${next}`);
  }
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
    if (!selectLocalTimer('problem', p.key)) return;
    switchTab('timer');
    showToast('Loaded ' + p.name);
  }
}

function switchTab(tab) {
  activeTab = tab;
  ['timer', 'today', 'queue', 'sync'].forEach((t) => $('tab-' + t).classList.toggle('hidden', t !== tab));
  document.querySelectorAll('.nav-btn').forEach((b) => {
    const active = b.dataset.tab === tab;
    b.classList.toggle('active', active);
    b.setAttribute('aria-current', active ? 'page' : 'false');
  });
  renderAll();
}

// Color swatches
const swatchesEl = $('nt-colors');
TOPIC_COLORS.forEach(([name, color], i) => {
  const btn = document.createElement('button');
  btn.type = 'button';
  btn.className = 'swatch' + (i === 0 ? ' active' : '');
  btn.style.background = color;
  btn.setAttribute('aria-label', name);
  btn.setAttribute('aria-pressed', String(i === 0));
  btn.onclick = () => {
    newTopicColor = color;
    swatchesEl.querySelectorAll('.swatch').forEach((swatch) => {
      swatch.classList.toggle('active', swatch === btn);
      swatch.setAttribute('aria-pressed', String(swatch === btn));
    });
  };
  swatchesEl.appendChild(btn);
});

// Event bindings
document.querySelectorAll('.nav-btn').forEach((b) => { b.onclick = () => switchTab(b.dataset.tab); });
$('conn-pill').onclick = () => switchTab('sync');
$('running-bar').onclick = () => switchTab('timer');
$('running-bar-pause').onclick = (e) => {
  e.stopPropagation();
  $('btn-toggle').click();
};

$('setup-cloud-btn').onclick = async () => {
  $('setup-err').textContent = '';
  $('setup-cloud-btn').disabled = true;
  try {
    await connectCloud($('setup-gh-token').value, $('setup-gh-gist').value);
    $('setup-gh-token').value = '';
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
  saveDB();
  renderAll();
  scheduleLANPoll();
};

async function setTimerOption(option, value) {
  unlockMobileAudio();
  const prevMode = currentTimerSnap().mode;
  if (isUsingLiveLAN()) {
    const endpoint = option === 'mode' ? 'mode' : 'limit';
    try {
      await lanFetch('/api/timer/' + endpoint, { method: 'POST', body: JSON.stringify({ [option]: value }) });
      await pollLAN();
      if (option === 'mode' && prevMode !== value) playMobileCue('status');
    } catch (error) {
      showToast(error.message);
    }
  } else {
    db.localTimer[option] = value;
    touchLocalTimer();
    renderAll();
    if (option === 'mode' && prevMode !== value) playMobileCue('status');
  }
}
$('mode-up').onclick = () => setTimerOption('mode', 'up');
$('mode-down').onclick = () => setTimerOption('mode', 'down');
document.querySelectorAll('.preset').forEach((button) => {
  button.onclick = () => setTimerOption('limitMin', Number(button.dataset.min));
});
const commitCustomLimit = () => {
  const input = $('preset-custom');
  const cur = currentTimerSnap().limitMin || 30;
  const parsed = Math.round(Number(input.value));
  const next = Number.isFinite(parsed) && parsed >= 1 ? Math.min(300, parsed) : cur;
  input.value = String(next);
  if (next !== cur) void setTimerOption('limitMin', next);
};
$('preset-custom').onchange = commitCustomLimit;
$('preset-custom').onkeydown = (e) => {
  if (e.key === 'Enter') {
    e.preventDefault();
    commitCustomLimit();
    $('preset-custom').blur();
  }
};

$('btn-toggle').onclick = async () => {
  unlockMobileAudio();
  if (isUsingLiveLAN()) {
    try {
      await lanFetch('/api/timer/toggle', { method: 'POST' });
      await pollLAN();
      playMobileCue(currentTimerSnap().running ? 'start' : 'pause');
    } catch (e) { showToast(e.message); }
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
    playMobileCue(lt.startedAt ? 'start' : 'pause');
  }
};

$('btn-reset').onclick = async () => {
  unlockMobileAudio();
  const hadTime = currentTimerSnap().running || currentTimerSnap().totalMs > 0;
  if (isUsingLiveLAN()) {
    try {
      await lanFetch('/api/timer/reset', { method: 'POST' });
      await pollLAN();
      if (hadTime) playMobileCue('reset');
    } catch (e) { showToast(e.message); }
  } else {
    db.localTimer.elapsedMs = 0; db.localTimer.startedAt = null;
    touchLocalTimer(); renderAll();
    if (hadTime) playMobileCue('reset');
  }
};

async function saveCurrentTimer(markSolved) {
  unlockMobileAudio();
  if (isUsingLiveLAN()) {
    const activeKey = lanState?.timerSnapshot?.key || '';
    const activeRating = lanState?.timerSnapshot?.problemRating || 0;
    const prevProb = (lanState?.problems || []).find((x) => x.key === activeKey);
    const wasSolved = prevProb?.status === 'Solved';
    try {
      const res = await lanFetch('/api/timer/save', { method: 'POST', body: JSON.stringify({ markSolved }) });
      await pollLAN();
      if (res.markedSolved && !wasSolved && db.celebrationsEnabled !== false) {
        celebrateSolvedMobile([{
          key: res.problem?.key || activeKey,
          name: res.title || res.problem?.name || 'Solved!',
          rating: res.problem?.rating || activeRating,
          timeMinutes: res.totalMinutes || 0,
        }], res.minutesSaved || 0);
      } else {
        playMobileCue('save');
        showToast(res.markedSolved ? `Solved! ${res.title}` : `Saved +${res.minutesSaved}m (${res.title})`);
      }
    } catch (e) { showToast(e.message); }
    return;
  }
  const snap = getLocalTimerSnapshot();
  if (!snap.key) return;
  if (snap.totalMs < 30000 && !(markSolved && snap.kind !== 'topic')) {
    return showToast('Timer needs at least 30s before saving');
  }
  const prevProb = db.snapshot.problems.find((x) => x.key === snap.key);
  const wasSolved = prevProb?.status === 'Solved';
  const mins = Math.max(snap.totalMs >= 30000 ? 1 : 0, Math.round(snap.totalMs / 60000));
  db.localTimer.elapsedMs = 0;
  db.localTimer.startedAt = null;
  if (mins > 0) {
    recordSessionLocally({
      kind: snap.kind, refKey: snap.key, title: snap.problemName,
      category: snap.category, color: snap.color, studyDate: todayISO(), minutes: mins, markSolved,
    });
  } else if (markSolved && snap.kind !== 'topic') {
    if (prevProb) setProblemStatus(prevProb, 'Solved');
  }
  touchLocalTimer();
  renderAll();
  if (lanOnline) void pollLAN();
  if (markSolved && snap.kind !== 'topic' && !wasSolved && db.celebrationsEnabled !== false) {
    celebrateSolvedMobile([{
      key: snap.key,
      name: snap.problemName,
      rating: snap.problemRating || 0,
      timeMinutes: (prevProb?.timeMinutes || 0) + mins,
    }], mins);
  } else {
    playMobileCue('save');
    showToast(markSolved ? `Solved! ${snap.problemName}` : `Saved +${mins}m (${snap.problemName})`);
  }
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

function syncQuickLogChips() {
  const val = Number($('ql-min').value);
  document.querySelectorAll('.ql-chip').forEach((b) => {
    b.classList.toggle('primary', Number(b.dataset.m) === val);
  });
}
$('btn-quick-log-toggle').onclick = () => {
  if ($('quick-log-box').classList.toggle('hidden')) return;
  $('ql-date').value = todayISO();
  syncQuickLogChips();
};
$('ql-target').onchange = () => $('ql-custom').classList.toggle('hidden', $('ql-target').value !== '__custom__');
$('ql-min').oninput = syncQuickLogChips;
document.querySelectorAll('.ql-chip').forEach((b) => {
  b.onclick = () => {
    $('ql-min').value = b.dataset.m;
    syncQuickLogChips();
  };
});
$('ql-submit').onclick = () => {
  unlockMobileAudio();
  const sel = $('ql-target').value;
  const mins = Number($('ql-min').value) || 0;
  const studyDate = $('ql-date').value || todayISO();
  const notes = $('ql-notes').value.trim();
  if (!Number.isInteger(mins) || mins < 1 || mins > 1440) return showToast('Enter 1–1440 whole minutes');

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

  const sess = recordSessionLocally({ kind, refKey, title, category, color, studyDate, minutes: mins, notes });
  $('ql-notes').value = '';
  $('ql-custom').value = '';
  $('quick-log-box').classList.add('hidden');
  renderAll();
  if (lanOnline) void pollLAN();
  playMobileCue('save');
  showToast(`Logged ${fmtDur(sess.minutes)} on ${sess.title}`);
};

$('q-search').oninput = (e) => { queueSearch = e.target.value; queuePage = 0; renderAll(); };
$('q-search-clear').onclick = () => { queueSearch = ''; $('q-search').value = ''; queuePage = 0; renderAll(); $('q-search').focus(); };
$('q-sort').onchange = (e) => {
  db.queueSort = e.target.value || 'priority';
  queuePage = 0;
  saveDB();
  renderAll();
};
document.querySelectorAll('.q-filter').forEach((b) => {
  b.onclick = () => {
    queueFilter = b.dataset.f;
    queuePage = 0;
    document.querySelectorAll('.q-filter').forEach((x) => x.classList.toggle('active', x.dataset.f === queueFilter));
    renderAll();
  };
});

async function runManualSync() {
  unlockMobileAudio();
  $('hdr-sync-btn').disabled = true;
  $('btn-sync-now').disabled = true;
  try {
    if (isLANOriginCapable()) {
      await pollLAN();
      if (lanOnline) {
        const res = await lanFetch('/api/sync', { method: 'POST' });
        await pollLAN();
        if (res.autoSolvedProblems?.length && db.celebrationsEnabled !== false) {
          celebrateSolvedMobile(res.autoSolvedProblems, 0);
        } else {
          showToast(res.summary || 'PC Synced');
        }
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
  if (!confirmDisconnect) {
    confirmDisconnect = true;
    clearTimeout(confirmDisconnectTimer);
    confirmDisconnectTimer = setTimeout(() => {
      confirmDisconnect = false;
      if (activeTab === 'sync') renderSync();
    }, 3500);
    renderSync();
    return;
  }
  clearTimeout(confirmDisconnectTimer);
  confirmDisconnect = false;
  db.cloudToken = '';
  db.cloudGistId = '';
  db.lastCloudEtag = '';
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

$('cfg-sound').onchange = (e) => {
  db.soundEnabled = Boolean(e.target.checked);
  saveDB();
  showToast(db.soundEnabled ? 'Sound effects enabled' : 'Sound effects muted');
};

$('cfg-celebrations').onchange = (e) => {
  db.celebrationsEnabled = Boolean(e.target.checked);
  saveDB();
  showToast(db.celebrationsEnabled ? 'Solve celebrations enabled' : 'Solve celebrations hidden');
};

$('btn-test-celebration').onclick = () => {
  unlockMobileAudio();
  celebrateSolvedMobile([{ key: 'preview#C', name: 'Sample Accepted Problem', rating: 1700, timeMinutes: 25 }], 25, true);
};

$('btn-save-lan').onclick = () => {
  const tok = $('cfg-lan-token').value.trim().toUpperCase();
  if (!tok) return;
  db.lanToken = tok;
  saveDB();
  scheduleLANPoll();
  showToast('Updated LAN token');
};

$('btn-export-json').onclick = () => {
  const backup = normalizeSnapshot({ ...db.snapshot });
  const blob = new Blob([JSON.stringify(backup, null, 2)], { type: 'application/json' });
  const a = document.createElement('a');
  a.href = URL.createObjectURL(blob);
  a.download = `copperlit-mobile-backup-${todayISO()}.json`;
  a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 1000);
};
$('btn-import-json').onclick = () => $('import-file').click();
$('import-file').onchange = async (e) => {
  const file = e.target.files?.[0];
  if (!file) return;
  try {
    const parsed = parseSnapshot(await file.text());
    db.snapshot = mergeSnapshots(db.snapshot, parsed, db.deviceId);
    saveDB();
    scheduleCloudSync();
    renderAll();
    showToast('Imported & merged JSON backup');
  } catch (err) { showToast('Invalid JSON: ' + err.message); }
  e.target.value = '';
};

// PWA Install & Service Worker
if ('serviceWorker' in navigator && window.isSecureContext) {
  window.addEventListener('load', () => {
    navigator.serviceWorker.register('./sw.js').catch(() => {});
  });
}
const isStandalone = window.matchMedia('(display-mode: standalone)').matches || navigator.standalone === true;
$('install-help').classList.toggle('hidden', !window.isSecureContext || isStandalone);

function clearInstallPrompt() {
  deferredInstallPrompt = null;
  $('install-btn').classList.add('hidden');
}

window.addEventListener('beforeinstallprompt', (e) => {
  if (isStandalone) return;
  e.preventDefault();
  deferredInstallPrompt = e;
  $('install-btn').classList.remove('hidden');
});
window.addEventListener('appinstalled', clearInstallPrompt);
$('install-btn').onclick = async () => {
  const prompt = deferredInstallPrompt;
  if (!prompt) return;
  clearInstallPrompt();
  try {
    await prompt.prompt();
  } catch {
    showToast('Try the install option in your browser menu, or keep using Copperlit here.');
  }
};

// Auto sync hooks
window.addEventListener('online', () => {
  updateConnPill();
  if (db.cloudToken && db.cloudGistId) void syncCloudNow({ silent: true, pollOnly: true });
  scheduleLANPoll();
});
window.addEventListener('offline', () => {
  lanOnline = false;
  scheduleLANPoll();
  renderAll();
});
document.addEventListener('visibilitychange', () => {
  scheduleLANPoll();
  if (!document.hidden) {
    renderAll();
    if (db.cloudToken && db.cloudGistId && !isUsingLiveLAN()) {
      void syncCloudNow({ silent: true, pollOnly: true });
    }
  } else {
    clearTimeout(clockTimeout);
    clearTimeout(overtimeAlarmTimeout);
  }
});

window.addEventListener('pointerdown', unlockMobileAudio, { capture: true, passive: true, once: true });
window.addEventListener('keydown', unlockMobileAudio, { capture: true, passive: true, once: true });

parseIncomingParams();
window.addEventListener('hashchange', parseIncomingParams);
if (window.location.protocol === 'https:') $('setup-lan-pane').classList.add('hidden');
if (!db.setupDismissed && isLANOriginCapable()) db.setupDismissed = true;
if (db.setupDismissed && db.mode === 'local') ensureStarterTopicsIfLocalOnly();
renderAll();
scheduleLANPoll();
setInterval(() => {
  if (!document.hidden && db.cloudToken && db.cloudGistId && !isUsingLiveLAN()) {
    void syncCloudNow({ silent: true, pollOnly: true });
  }
}, 6000);
if (db.cloudToken && db.cloudGistId) void syncCloudNow({ silent: true, pollOnly: false });
