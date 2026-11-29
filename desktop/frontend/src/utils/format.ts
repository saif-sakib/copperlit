import type { ThemeMode } from '../types';

export function ratingColor(rating: number, theme: ThemeMode): string {
  if (!rating || rating <= 0) return theme === 'dark' ? '#8B949E' : '#5F6368';
  if (theme === 'dark') {
    if (rating < 1200) return '#9CA3AF';
    if (rating < 1400) return '#4ADE80';
    if (rating < 1600) return '#22D3EE';
    if (rating < 1900) return '#60A5FA';
    if (rating < 2100) return '#E879F9';
    if (rating < 2400) return '#FB923C';
    if (rating < 3000) return '#F87171';
    return '#F8FAFC';
  }
  if (rating < 1200) return '#6E7781';
  if (rating < 1400) return '#008000';
  if (rating < 1600) return '#03A89E';
  if (rating < 1900) return '#0000FF';
  if (rating < 2100) return '#AA00AA';
  if (rating < 2400) return '#FF8C00';
  if (rating < 3000) return '#FF0000';
  return '#111827';
}

export function todayISO(): string {
  const d = new Date();
  const y = d.getFullYear();
  const m = String(d.getMonth() + 1).padStart(2, '0');
  const day = String(d.getDate()).padStart(2, '0');
  return `${y}-${m}-${day}`;
}

export function dayOffsetFromToday(isoDate: string, today = todayISO()): number | null {
  if (!isoDate) return null;
  const a = Date.parse(today);
  const b = Date.parse(isoDate);
  return Number.isFinite(b) ? Math.round((b - a) / 86400000) : null;
}

const dueDateFormatter = new Intl.DateTimeFormat(undefined, { weekday: 'short', day: '2-digit', month: 'short' });

export function formatDueShort(isoDate: string): string {
  if (!isoDate) return '—';
  const parts = isoDate.split('-').map(Number);
  if (parts.length !== 3 || parts.some(isNaN)) return isoDate;
  const d = new Date(parts[0], parts[1] - 1, parts[2]);
  return dueDateFormatter.format(d);
}

export function dueUrgency(isoDate: string, status: string, today?: string): 'overdue' | 'today' | 'soon' | 'normal' | 'muted' {
  if (status === 'Solved' || status === 'Skipped') return 'muted';
  const diff = dayOffsetFromToday(isoDate, today);
  if (diff === null) return 'normal';
  if (diff < 0) return 'overdue';
  if (diff === 0) return 'today';
  if (diff <= 3) return 'soon';
  return 'normal';
}

export function formatRelativeTime(isoTimestamp: string): string {
  if (!isoTimestamp) return 'Never synced';
  const t = new Date(isoTimestamp).getTime();
  if (isNaN(t)) return isoTimestamp;
  const diffSec = Math.max(0, Math.floor((Date.now() - t) / 1000));
  if (diffSec < 60) return 'Just now';
  if (diffSec < 3600) return `${Math.floor(diffSec / 60)}m ago`;
  if (diffSec < 86400) return `${Math.floor(diffSec / 3600)}h ago`;
  return new Date(t).toLocaleDateString(undefined, { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' });
}

export function formatClock(ms: number): string {
  const s = Math.max(0, Math.floor(ms / 1000));
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  const sec = s % 60;
  const pad = (n: number) => (n < 10 ? '0' : '') + n;
  return h > 0 ? `${h}:${pad(m)}:${pad(sec)}` : `${pad(m)}:${pad(sec)}`;
}

export function formatDuration(minutes: number): string {
  const m = Math.max(0, Math.round(minutes || 0));
  if (m === 0) return '0m';
  const h = Math.floor(m / 60);
  const rem = m % 60;
  if (h === 0) return `${rem}m`;
  if (rem === 0) return `${h}h`;
  return `${h}h ${rem}m`;
}

export function formatHoursShort(minutes: number): string {
  const m = Math.max(0, Math.round(minutes || 0));
  if (m === 0) return '0m';
  if (m < 60) return `${m}m`;
  const h = m / 60;
  return `${Number.isInteger(h) ? h : h.toFixed(1)}h`;
}

let sharedAudioCtx: AudioContext | null = null;

export function getSharedAudioContext(): AudioContext | null {
  try {
    const Ctx = window.AudioContext || (window as any).webkitAudioContext;
    if (!Ctx) return null;
    if (!sharedAudioCtx) {
      sharedAudioCtx = new Ctx();
    }
    return sharedAudioCtx;
  } catch {
    return null;
  }
}

export function unlockAudioContext() {
  const ac = getSharedAudioContext();
  if (!ac) return;
  try {
    if (ac.state === 'suspended') {
      void ac.resume().catch(() => {});
    }
  } catch {
    // ignore if unavailable
  }
}

export function playChime(enabled: boolean) {
  if (!enabled) return;
  const ac = getSharedAudioContext();
  if (!ac) return;
  const schedule = () => {
    try {
      [0, 0.26, 0.52].forEach((offset) => {
        const osc = ac.createOscillator();
        const gain = ac.createGain();
        osc.type = 'sine';
        osc.frequency.value = 880;
        osc.connect(gain);
        gain.connect(ac.destination);
        const t = ac.currentTime + offset;
        gain.gain.setValueAtTime(0.0001, t);
        gain.gain.exponentialRampToValueAtTime(0.32, t + 0.02);
        gain.gain.exponentialRampToValueAtTime(0.0001, t + 0.22);
        osc.start(t);
        osc.stop(t + 0.24);
      });
    } catch {
      // ignore
    }
  };
  try {
    if (ac.state === 'suspended') {
      void ac.resume().then(schedule).catch(() => {});
    } else {
      schedule();
    }
  } catch {
    // ignore
  }
}
