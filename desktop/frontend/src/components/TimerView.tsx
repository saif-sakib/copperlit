import { useEffect, useState } from 'preact/hooks';
import { useWindowProtection } from '../hooks/useWindowProtection';
import { api } from '../api';
import { useTimerClock, type TimerReading } from '../hooks/useTimerClock';
import type { Problem, StudyTopic, ThemeMode, WorkLists } from '../types';
import { formatClock, formatDueShort, formatDuration, ratingColor } from '../utils/format';

const TOPIC_COLORS = ['#38bdf8', '#a855f7', '#22c55e', '#f59e0b', '#ec4899', '#ef4444'];
const CATEGORY_SUGGESTIONS = ['Engineering', 'Backend', 'Systems', 'CS', 'Math', 'Reading', 'Project'];

export function TimerView({
  workLists,
  studyTopics,
  timer,
  currentProblem,
  currentTopic,
  soundEnabled,
  glassPillEnabled,
  theme,
  onSelectKey,
  onSelectTopic,
  onCreateTopic,
  onDeleteTopic,
  onRefreshList,
  onSetMode,
  onSetLimit,
  onToggleRun,
  onReset,
  onSave,
  onToggleSound,
  onEnterMini,
  onToggleGlassPill,
  onHideToTray,
  onOpenLogStudy,
}: {
  workLists: WorkLists;
  studyTopics: StudyTopic[];
  timer: TimerReading;
  currentProblem: Problem | null;
  currentTopic: StudyTopic | null;
  soundEnabled: boolean;
  glassPillEnabled: boolean;
  theme: ThemeMode;
  onSelectKey: (key: string) => void;
  onSelectTopic: (topicId: string) => void;
  onCreateTopic: (name: string, category: string, color: string) => Promise<void>;
  onDeleteTopic: (topicId: string) => Promise<void>;
  onRefreshList: () => void;
  onSetMode: (m: 'up' | 'down') => void;
  onSetLimit: (min: number) => void;
  onToggleRun: () => void;
  onReset: () => void;
  onSave: (markSolved: boolean) => void;
  onToggleSound: () => void;
  onEnterMini: () => void;
  onToggleGlassPill: () => void;
  onHideToTray: () => void;
  onOpenLogStudy: () => void;
}) {
  const timerSnap = timer.snapshot;
  const { running, elapsedMs, mode, limitMin } = timerSnap;
  const [pickerTab, setPickerTab] = useState<'topic' | 'problem'>(
    timerSnap.kind === 'topic' ? 'topic' : 'problem',
  );
  const [newOpen, setNewOpen] = useState(false);
  const [newName, setNewName] = useState('');
  const [newCategory, setNewCategory] = useState('Engineering');
  const [newColor, setNewColor] = useState('#38bdf8');
  const [creating, setCreating] = useState(false);
  useWindowProtection(newOpen || creating);

  useEffect(() => {
    setPickerTab(timerSnap.kind === 'topic' ? 'topic' : 'problem');
  }, [timerSnap.kind]);

  const hasTarget = Boolean(timerSnap.key);
  const isTopic = timerSnap.kind === 'topic';
  const rColor = !isTopic && currentProblem ? ratingColor(currentProblem.rating, theme) : 'var(--ink)';
  const inWorkLists =
    currentProblem &&
    (workLists.active.some((p) => p.key === currentProblem.key) ||
      workLists.upcoming.some((p) => p.key === currentProblem.key));

  const loggedLabel = isTopic
    ? formatDuration(currentTopic?.totalMinutes || 0)
    : `${currentProblem?.timeMinutes || 0} min`;

  const handleCreateSubmit = async (e: Event) => {
    e.preventDefault();
    const trimmed = newName.trim();
    if (!trimmed) return;
    setCreating(true);
    try {
      await onCreateTopic(trimmed, newCategory.trim() || 'General', newColor);
      setNewName('');
      setNewOpen(false);
    } finally {
      setCreating(false);
    }
  };

  return (
    <div class="view-scroll">
      <div class="page-header">
        <div>
          <h1 class="page-title">Study &amp; Upsolve Timer</h1>
          <div class="page-sub">
            Time any study topic or Codeforces problem · Minimizing or closing keeps it running in your system tray
          </div>
        </div>
        <div style={{ display: 'flex', gap: '0.5rem', flexWrap: 'wrap' }}>
          <button class="btn" onClick={onOpenLogStudy}>
            + Log Time
          </button>
          <button class="btn" onClick={onHideToTray} title="Minimize to system tray">
            ⬇ Tray
          </button>
          <button
            class={`btn ${glassPillEnabled ? 'primary' : ''}`}
            onClick={onToggleGlassPill}
            title="Tiny transparent click-through timer pill at top of screen (view-only, clicks pass through)"
          >
            {glassPillEnabled ? '◉ Glass Pill On' : '◎ Glass Pill'}
          </button>
          <button class="btn" onClick={onEnterMini} disabled={!hasTarget}>
            📌 Float Always-On-Top
          </button>
        </div>
      </div>

      <div class="timer-shell">
        <div class="timer-card">
          {/* Active Target Pill */}
          <div class="active-target-pill">
            {hasTarget ? (
              <>
                <span
                  class="topic-dot"
                  style={{ background: isTopic ? (timerSnap.color || '#38bdf8') : '#f59e0b' }}
                />
                <span
                  style={{
                    fontWeight: 700,
                    color: isTopic ? 'var(--ink)' : rColor,
                    overflow: 'hidden',
                    textOverflow: 'ellipsis',
                    whiteSpace: 'nowrap',
                  }}
                >
                  {timerSnap.problemName}
                </span>
                <span class="tag-chip" style={{ marginRight: 0, flexShrink: 0 }}>
                  {isTopic ? (timerSnap.category || 'Study') : (currentProblem?.rating || 'CF')}
                </span>
              </>
            ) : (
              <span style={{ color: 'var(--ink-muted)' }}>Pick a Study Topic or CF Problem →</span>
            )}
          </div>

          <div class="seg-control">
            <button class={mode === 'up' ? 'active' : ''} onClick={() => onSetMode('up')}>
              Stopwatch
            </button>
            <button class={mode === 'down' ? 'active' : ''} onClick={() => onSetMode('down')}>
              Countdown
            </button>
          </div>

          {mode === 'down' && (
            <div style={{ display: 'flex', gap: '0.4rem', alignItems: 'center', width: '100%' }}>
              <input
                class="input mono"
                type="number"
                min={1}
                max={300}
                style={{ width: '5.2rem', textAlign: 'center' }}
                value={limitMin}
                onChange={(e) => onSetLimit(Math.max(1, Math.min(300, Number((e.target as HTMLInputElement).value) || 30)))}
              />
              {[20, 30, 45, 60].map((m) => (
                <button
                  key={m}
                  class={`btn sm ${limitMin === m ? 'primary' : ''}`}
                  style={{ flex: 1 }}
                  onClick={() => onSetLimit(m)}
                >
                  {m}m
                </button>
              ))}
            </div>
          )}

          <TimerRing timer={timer} loggedLabel={loggedLabel} />

          <div style={{ display: 'flex', gap: '0.55rem', width: '100%' }}>
            <button
              class="btn primary"
              style={{ flex: 2 }}
              disabled={!hasTarget}
              onClick={onToggleRun}
            >
              {running ? '⏸ Pause' : elapsedMs > 0 ? '▶ Resume' : '▶ Start'}
            </button>
            <button class="btn" style={{ flex: 1 }} disabled={!hasTarget} onClick={onReset}>
              ⏹ Stop / Reset
            </button>
          </div>

          <div style={{ display: 'flex', gap: '0.5rem', width: '100%' }}>
            {isTopic ? (
              <button
                class="btn success"
                style={{ flex: 1 }}
                disabled={!hasTarget}
                onClick={() => onSave(false)}
              >
                ✓ Save Study Session
              </button>
            ) : (
              <>
                <button
                  class="btn"
                  style={{ flex: 1 }}
                  disabled={!hasTarget}
                  onClick={() => onSave(false)}
                >
                  Save Time
                </button>
                <button
                  class="btn success"
                  style={{ flex: 1 }}
                  disabled={!hasTarget}
                  onClick={() => onSave(true)}
                >
                  Save &amp; Mark Solved
                </button>
              </>
            )}
          </div>

          <div style={{ display: 'flex', justifyContent: 'space-between', width: '100%', paddingTop: '0.25rem' }}>
            <button class="btn ghost sm" onClick={onToggleSound}>
              {soundEnabled ? '🔊 Sound on' : '🔇 Sound off'}
            </button>
            {!isTopic && currentProblem && (
              <button class="btn ghost sm" onClick={() => api.openExternalURL(currentProblem.problemUrl)}>
                Open on Codeforces ↗
              </button>
            )}
          </div>
        </div>

        {/* Universal Target Picker Panel */}
        <div class="card" style={{ display: 'flex', flexDirection: 'column', gap: '0.85rem' }}>
          <div class="seg-control">
            <button
              type="button"
              class={pickerTab === 'topic' ? 'active' : ''}
              onClick={() => setPickerTab('topic')}
            >
              📚 Study Topics
            </button>
            <button
              type="button"
              class={pickerTab === 'problem' ? 'active' : ''}
              onClick={() => setPickerTab('problem')}
            >
              ⚔ CF Problems
            </button>
          </div>

          {pickerTab === 'topic' ? (
            <>
              <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
                <strong style={{ fontSize: '0.92rem' }}>Your Study Topics</strong>
                <button class="btn sm" onClick={() => setNewOpen((o) => !o)}>
                  {newOpen ? 'Cancel' : '+ New Topic'}
                </button>
              </div>

              {newOpen && (
                <form class="topic-form" onSubmit={handleCreateSubmit}>
                  <input
                    class="input"
                    autoFocus
                    placeholder="Topic name (e.g. Backend Study, System Design)"
                    value={newName}
                    onInput={(e) => setNewName((e.target as HTMLInputElement).value)}
                  />
                  <input
                    class="input"
                    placeholder="Category (e.g. Engineering, CS, Math)"
                    value={newCategory}
                    onInput={(e) => setNewCategory((e.target as HTMLInputElement).value)}
                  />
                  <div style={{ display: 'flex', gap: '0.3rem', flexWrap: 'wrap' }}>
                    {CATEGORY_SUGGESTIONS.map((c) => (
                      <button
                        key={c}
                        type="button"
                        class={`btn sm ${newCategory === c ? 'primary' : ''}`}
                        style={{ padding: '0.16rem 0.48rem', fontSize: '0.73rem' }}
                        onClick={() => setNewCategory(c)}
                      >
                        {c}
                      </button>
                    ))}
                  </div>
                  <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: '0.5rem' }}>
                    <div class="swatch-row">
                      {TOPIC_COLORS.map((col) => (
                        <button
                          key={col}
                          type="button"
                          class={`swatch-btn ${newColor === col ? 'active' : ''}`}
                          style={{ background: col }}
                          onClick={() => setNewColor(col)}
                        />
                      ))}
                    </div>
                    <button type="submit" class="btn primary sm" disabled={creating || !newName.trim()}>
                      {creating ? 'Adding…' : 'Create & Select'}
                    </button>
                  </div>
                </form>
              )}

              <div class="topic-list">
                {studyTopics.map((t) => {
                  const selected = timerSnap.kind === 'topic' && timerSnap.key === t.id;
                  return (
                    <div
                      key={t.id}
                      class={`topic-item ${selected ? 'active' : ''}`}
                      onClick={() => onSelectTopic(t.id)}
                    >
                      <span class="topic-dot" style={{ background: t.color || '#38bdf8' }} />
                      <div class="topic-main">
                        <div class="topic-name">{t.name}</div>
                        <div class="topic-sub">{t.category}</div>
                      </div>
                      <span class="mono" style={{ fontSize: '0.8rem', color: 'var(--ink-secondary)' }}>
                        {formatDuration(t.totalMinutes)}
                      </span>
                      <button
                        type="button"
                        class="btn ghost sm"
                        title="Delete topic (past sessions kept in history)"
                        style={{ padding: '0.15rem 0.4rem', color: 'var(--ink-muted)' }}
                        onClick={(e) => {
                          e.stopPropagation();
                          void onDeleteTopic(t.id);
                        }}
                      >
                        ×
                      </button>
                    </div>
                  );
                })}
                {studyTopics.length === 0 && (
                  <div style={{ color: 'var(--ink-muted)', fontSize: '0.85rem', textAlign: 'center', padding: '1rem 0' }}>
                    No topics yet — click "+ New Topic" above to add Backend Study, Reading, Math, etc.
                  </div>
                )}
              </div>
            </>
          ) : (
            <>
              <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
                <strong style={{ fontSize: '0.92rem' }}>Target CF Problem</strong>
                <button class="btn ghost sm" onClick={onRefreshList}>↻ Refresh</button>
              </div>

              <select
                class="select"
                value={currentProblem?.key || ''}
                onChange={(e) => onSelectKey((e.target as HTMLSelectElement).value)}
              >
                {currentProblem && !inWorkLists && (
                  <optgroup label="Current">
                    <option value={currentProblem.key}>
                      {currentProblem.name} · {currentProblem.rating || '?'} · {formatDueShort(currentProblem.deadline)}
                    </option>
                  </optgroup>
                )}
                {workLists.active.length > 0 && (
                  <optgroup label="In Progress">
                    {workLists.active.map((p) => (
                      <option key={p.key} value={p.key}>
                        {p.name} · {p.rating || '?'} · {formatDueShort(p.deadline)}
                      </option>
                    ))}
                  </optgroup>
                )}
                {workLists.upcoming.length > 0 && (
                  <optgroup label="Up Next">
                    {workLists.upcoming.map((p) => (
                      <option key={p.key} value={p.key}>
                        {p.name} · {p.rating || '?'} · {formatDueShort(p.deadline)}
                      </option>
                    ))}
                  </optgroup>
                )}
                {!currentProblem && workLists.active.length === 0 && workLists.upcoming.length === 0 && (
                  <option value="">Nothing pending — run Sync Now</option>
                )}
              </select>

              {currentProblem ? (
                <div style={{ padding: '0.85rem', borderRadius: '0.7rem', background: 'var(--surface-2)', border: '1px solid var(--border-subtle)' }}>
                  <div style={{ fontWeight: 700, fontSize: '1rem', color: rColor, marginBottom: '0.3rem' }}>
                    {currentProblem.name}
                  </div>
                  <div style={{ fontSize: '0.86rem', color: 'var(--ink-secondary)' }}>
                    {currentProblem.contestName}
                  </div>
                  <div style={{ display: 'flex', gap: '0.55rem', alignItems: 'center', marginTop: '0.55rem', fontSize: '0.86rem' }}>
                    <span class="rating-pill" style={{ color: rColor }}>{currentProblem.rating || 'Unrated'}</span>
                    <span>·</span>
                    <span>{currentProblem.status}</span>
                    <span>·</span>
                    <span>Do by {formatDueShort(currentProblem.deadline)}</span>
                  </div>
                </div>
              ) : (
                <div style={{ color: 'var(--ink-muted)', fontSize: '0.86rem' }}>
                  Pick a problem above or click ⏱ on any row in the Tracker.
                </div>
              )}
            </>
          )}
        </div>
      </div>
    </div>
  );
}

