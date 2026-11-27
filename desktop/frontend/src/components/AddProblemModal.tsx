import { useState } from 'preact/hooks';
import { api } from '../api';
import type { Problem } from '../types';

export function AddProblemModal({
  open,
  onClose,
  onAdded,
}: {
  open: boolean;
  onClose: () => void;
  onAdded: (p: Problem) => void;
}) {
  const [input, setInput] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  if (!open) return null;

  const submit = async (e: Event) => {
    e.preventDefault();
    if (!input.trim()) return;
    setBusy(true);
    setError('');
    try {
      const p = await api.addManualProblem(input.trim());
      setInput('');
      onAdded(p);
      onClose();
    } catch (err: any) {
      setError(err?.message || String(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div class="modal-backdrop" onClick={onClose}>
      <form class="modal" onClick={(e) => e.stopPropagation()} onSubmit={submit}>
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
          <strong style={{ fontSize: '1.08rem' }}>Add Problem Manually</strong>
          <button type="button" class="btn ghost sm" onClick={onClose}>✕</button>
        </div>

        <div class="field">
          <label class="field-label">Codeforces URL or Problem Key</label>
          <input
            class="input"
            placeholder="e.g. 2042C, 2042#C, or https://codeforces.com/contest/2042/problem/C"
            value={input}
            autoFocus
            onInput={(e) => setInput((e.target as HTMLInputElement).value)}
          />
          <span class="field-help">Metadata (name, rating, tags, contest) is fetched automatically from Codeforces.</span>
        </div>

        {error && <div style={{ color: 'var(--overdue-fg)', fontSize: '0.86rem' }}>{error}</div>}

        <div style={{ display: 'flex', justifyContent: 'flex-end', gap: '8px' }}>
          <button type="button" class="btn" onClick={onClose}>Cancel</button>
          <button type="submit" class="btn primary" disabled={busy || !input.trim()}>
            {busy ? 'Looking up…' : 'Add to Tracker'}
          </button>
        </div>
      </form>
    </div>
  );
}
