import { useEffect, useState } from 'preact/hooks';
import { useWindowProtection } from '../hooks/useWindowProtection';
import { api, onEvent } from '../api';
import type { Problem, RoutineDay, RoutineGoal, RoutineItem, TimerKind, Workspace } from '../types';
import { formatDuration } from '../utils/format';
import { RoutineGoalForm, routineScheduleLabel } from '../components/RoutineGoalForm';

function nextDate(date: string) {
  const day = new Date(date + 'T00:00:00Z');
  day.setUTCDate(day.getUTCDate() + 1);
  return day.toISOString().slice(0, 10);
}

function complete(item: RoutineItem) {
  return !item.skipped && item.progress >= item.effectiveGoal;
}

function quantity(item: RoutineItem, amount: number) {
  return item.kind === 'study' ? formatDuration(amount) : `${amount} ${amount === 1 ? 'problem' : 'problems'}`;
}

function plannedWork(items: RoutineItem[]) {
  const studyTargets = new Map<string, number>();
  const namedProblems = new Set<string>();
  let solveCount = 0;
  let tasks = 0;
  for (const item of items) {
    if (item.skipped) continue;
    if (item.kind === 'study') {
      studyTargets.set(item.refKey, Math.max(studyTargets.get(item.refKey) ?? 0, item.effectiveGoal));
    } else if (item.kind === 'solves') {
      solveCount = Math.max(solveCount, item.effectiveGoal);
    } else if (item.kind === 'problem') {
      namedProblems.add(item.refKey);
    } else {
      tasks += 1;
    }
  }
  const minutes = [...studyTargets.values()].reduce((sum, target) => sum + target, 0);
  return [
    minutes > 0 && `${formatDuration(minutes)} study`,
    solveCount > 0 && `${solveCount} ${solveCount === 1 ? 'solve' : 'solves'}`,
    namedProblems.size > 0 && `${namedProblems.size} linked ${namedProblems.size === 1 ? 'problem' : 'problems'}`,
    tasks > 0 && `${tasks} ${tasks === 1 ? 'task' : 'tasks'}`,
  ].filter(Boolean).join(' · ');
}

function focusFor(item: RoutineItem, nextProblem?: Problem): { kind: TimerKind; key: string; minutes: number } | null {
  if (item.missingTarget) return null;
  const key = item.kind === 'solves' ? nextProblem?.key : item.refKey;
  if (!key) return null;
  return {
    kind: item.kind === 'study' ? 'topic' : 'problem',
    key,
    minutes: item.kind === 'study' ? Math.max(1, Math.min(10, item.effectiveGoal - item.progress)) : 10,
  };
}

