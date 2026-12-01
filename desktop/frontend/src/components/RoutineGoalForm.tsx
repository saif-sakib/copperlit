import { useMemo, useState } from 'preact/hooks';
import type { Problem, RoutineGoal, RoutineKind, StudyTopic } from '../types';

const EVERY_DAY = 127;
const WEEKDAYS = 62;
const NEW_SUBJECT = '__new_subject__';
export const DAY_NAMES = [
  ['Mon', 1], ['Tue', 2], ['Wed', 3], ['Thu', 4], ['Fri', 5], ['Sat', 6], ['Sun', 0],
] as const;

const GOAL_TYPES: { id: RoutineKind; label: string }[] = [
  { id: 'study', label: 'Study time' },
  { id: 'solves', label: 'Solve count' },
  { id: 'problem', label: 'Specific problem' },
  { id: 'task', label: 'Checklist task' },
];

export function routineScheduleLabel(goal: RoutineGoal) {
  if (goal.weekdays === 0) return new Date(goal.startDate + 'T12:00:00').toLocaleDateString(undefined, { day: 'numeric', month: 'short' });
  if (goal.weekdays === EVERY_DAY) return 'Every day';
  if (goal.weekdays === WEEKDAYS) return 'Weekdays';
  return DAY_NAMES.filter(([, day]) => (goal.weekdays & (1 << day)) !== 0).map(([name]) => name).join(', ');
}

