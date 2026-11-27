import { useCallback, useEffect, useMemo, useRef, useState } from 'preact/hooks';
import { api, onEvent } from './api';
import { AddProblemModal } from './components/AddProblemModal';
import { CommandAction, CommandPalette } from './components/CommandPalette';
import { DashboardView } from './components/DashboardView';
import { LogStudyModal } from './components/LogStudyModal';
import { MiniTimer } from './components/MiniTimer';
import { PhoneRemoteModal } from './components/PhoneRemoteModal';
import { ProblemDrawer } from './components/ProblemDrawer';
import { SettingsView } from './components/SettingsView';
import { TimerView } from './components/TimerView';
import { ToastStack } from './components/Toast';
import { TrackerView } from './components/TrackerView';
import { VjudgeModal } from './components/VjudgeModal';
import type {
  CloudSyncStatus,
  DashboardStats,
  PlanOrder,
  Problem,
  ProblemStatus,
  RemoteStatus,
  Settings,
  SortBy,
  StudyTopic,
  SyncProgress,
  SyncResult,
  TimerKind,
  TimerSnapshot,
  ToastItem,
  VjudgeStatus,
  WorkLists,
} from './types';
import { formatClock, formatDuration, formatRelativeTime, playChime, unlockAudioContext } from './utils/format';

type Tab = 'tracker' | 'dashboard' | 'timer' | 'settings';

const EMPTY_TIMER: TimerSnapshot = {
  kind: 'problem',
  key: '',
  problemName: '',
  category: '',
  color: '',
  problemRating: 0,
  elapsedMs: 0,
  startedAt: null,
  mode: 'up',
  limitMin: 30,
  running: false,
  totalMs: 0,
  displayMs: 0,
  overtime: false,
  progress: 0,
  clockText: '00:00',
};

function clampZoom(z: number): number {
  const clamped = Math.min(1.75, Math.max(0.75, z));
  return Math.round(clamped * 100) / 100;
}

function applyRootZoom(z: number) {
  const px = Math.round(14 * z * 100) / 100;
  document.documentElement.style.setProperty('--ui-scale', String(z));
  document.documentElement.style.fontSize = `${px}px`;
}

