export type ProblemStatus = 'Todo' | 'In Progress' | 'Solved' | 'Skipped';

export type PlanMode = 'new_only' | 'replan_all';
export type PlanOrder = 'newest' | 'hard' | 'easy' | 'random';
export type SortBy = 'priority' | 'deadline' | 'rating_asc' | 'rating_desc' | 'newest';
export type ThemeMode = 'dark' | 'light';
export type TimerKind = 'problem' | 'topic';

export type RoutineKind = 'study' | 'solves' | 'problem' | 'task';
export type RoutineCheckIn = '' | 'done' | 'skip';

export interface RoutineGoal {
  id: string;
  title: string;
  kind: RoutineKind;
  refKey: string;
  target: number;
  minimum: number;
  startDate: string;
  weekdays: number;
}

export interface RoutineItem extends RoutineGoal {
  progress: number;
  effectiveGoal: number;
  skipped: boolean;
  missingTarget: boolean;
}

export interface RoutineDay {
  date: string;
  minimumDay: boolean;
  items: RoutineItem[];
  goals: RoutineGoal[];
}
export type TrayClickAction = 'toggle_window' | 'toggle_timer';
export type GlassPillPosition = 'top_center' | 'top_left' | 'top_right';

export interface Problem {
  key: string;
  contestId: number;
  index: string;
  name: string;
  rating: number;
  contestName: string;
  contestDate: string;
  deadline: string;
  status: ProblemStatus;
  solvedAt: string;
  timeMinutes: number;
  source: string;
  tags: string[];
  notes: string;
  problemUrl: string;
  contestUrl: string;
  createdAt: string;
  updatedAt: string;
}

export interface StudyTopic {
  id: string;
  name: string;
  category: string;
  color: string;
  totalMinutes: number;
  archived: boolean;
  createdAt: string;
  updatedAt: string;
}

export interface StudySession {
  id: number;
  clientId?: string;
  kind: TimerKind;
  refKey: string;
  title: string;
  category: string;
  color: string;
  studyDate: string;
  minutes: number;
  notes: string;
  createdAt: string;
}

export interface CategoryTimeStat {
  key: string;
  label: string;
  category: string;
  kind: TimerKind;
  color: string;
  minutes: number;
  percent: number;
}

export interface TimerSaveResult {
  kind: TimerKind;
  minutesSaved: number;
  totalMinutes: number;
  title: string;
  markedSolved: boolean;
  problem?: Problem;
  topic?: StudyTopic;
  session?: StudySession;
}

export interface Settings {
  handle: string;
  trackFrom: string;
  indices: string;
  includeContests: string;
  excludeContests: string;
  goalDay: number;
  goalWeek: number;
  goalStudyMin: number;
  planMode: PlanMode;
  planOrder: PlanOrder;
  autoSolve: boolean;
  importTried: boolean;
  triedMinRating: number;
  hideSolved: boolean;
  theme: ThemeMode;
  autoSyncOnLaunch: boolean;
  autoSyncMinutes: number;
  notificationsEnabled: boolean;
  soundEnabled: boolean;
  celebrationsEnabled: boolean;
  minimizeToTray: boolean;
  trayClickAction: TrayClickAction;
  glassPillEnabled: boolean;
  glassPillPosition: GlassPillPosition;
  remoteEnabled: boolean;
  remotePort: number;
  cloudSyncEnabled: boolean;
  cloudProvider: string;
  cloudGistId: string;
  cloudDriveFileId: string;
  googleClientId: string;
  googleClientSecret: string;
  cloudPwaUrl: string;
  uiZoom: number;
}

export interface RemoteStatus {
  running: boolean;
  port: number;
  token: string;
  url: string;
  pairUrl: string;
  altUrls: string[];
  qrDataUrl: string;
  lastError: string;
  firewallActive: boolean;
  firewallName: string;
  firewallHint: string;
  firewallCmd: string;
}

