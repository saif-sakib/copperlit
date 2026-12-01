import type {
  Bootstrap,
  CloudSyncResult,
  CloudSyncStatus,
  DashboardStats,
  ImportResult,
  PlanOrder,
  Problem,
  ProblemStatus,
  RemoteStatus,
  RoutineCheckIn,
  RoutineDay,
  RoutineGoal,
  Settings,
  StudySession,
  StudyTopic,
  SyncResult,
  TimerKind,
  TimerSaveResult,
  TimerSnapshot,
  Workspace,
} from './types';
import type { TrackerFilters } from './components/TrackerView';

export interface DesktopViewState {
  tab: 'today' | 'tracker' | 'dashboard' | 'timer' | 'settings';
  filters: TrackerFilters;
  sidebarCollapsed: boolean;
}

interface WindowBridge {
  Call(method: string, args: unknown[]): Promise<unknown>;
  GetView(): Promise<{ mini: boolean; view: DesktopViewState | null }>;
  SaveView(view: DesktopViewState): Promise<void>;
  Protect(protectedWindow: boolean): Promise<void>;
}

interface WailsApp {
  GetBootstrap(): Promise<Bootstrap>;
  GetWorkspace(): Promise<Workspace>;
  GetDashboardStats(): Promise<DashboardStats>;
  GetRoutineDay(date: string): Promise<RoutineDay>;
  SaveRoutineGoal(goal: RoutineGoal, newSubject: string): Promise<RoutineGoal>;
  RemoveRoutineGoal(id: string): Promise<void>;
  SetRoutineCheckIn(id: string, date: string, action: RoutineCheckIn): Promise<void>;
  SetRoutineMinimumDay(date: string, enabled: boolean): Promise<void>;
  StartRoutineFocus(kind: TimerKind, key: string, minutes: number): Promise<TimerSnapshot>;
  SyncNow(): Promise<SyncResult>;
  Replan(order: string, reshuffle: boolean): Promise<number>;
  UpdateProblemStatus(key: string, status: string): Promise<Problem>;
  UpdateProblemDetails(
    key: string,
    notes: string,
    deadline: string,
    timeMinutes: number,
    status: string,
  ): Promise<Problem>;
  AddManualProblem(input: string): Promise<Problem>;
  DeleteProblem(key: string): Promise<void>;
  GetTimerSnapshot(): Promise<TimerSnapshot>;
  TimerSelect(key: string): Promise<TimerSnapshot>;
  TimerSelectTopic(topicID: string): Promise<TimerSnapshot>;
  TimerToggle(): Promise<TimerSnapshot>;
  TimerReset(): Promise<TimerSnapshot>;
  TimerSetMode(mode: string): Promise<TimerSnapshot>;
  TimerSetLimit(limitMin: number): Promise<TimerSnapshot>;
  TimerSaveCurrent(markSolved: boolean): Promise<TimerSaveResult>;
  ListStudyTopics(): Promise<StudyTopic[]>;
  CreateStudyTopic(name: string, category: string, color: string): Promise<StudyTopic>;
  UpdateStudyTopic(id: string, name: string, category: string, color: string): Promise<StudyTopic>;
  DeleteStudyTopic(id: string): Promise<void>;
  LogManualStudySession(
    kind: string,
    refKey: string,
    title: string,
    category: string,
    color: string,
    studyDate: string,
    minutes: number,
    notes: string,
  ): Promise<StudySession>;
  DeleteStudySession(id: number): Promise<void>;
  ListRecentStudySessions(limit: number): Promise<StudySession[]>;
  GetSettings(): Promise<Settings>;
  SaveSettings(cfg: Settings): Promise<Settings>;
  GetRemoteStatus(): Promise<RemoteStatus>;
  SetRemoteConfig(enabled: boolean, port: number): Promise<RemoteStatus>;
  RegenerateRemoteToken(): Promise<RemoteStatus>;
  GetCloudSyncStatus(): Promise<CloudSyncStatus>;
  ConnectCloudSync(token: string, gistId: string, pwaUrl: string): Promise<CloudSyncStatus>;
  ConnectGoogleDrive(clientID: string, clientSecret: string): Promise<CloudSyncStatus>;
  DisconnectCloudSync(): Promise<CloudSyncStatus>;
  SyncCloudNow(): Promise<CloudSyncResult>;
  UpdateCloudPWAURL(pwaUrl: string): Promise<CloudSyncStatus>;
  HideToTray(): Promise<boolean>;
  EnterMiniMode(): Promise<void>;
  ExitMiniMode(): Promise<void>;
  ToggleGlassPill(): Promise<boolean>;
  OpenExternalURL(url: string): Promise<void>;
  SendNotification(title: string, body: string): Promise<void>;
  ExportBackupJSON(): Promise<string>;
  ImportBackupJSON(): Promise<ImportResult>;
  ExportProblemsCSV(): Promise<string>;
  ImportProblemsCSV(): Promise<ImportResult>;
  OpenDataFolder(): Promise<void>;
}

declare global {
  interface Window {
    go?: {
      main?: {
        App?: WailsApp;
        WindowBridge?: WindowBridge;
      };
    };
    runtime?: {
      EventsOn(eventName: string, callback: (...data: any[]) => void): () => void;
    };
  }
}

function windowBridge(): WindowBridge | undefined {
  return window.go?.main?.WindowBridge;
}

const detachedBackend = new Proxy({} as WailsApp, {
  get: (_target, method: string) => (...args: unknown[]) => windowBridge()!.Call(method, args),
});