export function App() {
  const [loading, setLoading] = useState(true);
  const [tab, setTab] = useState<Tab>('tracker');
  const [sidebarCollapsed, setSidebarCollapsed] = useState(false);

  const [appVersion, setAppVersion] = useState('1.0.0');
  const [settings, setSettings] = useState<Settings | null>(null);
  const [problems, setProblems] = useState<Problem[]>([]);
  const [studyTopics, setStudyTopics] = useState<StudyTopic[]>([]);
  const [stats, setStats] = useState<DashboardStats | null>(null);
  const [vjudge, setVjudge] = useState<VjudgeStatus>({ connected: false, username: '' });
  const [lastSyncAt, setLastSyncAt] = useState('');
  const [lastSyncSummary, setLastSyncSummary] = useState('');
  const [sortBy, setSortBy] = useState<SortBy>('priority');

  const [syncing, setSyncing] = useState(false);
  const [syncStageMsg, setSyncStageMsg] = useState('');

  const [selectedProblem, setSelectedProblem] = useState<Problem | null>(null);
  const [addOpen, setAddOpen] = useState(false);
  const [logStudyOpen, setLogStudyOpen] = useState(false);
  const [remoteOpen, setRemoteOpen] = useState(false);
  const [remoteStatus, setRemoteStatus] = useState<RemoteStatus | null>(null);
  const [cloudStatus, setCloudStatus] = useState<CloudSyncStatus | null>(null);
  const [vjudgeOpen, setVjudgeOpen] = useState(false);
  const [paletteOpen, setPaletteOpen] = useState(false);
  const [toasts, setToasts] = useState<ToastItem[]>([]);

  // Authoritative backend-synchronized timer snapshot + smooth 250ms display tick
  const [timerSnap, setTimerSnap] = useState<TimerSnapshot>(EMPTY_TIMER);
  const [snapReceivedAt, setSnapReceivedAt] = useState(Date.now());
  const [nowTick, setNowTick] = useState(Date.now());
  const [miniMode, setMiniMode] = useState(false);
  const [zoom, setZoomState] = useState(1.0);
  const zoomSaveTimerRef = useRef<number | null>(null);
  const settingsRef = useRef<Settings | null>(null);
  const searchInputRef = useRef<HTMLInputElement | null>(null);
  const toastIdRef = useRef(1);

  const updateTimerSnap = useCallback((snap: TimerSnapshot) => {
    setTimerSnap(snap);
    const now = Date.now();
    setSnapReceivedAt(now);
    setNowTick(now);
  }, []);

  useEffect(() => {
    settingsRef.current = settings;
  }, [settings]);

  const notifyToast = useCallback((message: string, kind: 'info' | 'ok' | 'err' = 'info', title?: string) => {
    const id = toastIdRef.current++;
    setToasts((prev) => [...prev, { id, title, message, kind }]);
    setTimeout(() => {
      setToasts((prev) => prev.filter((t) => t.id !== id));
    }, 4800);
  }, []);

  const handleRemoteStatusChange = useCallback((next: RemoteStatus) => {
    setRemoteStatus(next);
    setSettings((prev) => {
      if (!prev || (prev.remoteEnabled === next.running && prev.remotePort === next.port)) {
        return prev;
      }
      return { ...prev, remoteEnabled: next.running, remotePort: next.port };
    });
  }, []);

  const handleCloudStatusChange = useCallback((next: CloudSyncStatus) => {
    setCloudStatus(next);
    setSettings((prev) => {
      if (
        !prev ||
        (prev.cloudSyncEnabled === next.enabled &&
          prev.cloudGistId === next.gistId &&
          prev.cloudPwaUrl === next.pwaUrl)
      ) {
        return prev;
      }
      return {
        ...prev,
        cloudSyncEnabled: next.enabled,
        cloudGistId: next.gistId,
        cloudPwaUrl: next.pwaUrl,
      };
    });
  }, []);

  const applyZoom = useCallback((nextRaw: number) => {
    const next = clampZoom(nextRaw);
    setZoomState(next);
    applyRootZoom(next);
    setSettings((prev) => (prev ? { ...prev, uiZoom: next } : prev));
    if (zoomSaveTimerRef.current) {
      window.clearTimeout(zoomSaveTimerRef.current);
    }
    zoomSaveTimerRef.current = window.setTimeout(() => {
      const cur = settingsRef.current;
      if (cur) {
        void api.saveSettings({ ...cur, uiZoom: next }).then(setSettings);
      }
    }, 250);
  }, []);

  const refreshData = useCallback(async (activeSort?: SortBy) => {
    const [probs, st, topics] = await Promise.all([
      api.listProblems(activeSort || sortBy),
      api.getDashboardStats(),
      api.listStudyTopics(),
    ]);
    setProblems(probs);
    setStats(st);
    setStudyTopics(topics || []);
    setSelectedProblem((prev) => (prev ? probs.find((p) => p.key === prev.key) || null : null));
  }, [sortBy]);

  useEffect(() => {
    (async () => {
      try {
        const boot = await api.getBootstrap();
        setAppVersion(boot.appVersion);
        setSettings(boot.settings);
        setProblems(boot.problems);
        setStudyTopics(boot.studyTopics || []);
        setStats(boot.stats);
        setVjudge(boot.vjudge);
        setCloudStatus(boot.cloudSync || null);
        setLastSyncAt(boot.lastSyncAt);
        setLastSyncSummary(boot.lastSyncSummary);
        updateTimerSnap(boot.timerSnapshot || EMPTY_TIMER);
        const initialZoom = clampZoom(boot.settings.uiZoom || 1.0);
        setZoomState(initialZoom);
        applyRootZoom(initialZoom);
        document.documentElement.setAttribute('data-theme', boot.settings.theme || 'dark');
        void api.getRemoteStatus().then(handleRemoteStatusChange).catch(() => {});
      } catch (err: any) {
        notifyToast(err?.message || String(err), 'err', 'Startup Error');
      } finally {
        setLoading(false);
      }
    })();
  }, [handleRemoteStatusChange, notifyToast, updateTimerSnap]);

  // Listen to backend Wails events (sync, authoritative timer, tray mutations, mini mode)
  useEffect(() => {
    const offProg = onEvent<SyncProgress>('sync:progress', (p) => {
      setSyncing(true);
      setSyncStageMsg(p.message);
    });
    const offDone = onEvent<SyncResult>('sync:completed', async (res) => {
      setSyncing(false);
      setSyncStageMsg('');
      setLastSyncAt(res.lastSyncAt);
      setLastSyncSummary(res.summary);
      await refreshData();
      notifyToast(res.summary, 'ok', 'Sync Complete');
    });
    const offErr = onEvent<string>('sync:error', (msg) => {
      setSyncing(false);
      setSyncStageMsg('');
      notifyToast(msg, 'err', 'Sync Failed');
    });
    const offTimer = onEvent<TimerSnapshot>('timer:state', (snap) => {
      updateTimerSnap(snap);
    });
    const offOvertime = onEvent<TimerSnapshot>('timer:overtime', (snap) => {
      updateTimerSnap(snap);
      playChime(settingsRef.current?.soundEnabled ?? true);
      notifyToast(
        snap.problemName ? `${snap.problemName} — now counting overtime.` : 'Countdown finished — now counting overtime.',
        'info',
        'Time is up',
      );
    });
    const offRefresh = onEvent('data:refresh', () => {
      void refreshData();
    });
    const offMini = onEvent<boolean>('mini:mode', (isMini) => {
      setMiniMode(!!isMini);
    });
    const offTrayUnavail = onEvent('tray:unavailable', () => {
      notifyToast(
        'No system tray detected. Minimize will use the taskbar; closing quits the app.',
        'info',
        'Tray',
      );
    });
    const offCloudSynced = onEvent<CloudSyncStatus>('cloud:synced', (st) => {
      handleCloudStatusChange(st);
      void api.getTimerSnapshot().then(updateTimerSnap).catch(() => {});
      void refreshData();
    });
    return () => {
      offProg();
      offDone();
      offErr();
      offTimer();
      offOvertime();
      offRefresh();
      offMini();
      offTrayUnavail();
      offCloudSynced();
    };
  }, [handleCloudStatusChange, notifyToast, refreshData, updateTimerSnap]);

  // Resync timer snapshot when window wakes from tray or regains focus
  useEffect(() => {
    const resync = () => {
      void api.getTimerSnapshot().then(updateTimerSnap).catch(() => {});
    };
    const onVis = () => {
      if (!document.hidden) resync();
    };
    window.addEventListener('focus', resync);
    document.addEventListener('visibilitychange', onVis);
    return () => {
      window.removeEventListener('focus', resync);
      document.removeEventListener('visibilitychange', onVis);
    };
  }, [updateTimerSnap]);

  useEffect(() => {
    if (!timerSnap.running) return;
    const id = setInterval(() => setNowTick(Date.now()), 250);
    return () => clearInterval(id);
  }, [timerSnap.running]);

  const totalTimerMs = timerSnap.totalMs + (timerSnap.running ? Math.max(0, nowTick - snapReceivedAt) : 0);
  const timerOvertime = timerSnap.mode === 'down' && totalTimerMs > timerSnap.limitMin * 60000;
  const timerDisplayMs = timerSnap.mode === 'up'
    ? totalTimerMs
    : Math.abs(timerSnap.limitMin * 60000 - totalTimerMs);

  const timerProblem = useMemo(
    () => (timerSnap.kind !== 'topic' ? problems.find((p) => p.key === timerSnap.key) || null : null),
    [problems, timerSnap.key, timerSnap.kind],
  );
  const timerTopic = useMemo(
    () => (timerSnap.kind === 'topic' ? studyTopics.find((t) => t.id === timerSnap.key) || null : null),
    [studyTopics, timerSnap.key, timerSnap.kind],
  );

  const handleSyncNow = useCallback(async () => {
    if (syncing) return;
    setSyncing(true);
    setSyncStageMsg('Talking to Codeforces…');
    try {
      const res = await api.syncNow();
      setLastSyncAt(res.lastSyncAt);
      setLastSyncSummary(res.summary);
      await refreshData();
      notifyToast(res.summary, res.warnings?.length ? 'info' : 'ok', 'Sync Complete');
    } catch (err: any) {
      notifyToast(err?.message || String(err), 'err', 'Sync Failed');
    } finally {
      setSyncing(false);
      setSyncStageMsg('');
    }
  }, [notifyToast, refreshData, syncing]);

  const handleReplan = useCallback(
    async (order: PlanOrder | '', reshuffle: boolean) => {
      try {
        const count = await api.replan(order, reshuffle);
        const cfg = await api.getSettings();
        setSettings(cfg);
        await refreshData();
        notifyToast(
          count > 0 ? `${count} pending problems scheduled (${cfg.planOrder}).` : 'Nothing pending to schedule.',
          'ok',
          'Schedule Updated',
        );
      } catch (err: any) {
        notifyToast(err?.message || String(err), 'err', 'Replan Failed');
      }
    },
    [notifyToast, refreshData],
  );

  const handleStatusChange = useCallback(
    async (key: string, status: ProblemStatus) => {
      try {
        await api.updateStatus(key, status);
        await refreshData();
      } catch (err: any) {
        notifyToast(err?.message || String(err), 'err');
      }
    },
    [notifyToast, refreshData],
  );

  const handleStartTimerFor = useCallback(
    async (key: string) => {
      try {
        const snap = await api.timerSelect(key);
        updateTimerSnap(snap);
        setTab('timer');
      } catch (err: any) {
        notifyToast(err?.message || String(err), 'err', 'Timer Running');
        setTab('timer');
      }
    },
    [notifyToast, updateTimerSnap],
  );

  const handleSelectTopic = useCallback(
    async (topicId: string) => {
      try {
        const snap = await api.timerSelectTopic(topicId);
        updateTimerSnap(snap);
        setTab('timer');
      } catch (err: any) {
        notifyToast(err?.message || String(err), 'err', 'Timer Running');
        setTab('timer');
      }
    },
    [notifyToast, updateTimerSnap],
  );

  const handleCreateTopic = useCallback(
    async (name: string, category: string, color: string) => {
      try {
        const created = await api.createStudyTopic(name, category, color);
        await refreshData();
        const snap = await api.timerSelectTopic(created.id);
        updateTimerSnap(snap);
        notifyToast(`Created "${created.name}" (${created.category})`, 'ok', 'Study Topic Added');
      } catch (err: any) {
        notifyToast(err?.message || String(err), 'err', 'Topic Error');
      }
    },
    [notifyToast, refreshData, updateTimerSnap],
  );

  const handleDeleteTopic = useCallback(
    async (topicId: string) => {
      try {
        await api.deleteStudyTopic(topicId);
        const snap = await api.getTimerSnapshot();
        updateTimerSnap(snap);
        await refreshData();
        notifyToast('Topic removed (past sessions kept in Dashboard).', 'info');
      } catch (err: any) {
        notifyToast(err?.message || String(err), 'err');
      }
    },
    [notifyToast, refreshData, updateTimerSnap],
  );

  const handleLogManualSession = useCallback(
    async (payload: {
      kind: TimerKind;
      refKey: string;
      title: string;
      category: string;
      color: string;
      studyDate: string;
      minutes: number;
      notes: string;
    }) => {
      const sess = await api.logManualStudySession(
        payload.kind,
        payload.refKey,
        payload.title,
        payload.category,
        payload.color,
        payload.studyDate,
        payload.minutes,
        payload.notes,
      );
      await refreshData();
      notifyToast(
        `${formatDuration(sess.minutes)} logged on ${sess.title}`,
        'ok',
        'Study Logged',
      );
    },
    [notifyToast, refreshData],
  );

  const handleDeleteSession = useCallback(
    async (id: number) => {
      try {
        await api.deleteStudySession(id);
        await refreshData();
        notifyToast('Study session removed.', 'info');
      } catch (err: any) {
        notifyToast(err?.message || String(err), 'err');
      }
    },
    [notifyToast, refreshData],
  );

  const handleToggleTimerRun = useCallback(async () => {
    if (!timerSnap.key && !timerProblem && !timerTopic) return;
    if (!timerSnap.running) {
      unlockAudioContext();
    }
    try {
      const snap = await api.timerToggle();
      updateTimerSnap(snap);
    } catch (err: any) {
      notifyToast(err?.message || String(err), 'err');
    }
  }, [notifyToast, timerProblem, timerTopic, timerSnap.key, timerSnap.running, updateTimerSnap]);

  const handleResetTimer = useCallback(async () => {
    const snap = await api.timerReset();
    updateTimerSnap(snap);
  }, [updateTimerSnap]);

  const handleSaveTimer = useCallback(
    async (markSolved: boolean) => {
      if (!timerSnap.key) return;
      try {
        const res = await api.timerSaveCurrent(markSolved);
        const snap = await api.getTimerSnapshot();
        updateTimerSnap(snap);
        await refreshData();
        notifyToast(
          res.markedSolved
            ? `Solved · ${formatDuration(res.totalMinutes)} total logged`
            : `+${res.minutesSaved}m saved (${formatDuration(res.totalMinutes)} total)`,
          'ok',
          res.title,
        );
      } catch (err: any) {
        notifyToast(err?.message || String(err), 'err', 'Save Time');
      }
    },
    [notifyToast, refreshData, timerSnap.key, updateTimerSnap],
  );

  const handleModalCloudSynced = useCallback(async () => {
    await refreshData();
    const snap = await api.getTimerSnapshot();
    updateTimerSnap(snap);
  }, [refreshData, updateTimerSnap]);

  const handleToggleTheme = useCallback(async () => {
    if (!settings) return;
    const nextTheme = settings.theme === 'dark' ? 'light' : 'dark';
    document.documentElement.setAttribute('data-theme', nextTheme);
    const saved = await api.saveSettings({ ...settings, theme: nextTheme });
    setSettings(saved);
  }, [settings]);

  const handleEnterMini = useCallback(async () => {
    setMiniMode(true);
    await api.enterMiniMode();
  }, []);

  const handleExitMini = useCallback(async () => {
    setMiniMode(false);
    await api.exitMiniMode();
  }, []);

  const handleHideToTray = useCallback(async () => {
    const ok = await api.hideToTray();
    if (!ok) {
      notifyToast('System tray not detected — minimized to the taskbar instead.', 'info', 'Tray');
    }
  }, [notifyToast]);

  const workLists: WorkLists = useMemo(() => {
    const active = problems.filter((p) => p.status === 'In Progress');
    const upcoming = problems.filter((p) => p.status === 'Todo').slice(0, 8);
    return { active, upcoming };
  }, [problems]);

  const handleSyncCloudNow = useCallback(async () => {
    try {
      const res = await api.syncCloudNow();
      const st = await api.getCloudSyncStatus();
      setCloudStatus(st);
      await refreshData();
      notifyToast(res.summary || 'Cloud sync complete.', 'ok', 'Cloud Sync');
    } catch (err: any) {
      notifyToast(err?.message || String(err), 'err', 'Cloud Sync Failed');
    }
  }, [notifyToast, refreshData]);

  const commandActions: CommandAction[] = useMemo(
    () => [
      { id: 'log-study', label: 'Log Study Session', run: () => setLogStudyOpen(true) },
      { id: 'phone-remote', label: 'Phone & Cloud Sync (QR Code)', run: () => setRemoteOpen(true) },
      { id: 'cloud-sync', label: 'Sync Cloud Now (GitHub Gist)', run: handleSyncCloudNow },
      { id: 'sync', label: 'Sync Now with Codeforces', shortcut: 'Ctrl+R', run: handleSyncNow },
      { id: 'tray', label: 'Hide to System Tray', shortcut: 'Ctrl+H', run: handleHideToTray },
      { id: 'zoom-in', label: 'Zoom In UI', shortcut: 'Ctrl++', run: () => applyZoom(zoom + 0.1) },
      { id: 'zoom-out', label: 'Zoom Out UI', shortcut: 'Ctrl+-', run: () => applyZoom(zoom - 0.1) },
      { id: 'zoom-reset', label: 'Reset UI Zoom (100%)', shortcut: 'Ctrl+0', run: () => applyZoom(1.0) },
      { id: 'tab-tracker', label: 'Go to Tracker', shortcut: '1', run: () => setTab('tracker') },
      { id: 'tab-dash', label: 'Go to Study & Upsolve Dashboard', shortcut: '2', run: () => setTab('dashboard') },
      { id: 'tab-timer', label: 'Go to Study Timer', shortcut: '3', run: () => setTab('timer') },
      { id: 'tab-settings', label: 'Go to Settings', shortcut: '4', run: () => setTab('settings') },
      { id: 'float', label: 'Float Always-On-Top Mini Timer', run: handleEnterMini },
      { id: 'add', label: 'Add Codeforces Problem Manually', run: () => setAddOpen(true) },
      { id: 'plan-hard', label: 'Plan Deadlines: Hard → Easy', run: () => handleReplan('hard', false) },
      { id: 'plan-easy', label: 'Plan Deadlines: Easy → Hard', run: () => handleReplan('easy', false) },
      { id: 'plan-newest', label: 'Plan Deadlines: Newest Contest First', run: () => handleReplan('newest', false) },
      { id: 'plan-random', label: 'Plan Deadlines: Random Shuffle', run: () => handleReplan('random', true) },
      { id: 'theme', label: 'Toggle Dark / Light Theme', run: handleToggleTheme },
    ],
    [applyZoom, handleEnterMini, handleHideToTray, handleReplan, handleSyncCloudNow, handleSyncNow, handleToggleTheme, zoom],
  );

  // Global keyboard & Ctrl+Wheel zoom shortcuts
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.ctrlKey || e.metaKey) {
        const k = e.key.toLowerCase();
        if (k === 'k') {
          e.preventDefault();
          setPaletteOpen((o) => !o);
          return;
        }
        if (k === 'r') {
          e.preventDefault();
          void handleSyncNow();
          return;
        }
        if (k === 'h') {
          e.preventDefault();
          void handleHideToTray();
          return;
        }
        if (e.key === '+' || e.key === '=' || e.code === 'Equal' || e.code === 'NumpadAdd') {
          e.preventDefault();
          applyZoom(zoom + 0.1);
          return;
        }
        if (e.key === '-' || e.key === '_' || e.code === 'Minus' || e.code === 'NumpadSubtract') {
          e.preventDefault();
          applyZoom(zoom - 0.1);
          return;
        }
        if (e.key === '0' || e.code === 'Digit0' || e.code === 'Numpad0') {
          e.preventDefault();
          applyZoom(1.0);
          return;
        }
      }
      if (e.key === 'Escape') {
        if (paletteOpen) setPaletteOpen(false);
        else if (remoteOpen) setRemoteOpen(false);
        else if (logStudyOpen) setLogStudyOpen(false);
        else if (selectedProblem) setSelectedProblem(null);
        return;
      }
      const tag = (e.target as HTMLElement)?.tagName;
      if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return;
      if (e.key === '/') {
        e.preventDefault();
        setTab('tracker');
        setTimeout(() => searchInputRef.current?.focus(), 10);
      } else if (e.key === '1') setTab('tracker');
      else if (e.key === '2') setTab('dashboard');
      else if (e.key === '3') setTab('timer');
      else if (e.key === '4') setTab('settings');
    };

    const onWheel = (e: WheelEvent) => {
      if (e.ctrlKey || e.metaKey) {
        e.preventDefault();
        const delta = e.deltaY < 0 ? 0.1 : -0.1;
        applyZoom(zoom + delta);
      }
    };

    window.addEventListener('keydown', onKey);
    window.addEventListener('wheel', onWheel, { passive: false });
    return () => {
      window.removeEventListener('keydown', onKey);
      window.removeEventListener('wheel', onWheel);
    };
  }, [applyZoom, handleHideToTray, handleSyncNow, logStudyOpen, paletteOpen, remoteOpen, selectedProblem, zoom]);

  if (loading || !settings || !stats) {
    return (
      <div style={{ display: 'flex', height: '100%', alignItems: 'center', justifyContent: 'center', color: 'var(--ink-secondary)' }}>
        Loading Upsolve Tracker…
      </div>
    );
  }

  if (miniMode) {
    return (
      <>
        <MiniTimer
          timerSnap={timerSnap}
          problem={timerProblem}
          topic={timerTopic}
          displayMs={timerDisplayMs}
          overtime={timerOvertime}
          running={timerSnap.running}
          theme={settings.theme}
          onToggleRun={handleToggleTimerRun}
          onReset={handleResetTimer}
          onSave={handleSaveTimer}
          onExpand={handleExitMini}
          onHideToTray={handleHideToTray}
        />
        <ToastStack toasts={toasts} onDismiss={(id) => setToasts((p) => p.filter((t) => t.id !== id))} />
      </>
    );
  }

  return (
    <div class="shell">
      {/* Left Navigation Rail */}
      <aside class={`sidebar ${sidebarCollapsed ? 'collapsed' : ''}`}>
        <div class="brand">
          <svg class="brand-logo" viewBox="0 0 128 128" fill="none">
            <rect width="128" height="128" rx="28" fill="#1E293B" />
            <rect x="24" y="64" width="18" height="36" rx="5" fill="#38BDF8" />
            <rect x="55" y="44" width="18" height="56" rx="5" fill="#818CF8" />
            <rect x="86" y="24" width="18" height="76" rx="5" fill="#34D399" />
            <path d="M26 48L56 30L76 39L100 18" stroke="#FBBF24" stroke-width="6" stroke-linecap="round" stroke-linejoin="round" />
          </svg>
          {!sidebarCollapsed && (
            <div class="brand-text">
              <div class="brand-title">Upsolve Tracker</div>
              <div class="brand-sub">{settings.handle || 'Universal Study'}</div>
            </div>
          )}
        </div>

        <nav class="nav-list">
          <button class={`nav-btn ${tab === 'tracker' ? 'active' : ''}`} onClick={() => setTab('tracker')} title="Tracker (1)">
            <span>☰</span>
            {!sidebarCollapsed && <span>Tracker</span>}
            {!sidebarCollapsed && <span class="nav-badge">{stats.pending}</span>}
          </button>
          <button class={`nav-btn ${tab === 'dashboard' ? 'active' : ''}`} onClick={() => setTab('dashboard')} title="Dashboard (2)">
            <span>◔</span>
            {!sidebarCollapsed && <span>Dashboard</span>}
            {!sidebarCollapsed && stats.studiedTodayMin > 0 && (
              <span class="nav-badge">{formatHoursShortBadge(stats.studiedTodayMin)}</span>
            )}
          </button>
          <button class={`nav-btn ${tab === 'timer' ? 'active' : ''}`} onClick={() => setTab('timer')} title="Timer (3)">
            <span>⏱</span>
            {!sidebarCollapsed && <span>Timer</span>}
            {!sidebarCollapsed && timerSnap.running && (
              <span class="nav-badge" style={{ background: '#16a34a', color: '#fff' }}>LIVE</span>
            )}
          </button>
          <button class={`nav-btn ${tab === 'settings' ? 'active' : ''}`} onClick={() => setTab('settings')} title="Settings (4)">
            <span>⚙</span>
            {!sidebarCollapsed && <span>Settings</span>}
          </button>
        </nav>

        <div class="sidebar-spacer" />

        {/* Docked live timer preview on non-timer tabs (works for both topics & CF problems) */}
        {!sidebarCollapsed && tab !== 'timer' && timerSnap.key && (timerSnap.running || timerSnap.elapsedMs > 0) && (
          <div class="docked-timer">
            <div class="docked-timer-top">
              <span class="docked-timer-name" title={timerSnap.problemName}>
                {timerSnap.problemName}
              </span>
              <div style={{ display: 'flex', gap: '0.15rem' }}>
                <button class="btn ghost sm" title="Minimize to Tray" onClick={handleHideToTray}>⬇</button>
                <button class="btn ghost sm" title="Float Always-On-Top" onClick={handleEnterMini}>📌</button>
              </div>
            </div>
            <div class={`docked-timer-clock ${timerOvertime ? 'over' : timerSnap.running ? 'running' : ''}`}>
              {(timerOvertime ? '+' : '') + formatClock(timerDisplayMs)}
            </div>
            <div style={{ display: 'flex', gap: '0.4rem' }}>
              <button class="btn sm primary" style={{ flex: 1 }} onClick={handleToggleTimerRun}>
                {timerSnap.running ? 'Pause' : 'Resume'}
              </button>
              <button class="btn sm" onClick={() => setTab('timer')}>Open</button>
            </div>
          </div>
        )}

        {/* Sync Card */}
        {!sidebarCollapsed ? (
          <div class="sync-card">
            <button class="btn primary" style={{ width: '100%' }} onClick={handleSyncNow} disabled={syncing}>
              {syncing ? '↻ Syncing…' : '↻ Sync Now'}
            </button>
            <div class="sync-meta">
              {syncing
                ? syncStageMsg
                : lastSyncAt
                  ? `Synced ${formatRelativeTime(lastSyncAt)}`
                  : 'Never synced yet'}
            </div>
          </div>
        ) : (
          <button class="btn primary icon" title="Sync Now" onClick={handleSyncNow} disabled={syncing}>
            ↻
          </button>
        )}

        <div class="sidebar-foot">
          <button class="btn ghost sm" title="Toggle theme" onClick={handleToggleTheme}>
            {settings.theme === 'dark' ? '☀' : '☾'}
          </button>
          <button class="btn ghost sm" title="Hide to System Tray (Ctrl+H)" onClick={handleHideToTray}>
            ⬇
          </button>
          <button
            class="btn ghost sm"
            title={
              cloudStatus?.connected
                ? `Cloud Sync Active${remoteStatus?.running ? ` · LAN :${remoteStatus.port}` : ''}`
                : remoteStatus?.running
                  ? `LAN Remote Active (:${remoteStatus.port})`
                  : 'Phone & Cloud Sync (QR Code)'
            }
            style={cloudStatus?.connected || remoteStatus?.running ? { color: 'var(--done-fg)' } : undefined}
            onClick={() => setRemoteOpen(true)}
          >
            📱
          </button>
          {!sidebarCollapsed && (
            <div class="zoom-bar" title="Zoom UI (Ctrl++ / Ctrl+- / Ctrl+0)">
              <button type="button" onClick={() => applyZoom(zoom - 0.1)} title="Zoom out (Ctrl+-)">−</button>
              <button type="button" class="zoom-val" onClick={() => applyZoom(1.0)} title="Reset zoom (Ctrl+0)">
                {Math.round(zoom * 100)}%
              </button>
              <button type="button" onClick={() => applyZoom(zoom + 0.1)} title="Zoom in (Ctrl++)">+</button>
            </div>
          )}
          {!sidebarCollapsed && (
            <button class="btn ghost sm" style={{ flex: 1 }} onClick={() => setPaletteOpen(true)} title="Command Palette">
              ⌘K
            </button>
          )}
          <button
            class="btn ghost sm"
            title={sidebarCollapsed ? 'Expand sidebar' : 'Collapse sidebar'}
            onClick={() => setSidebarCollapsed((c) => !c)}
          >
            {sidebarCollapsed ? '»' : '«'}
          </button>
        </div>
      </aside>

      {/* Main Content */}
      <main class="main">
        {tab === 'tracker' && (
          <TrackerView
            problems={problems}
            settings={settings}
            syncing={syncing}
            selectedKey={selectedProblem?.key || null}
            searchInputRef={searchInputRef}
            onSelectProblem={(p) => setSelectedProblem(p)}
            onStatusChange={handleStatusChange}
            onStartTimer={handleStartTimerFor}
            onSortChange={async (s) => {
              setSortBy(s);
              await refreshData(s);
            }}
            onReplan={handleReplan}
            onOpenAdd={() => setAddOpen(true)}
            onOpenSettings={() => setTab('settings')}
            onSyncNow={handleSyncNow}
            onQuickSaveHandle={async (handle) => {
              const saved = await api.saveSettings({ ...settings, handle });
              setSettings(saved);
            }}
            onToggleHideSolved={async (hide) => {
              if (settings.hideSolved !== hide) {
                const saved = await api.saveSettings({ ...settings, hideSolved: hide });
                setSettings(saved);
              }
            }}
          />
        )}

        {tab === 'dashboard' && (
          <DashboardView
            stats={stats}
            settings={settings}
            studyTopics={studyTopics}
            liveTimerMs={totalTimerMs}
            liveTimerRunning={timerSnap.running}
            lastSyncAt={lastSyncAt}
            lastSyncSummary={lastSyncSummary}
            onStartTimer={handleStartTimerFor}
            onStartTopicTimer={handleSelectTopic}
            onOpenLogStudy={() => setLogStudyOpen(true)}
            onDeleteSession={handleDeleteSession}
          />
        )}

        {tab === 'timer' && (
          <TimerView
            workLists={workLists}
            studyTopics={studyTopics}
            timerSnap={timerSnap}
            currentProblem={timerProblem}
            currentTopic={timerTopic}
            displayMs={timerDisplayMs}
            overtime={timerOvertime}
            running={timerSnap.running}
            elapsedMs={timerSnap.elapsedMs}
            mode={timerSnap.mode}
            limitMin={timerSnap.limitMin}
            soundEnabled={settings.soundEnabled}
            theme={settings.theme}
            onSelectKey={async (k) => {
              try {
                const snap = await api.timerSelect(k);
                updateTimerSnap(snap);
              } catch (err: any) {
                notifyToast(err?.message || String(err), 'err');
              }
            }}
            onSelectTopic={handleSelectTopic}
            onCreateTopic={handleCreateTopic}
            onDeleteTopic={handleDeleteTopic}
            onRefreshList={() => refreshData()}
            onSetMode={async (m) => {
              const snap = await api.timerSetMode(m);
              updateTimerSnap(snap);
            }}
            onSetLimit={async (min) => {
              const snap = await api.timerSetLimit(min);
              updateTimerSnap(snap);
            }}
            onToggleRun={handleToggleTimerRun}
            onReset={handleResetTimer}
            onSave={handleSaveTimer}
            onToggleSound={async () => {
              const saved = await api.saveSettings({ ...settings, soundEnabled: !settings.soundEnabled });
              setSettings(saved);
            }}
            onEnterMini={handleEnterMini}
            onHideToTray={handleHideToTray}
            onOpenLogStudy={() => setLogStudyOpen(true)}
          />
        )}

        {tab === 'settings' && (
          <SettingsView
            settings={settings}
            vjudge={vjudge}
            remoteStatus={remoteStatus}
            cloudStatus={cloudStatus}
            appVersion={appVersion}
            onPreviewZoom={applyZoom}
            onSave={async (next) => {
              const saved = await api.saveSettings(next);
              setSettings(saved);
              const nextZoom = clampZoom(saved.uiZoom || 1.0);
              setZoomState(nextZoom);
              applyRootZoom(nextZoom);
              document.documentElement.setAttribute('data-theme', saved.theme);
              await refreshData();
              void api.getRemoteStatus().then(setRemoteStatus).catch(() => {});
              void api.getCloudSyncStatus().then(setCloudStatus).catch(() => {});
              notifyToast('Settings saved.', 'ok');
            }}
            onOpenVjudgeModal={() => setVjudgeOpen(true)}
            onDisconnectVjudge={async () => {
              await api.disconnectVjudge();
              setVjudge({ connected: false, username: '' });
              notifyToast('Vjudge account disconnected.', 'info');
            }}
            onOpenRemote={() => setRemoteOpen(true)}
            onSyncCloud={handleSyncCloudNow}
            onImported={() => refreshData()}
            notifyToast={notifyToast}
          />
        )}
      </main>

      <ProblemDrawer
        problem={selectedProblem}
        theme={settings.theme}
        onClose={() => setSelectedProblem(null)}
        onUpdated={async () => {
          await refreshData();
          notifyToast('Problem updated.', 'ok');
        }}
        onDeleted={async () => {
          await refreshData();
          notifyToast('Problem removed from tracker.', 'info');
        }}
        onStartTimer={(k) => {
          setSelectedProblem(null);
          handleStartTimerFor(k);
        }}
      />

      <AddProblemModal
        open={addOpen}
        onClose={() => setAddOpen(false)}
        onAdded={async (p) => {
          await refreshData();
          notifyToast(`Added ${p.name} (${p.key})`, 'ok');
        }}
      />

      <LogStudyModal
        open={logStudyOpen}
        topics={studyTopics}
        problems={problems}
        initialTopicId={timerSnap.kind === 'topic' ? timerSnap.key : undefined}
        onClose={() => setLogStudyOpen(false)}
        onSubmit={handleLogManualSession}
      />

      <PhoneRemoteModal
        open={remoteOpen}
        status={remoteStatus}
        cloudStatus={cloudStatus}
        onStatusChange={handleRemoteStatusChange}
        onCloudStatusChange={handleCloudStatusChange}
        onCloudSynced={handleModalCloudSynced}
        onClose={() => setRemoteOpen(false)}
        notifyToast={notifyToast}
      />

      <VjudgeModal
        open={vjudgeOpen}
        onClose={() => setVjudgeOpen(false)}
        onConnected={(st) => {
          setVjudge(st);
          notifyToast(`Connected as ${st.username}`, 'ok', 'Vjudge');
        }}
      />

      <CommandPalette
        open={paletteOpen}
        onClose={() => setPaletteOpen(false)}
        actions={commandActions}
      />

      <ToastStack
        toasts={toasts}
        onDismiss={(id) => setToasts((prev) => prev.filter((t) => t.id !== id))}
      />
    </div>
  );
}

function formatHoursShortBadge(mins: number): string {
  if (mins < 60) return `${mins}m`;
  const h = mins / 60;
  return `${Number.isInteger(h) ? h : h.toFixed(1)}h`;
}
