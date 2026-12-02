import { useCallback, useEffect, useState } from 'preact/hooks';
import { api } from '../api';
import type { Problem, ProblemStatus, ThemeMode } from '../types';
import { ratingColor, unlockAudioContext } from '../utils/format';

const STATUSES: ProblemStatus[] = ['In Progress', 'Todo', 'Solved', 'Skipped'];

export function ProblemDrawer({
  problem,
  theme,
  onClose,
  onUpdated,
  onDeleted,
  onStartTimer,
}: {
  problem: Problem | null;
  theme: ThemeMode;
  onClose: () => void;
  onUpdated: (p: Problem) => void;
  onDeleted: (key: string) => void;
  onStartTimer: (key: string) => void;
}) {
  const [status, setStatus] = useState<ProblemStatus>('Todo');
  const [deadline, setDeadline] = useState('');
  const [timeMinutes, setTimeMinutes] = useState(0);
  const [notes, setNotes] = useState('');
  const [saving, setSaving] = useState(false);
  const [confirmDelete, setConfirmDelete] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    if (problem) {
      setError('');
      setConfirmDelete(false);
      setStatus(problem.status);
      setDeadline(problem.deadline || '');
      setTimeMinutes(problem.timeMinutes || 0);
      setNotes(problem.notes || '');
    }
  }, [problem?.key, problem?.status, problem?.deadline, problem?.timeMinutes, problem?.notes]);

  const isDirty = Boolean(
    problem &&
      (status !== problem.status ||
        deadline !== (problem.deadline || '') ||
        timeMinutes !== (problem.timeMinutes || 0) ||
        notes !== (problem.notes || '')),
  );

  const handleSave = useCallback(async () => {
    if (!problem) return;
    unlockAudioContext();
    setSaving(true);
    setError('');
    try {
      const updated = await api.updateDetails(problem.key, notes, deadline, timeMinutes, status);
      onUpdated(updated);
      onClose();
    } catch (error) {
      setError(String(error));
    } finally {
      setSaving(false);
    }
  }, [problem, notes, deadline, timeMinutes, status, onUpdated, onClose]);

  useEffect(() => {
    if (!problem) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && (e.key.toLowerCase() === 's' || e.key === 'Enter')) {
        e.preventDefault();
        if (isDirty && !saving) {
          void handleSave();
        }
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [problem, isDirty, saving, handleSave]);

  if (!problem) return null;

  const rColor = ratingColor(problem.rating, theme);

  const handleDelete = async () => {
    setSaving(true);
    setError('');
    try {
      await api.deleteProblem(problem.key);
      onDeleted(problem.key);
      onClose();
    } catch (error) {
      setError(String(error));
    } finally {
      setSaving(false);
    }
  };

  return (
    <div class="drawer-backdrop" onClick={onClose}>
      <div class="drawer" onClick={(e) => e.stopPropagation()}>
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start', gap: '10px' }}>
          <div>
            <div style={{ fontSize: '0.8rem', color: 'var(--ink-muted)', marginBottom: '0.28rem' }}>
              {problem.key} · {problem.source}
            </div>
            <h2 style={{ margin: 0, fontSize: '1.22rem', color: rColor, lineHeight: 1.3 }}>
              {problem.name}
            </h2>
            <div style={{ fontSize: '0.86rem', color: 'var(--ink-secondary)', marginTop: '0.28rem' }}>
              {problem.contestName} {problem.contestDate ? `(${problem.contestDate})` : ''}
            </div>
          </div>
          <button class="btn ghost sm" onClick={onClose}>✕</button>
        </div>

        <div style={{ display: 'flex', gap: '8px', flexWrap: 'wrap' }}>
          <button class="btn primary sm" onClick={() => onStartTimer(problem.key)}>
            ⏱ Open in Timer
          </button>
          <button class="btn sm" onClick={() => api.openExternalURL(problem.problemUrl)}>
            Open Problem ↗
          </button>
          <button class="btn sm" onClick={() => api.openExternalURL(problem.contestUrl)}>
            Contest ↗
          </button>
        </div>

        {error && <p class="field-help" role="alert" style={{ color: 'var(--overdue-fg)' }}>{error}</p>}
        <div class="form-grid">
          <div class="field">
            <label class="field-label">Status</label>
            <select
              class="select"
              value={status}
              onChange={(e) => setStatus((e.target as HTMLSelectElement).value as ProblemStatus)}
            >
              {STATUSES.map((s) => (
                <option key={s} value={s}>{s}</option>
              ))}
            </select>
          </div>

          <div class="field">
            <label class="field-label">Do By</label>
            <input
              class="input"
              type="date"
              value={deadline}
              onInput={(e) => setDeadline((e.target as HTMLInputElement).value)}
            />
          </div>

          <div class="field">
            <label class="field-label">Time Logged (minutes)</label>
            <div style={{ display: 'flex', gap: '6px' }}>
              <input
                class="input mono"
                type="number"
                min={0}
                style={{ width: '90px' }}
                value={timeMinutes}
                onInput={(e) => setTimeMinutes(Math.max(0, Number((e.target as HTMLInputElement).value) || 0))}
              />
              <button class="btn sm" type="button" onClick={() => setTimeMinutes((m) => m + 15)}>+15m</button>
              <button class="btn sm" type="button" onClick={() => setTimeMinutes((m) => m + 30)}>+30m</button>
            </div>
          </div>

          <div class="field">
            <label class="field-label">Rating</label>
            <div class="mono" style={{ fontSize: '1.15rem', fontWeight: 700, color: rColor, paddingTop: '0.35rem' }}>
              {problem.rating > 0 ? problem.rating : 'Unrated'}
            </div>
          </div>
        </div>

        {problem.tags.length > 0 && (
          <div class="field">
            <label class="field-label">Tags</label>
            <div style={{ display: 'flex', flexWrap: 'wrap', gap: '0.28rem' }}>
              {problem.tags.map((t) => (
                <span key={t} class="tag-chip">{t}</span>
              ))}
            </div>
          </div>
        )}

        {problem.solvedAt && (
          <div style={{ fontSize: '0.82rem', color: 'var(--done-fg)' }}>
            Solved on {new Date(problem.solvedAt).toLocaleString()}
          </div>
        )}

        <div class="field" style={{ flex: 1 }}>
          <label class="field-label">Notes & Key Observations</label>
          <textarea
            class="textarea"
            style={{ minHeight: '10.5rem', flex: 1 }}
            placeholder="Write the insight, edge cases, complexity, or editorial takeaway…"
            value={notes}
            onInput={(e) => setNotes((e.target as HTMLTextAreaElement).value)}
          />
        </div>

        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', borderTop: '1px solid var(--border)', paddingTop: '12px' }}>
          {confirmDelete ? (
            <div style={{ display: 'flex', gap: '6px', alignItems: 'center' }}>
              <button class="btn danger sm" type="button" disabled={saving} onClick={handleDelete}>
                Confirm Delete
              </button>
              <button class="btn ghost sm" type="button" disabled={saving} onClick={() => setConfirmDelete(false)}>
                Cancel
              </button>
            </div>
          ) : (
            <button class="btn danger sm" type="button" disabled={saving} onClick={() => setConfirmDelete(true)}>
              Delete
            </button>
          )}
          <div style={{ display: 'flex', gap: '8px' }}>
            <button class="btn" type="button" onClick={onClose}>Cancel</button>
            <button class="btn primary" type="button" disabled={!isDirty || saving} onClick={handleSave} title="Ctrl+S or Ctrl+Enter">
              {saving ? 'Saving…' : isDirty ? 'Save Changes' : 'Saved'}
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}
