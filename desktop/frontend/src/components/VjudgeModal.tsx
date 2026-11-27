import { useState } from 'preact/hooks';
import { api } from '../api';
import type { VjudgeStatus } from '../types';

export function VjudgeModal({
  open,
  onClose,
  onConnected,
}: {
  open: boolean;
  onClose: () => void;
  onConnected: (st: VjudgeStatus) => void;
}) {
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  if (!open) return null;

  const submit = async (e: Event) => {
    e.preventDefault();
    if (!username.trim() || !password) {
      setError('Both username and password are required.');
      return;
    }
    setBusy(true);
    setError('');
    try {
      const st = await api.connectVjudge(username.trim(), password);
      setPassword('');
      onConnected(st);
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
          <strong style={{ fontSize: '1.08rem' }}>Connect Vjudge Account</strong>
          <button type="button" class="btn ghost sm" onClick={onClose}>✕</button>
        </div>

        <div class="field">
          <label class="field-label">Vjudge username</label>
          <input
            class="input"
            type="text"
            value={username}
            onInput={(e) => setUsername((e.target as HTMLInputElement).value)}
            autocomplete="off"
          />
        </div>

        <div class="field">
          <label class="field-label">Vjudge password</label>
          <input
            class="input"
            type="password"
            value={password}
            onInput={(e) => setPassword((e.target as HTMLInputElement).value)}
            autocomplete="off"
          />
        </div>

        {error && <div style={{ color: 'var(--overdue-fg)', fontSize: '0.86rem' }}>{error}</div>}

        <div style={{ fontSize: '0.82rem', color: 'var(--ink-secondary)', borderLeft: '3px solid var(--border)', paddingLeft: '0.7rem' }}>
          Credentials are verified against Vjudge before saving, and stored in your OS keyring (or a 0600 private local file if no keyring daemon is active). Only Codeforces problems are imported.
        </div>

        <div style={{ display: 'flex', justifyContent: 'flex-end', gap: '8px' }}>
          <button type="button" class="btn" onClick={onClose}>Cancel</button>
          <button type="submit" class="btn primary" disabled={busy}>
            {busy ? 'Signing in…' : 'Verify & Connect'}
          </button>
        </div>
      </form>
    </div>
  );
}
