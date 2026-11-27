import { api } from '../api';
import { useTimerClock, type TimerReading } from '../hooks/useTimerClock';
import type { Problem, StudyTopic, ThemeMode } from '../types';
import { formatClock, formatDuration, ratingColor } from '../utils/format';

export function MiniTimer({
  timer,
  problem,
  topic,
  theme,
  onToggleRun,
  onReset,
  onSave,
  onExpand,
  onHideToTray,
}: {
  timer: TimerReading;
  problem: Problem | null;
  topic: StudyTopic | null;
  theme: ThemeMode;
  onToggleRun: () => void;
  onReset: () => void;
  onSave: (markSolved: boolean) => void;
  onExpand: () => void;
  onHideToTray: () => void;
}) {
  const timerSnap = timer.snapshot;
  const { running } = timerSnap;
  const { displayMs, overtime } = useTimerClock(timer);
  const isTopic = timerSnap.kind === 'topic';
  const hasTarget = Boolean(timerSnap.key);
  const rColor = !isTopic && problem ? ratingColor(problem.rating, theme) : 'var(--ink)';
  const clockText = (overtime ? '+' : '') + formatClock(displayMs);
  const bankedText = isTopic
    ? `${formatDuration(topic?.totalMinutes || 0)} banked`
    : problem
      ? `+${problem.timeMinutes}m banked`
      : '';

  return (
    <div class="mini-shell">
      <div class="mini-top">
        {hasTarget && (
          <span
            style={{
              width: '8px',
              height: '8px',
              borderRadius: '999px',
              flexShrink: 0,
              background: isTopic ? (timerSnap.color || '#38bdf8') : '#f59e0b',
            }}
          />
        )}
        <span class="mini-problem" style={{ color: rColor }} title={timerSnap.problemName}>
          {hasTarget ? timerSnap.problemName : 'Nothing selected'}
        </span>
        {!isTopic && problem && (
          <span class="rating-pill" style={{ color: rColor, fontSize: '11px' }}>
            {problem.rating || '?'}
          </span>
        )}
        {isTopic && timerSnap.category && (
          <span style={{ fontSize: '10.5px', color: 'var(--ink-secondary)', background: 'var(--surface-2)', padding: '1px 6px', borderRadius: '4px' }}>
            {timerSnap.category}
          </span>
        )}
        {!isTopic && problem && (
          <button
            class="btn ghost sm"
            title="Open on Codeforces"
            onClick={() => api.openExternalURL(problem.problemUrl)}
          >
            ↗
          </button>
        )}
        <button class="btn ghost sm" title="Minimize to system tray" onClick={onHideToTray}>
          ⬇
        </button>
        <button class="btn ghost sm" title="Return to full window" onClick={onExpand}>
          ⤢
        </button>
      </div>

      <div class="mini-clock-row">
        <div class={`mini-clock ${overtime ? 'over' : running ? 'running' : ''}`}>
          {clockText}
        </div>
        <div style={{ fontSize: '11px', color: 'var(--ink-muted)' }} class="mono">
          {bankedText}
        </div>
      </div>

      <div class="mini-actions">
        <button class="btn primary" onClick={onToggleRun} disabled={!hasTarget}>
          {running ? 'Pause' : timerSnap.elapsedMs > 0 ? 'Resume' : 'Start'}
        </button>
        <button class="btn" style={{ flex: '0 0 auto', padding: '6px 9px' }} title="Stop & Reset" onClick={onReset} disabled={!hasTarget}>
          ↺
        </button>
        {isTopic ? (
          <button class="btn success" onClick={() => onSave(false)} disabled={!hasTarget}>
            ✓ Save Session
          </button>
        ) : (
          <>
            <button class="btn" onClick={() => onSave(false)} disabled={!hasTarget}>
              Save
            </button>
            <button class="btn success" onClick={() => onSave(true)} disabled={!hasTarget}>
              ✓ Solved
            </button>
          </>
        )}
      </div>
    </div>
  );
}
