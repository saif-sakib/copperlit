import { useEffect, useMemo, useRef, useState } from 'preact/hooks';
import { useWindowProtection } from '../hooks/useWindowProtection';
import { api } from '../api';
import type { PlanOrder, Problem, ProblemStatus, Settings, SortBy } from '../types';
import { dayOffsetFromToday, dueUrgency, formatDueShort, formatDuration, ratingColor } from '../utils/format';

type QuickFilter = 'active' | 'all' | 'overdue' | 'today' | 'soon' | 'doing' | 'solved';

export interface TrackerFilters {
  search: string;
  filter: QuickFilter;
  ratingBand: string;
  sortBy: SortBy;
  page: number;
}

const PAGE_SIZE = 50;

function compareText(a: string, b: string): number {
  return a < b ? -1 : a > b ? 1 : 0;
}

function compareProblems(a: Problem, b: Problem, sortBy: SortBy): number {
  const byDueDate = compareText(a.deadline || '9999-99-99', b.deadline || '9999-99-99');
  const byRating = (a.rating > 0 ? a.rating : 99999) - (b.rating > 0 ? b.rating : 99999);
  switch (sortBy) {
    case 'deadline': return byDueDate || byRating || compareText(a.key, b.key);
    case 'rating_asc': return byRating || byDueDate;
    case 'rating_desc': return b.rating - a.rating || byDueDate;
    case 'newest': return compareText(b.contestDate, a.contestDate) || b.contestId - a.contestId || compareText(a.index, b.index);
    default: return 0;
  }
}

const STATUSES: ProblemStatus[] = ['In Progress', 'Todo', 'Solved', 'Skipped'];

