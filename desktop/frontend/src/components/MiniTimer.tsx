import { useEffect, useRef, useState } from 'preact/hooks';
import { api } from '../api';
import { useTimerClock, type TimerReading } from '../hooks/useTimerClock';
import { formatClock } from '../utils/format';

const MIN_SAVE_MS = 30_000;

export function MiniTimer({
  timer,
  problemUrl,
  onToggleRun,
  onReset,
  onSave,
  onExpand,
  onHideToTray,
}: {
  timer: TimerReading;
  problemUrl?: string;
  onToggleRun: () => void;
  onReset: () => void;
  onSave: (markSolved: boolean) => void;
  onExpand: () => void;
  onHideToTray: () => void;
}) {
  const { snapshot } = timer;
  const { running, limitMin, key, mode } = snapshot;
  const { totalMs, displayMs, overtime } = useTimerClock(timer);
  const [menuOpen, setMenuOpen] = useState(false);
  const menu = useRef<HTMLDivElement>(null);
  const menuButton = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    if (!menuOpen) return;
    const dismiss = () => setMenuOpen(false);
    const dismissOutside = (event: Event) => {
      if (!menu.current?.contains(event.target as Node)) dismiss();
    };
    document.addEventListener('pointerdown', dismissOutside);
    document.addEventListener('focusin', dismissOutside);
    window.addEventListener('blur', dismiss);
    return () => {
      document.removeEventListener('pointerdown', dismissOutside);
      document.removeEventListener('focusin', dismissOutside);
      window.removeEventListener('blur', dismiss);
    };
  }, [menuOpen]);

  const hasElapsed = running || totalMs > 0;
  const canSave = Boolean(key) && totalMs >= MIN_SAVE_MS;
  const countdown = mode === 'down';
  const taskName = key ? snapshot.problemName || key : 'No task selected';
  const clockLabel = overtime ? 'Overtime' : !running && hasElapsed ? 'Paused' : countdown ? 'Time left' : 'Elapsed';
  const countdownProgress = Math.min(1, totalMs / Math.max(1, limitMin * 60_000));

  const closeMenu = () => {
    setMenuOpen(false);
    menuButton.current?.focus();
  };

  const runMenuAction = (action: () => void) => {
    closeMenu();
    action();
  };

  return (
    <section class="mini-shell" aria-label="Floating timer">
      <header class="mini-header">
        <div class="mini-task" title={taskName}>{taskName}</div>
        <button
          type="button"
          class="mini-button mini-icon-button"
          aria-label="Return to full window"
          title="Return to full window"
          onClick={onExpand}
        >
          <span aria-hidden="true">⤢</span>
        </button>
      </header>

      <div class="mini-reading" data-overtime={overtime || undefined}>
        <div class="mini-clock" role="timer" aria-labelledby="mini-clock-label">
          {overtime ? '+' : ''}{formatClock(displayMs)}
        </div>
        <div id="mini-clock-label" class="mini-clock-label">{clockLabel}</div>
      </div>

      <div class="mini-actions">
        <button
          type="button"
          class="mini-button mini-toggle"
          onClick={onToggleRun}
          disabled={!key}
        >
          {running ? 'Pause' : hasElapsed ? 'Resume' : 'Start'}
        </button>
        <button
          type="button"
          class="mini-button mini-save"
          onClick={() => onSave(false)}
          disabled={!canSave}
          title={key && !canSave ? 'Available after 30 seconds' : undefined}
        >
          Save time
        </button>
        <div
          class="mini-menu"
          ref={menu}
          onKeyDown={(event) => {
            if (event.key === 'Escape' && menuOpen) {
              event.stopPropagation();
              closeMenu();
            }
          }}
        >
          <button
            type="button"
            class="mini-button mini-icon-button"
            ref={menuButton}
            aria-label="More timer actions"
            title="More timer actions"
            aria-expanded={menuOpen}
            aria-controls={menuOpen ? 'mini-extra-actions' : undefined}
            onClick={() => setMenuOpen((open) => !open)}
          >
            <span aria-hidden="true">⋯</span>
          </button>
          {menuOpen && (
            <div id="mini-extra-actions" class="mini-menu-panel" role="group" aria-label="More timer actions">
              {key && snapshot.kind === 'problem' && (
                <button type="button" onClick={() => runMenuAction(() => onSave(true))}>
                  Save &amp; mark solved
                </button>
              )}
              <button type="button" disabled={!key || !hasElapsed} onClick={() => runMenuAction(onReset)}>
                Reset timer
              </button>
              {key && snapshot.kind === 'problem' && problemUrl && (
                <button type="button" onClick={() => runMenuAction(() => void api.openExternalURL(problemUrl))}>
                  Open on Codeforces
                </button>
              )}
              <button type="button" onClick={() => runMenuAction(onHideToTray)}>
                Hide to tray
              </button>
            </div>
          )}
        </div>
      </div>

      {key && countdown && hasElapsed && (
        <div class="mini-progress-bar" aria-hidden="true" data-overtime={overtime || undefined}>
          <div class="mini-progress-fill" style={{ width: `${countdownProgress * 100}%` }} />
        </div>
      )}
    </section>
  );
}
