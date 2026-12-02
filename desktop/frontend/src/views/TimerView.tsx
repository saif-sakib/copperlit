import { useEffect, useMemo, useState } from 'preact/hooks';
import { useWindowProtection } from '../hooks/useWindowProtection';
import { api } from '../api';
import { useTimerClock, type TimerReading } from '../hooks/useTimerClock';
import type { Problem, StudyTopic, ThemeMode } from '../types';
import { formatClock, formatDueShort, formatDuration, ratingColor } from '../utils/format';
import { CATEGORY_SUGGESTIONS, TOPIC_COLORS } from '../utils/topics';

export function TimerView({
  problems,
  studyTopics,
  timer,
  currentProblem,
  currentTopic,
  soundEnabled,
  glassPillEnabled,
  glassPillSupported = true,
  theme,
  onSelectKey,
  onSelectTopic,
  onCreateTopic,
  onUpdateTopic,
  onDeleteTopic,
  onSetMode,
  onSetLimit,
  onToggleRun,
  onReset,
  onSave,
  onToggleSound,
  onEnterMini,
  onToggleGlassPill,
  onOpenLogStudy,
}: {
  problems: Problem[];
  studyTopics: StudyTopic[];
  timer: TimerReading;
  currentProblem: Problem | null;
  currentTopic: StudyTopic | null;
  soundEnabled: boolean;
  glassPillEnabled: boolean;
  glassPillSupported?: boolean;
  theme: ThemeMode;
  onSelectKey: (key: string) => void;
  onSelectTopic: (topicId: string) => void;
  onCreateTopic: (name: string, category: string, color: string) => Promise<void>;
  onUpdateTopic: (id: string, name: string, category: string, color: string) => Promise<void>;
  onDeleteTopic: (topicId: string) => Promise<void>;
  onSetMode: (m: 'up' | 'down') => void;
  onSetLimit: (min: number) => void;
  onToggleRun: () => void;
  onReset: () => void;
  onSave: (markSolved: boolean) => void;
  onToggleSound: () => void;
  onEnterMini: () => void;
  onToggleGlassPill: () => void;
  onOpenLogStudy: () => void;
}) {
  const timerSnap = timer.snapshot;
  const { running, elapsedMs, mode, limitMin } = timerSnap;
  const [pickerTab, setPickerTab] = useState<'topic' | 'problem'>(
    timerSnap.kind === 'topic' ? 'topic' : 'problem',
  );
  const [limitDraft, setLimitDraft] = useState(String(limitMin));
  const [problemSearch, setProblemSearch] = useState('');
  const [newOpen, setNewOpen] = useState(false);
  const [editingTopicId, setEditingTopicId] = useState<string | null>(null);
  const [confirmDeleteTopicId, setConfirmDeleteTopicId] = useState<string | null>(null);
  const [newName, setNewName] = useState('');
  const [newCategory, setNewCategory] = useState('Engineering');
  const [newColor, setNewColor] = useState<string>(TOPIC_COLORS[0]);
  const [creating, setCreating] = useState(false);
  useWindowProtection(newOpen || creating || editingTopicId !== null || confirmDeleteTopicId !== null);

  useEffect(() => {
    setPickerTab(timerSnap.kind === 'topic' ? 'topic' : 'problem');
  }, [timerSnap.kind]);

  useEffect(() => {
    setLimitDraft(String(limitMin));
  }, [limitMin]);

  const hasTarget = Boolean(timerSnap.key);
  const hasElapsed = running || elapsedMs > 0;
  const isTopic = timerSnap.kind === 'topic';
  const rColor = !isTopic && currentProblem ? ratingColor(currentProblem.rating, theme) : 'var(--ink)';

  const matchingProblems = useMemo(() => {
    const doing: Problem[] = [];
    const todo: Problem[] = [];
    for (const p of problems) {
      if (p.status === 'In Progress') doing.push(p);
      else if (p.status === 'Todo') todo.push(p);
    }
    const base = [...doing, ...todo];
    if (currentProblem && currentProblem.status !== 'In Progress' && currentProblem.status !== 'Todo') {
      base.unshift(currentProblem);
    }
    const q = problemSearch.trim().toLowerCase();
    if (!q) return base;
    return base.filter((p) =>
      `${p.name} ${p.key} ${p.contestName} ${p.tags.join(' ')}`.toLowerCase().includes(q),
    );
  }, [problems, currentProblem, problemSearch]);

  const visibleProblems = matchingProblems.slice(0, 25);

  const loggedLabel = isTopic
    ? formatDuration(currentTopic?.totalMinutes || 0)
    : `${currentProblem?.timeMinutes || 0} min`;

  const commitLimitDraft = () => {
    const parsed = Math.round(Number(limitDraft));
    const next = Number.isFinite(parsed) && parsed >= 1 ? Math.min(300, parsed) : limitMin;
    setLimitDraft(String(next));
    if (next !== limitMin) {
      onSetLimit(next);
    }
  };

  const openNewTopicForm = () => {
    setEditingTopicId(null);
    setConfirmDeleteTopicId(null);
    setNewName('');
    setNewCategory('Engineering');
    setNewColor(TOPIC_COLORS[0]);
    setNewOpen(true);
  };

  const openEditTopicForm = (t: StudyTopic) => {
    setEditingTopicId(t.id);
    setConfirmDeleteTopicId(null);
    setNewName(t.name);
    setNewCategory(t.category || 'Engineering');
    setNewColor(t.color || TOPIC_COLORS[0]);
    setNewOpen(true);
  };

  const closeTopicForm = () => {
    setNewOpen(false);
    setEditingTopicId(null);
  };

  const handleCreateSubmit = async (e: Event) => {
    e.preventDefault();
    const trimmed = newName.trim();
    if (!trimmed) return;
    setCreating(true);
    try {
      if (editingTopicId) {
        await onUpdateTopic(editingTopicId, trimmed, newCategory.trim() || 'General', newColor);
      } else {
        await onCreateTopic(trimmed, newCategory.trim() || 'General', newColor);
      }
      setNewName('');
      setEditingTopicId(null);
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
            Time any study topic or Codeforces problem · Press Space to start/pause
          </div>
        </div>
        <div style={{ display: 'flex', gap: '0.5rem', flexWrap: 'wrap' }}>
          <button class="btn" onClick={onOpenLogStudy}>
            + Log Study
          </button>
          {glassPillSupported && (
            <button
              class={`btn ${glassPillEnabled ? 'primary' : ''}`}
              onClick={onToggleGlassPill}
              title="Tiny transparent click-through timer pill at top of screen (view-only, clicks pass through)"
            >
              {glassPillEnabled ? '◉ Glass Pill On' : '◎ Glass Pill'}
            </button>
          )}
          <button class="btn" onClick={onEnterMini} disabled={!hasTarget}>
            📌 Float Always-On-Top
          </button>
        </div>
      </div>

      <div class="timer-shell">
        <div class={`timer-card ${timerSnap.overtime ? 'over' : running ? 'running' : elapsedMs > 0 ? 'paused' : ''}`}>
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
                aria-label="Countdown minutes"
                style={{ width: '5.2rem', textAlign: 'center' }}
                value={limitDraft}
                onInput={(e) => setLimitDraft((e.target as HTMLInputElement).value)}
                onBlur={commitLimitDraft}
                onKeyDown={(e) => {
                  if (e.key === 'Enter') {
                    e.preventDefault();
                    commitLimitDraft();
                    (e.target as HTMLInputElement).blur();
                  }
                }}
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
            <button class="btn" style={{ flex: 1 }} disabled={!hasTarget || !hasElapsed} onClick={onReset}>
              ⏹ Stop / Reset
            </button>
          </div>

          <div style={{ display: 'flex', gap: '0.5rem', width: '100%' }}>
            {isTopic ? (
              <button
                class="btn success"
                style={{ flex: 1 }}
                disabled={!hasTarget || !hasElapsed}
                onClick={() => onSave(false)}
              >
                ✓ Save Study Session
              </button>
            ) : (
              <>
                <button
                  class="btn"
                  style={{ flex: 1 }}
                  disabled={!hasTarget || !hasElapsed}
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
                <button class="btn sm" type="button" onClick={() => (newOpen ? closeTopicForm() : openNewTopicForm())}>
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
                      {creating
                        ? (editingTopicId ? 'Saving…' : 'Adding…')
                        : (editingTopicId ? 'Save Topic' : 'Create & Select')}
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
                      {confirmDeleteTopicId === t.id ? (
                        <div style={{ display: 'flex', gap: '0.25rem', flexShrink: 0 }} onClick={(e) => e.stopPropagation()}>
                          <button
                            type="button"
                            class="btn danger sm"
                            style={{ padding: '0.15rem 0.45rem' }}
                            onClick={() => {
                              setConfirmDeleteTopicId(null);
                              void onDeleteTopic(t.id);
                            }}
                          >
                            Delete?
                          </button>
                          <button
                            type="button"
                            class="btn ghost sm"
                            style={{ padding: '0.15rem 0.4rem' }}
                            onClick={() => setConfirmDeleteTopicId(null)}
                          >
                            Cancel
                          </button>
                        </div>
                      ) : (
                        <div style={{ display: 'flex', gap: '0.15rem', flexShrink: 0 }} onClick={(e) => e.stopPropagation()}>
                          <button
                            type="button"
                            class="btn ghost sm"
                            title="Edit topic"
                            style={{ padding: '0.15rem 0.4rem', color: 'var(--ink-muted)' }}
                            onClick={() => openEditTopicForm(t)}
                          >
                            ✎
                          </button>
                          <button
                            type="button"
                            class="btn ghost sm"
                            title="Delete topic (past sessions kept in history)"
                            style={{ padding: '0.15rem 0.4rem', color: 'var(--ink-muted)' }}
                            onClick={() => setConfirmDeleteTopicId(t.id)}
                          >
                            ×
                          </button>
                        </div>
                      )}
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
                <span class="mono" style={{ fontSize: '0.76rem', color: 'var(--ink-muted)' }}>
                  {matchingProblems.length} available
                </span>
              </div>

              <div class="search-wrap" style={{ minWidth: 0, maxWidth: 'none' }}>
                <span class="search-icon">⌕</span>
                <input
                  class="input"
                  placeholder="Search pending problems…"
                  value={problemSearch}
                  onInput={(e) => setProblemSearch((e.target as HTMLInputElement).value)}
                />
                {problemSearch && (
                  <button
                    type="button"
                    class="search-clear"
                    aria-label="Clear problem search"
                    onClick={() => setProblemSearch('')}
                  >
                    ✕
                  </button>
                )}
              </div>

              <div class="timer-problem-list">
                {visibleProblems.map((p) => {
                  const selected = timerSnap.kind !== 'topic' && timerSnap.key === p.key;
                  const pColor = ratingColor(p.rating, theme);
                  return (
                    <div
                      key={p.key}
                      class={`topic-item ${selected ? 'active' : ''}`}
                      onClick={() => onSelectKey(p.key)}
                    >
                      <span class="rating-pill" style={{ color: pColor, minWidth: '2.6rem' }}>
                        {p.rating > 0 ? p.rating : '—'}
                      </span>
                      <div class="topic-main">
                        <div class="topic-name" style={{ color: pColor }}>{p.name}</div>
                        <div class="topic-sub">
                          {p.status} · Do by {formatDueShort(p.deadline)}
                        </div>
                      </div>
                      <button
                        type="button"
                        class="btn ghost sm"
                        title="Open on Codeforces"
                        style={{ padding: '0.15rem 0.4rem', color: 'var(--ink-muted)' }}
                        onClick={(e) => {
                          e.stopPropagation();
                          void api.openExternalURL(p.problemUrl);
                        }}
                      >
                        ↗
                      </button>
                    </div>
                  );
                })}
                {matchingProblems.length === 0 && (
                  <div style={{ color: 'var(--ink-muted)', fontSize: '0.85rem', textAlign: 'center', padding: '1rem 0' }}>
                    {problems.length === 0
                      ? 'Nothing pending — run Sync Now or pick a problem from the Tracker.'
                      : 'No pending problems match your search.'}
                  </div>
                )}
              </div>
              {matchingProblems.length > 25 && (
                <div style={{ fontSize: '0.76rem', color: 'var(--ink-muted)', textAlign: 'center' }}>
                  Showing 25 of {matchingProblems.length} — search to narrow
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
          r={radius - 11}
          fill="none"
          stroke="var(--border-subtle)"
          stroke-width="1"
          stroke-dasharray="2 5"
        />
        <circle
          cx="105"
          cy="105"
          r={radius}
          fill="none"
          stroke="var(--surface-2)"
          stroke-width="8"
        />
        <circle
          class="timer-ring-fg"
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
