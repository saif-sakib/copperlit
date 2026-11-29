import { useEffect, useMemo, useRef, useState } from 'preact/hooks';
import type { SolveCelebration as SolveCelebrationData, ThemeMode } from '../types';
import { pickCelebrationCopy } from '../utils/celebrate';
import { formatDuration, ratingColor } from '../utils/format';

interface Particle {
  x: number;
  y: number;
  vx: number;
  vy: number;
  size: number;
  color: string;
  shape: 'rect' | 'circle' | 'star';
  rot: number;
  vRot: number;
  flip: number;
  vFlip: number;
  wobbleFreq: number;
  phase: number;
  gravity: number;
  drag: number;
  age: number;
  maxLife: number;
}

const CONFETTI_COLORS = [
  '#22c55e',
  '#4ade80',
  '#facc15',
  '#f59e0b',
  '#38bdf8',
  '#a855f7',
  '#ec4899',
  '#fb7185',
];

function rand(min: number, max: number): number {
  return min + Math.random() * (max - min);
}

function drawFourPointStar(ctx: CanvasRenderingContext2D, r: number) {
  ctx.beginPath();
  for (let i = 0; i < 8; i++) {
    const rad = i % 2 === 0 ? r : r * 0.42;
    const ang = (i * Math.PI) / 4;
    const px = Math.cos(ang) * rad;
    const py = Math.sin(ang) * rad;
    if (i === 0) ctx.moveTo(px, py);
    else ctx.lineTo(px, py);
  }
  ctx.closePath();
  ctx.fill();
}

function spawnVolley(w: number, h: number, compact: boolean, grand: boolean): Particle[] {
  const shapes: Particle['shape'][] = ['rect', 'rect', 'circle', 'star'];
  const list: Particle[] = [];
  const make = (x: number, y: number, angle: number, speed: number): Particle => ({
    x,
    y,
    vx: Math.cos(angle) * speed,
    vy: Math.sin(angle) * speed,
    size: compact ? rand(3.8, 6.6) : rand(6, 10.5),
    color: CONFETTI_COLORS[Math.floor(Math.random() * CONFETTI_COLORS.length)],
    shape: shapes[Math.floor(Math.random() * shapes.length)],
    rot: rand(0, Math.PI * 2),
    vRot: rand(-8, 8),
    flip: rand(0, Math.PI * 2),
    vFlip: rand(4, 11),
    wobbleFreq: rand(3, 7),
    phase: rand(0, Math.PI * 2),
    gravity: compact ? rand(300, 420) : rand(460, 680),
    drag: compact ? 0.96 : 0.985,
    age: 0,
    maxLife: compact ? rand(1.1, 1.8) : rand(2.1, 3.3),
  });

  if (compact) {
    for (let i = 0; i < 34; i++) {
      const originX = i < 12 ? w * 0.16 : i < 24 ? w * 0.84 : w * 0.5;
      const baseAngle = i < 12 ? -Math.PI * 0.34 : i < 24 ? -Math.PI * 0.66 : -Math.PI * 0.5;
      list.push(make(originX + rand(-14, 14), h + 4, baseAngle + rand(-0.4, 0.4), rand(180, 320)));
    }
    return list;
  }

  const sideCount = grand ? 36 : 30;
  for (let i = 0; i < sideCount; i++) {
    // Bottom-left cannon
    list.push(
      make(
        rand(w * 0.05, w * 0.16),
        h + 10,
        -Math.PI * rand(0.24, 0.44),
        rand(h * 0.85, h * 1.38),
      ),
    );
    // Bottom-right cannon
    list.push(
      make(
        rand(w * 0.84, w * 0.95),
        h + 10,
        -Math.PI * rand(0.56, 0.76),
        rand(h * 0.85, h * 1.38),
      ),
    );
  }
  const topCount = grand ? 24 : 15;
  for (let i = 0; i < topCount; i++) {
    list.push(
      make(
        rand(w * 0.28, w * 0.72),
        -10,
        Math.PI * rand(0.32, 0.68),
        rand(150, 340),
      ),
    );
  }
  return list;
}