export interface CloudSyncStatus {
  connected: boolean;
  enabled: boolean;
  provider?: string;
  accountEmail?: string;
  gistId: string;
  gistUrl: string;
  driveFileId?: string;
  googleClientId?: string;
  hasBuiltinGoogleAuth?: boolean;
  pwaUrl: string;
  pairUrl: string;
  qrDataUrl: string;
  lastSyncAt: string;
  lastSyncSummary: string;
  lastError: string;
}

export interface CloudSyncResult {
  pulledProblems: number;
  pulledTopics: number;
  pulledSessions: number;
  pushedChanges: boolean;
  deletedItems: number;
  summary: string;
  lastSyncAt: string;
}

export interface TimerState {
  kind: TimerKind;
  key: string;
  elapsedMs: number;
  startedAt: number | null;
  mode: 'up' | 'down';
  limitMin: number;
  rev?: number;
  updatedAt?: string;
  updatedBy?: string;
}

export interface TimerSnapshot {
  kind: TimerKind;
  key: string;
  problemName: string;
  category: string;
  color: string;
  problemRating: number;
  elapsedMs: number;
  startedAt: number | null;
  mode: 'up' | 'down';
  limitMin: number;
  running: boolean;
  totalMs: number;
  displayMs: number;
  overtime: boolean;
  progress: number;
  clockText: string;
}

export interface SyncProgress {
  stage: string;
  message: string;
}

export interface SolvedProblemSummary {
  key: string;
  name: string;
  rating: number;
  timeMinutes: number;
  solvedAt?: string;
}

export interface SolveCelebration {
  problems: SolvedProblemSummary[];
  minutesSaved?: number;
  solvedToday: number;
  goalDay: number;
  goalJustMet: boolean;
  currentStreak: number;
  solvedAllTime: number;
  source: 'manual' | 'timer' | 'sync' | string;
}

export interface SyncResult {
  added: number;
  tried: number;
  refreshed: number;
  autoSolved: number;
  autoSolvedProblems?: SolvedProblemSummary[];
  reverted?: number;
  scheduled: number;
  warnings: string[];
  summary: string;
  lastSyncAt: string;
}

export interface RatingBandStat {
  label: string;
  color: string;
  min: number;
  max: number;
  pending: number;
  solved: number;
}

export interface DaySolveStat {
  date: string;
  label: string;
  count: number;
  studyMinutes: number;
  cfMinutes: number;
  customMinutes: number;
}

export interface DashboardStats {
  pending: number;
  inProgress: number;
  behindSchedule: number;
  dueToday: number;
  dueWithin3Days: number;
  solvedAllTime: number;
  skipped: number;
  totalTracked: number;
  solveRate: number;
  currentStreak: number;
  bestStreak: number;
  hoursInvested: number;
  avgMinutesPerSolve: number;
  backlogClearsOn: string;
  solvedToday: number;
  solvedThisWeek: number;
  solvedLast30d: number;
  goalDay: number;
  goalWeek: number;
  studiedTodayMin: number;
  studiedWeekMin: number;
  studiedLast30dMin: number;
  avgDailyStudyMin: number;
  goalStudyMin: number;
  studyStreak: number;
  bestStudyStreak: number;
  todayBreakdown: CategoryTimeStat[];
  weekBreakdown: CategoryTimeStat[];
  recentSessions: StudySession[];
  solveNext: Problem[];
  ratingBands: RatingBandStat[];
  last14Days: DaySolveStat[];
  last84Days: DaySolveStat[];
}

export interface WorkLists {
  active: Problem[];
  upcoming: Problem[];
}

export interface Workspace {
  problems: Problem[];
  studyTopics: StudyTopic[];
}

export interface Bootstrap extends Workspace {
  appVersion: string;
  glassPillSupported?: boolean;
  settings: Settings;
  timerSnapshot: TimerSnapshot;
  lastSyncAt: string;
  lastSyncSummary: string;
}

export interface ImportResult {
  imported: number;
  skipped: number;
  warnings: string[];
  settingsRestored?: boolean;
}

export interface ToastItem {
  id: number;
  title?: string;
  message: string;
  kind: 'info' | 'ok' | 'err';
}