function TimerRing({ timer, loggedLabel }: { timer: TimerReading; loggedLabel: string }) {
  const { running, elapsedMs, mode, limitMin, kind, color } = timer.snapshot;
  const { displayMs, overtime } = useTimerClock(timer);
  const totalLimitMs = limitMin * 60000;
  const pct = mode === 'down'
    ? (overtime ? 1 : Math.min(1, Math.max(0, 1 - displayMs / Math.max(1, totalLimitMs))))
    : ((displayMs % 3600000) / 3600000);

  const radius = 92;
  const circ = 2 * Math.PI * radius;
  const offset = circ * (1 - pct);

  const clockText = (overtime ? '+' : '') + formatClock(displayMs);
  const isPaused = !running && elapsedMs > 0;
  const statusBadge = overtime
    ? { cls: 'over', text: '● OVERTIME' }
    : running
      ? { cls: 'running', text: '● RUNNING' }
      : isPaused
        ? { cls: 'paused', text: '⏸ PAUSED' }
        : { cls: 'idle', text: '○ READY' };

  return (
    <div class="timer-ring-wrap">
      <svg class="timer-ring-svg" viewBox="0 0 210 210">
        <circle
          cx="105"
          cy="105"
          r={radius}
          fill="none"
          stroke="var(--surface-2)"
          stroke-width="8"
        />
        <circle
          cx="105"
          cy="105"
          r={radius}
          fill="none"
          stroke={
            overtime
              ? '#ef4444'
              : running
                ? '#22c55e'
                : isPaused
                  ? '#f59e0b'
                  : kind === 'topic'
                    ? (color || 'var(--accent)')
                    : 'var(--accent)'
          }
          stroke-width="8"
          stroke-linecap="round"
          stroke-dasharray={circ}
          stroke-dashoffset={offset}
        />
      </svg>
      <div class={`timer-badge ${statusBadge.cls}`} style={{ zIndex: 1, marginBottom: '0.2rem' }}>
        {statusBadge.text}
      </div>
      <div class={`timer-clock ${overtime ? 'over' : running ? 'running' : ''}`}>
        {clockText}
      </div>
      <div class="timer-sub">
        already logged: {loggedLabel}
      </div>
    </div>
  );
}