export function RoutineGoalForm({
  goal, initialDate, topics, problems, onSave, onRemove, onCancel,
}: {
  goal: RoutineGoal | null;
  initialDate: string;
  topics: StudyTopic[];
  problems: Problem[];
  onSave: (goal: RoutineGoal, newSubject: string) => Promise<void>;
  onRemove?: () => Promise<void>;
  onCancel: () => void;
}) {
  const [kind, setKind] = useState<RoutineKind>(goal?.kind ?? 'study');
  const [title, setTitle] = useState(goal?.title ?? '');
  const [date, setDate] = useState(goal?.startDate ?? initialDate);
  const [weekdays, setWeekdays] = useState(goal?.weekdays ?? EVERY_DAY);
  const [schedule, setSchedule] = useState(() => {
    if (weekdays === 0) return 'once';
    if (weekdays === EVERY_DAY) return 'daily';
    if (weekdays === WEEKDAYS) return 'weekdays';
    return 'custom';
  });
  const [scheduleEdited, setScheduleEdited] = useState(false);
  const [topicId, setTopicId] = useState(() => {
    if (goal?.kind === 'study') return topics.some((topic) => topic.id === goal.refKey) ? goal.refKey : NEW_SUBJECT;
    return topics[0]?.id ?? NEW_SUBJECT;
  });
  const [subject, setSubject] = useState('');
  const [selectedProblem, setSelectedProblem] = useState(goal?.kind === 'problem' ? goal.refKey : '');
  const [problemSearch, setProblemSearch] = useState('');
  const [target, setTarget] = useState(String(goal?.target ?? 60));
  const [minimum, setMinimum] = useState(goal?.minimum ? String(goal.minimum) : '');
  const [saving, setSaving] = useState(false);
  const [confirmRemove, setConfirmRemove] = useState(false);
  const [error, setError] = useState('');

  const problem = problems.find((p) => p.key === selectedProblem);
  const availableProblems = useMemo(() => {
    if (kind !== 'problem' || problem) return [];
    const query = problemSearch.trim().toLowerCase();
    const matches: Problem[] = [];
    for (const p of problems) {
      if (!query && (p.status === 'Solved' || p.status === 'Skipped')) continue;
      if (query && !p.name.toLowerCase().includes(query) && !p.key.toLowerCase().includes(query)) continue;
      matches.push(p);
      if (matches.length === 7) break;
    }
    return matches;
  }, [kind, problem, problemSearch, problems]);

  const quantified = kind === 'study' || kind === 'solves';
  const subjectName = topicId === NEW_SUBJECT ? subject.trim() : topics.find((topic) => topic.id === topicId)?.name;
  const labelHint = {
    study: subjectName || 'Physics practice',
    solves: `Solve ${Number(target) || 1} problems`,
    problem: problem?.name || 'Solve a specific problem',
    task: 'Read a chapter',
  }[kind];

  const submit = async (event: SubmitEvent) => {
    event.preventDefault();
    if (saving) return;
    setError('');
    if (schedule === 'custom' && weekdays === 0) {
      setError('Choose at least one repeat day.');
      return;
    }
    const newSubject = kind === 'study' && topicId === NEW_SUBJECT ? subject.trim() : '';
    const refKey = kind === 'study' && topicId !== NEW_SUBJECT ? topicId : kind === 'problem' ? selectedProblem : '';
    const goalTitle = title.trim() || (kind === 'task' ? '' : labelHint);
    if (!goalTitle) {
      setError('Enter a task name.');
      return;
    }
    if ((kind === 'study' && !refKey && !newSubject) || (kind === 'problem' && !problem)) {
      setError(kind === 'study' ? 'Choose or enter a study subject.' : 'Choose a problem.');
      return;
    }
    const repeat = { daily: EVERY_DAY, weekdays: WEEKDAYS, custom: weekdays, once: 0 }[schedule] ?? 0;
    setSaving(true);
    try {
      await onSave({
        id: goal?.id ?? '',
        title: goalTitle,
        kind,
        refKey,
        target: quantified ? Number(target) : 1,
        minimum: quantified ? Number(minimum) : 0,
        startDate: date,
        weekdays: repeat,
      }, newSubject);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : String(cause));
    } finally {
      setSaving(false);
    }
  };

  return (
    <section class="card routine-form" aria-labelledby="routine-form-title">
      <form onSubmit={submit}>
        <h2 class="card-title" id="routine-form-title">{goal ? 'Edit goal' : 'Add a goal'}</h2>
        <fieldset disabled={saving}>
          <div class="routine-types" role="group" aria-label="Goal type">
            {GOAL_TYPES.map(({ id, label }) => (
              <button key={id} type="button" class={`btn sm ${kind === id ? 'primary' : ''}`}
                aria-pressed={kind === id} onClick={() => {
                  if (kind === id) return;
                  setKind(id);
                  setTarget(id === 'study' ? '60' : '5');
                  setMinimum('');
                  if (!goal && !scheduleEdited) setSchedule(id === 'study' || id === 'solves' ? 'daily' : 'once');
                }}>
                {label}
              </button>
            ))}
          </div>
          <div class="field">
            <label class="field-label" for="routine-title">Goal name</label>
            <input id="routine-title" class="input" placeholder={labelHint} value={title} maxLength={120}
              onInput={(event) => setTitle(event.currentTarget.value)} />
          </div>

          {kind === 'study' && (
            <div class="routine-form-row">
              <div class="field">
                <label class="field-label" for="routine-subject">Study subject</label>
                <select id="routine-subject" class="select" value={topicId} onChange={(event) => setTopicId(event.currentTarget.value)}>
                  {topics.map((topic) => <option key={topic.id} value={topic.id}>{topic.name}</option>)}
                  <option value={NEW_SUBJECT}>Create a subject</option>
                </select>
                <span class="field-help">Saved timer sessions and study logs for this subject count toward the goal.</span>
              </div>
              {topicId === NEW_SUBJECT && (
                <div class="field">
                  <label class="field-label" for="routine-new-subject">New subject name</label>
                  <input id="routine-new-subject" class="input" value={subject} placeholder="Physics" maxLength={120}
                    onInput={(event) => setSubject(event.currentTarget.value)} />
                </div>
              )}
            </div>
          )}

          {kind === 'problem' && (
            <div class="field">
              <label class="field-label" for="routine-problem-search">Problem from tracker</label>
              {problem ? (
                <div class="routine-selected-problem">
                  <span>{problem.name} <small class="mono">{problem.key}</small></span>
                  <button class="btn sm" type="button" onClick={() => setSelectedProblem('')}>Change</button>
                </div>
              ) : (
                <>
                  <input id="routine-problem-search" class="input" value={problemSearch} placeholder="Search by name or key"
                    onInput={(event) => setProblemSearch(event.currentTarget.value)} />
                  {!availableProblems.length && <span class="field-help">Add or sync problems in Tracker to link a goal.</span>}
                  {availableProblems.length > 0 && (
                    <div class="routine-problem-picker">
                      {availableProblems.map((p) => (
                        <button key={p.key} class="btn sm" type="button" onClick={() => setSelectedProblem(p.key)}>
                          {p.name} <small class="mono">{p.key}</small>
                        </button>
                      ))}
                    </div>
                  )}
                </>
              )}
            </div>
          )}

          {quantified && (
            <div class="routine-form-row">
              <div class="field">
                <label class="field-label" for="routine-target">{kind === 'study' ? 'Target minutes' : 'Problems to solve'}</label>
                <input id="routine-target" class="input" type="number" required min="1" max={kind === 'study' ? 1440 : 999}
                  value={target} onInput={(event) => setTarget(event.currentTarget.value)} />
              </div>
              <div class="field">
                <label class="field-label" for="routine-minimum">Busy-day minimum</label>
                <input id="routine-minimum" class="input" type="number" min="1" max={Math.max(1, Number(target) - 1)}
                  value={minimum} placeholder={kind === 'study' ? 'e.g. 15 minutes' : 'e.g. 1 problem'}
                  onInput={(event) => setMinimum(event.currentTarget.value)} />
                <span class="field-help">Optional. Use when there’s less time.</span>
              </div>
            </div>
          )}

          <div class="routine-form-row">
            <div class="field">
              <label class="field-label" for="routine-repeat">Repeat</label>
              <select id="routine-repeat" class="select" value={schedule} onChange={(event) => {
                const next = event.currentTarget.value;
                setScheduleEdited(true);
                if (next === 'custom' && (weekdays === 0 || weekdays === EVERY_DAY || weekdays === WEEKDAYS)) {
                  setWeekdays(1 << new Date((date || initialDate) + 'T12:00:00').getDay());
                }
                setSchedule(next);
              }}>
                <option value="daily">Every day</option>
                <option value="weekdays">Weekdays</option>
                <option value="custom">Choose days</option>
                <option value="once">One time</option>
              </select>
            </div>
            <div class="field">
              <label class="field-label" for="routine-start">{schedule === 'once' ? 'Scheduled date' : 'Starts on'}</label>
              <input id="routine-start" class="input" type="date" value={date} required onInput={(event) => setDate(event.currentTarget.value)} />
            </div>
          </div>
          {schedule === 'custom' && (
            <div class="routine-types" role="group" aria-label="Repeat on">
              {DAY_NAMES.map(([name, day]) => (
                <button key={day} type="button" class={`btn sm ${weekdays & (1 << day) ? 'primary' : ''}`}
                  aria-pressed={Boolean(weekdays & (1 << day))} onClick={() => setWeekdays((prev) => prev ^ (1 << day))}>
                  {name}
                </button>
              ))}
            </div>
          )}
        </fieldset>
        {error && <p class="routine-error" role="alert">{error}</p>}
        <div class="routine-form-actions" style={{ justifyContent: goal && onRemove ? 'space-between' : 'flex-end' }}>
          {goal && onRemove && (
            <div style={{ display: 'flex', gap: '0.45rem', alignItems: 'center' }}>
              {confirmRemove ? (
                <>
                  <button
                    class="btn danger sm"
                    type="button"
                    disabled={saving}
                    onClick={async () => {
                      setSaving(true);
                      setError('');
                      try {
                        await onRemove();
                      } catch (cause) {
                        setError(cause instanceof Error ? cause.message : String(cause));
                      } finally {
                        setSaving(false);
                      }
                    }}
                  >
                    Confirm remove
                  </button>
                  <button class="btn ghost sm" type="button" disabled={saving} onClick={() => setConfirmRemove(false)}>Cancel</button>
                </>
              ) : (
                <button class="btn danger sm" type="button" disabled={saving} onClick={() => setConfirmRemove(true)}>Remove</button>
              )}
            </div>
          )}
          <div style={{ display: 'flex', gap: '0.5rem' }}>
            <button class="btn" type="button" disabled={saving} onClick={onCancel}>Cancel</button>
            <button class="btn primary" type="submit" disabled={saving}>{saving ? 'Saving…' : 'Save goal'}</button>
          </div>
        </div>
      </form>
    </section>
  );
}
