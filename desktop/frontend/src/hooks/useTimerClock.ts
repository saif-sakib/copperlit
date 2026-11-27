import { useEffect, useState } from 'preact/hooks';
import type { TimerSnapshot } from '../types';

export interface TimerReading {
  snapshot: TimerSnapshot;
  receivedAt: number;
}

export function useTimerClock({ snapshot, receivedAt }: TimerReading, interval = 1000) {
  const [sample, setSample] = useState(receivedAt);

  useEffect(() => {
    if (!snapshot.running) return;
    let timeout: number | undefined;
    const tick = () => {
      window.clearTimeout(timeout);
      if (document.hidden) return;
      const now = performance.now();
      const total = snapshot.totalMs + Math.max(0, now - receivedAt);
      setSample(now);
      timeout = window.setTimeout(tick, Math.max(16, interval - (total % interval) + 4));
    };
    tick();
    document.addEventListener('visibilitychange', tick);
    return () => {
      window.clearTimeout(timeout);
      document.removeEventListener('visibilitychange', tick);
    };
  }, [snapshot, receivedAt, interval]);

  const totalMs = snapshot.totalMs + (snapshot.running ? Math.max(0, sample - receivedAt) : 0);
  const remaining = snapshot.limitMin * 60000 - totalMs;
  return {
    totalMs,
    displayMs: snapshot.mode === 'up' ? totalMs : Math.abs(remaining),
    overtime: snapshot.mode === 'down' && remaining < 0,
  };
}
