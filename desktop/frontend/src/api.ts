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
  Settings,
  SortBy,
  StudySession,
  StudyTopic,
  SyncResult,
  TimerSaveResult,
  TimerSnapshot,
  TimerState,
  VjudgeStatus,
  WorkLists,
} from './types';

interface WailsApp {
  GetBootstrap(): Promise<Bootstrap>;
  ListProblems(sortBy: string): Promise<Problem[]>;
  GetDashboardStats(): Promise<DashboardStats>;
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
  TimerStart(key: string): Promise<Problem>;
  TimerSave(key: string, addMinutes: number, markSolved: boolean): Promise<Problem>;
  TimerSetState(state: TimerState): Promise<void>;
  TimerClearState(): Promise<void>;
  GetTimerWorkLists(): Promise<WorkLists>;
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
  DisconnectCloudSync(): Promise<CloudSyncStatus>;
  SyncCloudNow(): Promise<CloudSyncResult>;
  UpdateCloudPWAURL(pwaUrl: string): Promise<CloudSyncStatus>;
  ConnectVjudge(username: string, password: string): Promise<VjudgeStatus>;
  DisconnectVjudge(): Promise<void>;
  HideToTray(): Promise<boolean>;
  EnterMiniMode(): Promise<void>;
  ExitMiniMode(): Promise<void>;
  OpenExternalURL(url: string): Promise<void>;
  SendNotification(title: string, body: string): Promise<void>;
  ExportBackupJSON(): Promise<string>;
  ImportBackupJSON(): Promise<ImportResult>;
  ExportProblemsCSV(): Promise<string>;
  ImportSheetsCSV(): Promise<ImportResult>;
  OpenDataFolder(): Promise<void>;
}

declare global {
  interface Window {
    go?: {
      main?: {
        App?: WailsApp;
      };
    };
    runtime?: {
      EventsOn(eventName: string, callback: (...data: any[]) => void): () => void;
    };
  }
}

function backend(): WailsApp {
  const app = window.go?.main?.App;
  if (!app) {
    throw new Error('Wails desktop runtime unavailable');
  }
  return app;
}

export const api = {
  getBootstrap: () => backend().GetBootstrap(),
  listProblems: (sortBy: SortBy) => backend().ListProblems(sortBy),
  getDashboardStats: () => backend().GetDashboardStats(),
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
  timerStart: (key: string) => backend().TimerStart(key),
  timerSave: (key: string, addMinutes: number, markSolved: boolean) =>
    backend().TimerSave(key, addMinutes, markSolved),
  timerSetState: (state: TimerState) => backend().TimerSetState(state),
  timerClearState: () => backend().TimerClearState(),
  getTimerWorkLists: () => backend().GetTimerWorkLists(),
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
  disconnectCloudSync: () => backend().DisconnectCloudSync(),
  syncCloudNow: () => backend().SyncCloudNow(),
  updateCloudPwaUrl: (pwaUrl: string) => backend().UpdateCloudPWAURL(pwaUrl),
  connectVjudge: (user: string, pass: string) => backend().ConnectVjudge(user, pass),
  disconnectVjudge: () => backend().DisconnectVjudge(),
  hideToTray: () => backend().HideToTray(),
  enterMiniMode: () => backend().EnterMiniMode(),
  exitMiniMode: () => backend().ExitMiniMode(),
  openExternalURL: (url: string) => {
    if (window.go?.main?.App) {
      return window.go.main.App.OpenExternalURL(url);
    }
    window.open(url, '_blank', 'noopener');
    return Promise.resolve();
  },
  sendNotification: (title: string, body: string) => backend().SendNotification(title, body),
  exportBackupJSON: () => backend().ExportBackupJSON(),
  importBackupJSON: () => backend().ImportBackupJSON(),
  exportProblemsCSV: () => backend().ExportProblemsCSV(),
  importSheetsCSV: () => backend().ImportSheetsCSV(),
  openDataFolder: () => backend().OpenDataFolder(),
};

export function onEvent<T = any>(name: string, handler: (payload: T) => void): () => void {
  if (window.runtime?.EventsOn) {
    return window.runtime.EventsOn(name, handler);
  }
  return () => {};
}