export default function TodayView({
  today, workspace, nextProblem, hasHandle, newGoalSignal, onFocus, onLogStudy, onOpenTracker, onOpenTimer, onTaskDone,
}: {
  today: string;
  workspace: Workspace;
  nextProblem?: Problem;
  hasHandle?: boolean;
  newGoalSignal?: number;
  onFocus: (kind: TimerKind, key: string, minutes: number) => Promise<void>;
  onLogStudy: (topicId: string) => void;
  onOpenTracker: () => void;
  onOpenTimer?: () => void;
  onTaskDone?: () => void;
}) {
  const [tomorrow, setTomorrow] = useState(false);
  const date = tomorrow ? nextDate(today) : today;
  const [plan, setPlan] = useState<RoutineDay | null>(null);
  const [revision, setRevision] = useState(0);
  const [manage, setManage] = useState(false);
  const [editing, setEditing] = useState<RoutineGoal | 'new' | null>(null);
  const [pending, setPending] = useState(false);
  const [loadError, setLoadError] = useState('');
  const [actionError, setActionError] = useState('');
  const [confirmRemove, setConfirmRemove] = useState('');

  useWindowProtection(editing !== null || pending || confirmRemove !== '');

  useEffect(() => {
    if (newGoalSignal && newGoalSignal > 0) {
      setManage(false);
      setEditing('new');
      setConfirmRemove('');
      setActionError('');
    }
  }, [newGoalSignal]);

  useEffect(() => onEvent('routine:changed', () => setRevision((value) => value + 1)), []);

  useEffect(() => {
    let active = true;
    setLoadError('');
    void api.getRoutineDay(date).then((next) => {
      if (active) setPlan(next);
    }).catch((cause) => {
      if (active) setLoadError(cause instanceof Error ? cause.message : String(cause));
    });
    return () => { active = false; };
  }, [date, revision, workspace]);

  const change = async (action: () => Promise<unknown>, update?: (current: RoutineDay) => RoutineDay) => {
    const optimistic = plan && update ? update(plan) : null;
    if (optimistic) setPlan(optimistic);
    setPending(true);
    setActionError('');
    try {
      await action();
    } catch (cause) {
      if (optimistic) setPlan((current) => current === optimistic ? plan : current);
      setActionError(cause instanceof Error ? cause.message : String(cause));
    } finally {
      setPending(false);
    }
  };

  const visiblePlan = plan?.date === date ? plan : null;
  const scheduled = visiblePlan?.items ?? [];
  const activeItems = scheduled.filter((item) => !item.skipped);
  const done = activeItems.filter(complete).length;
  const nextItem = activeItems.find((item) => !complete(item) && (item.kind === 'task' || focusFor(item, nextProblem)));
  const targets = plannedWork(scheduled);

  const check = (item: RoutineItem, action: '' | 'done' | 'skip') => change(
    async () => {
      await api.setRoutineCheckIn(item.id, date, action);
      if (item.kind === 'task' && action === 'done') onTaskDone?.();
    },
    (current) => ({ ...current, items: current.items.map((row) => row.id === item.id ? {
      ...row,
      progress: row.kind === 'task' ? Number(action === 'done') : row.progress,
      skipped: action === 'skip',
    } : row) }),
  );

  const start = (item: RoutineItem) => {
    const focus = focusFor(item, nextProblem);
    if (focus) void change(() => onFocus(focus.kind, focus.key, focus.minutes));
  };

  const switchDay = (next: boolean) => {
    setTomorrow(next);
    setActionError('');
    setEditing(null);
  };

  const problemFor = (item: RoutineItem) => item.kind === 'solves' ? nextProblem :
    workspace.problems.find((problem) => problem.key === item.refKey);
  const nextLinkedProblem = nextItem && (nextItem.kind === 'problem' || nextItem.kind === 'solves') ? problemFor(nextItem) : undefined;

  const openEdit = (goal: RoutineGoal) => {
    setEditing(goal);
    setConfirmRemove('');
    setActionError('');
  };

  return (
    <div class="view-scroll">
      <div class="routine-view">
        <header class="page-header routine-header">
          <div>
            <div class="page-sub">
              {new Date(date + 'T12:00:00').toLocaleDateString(undefined, { weekday: 'long', month: 'long', day: 'numeric' })}
            </div>
            <h1 class="page-title">{tomorrow ? 'Tomorrow' : 'Today'}</h1>
          </div>
          <div class="routine-header-actions">
            {visiblePlan && visiblePlan.goals.length > 0 && (
              <button class="btn" type="button" disabled={pending || Boolean(editing)} onClick={() => {
                setManage((show) => !show);
                setConfirmRemove('');
              }}>{manage ? 'Back to plan' : 'Manage goals'}</button>
            )}
            <button class="btn primary" type="button" disabled={Boolean(editing)} onClick={() => setEditing('new')}>+ Add goal</button>
          </div>
        </header>

        {editing ? (
          <RoutineGoalForm
            key={editing === 'new' ? 'new' : editing.id}
            goal={editing === 'new' ? null : editing}
            initialDate={date}
            topics={workspace.studyTopics}
            problems={workspace.problems}
            onSave={async (goal, newSubject) => {
              await api.saveRoutineGoal(goal, newSubject);
              setEditing(null);
              setActionError('');
            }}
            onRemove={editing !== 'new' ? async () => {
              await api.removeRoutineGoal(editing.id);
              setEditing(null);
              setActionError('');
            } : undefined}
            onCancel={() => setEditing(null)}
          />
        ) : (
          <>
            {!manage && (
              <div class="routine-controls">
                <div class="seg-control" role="group" aria-label="Plan date">
                  <button type="button" class={!tomorrow ? 'active' : ''} aria-pressed={!tomorrow}
                    disabled={pending} onClick={() => switchDay(false)}>Today</button>
                  <button type="button" class={tomorrow ? 'active' : ''} aria-pressed={tomorrow}
                    disabled={pending} onClick={() => switchDay(true)}>Tomorrow</button>
                </div>
                {visiblePlan && scheduled.some((item) => item.minimum > 0) && (
                  <label class="routine-minimum">
                    <input type="checkbox" checked={visiblePlan.minimumDay} disabled={pending}
                      onChange={(event) => {
                        const enabled = event.currentTarget.checked;
                        void change(() => api.setRoutineMinimumDay(date, enabled), (current) => ({
                          ...current, minimumDay: enabled, items: current.items.map((item) => ({
                            ...item, effectiveGoal: enabled && item.minimum > 0 ? item.minimum : item.target,
                          })),
                        }));
                      }} />
                    <span>Busy-day plan</span>
                  </label>
                )}
              </div>
            )}

            {loadError && (
              <div class="routine-error" role="alert">
                <span>{loadError}</span>
                <button class="btn sm" type="button" onClick={() => setRevision((value) => value + 1)}>Retry</button>
              </div>
            )}
            {actionError && <p class="routine-error" role="alert">{actionError}</p>}
            {!visiblePlan && !loadError && <p class="page-sub" role="status">Loading plan…</p>}

            {visiblePlan && manage && (
              <section class="card routine-card" aria-labelledby="routine-manage-title">
                <h2 class="card-title" id="routine-manage-title">Saved goals</h2>
                {visiblePlan.goals.map((goal) => (
                  <div class="routine-row" key={goal.id}>
                    <div class="routine-row-label">
                      <strong>{goal.title}</strong>
                      <span class="page-sub">{routineScheduleLabel(goal)}</span>
                    </div>
                    <div class="routine-row-actions">
                      <button class="btn sm" type="button" onClick={() => openEdit(goal)}>Edit</button>
                      {confirmRemove === goal.id ? (
                        <>
                          <button class="btn danger sm" type="button" disabled={pending} onClick={() => {
                            void change(async () => {
                              await api.removeRoutineGoal(goal.id);
                              setConfirmRemove('');
                            });
                          }}>Remove goal</button>
                          <button class="btn ghost sm" type="button" onClick={() => setConfirmRemove('')}>Cancel</button>
                        </>
                      ) : (
                        <button class="btn ghost sm" type="button" onClick={() => setConfirmRemove(goal.id)}>Remove</button>
                      )}
                    </div>
                  </div>
                ))}
                {visiblePlan.goals.length === 0 && <p class="page-sub">Add a goal to start your routine.</p>}
              </section>
            )}

            {visiblePlan && !manage && (
              <>
                {!tomorrow && nextItem && (
                  <section class="routine-next" aria-labelledby="routine-next-title">
                    <div>
                      <div id="routine-next-title" class="routine-next-label">Next up</div>
                      <strong class="routine-next-name">{nextItem.title}</strong>
                      {nextItem.kind === 'study' && <div class="page-sub">{formatDuration(nextItem.effectiveGoal - nextItem.progress)} left</div>}
                      {nextItem.kind === 'solves' && nextProblem && <div class="page-sub">{nextProblem.name}</div>}
                    </div>
                    <div class="routine-row-actions">
                      {nextItem.kind === 'task' ? (
                        <button class="btn primary" type="button" disabled={pending} onClick={() => void check(nextItem, 'done')}>✓ Mark done</button>
                      ) : (
                        <button class="btn primary" type="button" disabled={pending} onClick={() => start(nextItem)}>
                          ▶ Start {focusFor(nextItem, nextProblem)?.minutes} min
                        </button>
                      )}
                      {nextLinkedProblem && (
                        <button class="btn" type="button" onClick={() => void api.openExternalURL(nextLinkedProblem.problemUrl)}>Open problem ↗</button>
                      )}
                    </div>
                  </section>
                )}

                {!tomorrow && activeItems.length > 0 && done === activeItems.length && (
                  <section class="routine-complete-banner" aria-label="Daily plan complete">
                    <div>
                      <div class="routine-next-label" style={{ color: 'var(--done-fg)' }}>Day complete</div>
                      <strong style={{ fontSize: '1.05rem', display: 'block', marginTop: '0.15rem' }}>
                        ✓ All {activeItems.length} scheduled {activeItems.length === 1 ? 'goal' : 'goals'} finished
                      </strong>
                    </div>
                    {targets && <span class="routine-tally complete">{targets}</span>}
                  </section>
                )}

                <section class="card routine-card" aria-labelledby="routine-plan-title">
                  <header class="routine-card-header">
                    <div>
                      <h2 class="card-title" id="routine-plan-title">{tomorrow ? 'Tomorrow’s plan' : 'Daily plan'}</h2>
                      {targets && <span class="page-sub">Planned · {targets}</span>}
                    </div>
                    {activeItems.length > 0 && <span class={`routine-tally ${done === activeItems.length ? 'complete' : ''}`}>
                      {done}/{activeItems.length} done
                    </span>}
                  </header>
                  {activeItems.length > 0 && (
                    <div class="progress-track routine-day-bar" aria-hidden="true">
                      <div
                        class={`progress-fill ${done === activeItems.length ? 'done' : ''}`}
                        style={{ width: `${Math.round((done / activeItems.length) * 100)}%` }}
                      />
                    </div>
                  )}
                  {scheduled.length === 0 && (
                    visiblePlan.goals.length === 0 ? (
                      <div class="routine-empty-box">
                        <div class="routine-empty-title">Build your daily routine</div>
                        <p class="page-sub" style={{ margin: 0 }}>
                          Track recurring study time targets, daily solve goals, specific Codeforces problems, or simple checklist tasks.
                        </p>
                        <div class="routine-empty-actions">
                          <button class="btn primary" type="button" onClick={() => setEditing('new')}>+ Add your first goal</button>
                          {!hasHandle && workspace.problems.length === 0 && (
                            <button class="btn" type="button" onClick={onOpenTracker}>Connect Codeforces in Tracker</button>
                          )}
                          {onOpenTimer && (
                            <button class="btn ghost" type="button" onClick={onOpenTimer}>Open Study Timer</button>
                          )}
                        </div>
                      </div>
                    ) : (
                      <p class="page-sub routine-empty">No goals scheduled for this day.</p>
                    )
                  )}
                  {scheduled.map((item) => {
                    const finished = complete(item);
                    const numeric = item.kind === 'study' || item.kind === 'solves';
                    const focus = focusFor(item, nextProblem);
                    const linkedProblem = item.kind === 'problem' ? problemFor(item) : undefined;
                    return (
                      <div class={`routine-row ${item.skipped ? 'skipped' : finished ? 'complete' : ''}`} key={item.id}>
                        {item.kind === 'task' && !tomorrow && !item.skipped && (
                          <input type="checkbox" checked={finished} disabled={pending} aria-label={item.title}
                            onChange={() => void check(item, finished ? '' : 'done')} />
                        )}
                        <div class="routine-row-label">
                          <strong>{item.title}</strong>
                          <div class="routine-row-meta">
                            <span>{routineScheduleLabel(item)}</span>
                            {item.skipped ? <span>Skipped</span> : finished ? <span class="routine-done">Done</span> : null}
                            {item.missingTarget && !item.skipped && <span>Link unavailable</span>}
                          </div>
                          {numeric && !item.skipped && (
                            <>
                              <div
                                class="progress-track routine-progress"
                                role="progressbar"
                                aria-label={`${item.title} progress`}
                                aria-valuenow={Math.min(item.progress, item.effectiveGoal)}
                                aria-valuemin={0}
                                aria-valuemax={item.effectiveGoal}
                              >
                                <div
                                  class="progress-fill"
                                  style={{ width: `${Math.min(100, Math.round((item.progress / Math.max(1, item.effectiveGoal)) * 100))}%` }}
                                />
                              </div>
                              <span class="routine-numeric">
                                {item.kind === 'study' ? formatDuration(item.progress) : item.progress} / {quantity(item, item.effectiveGoal)}
                                {item.minimum > 0 && <span> · {visiblePlan.minimumDay ? `Full target ${quantity(item, item.target)}` : `Busy day ${quantity(item, item.minimum)}`}</span>}
                              </span>
                            </>
                          )}
                        </div>
                        <div class="routine-row-actions">
                          {!tomorrow && !finished && !item.skipped && focus && (
                            <button class="btn sm" type="button" disabled={pending} title={`Start a ${focus.minutes}m focus block`} onClick={() => start(item)}>
                              Focus {focus.minutes}m
                            </button>
                          )}
                          {!tomorrow && !item.skipped && item.kind === 'study' && !item.missingTarget && (
                            <button class="btn ghost sm" type="button" onClick={() => onLogStudy(item.refKey)}>Log time</button>
                          )}
                          {!tomorrow && !finished && !item.skipped && item.kind === 'solves' && !nextProblem && (
                            <button class="btn sm" type="button" onClick={onOpenTracker}>Open tracker</button>
                          )}
                          {!tomorrow && !finished && !item.skipped && linkedProblem && (
                            <button class="btn ghost sm" type="button" title="Open problem on Codeforces" aria-label={`Open ${item.title} on Codeforces`} onClick={() => void api.openExternalURL(linkedProblem.problemUrl)}>↗</button>
                          )}
                          {item.skipped && (
                            <button class="btn sm" type="button" disabled={pending} onClick={() => void check(item, '')}>Undo skip</button>
                          )}
                          {!tomorrow && !finished && !item.skipped && item.weekdays === 0 && !item.missingTarget && (
                            <button class="btn ghost sm" type="button" disabled={pending} onClick={() => {
                              void change(() => api.saveRoutineGoal({ ...item, startDate: nextDate(date) }));
                            }}>Move to tomorrow</button>
                          )}
                          {!tomorrow && !finished && !item.skipped && item.weekdays > 0 && (
                            <button class="btn ghost sm" type="button" disabled={pending} onClick={() => void check(item, 'skip')}>Skip today</button>
                          )}
                          <button class="btn ghost sm" type="button" disabled={pending} onClick={() => openEdit(item)}>Edit</button>
                        </div>
                      </div>
                    );
                  })}
                </section>
              </>
            )}
          </>
        )}
      </div>
    </div>
  );
}
