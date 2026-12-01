import { lazy, Suspense } from 'preact/compat';
import { useCallback, useEffect, useMemo, useRef, useState } from 'preact/hooks';
import { api, onEvent, restoreDesktopView, saveDesktopView, type DesktopViewState } from './api';
import { AddProblemModal } from './components/AddProblemModal';
import { CommandAction, CommandPalette } from './components/CommandPalette';
import { MiniTimer } from './components/MiniTimer';
import { ProblemDrawer } from './components/ProblemDrawer';
import { SolveCelebration } from './components/SolveCelebration';
import { ToastStack } from './components/Toast';
import type { TrackerFilters } from './components/TrackerView';
import { useTimerClock, type TimerReading } from './hooks/useTimerClock';
import { useWindowProtection } from './hooks/useWindowProtection';
import type {
  CloudSyncStatus,
  DashboardStats,
  PlanOrder,
  Problem,
  ProblemStatus,
  RemoteStatus,
  Settings,
  SolveCelebration as SolveCelebrationData,
  SyncProgress,
  SyncResult,
  TimerKind,
  TimerSnapshot,
  ToastItem,
  Workspace,
} from './types';
import { isGrandCelebration, playOvertimeChime, playSolveFanfare, playSoundCue } from './utils/celebrate';
import { formatClock, formatDuration, formatHoursShort, formatRelativeTime, todayISO, unlockAudioContext } from './utils/format';

const DashboardView = lazy(() => import('./components/DashboardView').then((module) => ({ default: module.DashboardView })));
const LogStudyModal = lazy(() => import('./components/LogStudyModal').then((module) => ({ default: module.LogStudyModal })));
const PhoneRemoteModal = lazy(() => import('./components/PhoneRemoteModal').then((module) => ({ default: module.PhoneRemoteModal })));
const SettingsView = lazy(() => import('./components/SettingsView').then((module) => ({ default: module.SettingsView })));
const TimerView = lazy(() => import('./components/TimerView').then((module) => ({ default: module.TimerView })));
const TodayView = lazy(() => import('./components/TodayView'));
const TrackerView = lazy(() => import('./components/TrackerView').then((module) => ({ default: module.TrackerView })));

