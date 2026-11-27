import { useMemo, useRef, useState } from 'preact/hooks';
import { api } from '../api';
import type { PlanOrder, Problem, ProblemStatus, Settings, SortBy } from '../types';
import { dayOffsetFromToday, dueUrgency, formatDueShort, ratingColor } from '../utils/format';

type QuickFilter = 'active' | 'all' | 'overdue' | 'soon' | 'doing' | 'solved';

const STATUSES: ProblemStatus[] = ['In Progress', 'Todo', 'Solved', 'Skipped'];

export function TrackerView({
  problems,
  settings,
  syncing,
  selectedKey,
  searchInputRef,
  onSelectProblem,
  onStatusChange,
  onStartTimer,
  onSortChange,
  onReplan,
  onOpenAdd,
  onOpenSettings,
  onSyncNow,
  onQuickSaveHandle,
  onToggleHideSolved,
}: {
  problems: Problem[];
  settings: Settings;
  syncing: boolean;
  selectedKey: string | null;
  searchInputRef: { current: HTMLInputElement | null };
  onSelectProblem: (p: Problem) => void;
  onStatusChange: (key: string, status: ProblemStatus) => void;
  onStartTimer: (key: string) => void;
  onSortChange: (sortBy: SortBy) => void;
  onReplan: (order: PlanOrder | '', reshuffle: boolean) => void;
  onOpenAdd: () => void;
  onOpenSettings: () => void;
  onSyncNow: () => void;
  onQuickSaveHandle: (handle: string) => Promise<void>;
  onToggleHideSolved: (hide: boolean) => void;
}) {
  const [search, setSearch] = useState('');
  const [filter, setFilter] = useState<QuickFilter>(settings.hideSolved ? 'active' : 'all');
  const [ratingBand, setRatingBand] = useState('all');
  const [sortBy, setSortBy] = useState<SortBy>('priority');
  const [planMenuOpen, setPlanMenuOpen] = useState(false);
  const [quickHandle, setQuickHandle] = useState('');
  const menuWrapRef = useRef<HTMLDivElement>(null);

  const counts = useMemo(() => {
    let active = 0, doing = 0, overdue = 0, soon = 0, solved = 0;
    for (const p of problems) {
      if (p.status === 'Solved') {
        solved++;
      } else if (p.status !== 'Skipped') {
        active++;
        if (p.status === 'In Progress') doing++;
        const u = dueUrgency(p.deadline, p.status);
        if (u === 'overdue') overdue++;
        else if (u === 'today' || u === 'soon') soon++;
      }
    }
    return { active, all: problems.length, doing, overdue, soon, solved };
  }, [problems]);

  const filtered = useMemo(() => {
    const q = search.trim().toLowerCase();
    return problems.filter((p) => {
      if (filter === 'active' && (p.status === 'Solved' || p.status === 'Skipped')) return false;
      if (filter === 'doing' && p.status !== 'In Progress') return false;
      if (filter === 'solved' && p.status !== 'Solved') return false;
      if (filter === 'overdue' && dueUrgency(p.deadline, p.status) !== 'overdue') return false;
      if (filter === 'soon') {
        const u = dueUrgency(p.deadline, p.status);
        if (u !== 'today' && u !== 'soon') return false;
      }

      if (ratingBand !== 'all') {
        const [minS, maxS] = ratingBand.split('-').map(Number);
        if (p.rating < minS || p.rating >= maxS) return false;
      }

      if (q) {
        const hay = `${p.name} ${p.contestName} ${p.key} ${p.index} ${p.tags.join(' ')} ${p.notes}`.toLowerCase();
        if (!hay.includes(q)) return false;
      }
      return true;
    });
  }, [problems, filter, ratingBand, search]);

  if (problems.length === 0 && !settings.handle) {
    return (
      <div class="view-scroll">
        <div class="empty-card">
          <div style={{ fontSize: '2rem' }}>🚀</div>
          <h2 style={{ margin: 0, fontSize: '1.4rem' }}>Welcome to Upsolve Tracker</h2>
          <p style={{ margin: 0, color: 'var(--ink-secondary)', maxWidth: '28rem' }}>
            Enter your Codeforces handle below to pull unsolved Div. 2 / Div. 1+2 / Educational C &amp; D problems and build your daily upsolve plan.
          </p>
          <form
            style={{ display: 'flex', gap: '0.55rem', width: '100%', maxWidth: '24rem', marginTop: '0.4rem' }}
            onSubmit={async (e) => {
              e.preventDefault();
              if (!quickHandle.trim()) return;
              await onQuickSaveHandle(quickHandle.trim());
              onSyncNow();
            }}
          >
            <input
              class="input"
              style={{ flex: 1 }}
              placeholder="Codeforces handle (e.g. tourist)"
              value={quickHandle}
              onInput={(e) => setQuickHandle((e.target as HTMLInputElement).value)}
            />
            <button class="btn primary" type="submit" disabled={!quickHandle.trim() || syncing}>
              {syncing ? 'Syncing…' : 'Sync Now'}
            </button>
          </form>
          <div style={{ display: 'flex', gap: '0.7rem', marginTop: '0.3rem' }}>
            <button class="btn ghost sm" onClick={onOpenSettings}>Configure filters in Settings</button>
            <button class="btn ghost sm" onClick={onOpenAdd}>+ Add problem manually</button>
          </div>
        </div>
      </div>
    );
  }

  const statusClass = (s: ProblemStatus) => {
    switch (s) {
      case 'In Progress': return 'status-doing';
      case 'Solved': return 'status-solved';
      case 'Skipped': return 'status-skipped';
      default: return 'status-todo';
    }
  };

  const dueTitle = (p: Problem) => {
    const diff = dayOffsetFromToday(p.deadline);
    if (diff === null || p.status === 'Solved' || p.status === 'Skipped') return p.deadline || '';
    if (diff < 0) return `${Math.abs(diff)}d overdue (${p.deadline})`;
    if (diff === 0) return `Due today (${p.deadline})`;
    return `In ${diff}d (${p.deadline})`;
  };

  return (
    <div class="view-fixed" onClick={() => planMenuOpen && setPlanMenuOpen(false)}>
      <div class="toolbar">
        <div class="toolbar-top">
          <div class="search-wrap">
            <span class="search-icon">⌕</span>
            <input
              ref={(el) => { searchInputRef.current = el; }}
              class="input"
              placeholder="Search problem, contest, tag, note…"
              value={search}
              onInput={(e) => setSearch((e.target as HTMLInputElement).value)}
            />
            <span class="kbd-hint">/</span>
          </div>

          <select
            class="select"
            value={ratingBand}
            onChange={(e) => setRatingBand((e.target as HTMLSelectElement).value)}
            title="Filter by rating band"
          >
            <option value="all">All ratings</option>
            <option value="0-1200">&lt; 1200 / Unrated</option>
            <option value="1200-1400">1200 – 1399</option>
            <option value="1400-1600">1400 – 1599</option>
            <option value="1600-1900">1600 – 1899</option>
            <option value="1900-2100">1900 – 2099</option>
            <option value="2100-2400">2100 – 2399</option>
            <option value="2400-99999">2400+</option>
          </select>

          <select
            class="select"
            value={sortBy}
            onChange={(e) => {
              const next = (e.target as HTMLSelectElement).value as SortBy;
              setSortBy(next);
              onSortChange(next);
            }}
            title="Sort rows"
          >
            <option value="priority">Sort: Priority (next up)</option>
            <option value="deadline">Sort: Do By date</option>
            <option value="rating_asc">Sort: Easy → Hard</option>
            <option value="rating_desc">Sort: Hard → Easy</option>
            <option value="newest">Sort: Newest contest</option>
          </select>

          <div class="dropdown-wrap" ref={menuWrapRef} onClick={(e) => e.stopPropagation()}>
            <button class="btn" onClick={() => setPlanMenuOpen((o) => !o)}>
              📅 Plan deadlines ▾
            </button>
            {planMenuOpen && (
              <div class="dropdown-menu">
                <button class="dropdown-item" onClick={() => { setPlanMenuOpen(false); onReplan('hard', false); }}>
                  <strong>Hard → Easy</strong>
                  <span class="dropdown-item-sub">Highest rating earliest, unrated last</span>
                </button>
                <button class="dropdown-item" onClick={() => { setPlanMenuOpen(false); onReplan('easy', false); }}>
                  <strong>Easy → Hard</strong>
                  <span class="dropdown-item-sub">Lowest rating earliest</span>
                </button>
                <button class="dropdown-item" onClick={() => { setPlanMenuOpen(false); onReplan('newest', false); }}>
                  <strong>Newest contest first</strong>
                  <span class="dropdown-item-sub">Recent rounds scheduled first</span>
                </button>
                <button class="dropdown-item" onClick={() => { setPlanMenuOpen(false); onReplan('random', true); }}>
                  <strong>Random shuffle</strong>
                  <span class="dropdown-item-sub">New deterministic shuffle seed</span>
                </button>
                <div class="dropdown-sep" />
                <button class="dropdown-item" onClick={() => { setPlanMenuOpen(false); onReplan('', false); }}>
                  <strong>Replan backlog now</strong>
                  <span class="dropdown-item-sub">Keep current order ({settings.planOrder})</span>
                </button>
              </div>
            )}
          </div>

          <button class="btn primary" onClick={onOpenAdd}>+ Add</button>
        </div>

        <div class="toolbar-filters">
          <div class="pill-group">
            {([
              ['active', 'Active', counts.active],
              ['all', 'All', counts.all],
              ['doing', 'In Progress', counts.doing],
              ['overdue', 'Overdue', counts.overdue],
              ['soon', 'Due ≤3d', counts.soon],
              ['solved', 'Solved', counts.solved],
            ] as [QuickFilter, string, number][]).map(([id, label, cnt]) => (
              <button
                key={id}
                class={`filter-pill ${filter === id ? 'active' : ''}`}
                onClick={() => {
                  setFilter(id);
                  if (id === 'active') onToggleHideSolved(true);
                  else if (id === 'all') onToggleHideSolved(false);
                }}
              >
                <span>{label}</span>
                <span class="filter-count">{cnt}</span>
              </button>
            ))}
          </div>

          <span style={{ marginLeft: 'auto', fontSize: '0.84rem', color: 'var(--ink-muted)' }} class="mono">
            Showing {filtered.length} of {problems.length}
          </span>
        </div>
      </div>

      <div class="table-wrap">
        <table class="table">
          <thead>
            <tr>
              <th>Problem</th>
              <th>Rating</th>
              <th>Contest</th>
              <th>Idx</th>
              <th>Do By</th>
              <th>Status</th>
              <th>Time</th>
              <th>Tags</th>
              <th style={{ textAlign: 'right' }}>Timer</th>
            </tr>
          </thead>
          <tbody>
            {filtered.length === 0 ? (
              <tr>
                <td colSpan={9} style={{ textAlign: 'center', padding: '2.5rem 1rem', color: 'var(--ink-muted)' }}>
                  No problems match these filters.
                </td>
              </tr>
            ) : (
              filtered.map((p) => {
                const rColor = ratingColor(p.rating, settings.theme);
                const urg = dueUrgency(p.deadline, p.status);
                const nameCls =
                  p.status === 'Solved' ? 'prob-name solved' : p.status === 'Skipped' ? 'prob-name skipped' : 'prob-name';
                return (
                  <tr
                    key={p.key}
                    class={selectedKey === p.key ? 'selected-row' : ''}
                    onClick={() => onSelectProblem(p)}
                  >
                    <td>
                      <div class="prob-cell">
                        <span class={nameCls} style={{ color: rColor }} title={p.name}>
                          {p.name}
                        </span>
                        {p.notes && (
                          <span title="Has notes" style={{ fontSize: '0.8rem', color: 'var(--ink-muted)', flexShrink: 0 }}>
                            📝
                          </span>
                        )}
                        <button
                          class="ext-btn"
                          title="Open on Codeforces"
                          onClick={(e) => {
                            e.stopPropagation();
                            void api.openExternalURL(p.problemUrl);
                          }}
                        >
                          ↗
                        </button>
                      </div>
                    </td>
                    <td>
                      <span class="rating-pill" style={{ color: rColor }}>
                        {p.rating > 0 ? p.rating : '—'}
                      </span>
                    </td>
                    <td>
                      <div class="contest-cell" title={p.contestName}>{p.contestName}</div>
                    </td>
                    <td class="mono" style={{ color: 'var(--ink-secondary)', fontSize: '0.86rem' }}>
                      {p.index}
                    </td>
                    <td>
                      <span class={`due-pill ${urg}`} title={dueTitle(p)}>{formatDueShort(p.deadline)}</span>
                    </td>
                    <td onClick={(e) => e.stopPropagation()}>
                      <select
                        class={`status-select ${statusClass(p.status)}`}
                        value={p.status}
                        onChange={(e) => onStatusChange(p.key, (e.target as HTMLSelectElement).value as ProblemStatus)}
                      >
                        {STATUSES.map((s) => (
                          <option key={s} value={s}>{s}</option>
                        ))}
                      </select>
                    </td>
                    <td class="mono" style={{ color: p.timeMinutes > 0 ? 'var(--ink)' : 'var(--ink-muted)', fontSize: '0.86rem' }}>
                      {p.timeMinutes > 0 ? `${p.timeMinutes}m` : '—'}
                    </td>
                    <td>
                      {p.tags.slice(0, 2).map((t) => (
                        <span key={t} class="tag-chip">{t}</span>
                      ))}
                      {p.tags.length > 2 && (
                        <span style={{ fontSize: '0.76rem', color: 'var(--ink-muted)' }}>+{p.tags.length - 2}</span>
                      )}
                    </td>
                    <td style={{ textAlign: 'right' }} onClick={(e) => e.stopPropagation()}>
                      <button
                        class="btn ghost sm"
                        title="Start timer for this problem"
                        onClick={() => onStartTimer(p.key)}
                      >
                        ⏱
                      </button>
                    </td>
                  </tr>
                );
              })
            )}
          </tbody>
        </table>
      </div>
    </div>
  );
}
