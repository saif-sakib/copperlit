import type { ToastItem } from '../types';

export function ToastStack({
  toasts,
  onDismiss,
  compact = false,
}: {
  toasts: ToastItem[];
  onDismiss: (id: number) => void;
  compact?: boolean;
}) {
  if (!toasts.length) return null;
  return (
    <div class={`toast-stack${compact ? ' compact' : ''}`} role="status" aria-live="polite">
      {(compact ? toasts.slice(-1) : toasts).map((t) => (
        <div
          key={t.id}
          class={`toast ${t.kind}`}
          title={compact ? t.message : undefined}
          onClick={() => onDismiss(t.id)}
        >
          {!compact && t.title && <div class="toast-title">{t.title}</div>}
          <div class="toast-msg">{t.message}</div>
        </div>
      ))}
    </div>
  );
}
