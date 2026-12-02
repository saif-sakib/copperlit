import { useEffect, useMemo, useRef, useState } from 'preact/hooks';

export interface CommandAction {
  id: string;
  label: string;
  shortcut?: string;
  run: () => void;
}

export function CommandPalette({
  open,
  onClose,
  actions,
}: {
  open: boolean;
  onClose: () => void;
  actions: CommandAction[];
}) {
  const [query, setQuery] = useState('');
  const [cursor, setCursor] = useState(0);
  const inputRef = useRef<HTMLInputElement>(null);
  const listRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (open) {
      setQuery('');
      setCursor(0);
      setTimeout(() => inputRef.current?.focus(), 10);
    }
  }, [open]);

  useEffect(() => {
    if (!open) return;
    const activeEl = listRef.current?.querySelector('.palette-item.active');
    if (activeEl instanceof HTMLElement) {
      activeEl.scrollIntoView({ block: 'nearest' });
    }
  }, [open, cursor, query]);

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return actions;
    return actions.filter((a) => a.label.toLowerCase().includes(q));
  }, [actions, query]);

  if (!open) return null;

  const exec = (idx: number) => {
    const item = filtered[idx];
    if (!item) return;
    onClose();
    item.run();
  };

  return (
    <div class="modal-backdrop" onClick={onClose}>
      <div class="palette" onClick={(e) => e.stopPropagation()}>
        <div style={{ display: 'flex', alignItems: 'center', gap: '0.5rem', padding: '0.7rem 0.85rem', borderBottom: '1px solid var(--border)' }}>
          <span style={{ color: 'var(--ink-muted)', fontSize: '0.95rem' }} aria-hidden="true">⌕</span>
          <input
            ref={inputRef}
            class="input"
            style={{ flex: 1, border: 'none', boxShadow: 'none', background: 'transparent', padding: '0.28rem 0.1rem', fontSize: '1rem' }}
            placeholder="Type a command…"
            value={query}
            onInput={(e) => {
              setQuery((e.target as HTMLInputElement).value);
              setCursor(0);
            }}
            onKeyDown={(e) => {
              if (e.key === 'Escape') {
                onClose();
              } else if (e.key === 'ArrowDown') {
                e.preventDefault();
                setCursor((c) => Math.min(filtered.length - 1, c + 1));
              } else if (e.key === 'ArrowUp') {
                e.preventDefault();
                setCursor((c) => Math.max(0, c - 1));
              } else if (e.key === 'Enter') {
                e.preventDefault();
                exec(cursor);
              }
            }}
          />
          <kbd class="kbd-cap">ESC</kbd>
        </div>
        <div class="palette-list" ref={listRef}>
          {filtered.length === 0 ? (
            <div style={{ padding: '16px', textAlign: 'center', color: 'var(--ink-muted)' }}>
              No matching commands
            </div>
          ) : (
            filtered.map((a, i) => (
              <button
                key={a.id}
                class={`palette-item ${i === cursor ? 'active' : ''}`}
                onMouseEnter={() => setCursor(i)}
                onClick={() => exec(i)}
              >
                <span>{a.label}</span>
                {a.shortcut && <kbd class="kbd-cap">{a.shortcut}</kbd>}
              </button>
            ))
          )}
        </div>
      </div>
    </div>
  );
}