export function SolveCelebration({
  celebration,
  theme,
  compact = false,
  onDismiss,
}: {
  celebration: { id: number; data: SolveCelebrationData } | null;
  theme: ThemeMode;
  compact?: boolean;
  onDismiss: () => void;
}) {
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const [paused, setPaused] = useState(false);

  const copy = useMemo(
    () => (celebration ? pickCelebrationCopy(celebration.data, celebration.id) : null),
    [celebration],
  );

  const durationMs = compact ? 3400 : copy?.grand ? 5600 : 4600;
  const remainingRef = useRef(durationMs);
  const startedAtRef = useRef(0);
  const dismissTimerRef = useRef<number | null>(null);

  // Auto-dismiss lifecycle with hover pause
  useEffect(() => {
    if (!celebration) return;
    setPaused(false);
    remainingRef.current = durationMs;
    startedAtRef.current = performance.now();

    dismissTimerRef.current = window.setTimeout(() => {
      onDismiss();
    }, durationMs);

    return () => {
      if (dismissTimerRef.current !== null) {
        window.clearTimeout(dismissTimerRef.current);
        dismissTimerRef.current = null;
      }
    };
  }, [celebration?.id, durationMs, onDismiss]);

  const handleMouseEnter = () => {
    if (!celebration || paused) return;
    setPaused(true);
    if (dismissTimerRef.current !== null) {
      window.clearTimeout(dismissTimerRef.current);
      dismissTimerRef.current = null;
    }
    const elapsed = performance.now() - startedAtRef.current;
    remainingRef.current = Math.max(900, remainingRef.current - elapsed);
  };

  const handleMouseLeave = () => {
    if (!celebration || !paused) return;
    setPaused(false);
    startedAtRef.current = performance.now();
    dismissTimerRef.current = window.setTimeout(() => {
      onDismiss();
    }, remainingRef.current);
  };

  // HTML5 Canvas Confetti Blast
  useEffect(() => {
    if (!celebration || !copy) return;
    if (typeof window !== 'undefined' && window.matchMedia?.('(prefers-reduced-motion: reduce)').matches) {
      return;
    }
    const canvas = canvasRef.current;
    if (!canvas) return;
    const ctx = canvas.getContext('2d');
    if (!ctx) return;

    let width = window.innerWidth || 800;
    let height = window.innerHeight || 600;
    const syncSize = () => {
      const dpr = Math.min(2, window.devicePixelRatio || 1);
      width = window.innerWidth || 800;
      height = window.innerHeight || 600;
      canvas.width = Math.floor(width * dpr);
      canvas.height = Math.floor(height * dpr);
      canvas.style.width = `${width}px`;
      canvas.style.height = `${height}px`;
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    };
    syncSize();
    window.addEventListener('resize', syncSize);

    let particles = spawnVolley(width, height, compact, copy.grand);
    let secondVolleyTimer: number | null = null;
    if (copy.grand && !compact) {
      secondVolleyTimer = window.setTimeout(() => {
        particles = particles.concat(spawnVolley(width, height, false, false).slice(0, 55));
      }, 360);
    }

    let rafId = 0;
    let lastTs = performance.now();

    const frame = (ts: number) => {
      const dt = Math.min(0.05, Math.max(0.001, (ts - lastTs) / 1000));
      lastTs = ts;

      ctx.clearRect(0, 0, width, height);
      const alive: Particle[] = [];

      for (let i = 0; i < particles.length; i++) {
        const p = particles[i];
        p.age += dt;
        if (p.age >= p.maxLife || p.y > height + 48) continue;

        const dragFactor = Math.pow(p.drag, dt * 60);
        p.vx *= dragFactor;
        p.vy = p.vy * dragFactor + p.gravity * dt;
        p.x += p.vx * dt + Math.sin(p.age * p.wobbleFreq + p.phase) * (compact ? 18 : 34) * dt;
        p.y += p.vy * dt;
        p.rot += p.vRot * dt;
        p.flip += p.vFlip * dt;

        const lifeRatio = p.age / p.maxLife;
        const alpha = lifeRatio > 0.72 ? Math.max(0, 1 - (lifeRatio - 0.72) / 0.28) : 1;

        ctx.save();
        ctx.globalAlpha = alpha;
        ctx.translate(p.x, p.y);
        ctx.rotate(p.rot);
        ctx.scale(1, Math.max(0.22, Math.abs(Math.cos(p.flip))));
        ctx.fillStyle = p.color;

        if (p.shape === 'circle') {
          ctx.beginPath();
          ctx.arc(0, 0, p.size * 0.45, 0, Math.PI * 2);
          ctx.fill();
        } else if (p.shape === 'star') {
          drawFourPointStar(ctx, p.size * 0.58);
        } else {
          ctx.fillRect(-p.size * 0.55, -p.size * 0.3, p.size * 1.1, p.size * 0.6);
        }
        ctx.restore();
        alive.push(p);
      }

      particles = alive;
      if (particles.length > 0) {
        rafId = window.requestAnimationFrame(frame);
      } else {
        ctx.clearRect(0, 0, width, height);
      }
    };

    rafId = window.requestAnimationFrame(frame);

    return () => {
      window.removeEventListener('resize', syncSize);
      if (secondVolleyTimer !== null) window.clearTimeout(secondVolleyTimer);
      if (rafId) window.cancelAnimationFrame(rafId);
      ctx.clearRect(0, 0, width, height);
    };
  }, [celebration?.id, compact, copy]);

  if (!celebration || !copy) return null;

  const { data } = celebration;
  const shownProblems = data.problems.slice(0, 3);
  const extraCount = Math.max(0, data.problems.length - shownProblems.length);

  if (compact) {
    const lead = data.problems[0];
    return (
      <div class="celebrate-layer compact">
        <canvas ref={canvasRef} class="celebrate-canvas" aria-hidden="true" />
        <div
          key={celebration.id}
          class={`celebrate-card compact ${copy.grand ? 'grand' : ''}`}
          role="status"
          aria-live="polite"
          onClick={onDismiss}
          onMouseEnter={handleMouseEnter}
          onMouseLeave={handleMouseLeave}
          title="Click to dismiss"
        >
          <div class="celebrate-compact-row">
            <span class="celebrate-compact-icon" aria-hidden="true">{copy.icon}</span>
            <div class="celebrate-compact-body">
              <div class="celebrate-compact-title">{copy.headline}</div>
              {lead && (
                <div class="celebrate-compact-sub" style={{ color: ratingColor(lead.rating, theme) }}>
                  {lead.name || lead.key}
                  {extraCount + (data.problems.length > 1 ? data.problems.length - 1 : 0) > 0
                    ? ` +${data.problems.length - 1}`
                    : ''}
                </div>
              )}
            </div>
            <span class="celebrate-pill goal">{data.solvedToday}/{data.goalDay}</span>
          </div>
          <div class="celebrate-progress">
            <div
              class={`celebrate-progress-fill ${paused ? 'paused' : ''}`}
              style={{ animationDuration: `${durationMs}ms` }}
            />
          </div>
        </div>
      </div>
    );
  }

  return (
    <div class="celebrate-layer">
      <canvas ref={canvasRef} class="celebrate-canvas" aria-hidden="true" />
      <div
        key={celebration.id}
        class={`celebrate-card ${copy.grand ? 'grand' : ''}`}
        role="status"
        aria-live="polite"
        onClick={onDismiss}
        onMouseEnter={handleMouseEnter}
        onMouseLeave={handleMouseLeave}
      >
        <div class="celebrate-head">
          <div class="celebrate-icon" aria-hidden="true">{copy.icon}</div>
          <div class="celebrate-titles">
            <div class="celebrate-headline">{copy.headline}</div>
            <div class="celebrate-sub">{copy.subtitle}</div>
          </div>
          <button
            type="button"
            class="btn ghost sm celebrate-close"
            aria-label="Dismiss celebration"
            onClick={(e) => {
              e.stopPropagation();
              onDismiss();
            }}
          >
            ✕
          </button>
        </div>

        <div class="celebrate-problems">
          {shownProblems.map((p) => {
            const col = ratingColor(p.rating, theme);
            const mins = data.problems.length === 1 && data.minutesSaved && data.minutesSaved > 0
              ? data.minutesSaved
              : p.timeMinutes;
            return (
              <div class="celebrate-prob-row" key={p.key}>
                <span class="celebrate-prob-name" style={{ color: col }}>
                  {p.name || p.key}
                </span>
                <span class="celebrate-prob-meta">
                  {p.rating > 0 && (
                    <span class="rating-pill" style={{ color: col }}>{p.rating}</span>
                  )}
                  {mins > 0 && (
                    <span class="mono celebrate-time-chip">
                      {data.problems.length === 1 && data.minutesSaved ? `+${formatDuration(mins)}` : formatDuration(mins)}
                    </span>
                  )}
                </span>
              </div>
            );
          })}
          {extraCount > 0 && (
            <div class="celebrate-more">+{extraCount} more problem{extraCount === 1 ? '' : 's'} solved</div>
          )}
        </div>

        <div class="celebrate-pills">
          <span class={`celebrate-pill ${data.solvedToday >= data.goalDay ? 'goal' : ''}`}>
            ✓ Today {data.solvedToday}/{data.goalDay}
          </span>
          {data.currentStreak > 0 && (
            <span class="celebrate-pill streak">
              🔥 {data.currentStreak}d streak
            </span>
          )}
          <span class="celebrate-pill">
            ★ {data.solvedAllTime} solved
          </span>
        </div>

        <div class="celebrate-progress">
          <div
            class={`celebrate-progress-fill ${paused ? 'paused' : ''}`}
            style={{ animationDuration: `${durationMs}ms` }}
          />
        </div>
      </div>
    </div>
  );
}
