import type { ToastItem } from '../types';

export function ToastStack({
  toasts,
  onDismiss,
}: {
  toasts: ToastItem[];
  onDismiss: (id: number) => void;
}) {
  if (!toasts.length) return null;
  return (
    <div class="toast-stack" role="status" aria-live="polite">
      {toasts.map((t) => (
        <div key={t.id} class={`toast ${t.kind}`} onClick={() => onDismiss(t.id)}>
          {t.title && <div class="toast-title">{t.title}</div>}
          <div class="toast-msg">{t.message}</div>
        </div>
      ))}
    </div>
  );
}