function backend(): WailsApp {
  const app = window.go?.main?.App;
  if (app) return app;
  if (windowBridge()) return detachedBackend;
  throw new Error('Wails desktop runtime unavailable');
}

export async function restoreDesktopView() {
  return windowBridge()?.GetView() ?? null;
}

export function saveDesktopView(view: DesktopViewState) {
  void windowBridge()?.SaveView(view).catch(() => {});
}

export async function protectDesktopView(protectedWindow: boolean) {
  await windowBridge()?.Protect(protectedWindow);
}

export const api = {
  getBootstrap: () => backend().GetBootstrap(),
  getWorkspace: () => backend().GetWorkspace(),
  getDashboardStats: () => backend().GetDashboardStats(),
  getRoutineDay: (date: string) => backend().GetRoutineDay(date),
  saveRoutineGoal: (goal: RoutineGoal, newSubject = '') => backend().SaveRoutineGoal(goal, newSubject),
  removeRoutineGoal: (id: string) => backend().RemoveRoutineGoal(id),
  setRoutineCheckIn: (id: string, date: string, action: RoutineCheckIn) => backend().SetRoutineCheckIn(id, date, action),
  setRoutineMinimumDay: (date: string, enabled: boolean) => backend().SetRoutineMinimumDay(date, enabled),
  startRoutineFocus: (kind: TimerKind, key: string, minutes: number) => backend().StartRoutineFocus(kind, key, minutes),
  syncNow: () => backend().SyncNow(),
  replan: (order: PlanOrder | '', reshuffle: boolean) => backend().Replan(order, reshuffle),
  updateStatus: (key: string, status: ProblemStatus) => backend().UpdateProblemStatus(key, status),
  updateDetails: (
    key: string,
    notes: string,
    deadline: string,
    timeMinutes: number,
    status: ProblemStatus,
  ) => backend().UpdateProblemDetails(key, notes, deadline, timeMinutes, status),
  addManualProblem: (input: string) => backend().AddManualProblem(input),
  deleteProblem: (key: string) => backend().DeleteProblem(key),
  getTimerSnapshot: () => backend().GetTimerSnapshot(),
  timerSelect: (key: string) => backend().TimerSelect(key),
  timerSelectTopic: (topicID: string) => backend().TimerSelectTopic(topicID),
  timerToggle: () => backend().TimerToggle(),
  timerReset: () => backend().TimerReset(),
  timerSetMode: (mode: 'up' | 'down') => backend().TimerSetMode(mode),
  timerSetLimit: (limitMin: number) => backend().TimerSetLimit(limitMin),
  timerSaveCurrent: (markSolved: boolean) => backend().TimerSaveCurrent(markSolved),
  listStudyTopics: () => backend().ListStudyTopics(),
  createStudyTopic: (name: string, category: string, color: string) =>
    backend().CreateStudyTopic(name, category, color),
  updateStudyTopic: (id: string, name: string, category: string, color: string) =>
    backend().UpdateStudyTopic(id, name, category, color),
  deleteStudyTopic: (id: string) => backend().DeleteStudyTopic(id),
  logManualStudySession: (
    kind: string,
    refKey: string,
    title: string,
    category: string,
    color: string,
    studyDate: string,
    minutes: number,
    notes: string,
  ) => backend().LogManualStudySession(kind, refKey, title, category, color, studyDate, minutes, notes),
  deleteStudySession: (id: number) => backend().DeleteStudySession(id),
  listRecentStudySessions: (limit: number) => backend().ListRecentStudySessions(limit),
  getSettings: () => backend().GetSettings(),
  saveSettings: (cfg: Settings) => backend().SaveSettings(cfg),
  getRemoteStatus: () => backend().GetRemoteStatus(),
  setRemoteConfig: (enabled: boolean, port: number) => backend().SetRemoteConfig(enabled, port),
  regenerateRemoteToken: () => backend().RegenerateRemoteToken(),
  getCloudSyncStatus: () => backend().GetCloudSyncStatus(),
  connectCloudSync: (token: string, gistId: string, pwaUrl: string) =>
    backend().ConnectCloudSync(token, gistId, pwaUrl),
  connectGoogleDrive: (clientId: string, clientSecret: string) =>
    backend().ConnectGoogleDrive(clientId, clientSecret),
  disconnectCloudSync: () => backend().DisconnectCloudSync(),
  syncCloudNow: () => backend().SyncCloudNow(),
  updateCloudPwaUrl: (pwaUrl: string) => backend().UpdateCloudPWAURL(pwaUrl),
  hideToTray: () => backend().HideToTray(),
  enterMiniMode: () => backend().EnterMiniMode(),
  exitMiniMode: () => backend().ExitMiniMode(),
  toggleGlassPill: () => backend().ToggleGlassPill(),
  openExternalURL: (url: string) => {
    if (window.go?.main?.App || windowBridge()) {
      return backend().OpenExternalURL(url);
    }
    window.open(url, '_blank', 'noopener');
    return Promise.resolve();
  },
  sendNotification: (title: string, body: string) => backend().SendNotification(title, body),
  exportBackupJSON: () => backend().ExportBackupJSON(),
  importBackupJSON: () => backend().ImportBackupJSON(),
  exportProblemsCSV: () => backend().ExportProblemsCSV(),
  importProblemsCSV: () => backend().ImportProblemsCSV(),
  openDataFolder: () => backend().OpenDataFolder(),
};

export function onEvent<T = any>(name: string, handler: (payload: T, ...rest: any[]) => void): () => void {
  if (window.runtime?.EventsOn) {
    return window.runtime.EventsOn(name, handler);
  }
  return () => {};
}