type Tab = DesktopViewState['tab'];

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
  const [tab, setTab] = useState<Tab>('today');
  const [sidebarCollapsed, setSidebarCollapsed] = useState(false);

  const [appVersion, setAppVersion] = useState('1.0.0');
  const [glassPillSupported, setGlassPillSupported] = useState(true);
  const [settings, setSettings] = useState<Settings | null>(null);
  const [workspace, setWorkspace] = useState<Workspace>({ problems: [], studyTopics: [] });
  const { problems, studyTopics } = workspace;
  const [stats, setStats] = useState<DashboardStats | null>(null);
  const [dashboardError, setDashboardError] = useState('');
  const [dashboardRetry, setDashboardRetry] = useState(0);
  const [localDay, setLocalDay] = useState(todayISO);
  const statsSource = useRef<{ workspace: Workspace; day: string } | null>(null);
  const [lastSyncAt, setLastSyncAt] = useState('');
  const [lastSyncSummary, setLastSyncSummary] = useState('');
  const [filters, setFilters] = useState<TrackerFilters>({ search: '', filter: 'active', ratingBand: 'all', sortBy: 'priority', page: 0 });
  const [bootError, setBootError] = useState('');
  const bootReady = useRef(false);
  const workspaceLoad = useRef<{ pending: boolean; again: boolean }>({ pending: false, again: false });

  const [syncing, setSyncing] = useState(false);
  const [syncStageMsg, setSyncStageMsg] = useState('');

  const [selectedKey, setSelectedKey] = useState<string | null>(null);
  const selectedProblem = useMemo(() => problems.find((p) => p.key === selectedKey) ?? null, [problems, selectedKey]);
  const [addOpen, setAddOpen] = useState(false);
  const [logStudy, setLogStudy] = useState<{ topicId?: string; problemKey?: string } | null>(null);
  const logStudyOpen = logStudy !== null;
  const [newGoalSignal, setNewGoalSignal] = useState(0);
  const [remoteOpen, setRemoteOpen] = useState(false);
  const [remoteStatus, setRemoteStatus] = useState<RemoteStatus | null>(null);
  const [cloudStatus, setCloudStatus] = useState<CloudSyncStatus | null>(null);
  const [paletteOpen, setPaletteOpen] = useState(false);
  const [toasts, setToasts] = useState<ToastItem[]>([]);
  const [celebration, setCelebration] = useState<{ id: number; data: SolveCelebrationData } | null>(null);

  const [timer, setTimer] = useState<TimerReading>(() => ({ snapshot: EMPTY_TIMER, receivedAt: performance.now() }));
  const timerSnap = timer.snapshot;
  const [miniMode, setMiniMode] = useState(false);
  const [zoom, setZoomState] = useState(1.0);
  const zoomSaveTimerRef = useRef<number | null>(null);
  const settingsRef = useRef<Settings | null>(null);
  const searchInputRef = useRef<HTMLInputElement | null>(null);
  const focusTrackerSearch = useRef(false);
  const toastIdRef = useRef(1);
  const celebrationIdRef = useRef(1);
  const prevTimerSnapRef = useRef<TimerSnapshot | null>(null);
  const localTimerCueUntilRef = useRef(0);

  useWindowProtection(loading || !!selectedProblem || addOpen || logStudyOpen || remoteOpen);

  useEffect(() => {
    if (!loading && !bootError) saveDesktopView({ tab, filters, sidebarCollapsed });
  }, [loading, bootError, tab, filters, sidebarCollapsed]);

  const updateTimerSnap = useCallback((snap: TimerSnapshot) => {
    prevTimerSnapRef.current = snap;
    setTimer({ snapshot: snap, receivedAt: performance.now() });
  }, []);

  const setTrackerSearchInput = useCallback((input: HTMLInputElement | null) => {
    searchInputRef.current = input;
    if (input && focusTrackerSearch.current) {
      input.focus();
      focusTrackerSearch.current = false;
    }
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

  const triggerCelebration = useCallback((data: SolveCelebrationData, soundOverride?: boolean) => {
    const id = celebrationIdRef.current++;
    setCelebration({ id, data });
    playSolveFanfare(soundOverride ?? (settingsRef.current?.soundEnabled ?? true), isGrandCelebration(data));
  }, []);

  const dismissCelebration = useCallback(() => setCelebration(null), []);

  useEffect(() => {
    const unlock = () => unlockAudioContext();
    window.addEventListener('pointerdown', unlock, { capture: true, passive: true, once: true });
    window.addEventListener('keydown', unlock, { capture: true, passive: true, once: true });
    return () => {
      window.removeEventListener('pointerdown', unlock, true);
      window.removeEventListener('keydown', unlock, true);
    };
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
          prev.cloudProvider === (next.provider || '') &&
          prev.cloudGistId === next.gistId &&
          prev.cloudDriveFileId === (next.driveFileId || '') &&
          prev.googleClientId === (next.googleClientId || prev.googleClientId) &&
          prev.cloudPwaUrl === next.pwaUrl)
      ) {
        return prev;
      }
      return {
        ...prev,
        cloudSyncEnabled: next.enabled,
        cloudProvider: next.provider || '',
        cloudGistId: next.gistId,
        cloudDriveFileId: next.driveFileId || '',
        googleClientId: next.googleClientId ?? prev.googleClientId,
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

  const refreshData = useCallback(async () => {
    const request = workspaceLoad.current;
    request.again = true;
    if (!bootReady.current || request.pending) return;
    request.pending = true;
    try {
      do {
        request.again = false;
        const next = await api.getWorkspace();
        if (!request.again) {
          setWorkspace(next);
          setSelectedKey((key) => key && next.problems.some((p) => p.key === key) ? key : null);
        }
      } while (request.again);
    } catch (error) {
      notifyToast(String(error), 'err', 'Refresh failed');
    } finally {
      request.pending = false;
    }
  }, [notifyToast]);

  const loadBootstrap = useCallback(async () => {
    setLoading(true);
    setBootError('');
    try {
      const [boot, resume] = await Promise.all([
        api.getBootstrap(),
        bootReady.current ? null : restoreDesktopView(),
      ]);
      setAppVersion(boot.appVersion);
      setGlassPillSupported(boot.glassPillSupported !== false);
      setSettings(boot.settings);
      setWorkspace({ problems: boot.problems, studyTopics: boot.studyTopics });
      setFilters((previous) => resume?.view?.filters ?? {
        ...previous, filter: boot.settings.hideSolved ? 'active' : 'all',
      });
      if (resume?.view) {
        setTab(resume.view.tab);
        setSidebarCollapsed(resume.view.sidebarCollapsed);
      }
      if (resume) setMiniMode(resume.mini);
      setLastSyncAt(boot.lastSyncAt);
      setLastSyncSummary(boot.lastSyncSummary);
      updateTimerSnap(boot.timerSnapshot || EMPTY_TIMER);
      const initialZoom = clampZoom(boot.settings.uiZoom || 1.0);
      setZoomState(initialZoom);
      applyRootZoom(initialZoom);
      document.documentElement.setAttribute('data-theme', boot.settings.theme || 'dark');
      bootReady.current = true;
      if (workspaceLoad.current.again) void refreshData();
    } catch (error) {
      setBootError(String(error));
    } finally {
      setLoading(false);
    }
  }, [refreshData, updateTimerSnap]);

  useEffect(() => {
    void loadBootstrap();
  }, [loadBootstrap]);

  useEffect(() => {
    if (tab !== 'dashboard' || !settingsRef.current) return;
    if (statsSource.current?.workspace === workspace && statsSource.current.day === localDay) return;
    let active = true;
    setDashboardError('');
    void api.getDashboardStats().then((next) => {
      if (!active) return;
      statsSource.current = { workspace, day: localDay };
      setStats(next);
    }).catch((error) => {
      if (active) setDashboardError(String(error));
    });
    return () => { active = false; };
  }, [tab, workspace, localDay, dashboardRetry]);

  useEffect(() => {
    let timeout: number | undefined;
    const update = () => {
      window.clearTimeout(timeout);
      setLocalDay(todayISO());
      const midnight = new Date();
      midnight.setHours(24, 0, 0, 0);
      timeout = window.setTimeout(update, Math.max(1000, midnight.getTime() - Date.now() + 100));
    };
    update();
    window.addEventListener('focus', update);
    return () => {
      window.clearTimeout(timeout);
      window.removeEventListener('focus', update);
    };
  }, []);

  useEffect(() => {
    if (tab !== 'settings') return;
    void api.getRemoteStatus().then(handleRemoteStatusChange).catch(() => {});
    void api.getCloudSyncStatus().then(handleCloudStatusChange).catch(() => {});
  }, [tab, handleRemoteStatusChange, handleCloudStatusChange]);

  // Listen to backend Wails events (sync, authoritative timer, tray mutations, mini mode)
  useEffect(() => {
    const offProg = onEvent<SyncProgress>('sync:progress', (p) => {
      setSyncing(true);
      setSyncStageMsg(p.message);
    });
    const offDone = onEvent<SyncResult>('sync:completed', (res) => {
      setSyncing(false);
      setSyncStageMsg('');
      setLastSyncAt(res.lastSyncAt);
      setLastSyncSummary(res.summary);
      if (
        !res.autoSolvedProblems?.length &&
        res.added + res.tried + res.refreshed + (res.reverted || 0) + res.scheduled > 0
      ) {
        playSoundCue(settingsRef.current?.soundEnabled ?? true, 'sync');
      }
      notifyToast(res.summary, res.warnings?.length ? 'info' : 'ok', 'Sync Complete');
    });
    const offErr = onEvent<string>('sync:error', (msg) => {
      setSyncing(false);
      setSyncStageMsg('');
      notifyToast(msg, 'err', 'Sync Failed');
    });
    const offTimer = onEvent<TimerSnapshot>('timer:state', (snap) => {
      const prev = prevTimerSnapRef.current;
      if (prev && Date.now() > localTimerCueUntilRef.current && prev.running !== snap.running) {
        if (snap.running) {
          playSoundCue(settingsRef.current?.soundEnabled ?? true, 'start');
        } else if (snap.elapsedMs > 0) {
          playSoundCue(settingsRef.current?.soundEnabled ?? true, 'pause');
        }
      }
      updateTimerSnap(snap);
    });
    const offOvertime = onEvent<TimerSnapshot>('timer:overtime', (snap, nativePlayed?: boolean, overtimeMin?: number) => {
      localTimerCueUntilRef.current = Date.now() + 500;
      updateTimerSnap(snap);
      if (!nativePlayed) {
        playOvertimeChime(settingsRef.current?.soundEnabled ?? true);
      }
      if (typeof overtimeMin === 'number' && overtimeMin >= 30) {
        const overLabel = formatDuration(overtimeMin);
        notifyToast(
          snap.problemName ? `${snap.problemName} — ${overLabel} in overtime.` : `${overLabel} in overtime — still running.`,
          'info',
          `Overtime Reminder (+${overLabel})`,
        );
      } else {
        notifyToast(
          snap.problemName ? `${snap.problemName} — now counting overtime.` : 'Countdown finished — now counting overtime.',
          'info',
          'Time is up',
        );
      }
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
    const offCloudSynced = onEvent<CloudSyncStatus>('cloud:synced', handleCloudStatusChange);
    const offSolved = onEvent<SolveCelebrationData>('problem:solved', (data) => {
      triggerCelebration(data);
    });
    const offSettings = onEvent<Settings>('settings:changed', (cfg) => {
      setSettings(cfg);
      const nextZoom = clampZoom(cfg.uiZoom || 1.0);
      setZoomState(nextZoom);
      applyRootZoom(nextZoom);
      document.documentElement.setAttribute('data-theme', cfg.theme);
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
      offSolved();
      offSettings();
    };
  }, [handleCloudStatusChange, notifyToast, refreshData, triggerCelebration, updateTimerSnap]);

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
    unlockAudioContext();
    setSyncing(true);
    setSyncStageMsg('Talking to Codeforces…');
    try {
      await api.syncNow();
    } catch (error) {
      if (!window.runtime || !settingsRef.current?.handle || String(error).includes('already running')) {
        setSyncing(false);
        setSyncStageMsg('');
        if (!window.runtime) notifyToast(String(error), 'err', 'Sync Failed');
      }
    }
  }, [notifyToast, syncing]);

  const handleReplan = useCallback(
    async (order: PlanOrder | '', reshuffle: boolean) => {
      try {
        const count = await api.replan(order, reshuffle);
        const cfg = await api.getSettings();
        setSettings(cfg);
        notifyToast(
          count > 0 ? `${count} pending problems scheduled (${cfg.planOrder}).` : 'Nothing pending to schedule.',
          'ok',
          'Schedule Updated',
        );
      } catch (err: any) {
        notifyToast(err?.message || String(err), 'err', 'Replan Failed');
      }
    },
    [notifyToast],
  );

  const handleStatusChange = useCallback(
    async (key: string, status: ProblemStatus) => {
      unlockAudioContext();
      const prevStatus = problems.find((p) => p.key === key)?.status;
      try {
        await api.updateStatus(key, status);
        if (prevStatus && prevStatus !== status && status !== 'Solved') {
          playSoundCue(settingsRef.current?.soundEnabled ?? true, 'status');
        }
      } catch (err: any) {
        notifyToast(err?.message || String(err), 'err');
      }
    },
    [notifyToast, problems],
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

  const handleRoutineFocus = useCallback(async (kind: TimerKind, key: string, minutes: number) => {
    const wasRunning = timerSnap.running;
    if (!wasRunning) unlockAudioContext();
    const snap = await api.startRoutineFocus(kind, key, minutes);
    localTimerCueUntilRef.current = Date.now() + 500;
    updateTimerSnap(snap);
    if (!wasRunning && snap.running) {
      playSoundCue(settingsRef.current?.soundEnabled ?? true, 'start');
    }
    setTab('timer');
  }, [timerSnap.running, updateTimerSnap]);

  const handleCreateTopic = useCallback(
    async (name: string, category: string, color: string) => {
      try {
        const created = await api.createStudyTopic(name, category, color);
        const snap = await api.timerSelectTopic(created.id);
        updateTimerSnap(snap);
        notifyToast(`Created "${created.name}" (${created.category})`, 'ok', 'Study Topic Added');
      } catch (err: any) {
        notifyToast(err?.message || String(err), 'err', 'Topic Error');
      }
    },
    [notifyToast, updateTimerSnap],
  );

  const handleUpdateTopic = useCallback(
    async (id: string, name: string, category: string, color: string) => {
      try {
        const updated = await api.updateStudyTopic(id, name, category, color);
        notifyToast(`Updated "${updated.name}" (${updated.category})`, 'ok', 'Study Topic Updated');
      } catch (err: any) {
        notifyToast(err?.message || String(err), 'err', 'Topic Error');
      }
    },
    [notifyToast],
  );

  const handleDeleteTopic = useCallback(
    async (topicId: string) => {
      try {
        await api.deleteStudyTopic(topicId);
        notifyToast('Topic removed (past sessions kept in Dashboard).', 'info');
      } catch (err: any) {
        notifyToast(err?.message || String(err), 'err');
      }
    },
    [notifyToast, updateTimerSnap],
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
      unlockAudioContext();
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
      playSoundCue(settingsRef.current?.soundEnabled ?? true, 'save');
      notifyToast(
        `${formatDuration(sess.minutes)} logged on ${sess.title}`,
        'ok',
        'Study Logged',
      );
    },
    [notifyToast],
  );

  const handleDeleteSession = useCallback(
    async (id: number) => {
      try {
        await api.deleteStudySession(id);
        notifyToast('Study session removed.', 'info');
      } catch (err: any) {
        notifyToast(err?.message || String(err), 'err');
      }
    },
    [notifyToast],
  );

  const handleToggleTimerRun = useCallback(async () => {
    if (!timerSnap.key && !timerProblem && !timerTopic) return;
    unlockAudioContext();
    try {
      const snap = await api.timerToggle();
      localTimerCueUntilRef.current = Date.now() + 500;
      updateTimerSnap(snap);
      playSoundCue(settingsRef.current?.soundEnabled ?? true, snap.running ? 'start' : 'pause');
    } catch (err: any) {
      notifyToast(err?.message || String(err), 'err');
    }
  }, [notifyToast, timerProblem, timerTopic, timerSnap.key, updateTimerSnap]);

  const handleResetTimer = useCallback(async () => {
    const hadTime = timerSnap.running || timerSnap.elapsedMs > 0;
    unlockAudioContext();
    localTimerCueUntilRef.current = Date.now() + 500;
    const snap = await api.timerReset();
    updateTimerSnap(snap);
    if (hadTime) {
      playSoundCue(settingsRef.current?.soundEnabled ?? true, 'reset');
    }
  }, [timerSnap.elapsedMs, timerSnap.running, updateTimerSnap]);

  const handleSaveTimer = useCallback(
    async (markSolved: boolean) => {
      if (!timerSnap.key) return;
      unlockAudioContext();
      const wasSolved = timerProblem?.status === 'Solved';
      try {
        localTimerCueUntilRef.current = Date.now() + 500;
        const res = await api.timerSaveCurrent(markSolved);
        if (!res.markedSolved || wasSolved || !(settingsRef.current?.celebrationsEnabled ?? true)) {
          playSoundCue(settingsRef.current?.soundEnabled ?? true, 'save');
        }
        if (!(res.markedSolved && !wasSolved && (settingsRef.current?.celebrationsEnabled ?? true))) {
          notifyToast(
            res.markedSolved
              ? `Solved · ${formatDuration(res.totalMinutes)} total logged`
              : `+${res.minutesSaved}m saved (${formatDuration(res.totalMinutes)} total)`,
            'ok',
            res.title,
          );
        }
      } catch (err: any) {
        notifyToast(err?.message || String(err), 'err', 'Save Time');
      }
    },
    [notifyToast, timerProblem?.status, timerSnap.key],
  );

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

  const handleToggleGlassPill = useCallback(async () => {
    try {
      const enabled = await api.toggleGlassPill();
      setSettings((prev) => (prev ? { ...prev, glassPillEnabled: enabled } : prev));
      notifyToast(
        enabled ? 'Click-through glass pill active — clicks pass right through it.' : 'Glass pill hidden.',
        'info',
        'Glass Pill',
      );
    } catch (err: any) {
      notifyToast(err?.message || String(err), 'err', 'Glass Pill');
    }
  }, [notifyToast]);

  const handleHideToTray = useCallback(async () => {
    const ok = await api.hideToTray();
    if (!ok) {
      notifyToast('System tray not detected — minimized to the taskbar instead.', 'info', 'Tray');
    }
  }, [notifyToast]);

  const { nextProblem, pendingCount } = useMemo(() => {
    let firstActive: Problem | undefined;
    let firstTodo: Problem | undefined;
    let pendingCount = 0;
    for (const problem of problems) {
      if (problem.status === 'In Progress') {
        if (!firstActive) firstActive = problem;
        pendingCount += 1;
      } else if (problem.status === 'Todo') {
        if (!firstTodo) firstTodo = problem;
        pendingCount += 1;
      }
    }
    return { nextProblem: firstActive || firstTodo, pendingCount };
  }, [problems]);

  const handleSyncCloudNow = useCallback(async () => {
    try {
      const res = await api.syncCloudNow();
      const st = await api.getCloudSyncStatus();
      setCloudStatus(st);
      notifyToast(res.summary || 'Cloud sync complete.', 'ok', 'Cloud Sync');
    } catch (err: any) {
      notifyToast(err?.message || String(err), 'err', 'Cloud Sync Failed');
    }
  }, [notifyToast]);

  const cloudConnected = Boolean(cloudStatus?.connected ?? settings?.cloudSyncEnabled);

  const commandActions: CommandAction[] = useMemo(
    () => [
      ...(timerSnap.key
        ? [{
            id: 'timer-toggle',
            label: timerSnap.running ? 'Pause Active Timer' : 'Start / Resume Timer',
            shortcut: 'Space',
            run: handleToggleTimerRun,
          }]
        : []),
      { id: 'log-study', label: 'Log Study Session', run: () => setLogStudy({}) },
      { id: 'add-goal', label: 'Add Daily Goal (Today)', run: () => { setTab('today'); setNewGoalSignal((n) => n + 1); } },
      { id: 'phone-remote', label: 'Phone & Cloud Sync (QR Code)', run: () => setRemoteOpen(true) },
      ...(cloudConnected
        ? [{
            id: 'cloud-sync',
            label: cloudStatus?.provider === 'gdrive' ? 'Sync Google Drive Now' : 'Sync Cloud Now',
            run: handleSyncCloudNow,
          }]
        : []),
      { id: 'sync', label: 'Sync Now with Codeforces', shortcut: 'Ctrl+R', run: handleSyncNow },
      { id: 'tray', label: 'Hide to System Tray', shortcut: 'Ctrl+H', run: handleHideToTray },
      { id: 'zoom-in', label: 'Zoom In UI', shortcut: 'Ctrl++', run: () => applyZoom(zoom + 0.1) },
      { id: 'zoom-out', label: 'Zoom Out UI', shortcut: 'Ctrl+-', run: () => applyZoom(zoom - 0.1) },
      { id: 'zoom-reset', label: 'Reset UI Zoom (100%)', shortcut: 'Ctrl+0', run: () => applyZoom(1.0) },
      { id: 'tab-today', label: 'Go to Today’s Plan', shortcut: '1', run: () => setTab('today') },
      { id: 'tab-tracker', label: 'Go to Tracker', shortcut: '2', run: () => setTab('tracker') },
      { id: 'tab-dash', label: 'Go to Study & Upsolve Dashboard', shortcut: '3', run: () => setTab('dashboard') },
      { id: 'tab-timer', label: 'Go to Study Timer', shortcut: '4', run: () => setTab('timer') },
      { id: 'tab-settings', label: 'Go to Settings', shortcut: '5', run: () => setTab('settings') },
      ...(glassPillSupported
        ? [{
            id: 'glass-pill',
            label: settings?.glassPillEnabled
              ? 'Hide Glass Pill Overlay'
              : 'Show Glass Pill Overlay (Click-Through)',
            run: handleToggleGlassPill,
          }]
        : []),
      { id: 'float', label: 'Float Always-On-Top Mini Timer', run: handleEnterMini },
      { id: 'add', label: 'Add Codeforces Problem Manually', run: () => setAddOpen(true) },
      { id: 'plan-hard', label: 'Plan Deadlines: Hard → Easy', run: () => handleReplan('hard', false) },
      { id: 'plan-easy', label: 'Plan Deadlines: Easy → Hard', run: () => handleReplan('easy', false) },
      { id: 'plan-newest', label: 'Plan Deadlines: Newest Contest First', run: () => handleReplan('newest', false) },
      { id: 'plan-random', label: 'Plan Deadlines: Random Shuffle', run: () => handleReplan('random', true) },
      { id: 'toggle-sidebar', label: sidebarCollapsed ? 'Expand Sidebar' : 'Collapse Sidebar', run: () => setSidebarCollapsed((c) => !c) },
      { id: 'theme', label: 'Toggle Dark / Light Theme', run: handleToggleTheme },
    ],
    [
      applyZoom,
      cloudConnected,
      cloudStatus?.provider,
      glassPillSupported,
      handleEnterMini,
      handleHideToTray,
      handleReplan,
      handleSyncCloudNow,
      handleSyncNow,
      handleToggleGlassPill,
      handleToggleTheme,
      handleToggleTimerRun,
      settings?.glassPillEnabled,
      sidebarCollapsed,
      timerSnap.key,
      timerSnap.running,
      zoom,
    ],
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
        if (celebration) setCelebration(null);
        else if (paletteOpen) setPaletteOpen(false);
        else if (remoteOpen) setRemoteOpen(false);
        else if (logStudyOpen) setLogStudy(null);
        else if (addOpen) setAddOpen(false);
        else if (selectedKey) setSelectedKey(null);
        return;
      }
      if (paletteOpen || remoteOpen || logStudyOpen || addOpen || selectedKey || miniMode) return;
      if ((e.target as HTMLElement)?.closest?.('input, textarea, select, [contenteditable]')) return;
      if (tab === 'timer' && e.key === ' ' && !e.ctrlKey && !e.metaKey && !e.altKey) {
        if (!(e.target as HTMLElement)?.closest?.('button, a')) {
          e.preventDefault();
          void handleToggleTimerRun();
        }
        return;
      }
      if (e.key === '/') {
        e.preventDefault();
        if (searchInputRef.current) searchInputRef.current.focus();
        else {
          focusTrackerSearch.current = true;
          setTab('tracker');
        }
      } else if (e.key === '1') setTab('today');
      else if (e.key === '2') setTab('tracker');
      else if (e.key === '3') setTab('dashboard');
      else if (e.key === '4') setTab('timer');
      else if (e.key === '5') setTab('settings');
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
  }, [applyZoom, celebration, handleHideToTray, handleSyncNow, handleToggleTimerRun, addOpen, logStudyOpen, miniMode, paletteOpen, remoteOpen, selectedKey, tab, zoom]);

  if (loading) return <ViewMessage>Loading Copperlit…</ViewMessage>;
  if (!settings) {
    return (
      <ViewMessage>
        <p>{bootError || 'Could not load the tracker.'}</p>
        <button class="btn primary" onClick={loadBootstrap}>Try Again</button>
      </ViewMessage>
    );
  }

  if (miniMode) {
    return (
      <>
        <MiniTimer
          timer={timer}
          problem={timerProblem}
          topic={timerTopic}
          theme={settings.theme}
          onToggleRun={handleToggleTimerRun}
          onReset={handleResetTimer}
          onSave={handleSaveTimer}
          onExpand={handleExitMini}
          onHideToTray={handleHideToTray}
        />
        <ToastStack toasts={toasts} onDismiss={(id) => setToasts((p) => p.filter((t) => t.id !== id))} />
        <SolveCelebration
          celebration={celebration}
          theme={settings.theme}
          compact
          onDismiss={dismissCelebration}
        />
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
              <div class="brand-title">Copperlit</div>
              <div class="brand-sub">{settings.handle || 'Universal Study'}</div>
            </div>
          )}
        </div>

        <nav class="nav-list">
          <button class={`nav-btn ${tab === 'today' ? 'active' : ''}`} onClick={() => setTab('today')} title="Today (1)">
            <NavIcon name="today" />
            {!sidebarCollapsed && <span>Today</span>}
          </button>
          <button class={`nav-btn ${tab === 'tracker' ? 'active' : ''}`} onClick={() => setTab('tracker')} title="Tracker (2)">
            <NavIcon name="tracker" />
            {!sidebarCollapsed && <span>Tracker</span>}
            {!sidebarCollapsed && <span class="nav-badge">{pendingCount}</span>}
          </button>
          <button class={`nav-btn ${tab === 'dashboard' ? 'active' : ''}`} onClick={() => setTab('dashboard')} title="Dashboard (3)">
            <NavIcon name="dashboard" />
            {!sidebarCollapsed && <span>Dashboard</span>}
            {!sidebarCollapsed && statsSource.current?.day === localDay && (stats?.studiedTodayMin ?? 0) > 0 && (
              <span class="nav-badge">{formatHoursShort(stats?.studiedTodayMin ?? 0)}</span>
            )}
          </button>
          <button class={`nav-btn ${tab === 'timer' ? 'active' : ''}`} onClick={() => setTab('timer')} title="Timer (4)">
            <NavIcon name="timer" />
            {!sidebarCollapsed && <span>Timer</span>}
            {!sidebarCollapsed && timerSnap.running && (
              <span class="nav-badge" style={{ background: '#16a34a', color: '#fff' }}>LIVE</span>
            )}
            {sidebarCollapsed && timerSnap.running && (
              <span class="nav-live-dot" aria-label="Timer running" />
            )}
          </button>
          <button class={`nav-btn ${tab === 'settings' ? 'active' : ''}`} onClick={() => setTab('settings')} title="Settings (5)">
            <NavIcon name="settings" />
            {!sidebarCollapsed && <span>Settings</span>}
          </button>
        </nav>

        <div class="sidebar-spacer" />

        {/* Docked live timer preview on non-timer tabs (works for both topics & CF problems) */}
        {!sidebarCollapsed && tab !== 'timer' && timerSnap.key && (timerSnap.running || timerSnap.elapsedMs > 0) && (
          <div class={`docked-timer ${timerSnap.overtime ? 'over' : timerSnap.running ? 'running' : ''}`}>
            <div class="docked-timer-top">
              <div class="docked-timer-title-wrap">
                <span
                  class="topic-dot"
                  style={{ background: timerSnap.kind === 'topic' ? (timerSnap.color || '#38bdf8') : '#f59e0b' }}
                />
                <span class="docked-timer-name" title={timerSnap.problemName}>
                  {timerSnap.problemName}
                </span>
              </div>
              <div style={{ display: 'flex', gap: '0.15rem' }}>
                {glassPillSupported && (
                  <button
                    class="btn ghost sm"
                    style={settings.glassPillEnabled ? { color: 'var(--done-fg)' } : undefined}
                    title={settings.glassPillEnabled ? 'Hide Glass Pill Overlay' : 'Show Click-Through Glass Pill'}
                    onClick={handleToggleGlassPill}
                  >
                    {settings.glassPillEnabled ? '◉' : '◎'}
                  </button>
                )}
                <button class="btn ghost sm" title="Float Always-On-Top" onClick={handleEnterMini}>📌</button>
              </div>
            </div>
            <DockedClock timer={timer} />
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
            <div class="sync-meta" title={lastSyncSummary || undefined}>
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
              (cloudStatus?.connected ?? settings.cloudSyncEnabled)
                ? `Cloud Sync Active${remoteStatus?.running ? ` · LAN :${remoteStatus.port}` : ''}`
                : (remoteStatus?.running ?? settings.remoteEnabled)
                  ? `LAN Remote Active (:${remoteStatus?.port ?? settings.remotePort})`
                  : 'Phone & Cloud Sync (QR Code)'
            }
            style={(cloudStatus?.connected ?? settings.cloudSyncEnabled) || (remoteStatus?.running ?? settings.remoteEnabled) ? { color: 'var(--done-fg)' } : undefined}
            onClick={() => setRemoteOpen(true)}
          >
            📱
          </button>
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
        <Suspense fallback={<ViewMessage>Loading…</ViewMessage>}>
          {tab === 'today' && (
            <TodayView
              today={localDay}
              workspace={workspace}
              nextProblem={nextProblem}
              hasHandle={Boolean(settings.handle.trim())}
              newGoalSignal={newGoalSignal}
              onFocus={handleRoutineFocus}
              onLogStudy={(topicId) => setLogStudy({ topicId })}
              onOpenTracker={() => setTab('tracker')}
              onOpenTimer={() => setTab('timer')}
              onTaskDone={() => {
                unlockAudioContext();
                playSoundCue(settingsRef.current?.soundEnabled ?? true, 'task');
              }}
            />
          )}
          {tab === 'tracker' && (
            <TrackerView
              problems={problems}
              settings={settings}
              syncing={syncing}
              selectedKey={selectedKey}
              filters={filters}
              onFiltersChange={setFilters}
              today={localDay}
              onSearchInput={setTrackerSearchInput}
              onSelectProblem={(p) => setSelectedKey(p.key)}
              onStatusChange={handleStatusChange}
              onStartTimer={handleStartTimerFor}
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

          {tab === 'dashboard' && (dashboardError || !stats ? (
            <ViewMessage>
              {dashboardError ? (
                <>
                  <p>{dashboardError}</p>
                  <button class="btn" onClick={() => setDashboardRetry((count) => count + 1)}>Retry Dashboard</button>
                </>
              ) : 'Loading Dashboard…'}
            </ViewMessage>
          ) : (
            <DashboardView
              stats={stats}
              settings={settings}
              studyTopics={studyTopics}
              timer={timer}
              lastSyncAt={lastSyncAt}
              lastSyncSummary={lastSyncSummary}
              onStartTimer={handleStartTimerFor}
              onStartTopicTimer={handleSelectTopic}
              onOpenLogStudy={() => setLogStudy({})}
              onDeleteSession={handleDeleteSession}
              onOpenProblem={(p) => setSelectedKey(p.key)}
              onFilterTracker={(patch) => {
                setFilters((prev) => ({
                  ...prev,
                  search: '',
                  filter: 'active',
                  ratingBand: 'all',
                  page: 0,
                  ...patch,
                }));
                setTab('tracker');
              }}
            />
          ))}

          {tab === 'timer' && (
            <TimerView
              problems={problems}
              studyTopics={studyTopics}
              timer={timer}
              currentProblem={timerProblem}
              currentTopic={timerTopic}
              soundEnabled={settings.soundEnabled}
              glassPillEnabled={settings.glassPillEnabled}
              glassPillSupported={glassPillSupported}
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
              onUpdateTopic={handleUpdateTopic}
              onDeleteTopic={handleDeleteTopic}
              onSetMode={async (m) => {
                unlockAudioContext();
                const prevMode = timerSnap.mode;
                const snap = await api.timerSetMode(m);
                updateTimerSnap(snap);
                if (m !== prevMode) {
                  playSoundCue(settingsRef.current?.soundEnabled ?? true, 'status');
                }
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
              onToggleGlassPill={handleToggleGlassPill}
              onOpenLogStudy={() =>
                setLogStudy(
                  timerSnap.kind === 'problem' && timerSnap.key
                    ? { problemKey: timerSnap.key }
                    : timerSnap.kind === 'topic' && timerSnap.key
                      ? { topicId: timerSnap.key }
                      : {},
                )
              }
            />
          )}

          {tab === 'settings' && (
            <SettingsView
              settings={settings}
              remoteStatus={remoteStatus}
              cloudStatus={cloudStatus}
              appVersion={appVersion}
              glassPillSupported={glassPillSupported}
              onPreviewZoom={applyZoom}
              onSave={async (next) => {
                const saved = await api.saveSettings(next);
                setSettings(saved);
                const nextZoom = clampZoom(saved.uiZoom || 1.0);
                setZoomState(nextZoom);
                applyRootZoom(nextZoom);
                document.documentElement.setAttribute('data-theme', saved.theme);
                notifyToast('Settings saved.', 'ok');
              }}
              onOpenRemote={() => setRemoteOpen(true)}
              onSyncCloud={handleSyncCloudNow}
              onPreviewCelebration={(soundOn) => {
                unlockAudioContext();
                triggerCelebration({
                  problems: [{
                    key: 'preview#C',
                    name: 'Sample Accepted Problem',
                    rating: 1700,
                    timeMinutes: 25,
                  }],
                  minutesSaved: 25,
                  solvedToday: Math.max(1, settings.goalDay),
                  goalDay: Math.max(1, settings.goalDay),
                  goalJustMet: true,
                  currentStreak: 5,
                  solvedAllTime: 25,
                  source: 'manual',
                }, soundOn);
              }}
              onPreviewOvertimeSound={() => {
                unlockAudioContext();
                playOvertimeChime(true);
              }}
              notifyToast={notifyToast}
            />
          )}
        </Suspense>
      </main>

      <ProblemDrawer
        problem={selectedProblem}
        theme={settings.theme}
        onClose={() => setSelectedKey(null)}
        onUpdated={(updated) => {
          const justSolved = selectedProblem?.status !== 'Solved' && updated.status === 'Solved';
          if (selectedProblem && selectedProblem.status !== updated.status && updated.status !== 'Solved') {
            playSoundCue(settingsRef.current?.soundEnabled ?? true, 'status');
          }
          if (!(justSolved && (settingsRef.current?.celebrationsEnabled ?? true))) {
            notifyToast('Problem updated.', 'ok');
          }
        }}
        onDeleted={() => notifyToast('Problem removed from tracker.', 'info')}
        onStartTimer={(k) => {
          setSelectedKey(null);
          handleStartTimerFor(k);
        }}
      />

      <AddProblemModal
        open={addOpen}
        onClose={() => setAddOpen(false)}
        onAdded={(p) => {
          if (problems.some((x) => x.key === p.key)) {
            notifyToast(`${p.name} is already in your tracker — opened details.`, 'info');
            setSelectedKey(p.key);
          } else {
            notifyToast(`Added ${p.name} (${p.key})`, 'ok');
          }
        }}
      />

      <Suspense fallback={null}>
        {logStudyOpen && (
          <LogStudyModal
            open
            topics={studyTopics}
            problems={problems}
            initialTopicId={logStudy?.topicId ?? (timerSnap.kind === 'topic' ? timerSnap.key : undefined)}
            initialProblemKey={logStudy?.problemKey}
            onClose={() => setLogStudy(null)}
            onSubmit={handleLogManualSession}
          />
        )}
        {remoteOpen && (
          <PhoneRemoteModal
            open
            status={remoteStatus}
            cloudStatus={cloudStatus}
            onStatusChange={handleRemoteStatusChange}
            onCloudStatusChange={handleCloudStatusChange}
            onClose={() => setRemoteOpen(false)}
            notifyToast={notifyToast}
          />
        )}
      </Suspense>

      <CommandPalette
        open={paletteOpen}
        onClose={() => setPaletteOpen(false)}
        actions={commandActions}
      />

      <ToastStack
        toasts={toasts}
        onDismiss={(id) => setToasts((prev) => prev.filter((t) => t.id !== id))}
      />
      <SolveCelebration
        celebration={celebration}
        theme={settings.theme}
        onDismiss={dismissCelebration}
      />
    </div>
  );
}

function NavIcon({ name }: { name: Tab }) {
  const common = {
    class: 'nav-ico',
    viewBox: '0 0 20 20',
    fill: 'none',
    stroke: 'currentColor',
    'stroke-width': '1.75',
    'stroke-linecap': 'round' as const,
    'stroke-linejoin': 'round' as const,
    'aria-hidden': 'true' as const,
  };
  switch (name) {
    case 'today':
      return (
        <svg {...common}>
          <circle cx="10" cy="10" r="7.5" />
          <path d="M6.8 10.2l2.1 2.1 4.4-4.6" />
        </svg>
      );
    case 'tracker':
      return (
        <svg {...common}>
          <path d="M4 5.5h12M4 10h12M4 14.5h8" />
        </svg>
      );
    case 'dashboard':
      return (
        <svg {...common}>
          <path d="M4 15.5V11M8.5 15.5V6.5M13 15.5V9M16.5 15.5V4.5" />
        </svg>
      );
    case 'timer':
      return (
        <svg {...common}>
          <circle cx="10" cy="11" r="6.5" />
          <path d="M10 11V7.8M8 2.5h4" />
        </svg>
      );
    case 'settings':
      return (
        <svg {...common}>
          <circle cx="10" cy="10" r="2.6" />
          <path d="M10 2.5v2M10 15.5v2M3.5 10h2M14.5 10h2M4.7 4.7l1.4 1.4M13.9 13.9l1.4 1.4M15.3 4.7l-1.4 1.4M6.1 13.9l-1.4 1.4" />
        </svg>
      );
  }
}

function DockedClock({ timer }: { timer: TimerReading }) {
  const { displayMs, overtime } = useTimerClock(timer);
  return (
    <div class={`docked-timer-clock ${overtime ? 'over' : timer.snapshot.running ? 'running' : ''}`}>
      {(overtime ? '+' : '') + formatClock(displayMs)}
    </div>
  );
}

function ViewMessage({ children }: { children: import('preact').ComponentChildren }) {
  return <div class="view-message" role="status">{children}</div>;
}
