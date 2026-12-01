import { useState } from 'preact/hooks';
import { api } from '../api';
import { useTimerClock, type TimerReading } from '../hooks/useTimerClock';
import type { DashboardStats, DaySolveStat, Problem, Settings, StudyTopic } from '../types';
import {
  dueUrgency,
  formatDueShort,
  formatDuration,
  formatHoursShort,
  formatRelativeTime,
  ratingColor,
} from '../utils/format';
import type { TrackerFilters } from './TrackerView';

export function DashboardView({
  stats,
  settings,
  studyTopics,
  timer,
  lastSyncAt,
  lastSyncSummary,
  onStartTimer,
  onStartTopicTimer,
  onOpenLogStudy,
  onDeleteSession,
  onOpenProblem,
  onFilterTracker,
}: {
  stats: DashboardStats;
  settings: Settings;
  studyTopics: StudyTopic[];
  timer: TimerReading;
  lastSyncAt: string;
  lastSyncSummary: string;
  onStartTimer: (key: string) => void;
  onStartTopicTimer: (topicId: string) => void;
  onOpenLogStudy: () => void;
  onDeleteSession: (id: number) => void;
  onOpenProblem: (p: Problem) => void;
  onFilterTracker: (patch: Partial<TrackerFilters>) => void;
}) {
  const [chartMode, setChartMode] = useState<'hours' | 'solves'>('hours');
  const [breakdownTab, setBreakdownTab] = useState<'today' | 'week'>('today');
  const [heatmapMode, setHeatmapMode] = useState<'hours' | 'solves'>('hours');
  const [hoverDayIdx, setHoverDayIdx] = useState<number | null>(null);
  const [hoverHeatDay, setHoverHeatDay] = useState<DaySolveStat | null>(null);
  const [confirmDeleteId, setConfirmDeleteId] = useState<number | null>(null);

  const studyGoalMin = Math.max(15, stats.goalStudyMin || settings.goalStudyMin || 120);
  const studyDayPct = Math.min(100, Math.round((stats.studiedTodayMin / studyGoalMin) * 100));
  const cfDayPct = Math.min(100, Math.round((stats.solvedToday / Math.max(1, stats.goalDay)) * 100));

  const maxBandTotal = Math.max(
    1,
    ...stats.ratingBands.map((b) => b.pending + b.solved),
  );
  const maxDayCount = Math.max(
    stats.goalDay || 2,
    ...stats.last14Days.map((d) => d.count),
  );
  const maxStudyMin = Math.max(
    studyGoalMin,
    60,
    ...stats.last14Days.map((d) => d.studyMinutes || 0),
  );

  // 12 weeks x 7 days columns for compact activity heatmap
  const heatmapWeeks: DaySolveStat[][] = [];
  for (let w = 0; w < 12; w++) {
    heatmapWeeks.push(stats.last84Days.slice(w * 7, w * 7 + 7));
  }

  const activeBreakdown = breakdownTab === 'today' ? (stats.todayBreakdown || []) : (stats.weekBreakdown || []);
  const topicIds = new Set(studyTopics.map((t) => t.id));
  const hoveredDay = hoverDayIdx !== null ? stats.last14Days[hoverDayIdx] : null;
  const recentSessions = stats.recentSessions || [];

  return (
    <div class="view-scroll">
      <div class="page-header">
        <div>
          <h1 class="page-title">Study &amp; Upsolve Dashboard</h1>
          <div class="page-sub">
            {lastSyncAt
              ? `Last sync ${formatRelativeTime(lastSyncAt)} — ${lastSyncSummary || 'Up to date'}`
              : 'Not synced yet — track any study topic or connect your Codeforces handle'}
          </div>
        </div>
        <button class="btn primary" onClick={onOpenLogStudy}>
          + Log Study
        </button>
      </div>

      {/* Top KPI Row */}
      <div class="kpi-grid">
        <div class="kpi-card kpi-study">
          <div class="kpi-label" style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
            <span>Studied Today</span>
            {timer.snapshot.running && <LiveMinutes timer={timer} />}
          </div>
          <div class="kpi-val" style={{ color: stats.studiedTodayMin > 0 ? '#38bdf8' : 'var(--ink)' }}>
            {formatDuration(stats.studiedTodayMin)}
          </div>
          <div class="progress-track">
            <div class="progress-fill" style={{ width: `${studyDayPct}%`, background: '#38bdf8' }} />
          </div>
          <div class="kpi-foot">
            Goal {formatDuration(studyGoalMin)}/d · Week {formatDuration(stats.studiedWeekMin)}
          </div>
        </div>

        <div class="kpi-card kpi-streak">
          <div class="kpi-label">Study Streak</div>
          <div class="kpi-val" style={{ color: stats.studyStreak > 0 ? '#f59e0b' : 'var(--ink)' }}>
            🔥 {stats.studyStreak}d
          </div>
          <div class="kpi-foot">
            Best {stats.bestStudyStreak}d · CF solves {stats.currentStreak}d (best {stats.bestStreak}d)
          </div>
        </div>

        <div class="kpi-card kpi-solves">
          <div class="kpi-label">CF Solved Today</div>
          <div class="kpi-val">
            {stats.solvedToday}{' '}
            <span style={{ fontSize: '1rem', color: 'var(--ink-muted)' }}>/ {stats.goalDay}</span>
          </div>
          <div class="progress-track">
            <div class="progress-fill done" style={{ width: `${cfDayPct}%` }} />
          </div>
          <div class="kpi-foot">
            Week {stats.solvedThisWeek}/{stats.goalWeek} · Clears{' '}
            {stats.backlogClearsOn ? formatDueShort(stats.backlogClearsOn) : 'All Clear 🎉'}
          </div>
        </div>

        <div class="kpi-card kpi-total">
          <div class="kpi-label">Total Time Invested</div>
          <div class="kpi-val">{stats.hoursInvested} h</div>
          <div class="kpi-foot">
            14d avg {formatDuration(stats.avgDailyStudyMin)}/d · {stats.solvedAllTime} CF solved ({(stats.solveRate * 100).toFixed(0)}%)
          </div>
        </div>
      </div>

      {/* Hero Charts Row: 14-Day Hours/Solves + Subject Breakdown & Heatmap */}
      <div class="dash-grid-2">
        <div class="card">
          <h3 class="card-title">
            <span>14-Day Daily Activity</span>
            <div class="seg-mini">
              <button
                type="button"
                class={chartMode === 'hours' ? 'active' : ''}
                onClick={() => setChartMode('hours')}
              >
                Study Hours
              </button>
              <button
                type="button"
                class={chartMode === 'solves' ? 'active' : ''}
                onClick={() => setChartMode('solves')}
              >
                CF Solved
              </button>
            </div>
          </h3>

          <div class="chart-readout">
            {hoveredDay ? (
              <span>
                <strong>{hoveredDay.label}</strong>: {formatDuration(hoveredDay.studyMinutes)} total
                {' '}(<span style={{ color: '#f59e0b' }}>CF {formatDuration(hoveredDay.cfMinutes)}</span> ·{' '}
                <span style={{ color: '#38bdf8' }}>Other {formatDuration(hoveredDay.customMinutes)}</span>) ·{' '}
                {hoveredDay.count} solved
              </span>
            ) : chartMode === 'hours' ? (
              <span>
                <span style={{ color: '#f59e0b' }}>■</span> CF &nbsp;
                <span style={{ color: '#38bdf8' }}>■</span> Other Study · Goal {formatHoursShort(studyGoalMin)}/day
              </span>
            ) : (
              <span>
                <span style={{ color: '#22c55e' }}>■</span> Goal met ({stats.goalDay}+ solved) &nbsp;
                <span style={{ color: 'var(--accent)' }}>■</span> Below goal
              </span>
            )}
          </div>

          <svg
            viewBox="0 0 420 158"
            style={{ width: '100%', height: '11.6rem', overflow: 'visible' }}
            onMouseLeave={() => setHoverDayIdx(null)}
          >
            {(() => {
              const goalVal = chartMode === 'hours' ? Math.min(studyGoalMin, maxStudyMin) : Math.min(stats.goalDay, maxDayCount);
              const goalMax = chartMode === 'hours' ? maxStudyMin : maxDayCount;
              const goalY = 122 - (goalVal / Math.max(1, goalMax)) * 102;
              return (
                <g>
                  <line
                    x1="0"
                    y1={goalY}
                    x2="420"
                    y2={goalY}
                    stroke="var(--ink-muted)"
                    stroke-dasharray="4 4"
                    stroke-width="1"
                    opacity="0.55"
                  />
                  <text
                    x="418"
                    y={Math.max(10, goalY - 3)}
                    text-anchor="end"
                    font-size="8.5"
                    fill="var(--ink-muted)"
                  >
                    Goal
                  </text>
                </g>
              );
            })()}
            {stats.last14Days.map((d, i) => {
              const x = i * 30 + 5;
              const isHover = hoverDayIdx === i;

              if (chartMode === 'hours') {
                const totalMin = d.studyMinutes || 0;
                const cfMin = d.cfMinutes || 0;
                const customMin = d.customMinutes || 0;
                const totalH = totalMin > 0 ? Math.max(6, (totalMin / maxStudyMin) * 102) : 2;
                const cfH = totalMin > 0 ? (cfMin / totalMin) * totalH : 0;
                const customH = totalMin > 0 ? totalH - cfH : 0;
                const topY = 122 - totalH;
                const cfY = 122 - cfH;
                return (
                  <g key={d.date} onMouseEnter={() => setHoverDayIdx(i)} style={{ cursor: 'default' }}>
                    <title>{`${d.label}: ${formatDuration(totalMin)} (CF ${formatDuration(cfMin)}, Other ${formatDuration(customMin)}), ${d.count} solved`}</title>
                    <rect x={x - 3} y="10" width="26" height="122" rx="5" fill={isHover ? 'var(--accent-soft)' : 'transparent'} />
                    {totalMin === 0 ? (
                      <rect x={x} y={120} width="20" height="2" rx="1" fill="var(--surface-2)" />
                    ) : (
                      <>
                        {customH > 0 && (
                          <rect
                            x={x}
                            y={topY}
                            width="20"
                            height={customH}
                            rx={cfH > 0 ? '2' : '4'}
                            fill="#38bdf8"
                            opacity={isHover ? 1 : 0.9}
                          />
                        )}
                        {cfH > 0 && (
                          <rect
                            x={x}
                            y={cfY}
                            width="20"
                            height={cfH}
                            rx={customH > 0 ? '2' : '4'}
                            fill="#f59e0b"
                            opacity={isHover ? 1 : 0.9}
                          />
                        )}
                        <text
                          x={x + 10}
                          y={topY - 4}
                          text-anchor="middle"
                          font-size="9.5"
                          font-weight="700"
                          fill={totalMin >= studyGoalMin ? '#22c55e' : 'var(--ink-secondary)'}
                        >
                          {formatHoursShort(totalMin)}
                        </text>
                      </>
                    )}
                    {(i % 2 === 0 || i === 13) && (
                      <text
                        x={x + 10}
                        y="142"
                        text-anchor="middle"
                        font-size="9"
                        fill={isHover ? 'var(--ink)' : 'var(--ink-muted)'}
                      >
                        {i === 13 ? 'Today' : d.label.slice(0, 2)}
                      </text>
                    )}
                  </g>
                );
              }

              const h = Math.max(d.count > 0 ? 6 : 2, (d.count / maxDayCount) * 102);
              const y = 122 - h;
              const metGoal = d.count >= stats.goalDay;
              return (
                <g key={d.date} onMouseEnter={() => setHoverDayIdx(i)} style={{ cursor: 'default' }}>
                  <title>{`${d.label}: ${d.count} solved`}</title>
                  <rect x={x - 3} y="10" width="26" height="122" rx="5" fill={isHover ? 'var(--accent-soft)' : 'transparent'} />
                  <rect
                    x={x}
                    y={y}
                    width="20"
                    height={h}
                    rx="4"
                    fill={d.count === 0 ? 'var(--surface-2)' : metGoal ? '#22c55e' : 'var(--accent)'}
                    opacity={isHover ? 1 : 0.9}
                  />
                  {d.count > 0 && (
                    <text
                      x={x + 10}
                      y={y - 4}
                      text-anchor="middle"
                      font-size="10"
                      fill="var(--ink-secondary)"
                    >
                      {d.count}
                    </text>
                  )}
                  {(i % 2 === 0 || i === 13) && (
                    <text
                      x={x + 10}
                      y="142"
                      text-anchor="middle"
                      font-size="9"
                      fill={isHover ? 'var(--ink)' : 'var(--ink-muted)'}
                    >
                      {i === 13 ? 'Today' : d.label.slice(0, 2)}
                    </text>
                  )}
                </g>
              );
            })}
          </svg>
        </div>

        {/* Breakdown + 12-week heatmap */}
        <div class="card" style={{ display: 'flex', flexDirection: 'column', justifyContent: 'space-between', gap: '0.85rem' }}>
          <div>
            <h3 class="card-title">
              <span>Where Time Went</span>
              <div class="seg-mini">
                <button
                  type="button"
                  class={breakdownTab === 'today' ? 'active' : ''}
                  onClick={() => setBreakdownTab('today')}
                >
                  Today ({formatDuration(stats.studiedTodayMin)})
                </button>
                <button
                  type="button"
                  class={breakdownTab === 'week' ? 'active' : ''}
                  onClick={() => setBreakdownTab('week')}
                >
                  Week ({formatDuration(stats.studiedWeekMin)})
                </button>
              </div>
            </h3>

            {activeBreakdown.length === 0 ? (
              <div class="breakdown-empty">
                <span>
                  No study sessions logged {breakdownTab === 'today' ? 'today' : 'this week'} yet.
                </span>
                <button class="btn sm" onClick={onOpenLogStudy}>
                  + Log Study
                </button>
              </div>
            ) : (
              <div class="breakdown-list">
                {activeBreakdown.slice(0, 6).map((item) => {
                  const canStartTopic = item.kind === 'topic' && topicIds.has(item.key);
                  return (
                    <div key={item.key} class="breakdown-row">
                      <div class="breakdown-top">
                        <span class="breakdown-name">
                          <span class="topic-dot" style={{ background: item.color || '#38bdf8' }} />
                          <span>{item.label}</span>
                          {item.kind === 'topic' && item.category && item.category !== item.label && (
                            <span class="tag-chip">{item.category}</span>
                          )}
                        </span>
                        <span style={{ display: 'inline-flex', alignItems: 'center', gap: '0.4rem' }}>
                          <span class="mono" style={{ fontSize: '0.82rem', fontWeight: 700 }}>
                            {formatDuration(item.minutes)}
                          </span>
                          <span style={{ fontSize: '0.75rem', color: 'var(--ink-muted)' }}>
                            {item.percent.toFixed(0)}%
                          </span>
                          {canStartTopic && (
                            <button
                              class="btn ghost sm"
                              style={{ padding: '0.1rem 0.35rem' }}
                              title={`Start timer on ${item.label}`}
                              onClick={() => onStartTopicTimer(item.key)}
                            >
                              ▶
                            </button>
                          )}
                        </span>
                      </div>
                      <div class="progress-track" style={{ height: '0.38rem' }}>
                        <div
                          class="progress-fill"
                          style={{
                            width: `${Math.min(100, Math.max(3, item.percent))}%`,
                            background: item.color || '#38bdf8',
                          }}
                        />
                      </div>
                    </div>
                  );
                })}
              </div>
            )}
          </div>

          <div style={{ borderTop: '1px solid var(--border-subtle)', paddingTop: '0.7rem' }}>
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '0.45rem', gap: '0.5rem', flexWrap: 'wrap' }}>
              <span style={{ fontSize: '0.78rem', color: 'var(--ink-secondary)' }}>
                {hoverHeatDay ? (
                  <>
                    <strong>{hoverHeatDay.label}</strong>:{' '}
                    {formatDuration(hoverHeatDay.studyMinutes)} studied · {hoverHeatDay.count} solved
                  </>
                ) : (
                  '12-week study & solve heatmap'
                )}
              </span>
              <div class="seg-mini">
                <button
                  type="button"
                  class={heatmapMode === 'hours' ? 'active' : ''}
                  onClick={() => setHeatmapMode('hours')}
                >
                  Hours
                </button>
                <button
                  type="button"
                  class={heatmapMode === 'solves' ? 'active' : ''}
                  onClick={() => setHeatmapMode('solves')}
                >
                  Solves
                </button>
              </div>
            </div>
            <div class="heatmap-grid" onMouseLeave={() => setHoverHeatDay(null)}>
              {heatmapWeeks.map((week, wi) => (
                <div key={wi} class="heatmap-col">
                  {week.map((day) => {
                    let bg = 'var(--surface-2)';
                    if (heatmapMode === 'hours') {
                      const mins = day.studyMinutes || 0;
                      const ratio = mins / studyGoalMin;
                      if (mins > 0) {
                        if (ratio >= 1.0) bg = '#38bdf8';
                        else if (ratio >= 0.65) bg = 'rgba(56, 189, 248, 0.72)';
                        else if (ratio >= 0.3) bg = 'rgba(56, 189, 248, 0.48)';
                        else bg = 'rgba(56, 189, 248, 0.25)';
                      }
                    } else if (day.count > 0) {
                      bg =
                        day.count === 1
                          ? 'rgba(34, 197, 94, 0.42)'
                          : day.count === 2
                            ? 'rgba(34, 197, 94, 0.72)'
                            : '#22c55e';
                    }
                    return (
                      <div
                        key={day.date}
                        class="heatmap-cell"
                        style={{ background: bg }}
                        title={`${day.date}: ${formatDuration(day.studyMinutes)} studied · ${day.count} solved`}
                        onMouseEnter={() => setHoverHeatDay(day)}
                      />
                    );
                  })}
                </div>
              ))}
            </div>
          </div>
        </div>
      </div>

      {/* Action Row: Recent Study Log + Solve These Next */}
      <div class="dash-grid-2">
        <div class="card">
          <h3 class="card-title">
            <span>Recent Study Log</span>
            {recentSessions.length > 0 && (
              <span style={{ fontSize: '0.78rem', fontWeight: 500, textTransform: 'none' }}>
                {recentSessions.length} latest
              </span>
            )}
          </h3>
          {recentSessions.length === 0 ? (
            <div class="breakdown-empty" style={{ padding: '1.8rem 0.85rem' }}>
              <span>Save a Timer session or click + Log Study to record your daily study hours.</span>
            </div>
          ) : (
            <div class="session-list">
              {recentSessions.map((s) => (
                <div key={s.id} class="session-row">
                  <span class="topic-dot" style={{ background: s.color || '#38bdf8' }} />
                  <div class="session-main">
                    <div class="session-title">
                      <span>{s.title}</span>
                      <span class="tag-chip">{s.category}</span>
                    </div>
                    <div class="session-sub">
                      {formatDueShort(s.studyDate)}
                      {s.notes ? ` · ${s.notes}` : ''}
                    </div>
                  </div>
                  <span class="mono session-mins">{formatDuration(s.minutes)}</span>
                  {confirmDeleteId === s.id ? (
                    <div style={{ display: 'flex', gap: '0.25rem', flexShrink: 0 }}>
                      <button
                        type="button"
                        class="btn danger sm"
                        style={{ padding: '0.15rem 0.45rem' }}
                        onClick={() => {
                          setConfirmDeleteId(null);
                          onDeleteSession(s.id);
                        }}
                      >
                        Delete?
                      </button>
                      <button
                        type="button"
                        class="btn ghost sm"
                        style={{ padding: '0.15rem 0.4rem' }}
                        onClick={() => setConfirmDeleteId(null)}
                      >
                        Cancel
                      </button>
                    </div>
                  ) : (
                    <button
                      type="button"
                      class="btn ghost sm"
                      title="Delete session entry"
                      style={{ padding: '0.15rem 0.4rem', color: 'var(--ink-muted)' }}
                      onClick={() => setConfirmDeleteId(s.id)}
                    >
                      ×
                    </button>
                  )}
                </div>
              ))}
            </div>
          )}
        </div>

        <div class="card">
          <h3 class="card-title">
            <span>Solve These Next</span>
            <span style={{ fontSize: '0.8rem', fontWeight: 500, textTransform: 'none' }}>Priority queue</span>
          </h3>
          {stats.solveNext.length === 0 ? (
            <div style={{ padding: '1.8rem 0.85rem', textAlign: 'center', color: 'var(--ink-muted)' }}>
              Nothing pending 🎉
            </div>
          ) : (
            <div class="next-list">
              {stats.solveNext.map((p) => {
                const rColor = ratingColor(p.rating, settings.theme);
                const urg = dueUrgency(p.deadline, p.status);
                return (
                  <div key={p.key} class="next-item">
                    <span class="rating-pill" style={{ color: rColor, minWidth: '2.9rem' }}>
                      {p.rating > 0 ? p.rating : '—'}
                    </span>
                    <div class="next-item-main">
                      <button
                        type="button"
                        class="next-item-name-btn"
                        style={{ color: rColor }}
                        title={`Inspect ${p.name}`}
                        onClick={() => onOpenProblem(p)}
                      >
                        {p.name}
                      </button>
                      <div class="next-item-sub">
                        {p.status} · <span class={`due-pill ${urg}`} style={{ padding: '0 0.3rem' }}>{formatDueShort(p.deadline)}</span>
                      </div>
                    </div>
                    <button class="btn ghost sm" title="Open on Codeforces" onClick={() => api.openExternalURL(p.problemUrl)}>
                      ↗
                    </button>
                    <button class="btn primary sm" onClick={() => onStartTimer(p.key)}>
                      ▶ Time
                    </button>
                  </div>
                );
              })}
            </div>
          )}
        </div>
      </div>

      {/* Bottom CF Analytics Row: Rating Bands + Where You Stand */}
      <div class="dash-grid-2">
        <div class="card">
          <h3 class="card-title">
            <span>Pending vs Solved by Rating</span>
            <span style={{ fontSize: '0.8rem', fontWeight: 500, textTransform: 'none' }}>
              <span style={{ color: '#22c55e' }}>■</span> Solved &nbsp;
              <span style={{ color: '#f59e0b' }}>■</span> Pending
            </span>
          </h3>
          <div style={{ display: 'flex', flexDirection: 'column', gap: '0.35rem' }}>
            {stats.ratingBands.map((b) => {
              const solvedW = (b.solved / maxBandTotal) * 100;
              const pendW = (b.pending / maxBandTotal) * 100;
              return (
                <button
                  key={b.label}
                  type="button"
                  class="rating-band-row"
                  title={`Filter Tracker by ${b.label}`}
                  onClick={() => onFilterTracker({ filter: 'all', ratingBand: `${b.min}-${b.max}` })}
                >
                  <span style={{ fontSize: '0.82rem', fontWeight: 700, color: ratingColor(b.min || 800, settings.theme), textAlign: 'left' }}>
                    {b.label}
                  </span>
                  <div style={{ height: '0.7rem', borderRadius: '999px', background: 'var(--surface-2)', overflow: 'hidden', display: 'flex' }}>
                    <div style={{ width: `${solvedW}%`, background: '#22c55e' }} />
                    <div style={{ width: `${pendW}%`, background: '#f59e0b' }} />
                  </div>
                  <span class="mono" style={{ fontSize: '0.82rem', textAlign: 'right', color: 'var(--ink-secondary)' }}>
                    {b.solved}/{b.solved + b.pending}
                  </span>
                </button>
              );
            })}
          </div>
        </div>

        <div class="card">
          <h3 class="card-title">
            <span>Where You Stand</span>
            {stats.skipped > 0 && (
              <button
                type="button"
                class="btn ghost sm"
                style={{ fontSize: '0.76rem', fontWeight: 600, textTransform: 'none', letterSpacing: 0 }}
                title="View all problems in Tracker"
                onClick={() => onFilterTracker({ filter: 'all' })}
              >
                {stats.skipped} skipped
              </button>
            )}
          </h3>
          <div class="stat-list">
            <button type="button" class="stat-row clickable" onClick={() => onFilterTracker({ filter: 'active' })}>
              <span class="stat-row-label">Pending</span>
              <span class="stat-row-val">{stats.pending}</span>
            </button>
            <button type="button" class="stat-row clickable" onClick={() => onFilterTracker({ filter: 'doing' })}>
              <span class="stat-row-label">In progress</span>
              <span class="stat-row-val" style={{ color: 'var(--doing-fg)' }}>{stats.inProgress}</span>
            </button>
            <button type="button" class="stat-row clickable" onClick={() => onFilterTracker({ filter: 'overdue' })}>
              <span class="stat-row-label">Behind schedule</span>
              <span class="stat-row-val" style={{ color: stats.behindSchedule > 0 ? 'var(--overdue-fg)' : 'var(--ink)' }}>
                {stats.behindSchedule}
              </span>
            </button>
            <button type="button" class="stat-row clickable" onClick={() => onFilterTracker({ filter: 'today' })}>
              <span class="stat-row-label">Due today</span>
              <span class="stat-row-val" style={{ color: stats.dueToday > 0 ? 'var(--soon-fg)' : 'var(--ink)' }}>
                {stats.dueToday}
              </span>
            </button>
            <button type="button" class="stat-row clickable" onClick={() => onFilterTracker({ filter: 'soon' })}>
              <span class="stat-row-label">Due within 3 days</span>
              <span class="stat-row-val" style={{ color: stats.dueWithin3Days > 0 ? 'var(--soon-fg)' : 'var(--ink)' }}>
                {stats.dueWithin3Days}
              </span>
            </button>
            <div class="stat-row">
              <span class="stat-row-label">Studied (last 30d)</span>
              <span class="stat-row-val" style={{ color: '#38bdf8' }}>{formatDuration(stats.studiedLast30dMin)}</span>
            </div>
            <div class="stat-row">
              <span class="stat-row-label">Solved (last 30d)</span>
              <span class="stat-row-val">{stats.solvedLast30d}</span>
            </div>
            <div class="stat-row">
              <span class="stat-row-label">Avg / CF solve</span>
              <span class="stat-row-val">{stats.avgMinutesPerSolve > 0 ? formatDuration(stats.avgMinutesPerSolve) : '—'}</span>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}

function LiveMinutes({ timer }: { timer: TimerReading }) {
  const { totalMs } = useTimerClock(timer, 60000);
  const minutes = Math.floor(totalMs / 60000);
  return <span class="live-chip">● {minutes > 0 ? `+${minutes}m` : 'LIVE'}</span>;
}
