import { useLayoutEffect } from 'preact/hooks';
import { protectDesktopView } from '../api';

const editors = new Set<symbol>();
let protectedWindow: boolean | undefined;
let scheduled = false;
let update = Promise.resolve();

function reportProtection() {
  if (scheduled) return;
  scheduled = true;
  queueMicrotask(() => {
    scheduled = false;
    const next = editors.size > 0;
    if (next === protectedWindow) return;
    protectedWindow = next;
    update = update.then(() => protectDesktopView(next)).catch(() => {});
  });
}

// An editor stays mounted while the window is hidden so drafts and credentials
// stay in memory until the user saves or cancels them.
export function useWindowProtection(editing: boolean) {
  useLayoutEffect(() => {
    const editor = Symbol();
    if (editing) editors.add(editor);
    reportProtection();
    return () => {
      editors.delete(editor);
      reportProtection();
    };
  }, [editing]);
}