export function TrackerView({
  problems,
  settings,
  syncing,
  selectedKey,
  filters,
  onFiltersChange,
  today,
  onSearchInput,
  onSelectProblem,
  onStatusChange,
  onStartTimer,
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
  filters: TrackerFilters;
  onFiltersChange: (filters: TrackerFilters) => void;
  today: string;
  onSearchInput: (input: HTMLInputElement | null) => void;
  onSelectProblem: (p: Problem) => void;
  onStatusChange: (key: string, status: ProblemStatus) => void;
  onStartTimer: (key: string) => void;
  onReplan: (order: PlanOrder | '', reshuffle: boolean) => void;
  onOpenAdd: () => void;
  onOpenSettings: () => void;
  onSyncNow: () => void;
  onQuickSaveHandle: (handle: string) => Promise<void>;
  onToggleHideSolved: (hide: boolean) => void;
}) {
  const { search, filter, ratingBand, sortBy } = filters;
  const tableWrap = useRef<HTMLDivElement>(null);
  const changeFilters = (next: Partial<TrackerFilters>) => {
    onFiltersChange({ ...filters, page: 0, ...next });
    tableWrap.current?.scrollTo(0, 0);
  };
  const [planMenuOpen, setPlanMenuOpen] = useState(false);
  const [quickHandle, setQuickHandle] = useState('');
  useWindowProtection(!settings.handle && quickHandle.trim() !== '');

  useEffect(() => {
    if (!planMenuOpen) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.stopPropagation();
        setPlanMenuOpen(false);
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [planMenuOpen]);

  const counts = useMemo(() => {
    let active = 0, doing = 0, overdue = 0, dueToday = 0, soon = 0, solved = 0;
    for (const p of problems) {
      if (p.status === 'Solved') {
        solved++;
      } else if (p.status !== 'Skipped') {
        active++;
        if (p.status === 'In Progress') doing++;
        const u = dueUrgency(p.deadline, p.status, today);
        if (u === 'overdue') overdue++;
        else if (u === 'today' || u === 'soon') soon++;
        if (u === 'today') dueToday++;
      }
    }
    return { active, all: problems.length, doing, overdue, dueToday, soon, solved };
  }, [problems, today]);

  const query = search.trim().toLowerCase();
  const hasQuery = Boolean(query);
  const indexedText = useMemo(() => {
    if (!hasQuery) return null;
    const index = new Map<string, string>();
    for (const p of problems) {
      index.set(p.key, `${p.name} ${p.contestName} ${p.key} ${p.index} ${p.tags.join(' ')} ${p.notes}`.toLowerCase());
    }
    return index;
  }, [problems, hasQuery]);
  const sorted = useMemo(() => sortBy === 'priority' ? problems :
    [...problems].sort((a, b) => compareProblems(a, b, sortBy)), [problems, sortBy]);
  const filtered = useMemo(() => {
    const [minRating, maxRating] = ratingBand === 'all' ? [0, Infinity] : ratingBand.split('-').map(Number);
    return sorted.filter((p) => {
      if (filter === 'active' && (p.status === 'Solved' || p.status === 'Skipped')) return false;
      if (filter === 'doing' && p.status !== 'In Progress') return false;
      if (filter === 'solved' && p.status !== 'Solved') return false;
      if (filter === 'overdue' || filter === 'today' || filter === 'soon') {
        const urgency = dueUrgency(p.deadline, p.status, today);
        if (urgency !== filter && !(filter === 'soon' && urgency === 'today')) return false;
      }
      if (ratingBand !== 'all' && (p.rating < minRating || p.rating >= maxRating)) return false;
      return !query || indexedText?.get(p.key)?.includes(query);
    });
  }, [sorted, filter, ratingBand, query, indexedText, today]);

  const pageCount = Math.max(1, Math.ceil(filtered.length / PAGE_SIZE));
  const page = Math.min(filters.page, pageCount - 1);
  const start = page * PAGE_SIZE;
  const end = Math.min(start + PAGE_SIZE, filtered.length);
  const visible = filtered.slice(start, end);

  if (problems.length === 0 && !settings.handle) {
    return (
      <div class="view-scroll">
        <div class="empty-card">
          <div style={{ fontSize: '2rem' }}>🚀</div>
          <h2 style={{ margin: 0, fontSize: '1.4rem' }}>Welcome to Copperlit</h2>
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
    const diff = dayOffsetFromToday(p.deadline, today);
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
              ref={onSearchInput}
              class="input"
              placeholder="Search problem, contest, tag, note…"
              value={search}
              onInput={(e) => changeFilters({ search: (e.target as HTMLInputElement).value })}
            />
            {search ? (
              <button
                type="button"
                class="search-clear"
                aria-label="Clear search"
                title="Clear search"
                onClick={() => changeFilters({ search: '' })}
              >
                ✕
              </button>
            ) : (
              <span class="kbd-hint">/</span>
            )}
          </div>

          <select
            class="select"
            value={ratingBand}
            onChange={(e) => changeFilters({ ratingBand: (e.target as HTMLSelectElement).value })}
            title="Filter by rating band"
          >
            <option value="all">All ratings</option>
            <option value="0-1200">&lt; 1200 / Unrated</option>
            <option value="1200-1400">1200 – 1399</option>
            <option value="1400-1600">1400 – 1599</option>
            <option value="1600-1900">1600 – 1899</option>
            <option value="1900-2100">1900 – 2099</option>
            <option value="2100-2400">2100 – 2399</option>
            <option value="2400-3000">2400 – 2999</option>
            <option value="3000-99999">3000+</option>
          </select>

          <select
            class="select"
            value={sortBy}
            onChange={(e) => changeFilters({ sortBy: (e.target as HTMLSelectElement).value as SortBy })}
            title="Sort rows"
          >
            <option value="priority">Sort: Priority (next up)</option>
            <option value="deadline">Sort: Do By date</option>
            <option value="rating_asc">Sort: Easy → Hard</option>
            <option value="rating_desc">Sort: Hard → Easy</option>
            <option value="newest">Sort: Newest contest</option>
          </select>

          <div class="dropdown-wrap" onClick={(e) => e.stopPropagation()}>
            <button class="btn" onClick={() => setPlanMenuOpen((o) => !o)}>
              📅 Plan deadlines ▾
            </button>
            {planMenuOpen && (
              <div class="dropdown-menu">
                <button class={`dropdown-item ${settings.planOrder === 'hard' ? 'active' : ''}`} onClick={() => { setPlanMenuOpen(false); onReplan('hard', false); }}>
                  <strong>{settings.planOrder === 'hard' ? '✓ ' : ''}Hard → Easy</strong>
                  <span class="dropdown-item-sub">Highest rating earliest, unrated last</span>
                </button>
                <button class={`dropdown-item ${settings.planOrder === 'easy' ? 'active' : ''}`} onClick={() => { setPlanMenuOpen(false); onReplan('easy', false); }}>
                  <strong>{settings.planOrder === 'easy' ? '✓ ' : ''}Easy → Hard</strong>
                  <span class="dropdown-item-sub">Lowest rating earliest</span>
                </button>
                <button class={`dropdown-item ${settings.planOrder === 'newest' ? 'active' : ''}`} onClick={() => { setPlanMenuOpen(false); onReplan('newest', false); }}>
                  <strong>{settings.planOrder === 'newest' ? '✓ ' : ''}Newest contest first</strong>
                  <span class="dropdown-item-sub">Recent rounds scheduled first</span>
                </button>
                <button class={`dropdown-item ${settings.planOrder === 'random' ? 'active' : ''}`} onClick={() => { setPlanMenuOpen(false); onReplan('random', true); }}>
                  <strong>{settings.planOrder === 'random' ? '✓ ' : ''}Random shuffle</strong>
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
              ['today', 'Due Today', counts.dueToday],
              ['soon', 'Due ≤3d', counts.soon],
              ['solved', 'Solved', counts.solved],
            ] as [QuickFilter, string, number][]).map(([id, label, cnt]) => (
              <button
                key={id}
                class={`filter-pill ${filter === id ? 'active' : ''} ${id === 'overdue' && cnt > 0 ? 'overdue-alert' : ''}`}
                onClick={() => {
                  changeFilters({ filter: id });
                  if (id === 'active') onToggleHideSolved(true);
                  else if (id === 'all') onToggleHideSolved(false);
                }}
              >
                <span>{label}</span>
                <span class="filter-count">{cnt}</span>
              </button>
            ))}
          </div>

          <span class="tracker-count mono" aria-live="polite">
            {filtered.length ? `${start + 1}–${end} of ${filtered.length}` : '0 matches'}
          </span>
        </div>
      </div>

      <div class="table-wrap" ref={tableWrap}>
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
                  <div>No problems match these filters.</div>
                  {(search || filter !== 'all' || ratingBand !== 'all') && (
                    <button
                      type="button"
                      class="btn sm"
                      style={{ marginTop: '0.65rem' }}
                      onClick={() => {
                        changeFilters({ search: '', filter: 'all', ratingBand: 'all' });
                        onToggleHideSolved(false);
                      }}
                    >
                      Reset filters
                    </button>
                  )}
                </td>
              </tr>
            ) : (
              visible.map((p) => {
                const rColor = ratingColor(p.rating, settings.theme);
                const urg = dueUrgency(p.deadline, p.status, today);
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
                        <button class={`${nameCls} prob-details`} style={{ color: rColor }} title={p.name} type="button"
                          onClick={(event) => { event.stopPropagation(); onSelectProblem(p); }}>
                          {p.name}
                        </button>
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
                        aria-label={`Status of ${p.name}`}
                        value={p.status}
                        onChange={(e) => onStatusChange(p.key, (e.target as HTMLSelectElement).value as ProblemStatus)}
                      >
                        {STATUSES.map((s) => (
                          <option key={s} value={s}>{s}</option>
                        ))}
                      </select>
                    </td>
                    <td class="mono" style={{ color: p.timeMinutes > 0 ? 'var(--ink)' : 'var(--ink-muted)', fontSize: '0.86rem' }}>
                      {p.timeMinutes > 0 ? formatDuration(p.timeMinutes) : '—'}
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
                        title="Open in timer"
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
      {pageCount > 1 && (
        <nav class="tracker-pages" aria-label="Problem pages">
          <button class="btn sm" disabled={page === 0} onClick={() => changeFilters({ page: page - 1 })}>Previous</button>
          <span class="mono">Page {page + 1} of {pageCount}</span>
          <button class="btn sm" disabled={page + 1 === pageCount} onClick={() => changeFilters({ page: page + 1 })}>Next</button>
        </nav>
      )}
    </div>
  );
}
