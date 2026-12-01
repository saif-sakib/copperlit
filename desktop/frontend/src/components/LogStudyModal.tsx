import { useEffect, useMemo, useState } from 'preact/hooks';
import type { Problem, StudyTopic, TimerKind } from '../types';
import { todayISO } from '../utils/format';
import { CATEGORY_SUGGESTIONS, TOPIC_COLORS } from '../utils/topics';

const QUICK_MINUTES = [15, 30, 45, 60, 90, 120];

export function LogStudyModal({
  open,
  topics,
  problems,
  initialTopicId,
  initialProblemKey,
  onClose,
  onSubmit,
}: {
  open: boolean;
  topics: StudyTopic[];
  problems: Problem[];
  initialTopicId?: string;
  initialProblemKey?: string;
  onClose: () => void;
  onSubmit: (payload: {
    kind: TimerKind;
    refKey: string;
    title: string;
    category: string;
    color: string;
    studyDate: string;
    minutes: number;
    notes: string;
  }) => Promise<void>;
}) {
  const [kind, setKind] = useState<TimerKind>('topic');
  const [topicId, setTopicId] = useState<string>('');
  const [customTitle, setCustomTitle] = useState('');
  const [customCategory, setCustomCategory] = useState('Engineering');
  const [customColor, setCustomColor] = useState<string>(TOPIC_COLORS[0]);
  const [problemKey, setProblemKey] = useState('');
  const [problemQuery, setProblemQuery] = useState('');
  const [minutes, setMinutes] = useState(45);
  const [studyDate, setStudyDate] = useState(todayISO());
  const [notes, setNotes] = useState('');
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');

  const selectableProblems = useMemo(() => {
    const rank = (status: Problem['status']) =>
      status === 'In Progress' ? 0 : status === 'Todo' ? 1 : status === 'Solved' ? 2 : 3;
    const base = problems
      .filter((p) => p.status !== 'Skipped' || p.key === initialProblemKey)
      .sort((a, b) => rank(a.status) - rank(b.status));
    const q = problemQuery.trim().toLowerCase();
    if (!q) return base;
    return base.filter((p) =>
      `${p.name} ${p.key} ${p.contestName} ${p.tags.join(' ')}`.toLowerCase().includes(q),
    );
  }, [problems, problemQuery, initialProblemKey]);

  useEffect(() => {
    if (!open) return;
    setError('');
    setSaving(false);
    setStudyDate(todayISO());
    setNotes('');
    setProblemQuery('');
    if (initialProblemKey && problems.some((p) => p.key === initialProblemKey)) {
      setKind('problem');
      setProblemKey(initialProblemKey);
    } else if (initialTopicId && topics.some((t) => t.id === initialTopicId)) {
      setKind('topic');
      setTopicId(initialTopicId);
    } else {
      setKind('topic');
      setTopicId(topics.length > 0 ? topics[0].id : '__custom__');
    }
    if (!initialProblemKey && selectableProblems.length > 0) {
      setProblemKey((prev) => prev || selectableProblems[0].key);
    }
  }, [open, initialProblemKey, initialTopicId, topics, problems]);

  useEffect(() => {
    if (selectableProblems.length > 0 && !selectableProblems.some((p) => p.key === problemKey)) {
      setProblemKey(selectableProblems[0].key);
    }
  }, [selectableProblems, problemKey]);

  if (!open) return null;

  const handleSubmit = async (e: Event) => {
    e.preventDefault();
    const mins = Math.round(Number(minutes) || 0);
    if (mins <= 0 || mins > 1440) {
      setError('Enter between 1 and 1440 minutes.');
      return;
    }

    let refKey = '';
    let title = '';
    let category = '';
    let color = '#38bdf8';

    if (kind === 'problem') {
      const p = problems.find((x) => x.key === problemKey);
      if (!p) {
        setError('Pick a Codeforces problem or switch to Study Topic.');
        return;
      }
      refKey = p.key;
      title = p.name;
      category = 'Codeforces';
      color = '#f59e0b';
    } else {
      if (topicId && topicId !== '__custom__') {
        const t = topics.find((x) => x.id === topicId);
        if (t) {
          refKey = t.id;
          title = t.name;
          category = t.category;
          color = t.color;
        }
      }
      if (!refKey) {
        const trimmed = customTitle.trim();
        if (!trimmed) {
          setError('Enter what you studied.');
          return;
        }
        title = trimmed;
        category = customCategory.trim() || 'General';
        color = customColor;
      }
    }

    setSaving(true);
    setError('');
    try {
      await onSubmit({
        kind,
        refKey,
        title,
        category,
        color,
        studyDate: studyDate || todayISO(),
        minutes: mins,
        notes: notes.trim(),
      });
      onClose();
    } catch (err: any) {
      setError(err?.message || String(err));
    } finally {
      setSaving(false);
    }
  };

  return (
    <div class="modal-backdrop" onClick={onClose}>
      <form class="modal" onSubmit={handleSubmit} onClick={(e) => e.stopPropagation()}>
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
          <h3 style={{ margin: 0, fontSize: '1.1rem' }}>Log Study Session</h3>
          <button type="button" class="btn ghost sm" onClick={onClose}>✕</button>
        </div>

        <div class="seg-control">
          <button
            type="button"
            class={kind === 'topic' ? 'active' : ''}
            onClick={() => setKind('topic')}
          >
            📚 Study Topic
          </button>
          <button
            type="button"
            class={kind === 'problem' ? 'active' : ''}
            onClick={() => setKind('problem')}
          >
            ⚔ CF Problem
          </button>
        </div>

        {kind === 'topic' ? (
          <>
            <div class="field">
              <label class="field-label">Topic</label>
              <select
                class="select"
                value={topicId}
                onChange={(e) => setTopicId((e.target as HTMLSelectElement).value)}
              >
                {topics.map((t) => (
                  <option key={t.id} value={t.id}>
                    {t.name} ({t.category})
                  </option>
                ))}
                <option value="__custom__">+ Quick one-off subject…</option>
              </select>
            </div>

            {topicId === '__custom__' && (
              <div style={{ display: 'flex', flexDirection: 'column', gap: '0.65rem', padding: '0.75rem', borderRadius: '0.65rem', background: 'var(--surface-2)', border: '1px solid var(--border-subtle)' }}>
                <div class="field">
                  <label class="field-label">Subject / Activity</label>
                  <input
                    class="input"
                    autoFocus
                    placeholder="e.g. PostgreSQL Indexing, OS Lab, Graph Theory"
                    value={customTitle}
                    onInput={(e) => setCustomTitle((e.target as HTMLInputElement).value)}
                  />
                </div>
                <div class="field">
                  <label class="field-label">Category</label>
                  <input
                    class="input"
                    placeholder="Engineering"
                    value={customCategory}
                    onInput={(e) => setCustomCategory((e.target as HTMLInputElement).value)}
                  />
                  <div style={{ display: 'flex', gap: '0.3rem', flexWrap: 'wrap', marginTop: '0.2rem' }}>
                    {CATEGORY_SUGGESTIONS.map((c) => (
                      <button
                        key={c}
                        type="button"
                        class={`btn sm ${customCategory === c ? 'primary' : ''}`}
                        style={{ padding: '0.18rem 0.5rem', fontSize: '0.74rem' }}
                        onClick={() => setCustomCategory(c)}
                      >
                        {c}
                      </button>
                    ))}
                  </div>
                </div>
                <div class="swatch-row">
                  {TOPIC_COLORS.map((col) => (
                    <button
                      key={col}
                      type="button"
                      class={`swatch-btn ${customColor === col ? 'active' : ''}`}
                      style={{ background: col }}
                      onClick={() => setCustomColor(col)}
                      title={col}
                    />
                  ))}
                </div>
              </div>
            )}
          </>
        ) : (
          <div class="field">
            <label class="field-label">Codeforces Problem</label>
            <div class="search-wrap" style={{ minWidth: 0, maxWidth: 'none' }}>
              <span class="search-icon">⌕</span>
              <input
                class="input"
                placeholder="Filter Codeforces problems…"
                value={problemQuery}
                onInput={(e) => setProblemQuery((e.target as HTMLInputElement).value)}
              />
              {problemQuery && (
                <button
                  type="button"
                  class="search-clear"
                  aria-label="Clear problem search"
                  onClick={() => setProblemQuery('')}
                >
                  ✕
                </button>
              )}
            </div>
            <select
              class="select"
              value={problemKey}
              onChange={(e) => setProblemKey((e.target as HTMLSelectElement).value)}
            >
              {selectableProblems.length === 0 ? (
                <option value="">
                  {problems.length === 0 ? 'No Codeforces problems tracked yet' : 'No matching problems'}
                </option>
              ) : (
                selectableProblems.map((p) => (
                  <option key={p.key} value={p.key}>
                    [{p.status}] {p.name} ({p.rating || '?'})
                  </option>
                ))
              )}
            </select>
          </div>
        )}

        <div class="form-grid">
          <div class="field">
            <label class="field-label">Duration (minutes)</label>
            <input
              class="input mono"
              type="number"
              min={1}
              max={1440}
              value={minutes}
              onInput={(e) => setMinutes(Number((e.target as HTMLInputElement).value) || 0)}
            />
          </div>
          <div class="field">
            <label class="field-label">Date</label>
            <input
              class="input"
              type="date"
              value={studyDate}
              onInput={(e) => setStudyDate((e.target as HTMLInputElement).value)}
            />
          </div>
        </div>

        <div style={{ display: 'flex', gap: '0.35rem', flexWrap: 'wrap' }}>
          {QUICK_MINUTES.map((m) => (
            <button
              key={m}
              type="button"
              class={`btn sm ${minutes === m ? 'primary' : ''}`}
              style={{ flex: 1 }}
              onClick={() => setMinutes(m)}
            >
              {m >= 60 ? `${m / 60}h` : `${m}m`}
            </button>
          ))}
        </div>

        <div class="field">
          <label class="field-label">Notes (optional)</label>
          <input
            class="input"
            placeholder="What did you cover or accomplish?"
            value={notes}
            onInput={(e) => setNotes((e.target as HTMLInputElement).value)}
          />
        </div>

        {error && <div style={{ color: 'var(--overdue-fg)', fontSize: '0.84rem' }}>{error}</div>}

        <div style={{ display: 'flex', justifyContent: 'flex-end', gap: '0.5rem' }}>
          <button type="button" class="btn" onClick={onClose}>Cancel</button>
          <button type="submit" class="btn primary" disabled={saving}>
            {saving ? 'Logging…' : 'Save Study Session'}
          </button>
        </div>
      </form>
    </div>
  );
}
