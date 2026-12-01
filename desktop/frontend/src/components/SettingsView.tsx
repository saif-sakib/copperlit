import { useEffect, useRef, useState } from 'preact/hooks';
import { useWindowProtection } from '../hooks/useWindowProtection';
import { api } from '../api';
import type { CloudSyncStatus, GlassPillPosition, PlanMode, PlanOrder, RemoteStatus, Settings, TrayClickAction } from '../types';

export function SettingsView({
  settings,
  remoteStatus,
  cloudStatus,
  appVersion,
  glassPillSupported = true,
  onPreviewZoom,
  onSave,
  onOpenRemote,
  onSyncCloud,
  onPreviewCelebration,
  onPreviewOvertimeSound,
  notifyToast,
}: {
  settings: Settings;
  remoteStatus: RemoteStatus | null;
  cloudStatus: CloudSyncStatus | null;
  appVersion: string;
  glassPillSupported?: boolean;
  onPreviewZoom: (z: number) => void;
  onSave: (next: Settings) => Promise<void>;
  onOpenRemote: () => void;
  onSyncCloud: () => Promise<void>;
  onPreviewCelebration: (soundEnabled: boolean) => void;
  onPreviewOvertimeSound: () => void;
  notifyToast: (msg: string, kind?: 'info' | 'ok' | 'err', title?: string) => void;
}) {
  const [form, setForm] = useState<Settings>(settings);
  const [saving, setSaving] = useState(false);
  const prevSettingsRef = useRef<Settings>(settings);
  const savedThemeRef = useRef(settings.theme);
  const justSavedRef = useRef(false);

  const isDirty = (Object.keys(settings) as (keyof Settings)[]).some((k) => form[k] !== settings[k]);
  useWindowProtection(isDirty || saving);

  useEffect(() => {
    savedThemeRef.current = settings.theme;
    const prev = prevSettingsRef.current;
    prevSettingsRef.current = settings;
    if (justSavedRef.current) {
      justSavedRef.current = false;
      setForm(settings);
      return;
    }
    setForm((cur) => {
      const next = { ...cur };
      let changed = false;
      for (const key of Object.keys(settings) as (keyof Settings)[]) {
        if (prev[key] !== settings[key] && cur[key] === prev[key]) {
          (next as Record<keyof Settings, Settings[keyof Settings]>)[key] = settings[key];
          changed = true;
        }
      }
      return changed ? next : cur;
    });
  }, [settings]);

  useEffect(() => {
    document.documentElement.setAttribute('data-theme', form.theme);
  }, [form.theme]);

  useEffect(() => {
    return () => {
      document.documentElement.setAttribute('data-theme', savedThemeRef.current);
    };
  }, []);

  const submit = async (e: Event) => {
    e.preventDefault();
    if (!isDirty || saving) return;
    setSaving(true);
    justSavedRef.current = true;
    try {
      await onSave(form);
    } catch (error) {
      justSavedRef.current = false;
      notifyToast(String(error), 'err', 'Settings save failed');
    } finally {
      setSaving(false);
    }
  };

  const set = <K extends keyof Settings>(k: K, val: Settings[K]) => {
    setForm((prev) => ({ ...prev, [k]: val }));
  };

  return (
    <div class="view-scroll">
      <form class="settings-wrap" onSubmit={submit}>
        <div class="page-header" style={{ marginBottom: '4px' }}>
          <div>
            <h1 class="page-title">Settings</h1>
            <div class="page-sub">Copperlit v{appVersion} · Stored locally in SQLite</div>
          </div>
          <button class="btn primary" type="submit" disabled={!isDirty || saving}>
            {saving ? 'Saving…' : isDirty ? 'Save Settings' : 'Saved'}
          </button>
        </div>

        {/* 1. Goals & Study Pace */}
        <div class="card">
          <h3 class="card-title">Goals &amp; Study Pace</h3>
          <div class="form-grid">
            <div class="field full">
              <label class="field-label">
                Daily Study Time Goal ({Math.round(((form.goalStudyMin || 120) / 60) * 10) / 10}h / {form.goalStudyMin || 120} min)
              </label>
              <div style={{ display: 'flex', gap: '0.45rem', alignItems: 'center', flexWrap: 'wrap' }}>
                <input
                  class="input mono"
                  type="number"
                  min={15}
                  max={960}
                  step={15}
                  style={{ width: '6.2rem' }}
                  value={form.goalStudyMin || 120}
                  onInput={(e) => set('goalStudyMin', Math.max(15, Math.min(960, Number((e.target as HTMLInputElement).value) || 120)))}
                />
                {[60, 120, 180, 240, 360].map((m) => (
                  <button
                    key={m}
                    type="button"
                    class={`btn sm ${(form.goalStudyMin || 120) === m ? 'primary' : ''}`}
                    onClick={() => set('goalStudyMin', m)}
                  >
                    {m / 60}h
                  </button>
                ))}
              </div>
              <span class="field-help">Tracks daily study hours across CF problems and custom study topics on the Dashboard.</span>
            </div>

            <div class="field">
              <label class="field-label">Codeforces Problems Per Day</label>
              <input
                class="input mono"
                type="number"
                min={1}
                max={20}
                value={form.goalDay}
                onInput={(e) => set('goalDay', Math.max(1, Number((e.target as HTMLInputElement).value) || 1))}
              />
              <span class="field-help">Sets the daily pace for every "Do By" date.</span>
            </div>

            <div class="field">
              <label class="field-label">Weekly Solve Goal</label>
              <input
                class="input mono"
                type="number"
                min={1}
                max={100}
                value={form.goalWeek}
                onInput={(e) => set('goalWeek', Math.max(1, Number((e.target as HTMLInputElement).value) || 1))}
              />
              <span class="field-help">Used for the weekly progress bar on Dashboard.</span>
            </div>

            <div class="field">
              <label class="field-label">When New Problems Arrive</label>
              <select
                class="select"
                value={form.planMode}
                onChange={(e) => set('planMode', (e.target as HTMLSelectElement).value as PlanMode)}
              >
                <option value="new_only">Schedule only the new ones</option>
                <option value="replan_all">Replan everything pending</option>
              </select>
            </div>

            <div class="field">
              <label class="field-label">Default Plan Order</label>
              <select
                class="select"
                value={form.planOrder}
                onChange={(e) => set('planOrder', (e.target as HTMLSelectElement).value as PlanOrder)}
              >
                <option value="newest">Newest contest first</option>
                <option value="hard">Hardest first (high → low rating)</option>
                <option value="easy">Easiest first (low → high rating)</option>
                <option value="random">Random</option>
              </select>
            </div>
          </div>
        </div>

        {/* 2. Codeforces & Sync */}
        <div class="card">
          <h3 class="card-title">Codeforces &amp; Sync</h3>
          <div class="form-grid">
            <div class="field">
              <label class="field-label">Codeforces Handle</label>
              <input
                class="input"
                placeholder="e.g. tourist"
                value={form.handle}
                onInput={(e) => set('handle', (e.target as HTMLInputElement).value)}
              />
              <span class="field-help">Everything syncs from this handle.</span>
            </div>

            <div class="field">
              <label class="field-label">Track Contests From</label>
              <input
                class="input"
                type="date"
                value={form.trackFrom}
                onInput={(e) => set('trackFrom', (e.target as HTMLInputElement).value)}
              />
              <span class="field-help">Contests before this date are ignored.</span>
            </div>

            <div class="field">
              <label class="field-label">Problem Indices to Track</label>
              <input
                class="input"
                value={form.indices}
                onInput={(e) => set('indices', (e.target as HTMLInputElement).value)}
              />
              <span class="field-help">Default: C, C1, C2, D, D1, D2</span>
            </div>

            <div class="field">
              <label class="field-label">Include Contests Containing</label>
              <input
                class="input"
                value={form.includeContests}
                onInput={(e) => set('includeContests', (e.target as HTMLInputElement).value)}
              />
              <span class="field-help">Tracked if name contains any comma-separated phrase.</span>
            </div>

            <div class="field full">
              <label class="field-label">Exclude Contests Containing</label>
              <input
                class="input"
                value={form.excludeContests}
                onInput={(e) => set('excludeContests', (e.target as HTMLInputElement).value)}
              />
              <span class="field-help">Checked first — beats the include list (e.g. Div. 3, Div. 4).</span>
            </div>
          </div>

          <div style={{ marginTop: '10px' }}>
            <div class="toggle-row">
              <div>
                <div class="field-label">Auto-mark solved from Codeforces</div>
                <div class="field-help">Solve on Codeforces → row flips to Solved with exact AC timestamp.</div>
              </div>
              <input type="checkbox" checked={form.autoSolve} onChange={(e) => set('autoSolve', (e.target as HTMLInputElement).checked)} />
            </div>
            <div class="toggle-row">
              <div>
                <div class="field-label">Import my unsolved attempts (Codeforces)</div>
                <div class="field-help">Pulls problems you submitted to but never got AC on.</div>
              </div>
              <input type="checkbox" checked={form.importTried} onChange={(e) => set('importTried', (e.target as HTMLInputElement).checked)} />
            </div>
            {form.importTried && (
              <div class="toggle-row" style={{ paddingLeft: '1rem' }}>
                <div>
                  <div class="field-label">Unsolved attempts minimum rating</div>
                  <div class="field-help">Ignore unsolved Codeforces attempts easier than this rating.</div>
                </div>
                <input
                  class="input mono"
                  type="number"
                  step={100}
                  style={{ width: '96px' }}
                  value={form.triedMinRating}
                  onInput={(e) => set('triedMinRating', Number((e.target as HTMLInputElement).value) || 0)}
                />
              </div>
            )}
            <div class="toggle-row">
              <div>
                <div class="field-label">Auto-sync on app launch</div>
                <div class="field-help">Silently checks Codeforces shortly after opening the app.</div>
              </div>
              <input type="checkbox" checked={form.autoSyncOnLaunch} onChange={(e) => set('autoSyncOnLaunch', (e.target as HTMLInputElement).checked)} />
            </div>
            <div class="toggle-row">
              <div>
                <div class="field-label">Background Auto-Sync Interval (minutes)</div>
                <div class="field-help">0 disables periodic background sync.</div>
              </div>
              <input
                class="input mono"
                type="number"
                min={0}
                max={1440}
                style={{ width: '96px' }}
                value={form.autoSyncMinutes}
                onInput={(e) => set('autoSyncMinutes', Math.max(0, Number((e.target as HTMLInputElement).value) || 0))}
              />
            </div>
          </div>
        </div>

        {/* 3. Appearance & Window */}
        <div class="card">
          <h3 class="card-title">Appearance &amp; Window</h3>
          <div class="form-grid">
            <div class="field">
              <label class="field-label">Appearance Theme</label>
              <div class="seg-control" role="group" aria-label="Appearance theme">
                <button
                  type="button"
                  class={form.theme === 'dark' ? 'active' : ''}
                  aria-pressed={form.theme === 'dark'}
                  onClick={() => set('theme', 'dark')}
                >
                  ☾ Dark
                </button>
                <button
                  type="button"
                  class={form.theme === 'light' ? 'active' : ''}
                  aria-pressed={form.theme === 'light'}
                  onClick={() => set('theme', 'light')}
                >
                  ☀ Light
                </button>
              </div>
            </div>

            <div class="field full">
              <label class="field-label">
                Interface Zoom ({Math.round((form.uiZoom || 1) * 100)}%)
              </label>
              <div style={{ display: 'flex', gap: '0.45rem', alignItems: 'center', flexWrap: 'wrap' }}>
                <input
                  type="range"
                  min={0.75}
                  max={1.75}
                  step={0.05}
                  value={form.uiZoom || 1}
                  style={{ flex: 1, minWidth: '10rem' }}
                  onInput={(e) => {
                    const next = Number((e.target as HTMLInputElement).value) || 1;
                    set('uiZoom', next);
                    onPreviewZoom(next);
                  }}
                />
                {[0.85, 1.0, 1.15, 1.25, 1.4, 1.5].map((z) => (
                  <button
                    key={z}
                    type="button"
                    class={`btn sm ${Math.abs((form.uiZoom || 1) - z) < 0.02 ? 'primary' : ''}`}
                    onClick={() => {
                      set('uiZoom', z);
                      onPreviewZoom(z);
                    }}
                  >
                    {Math.round(z * 100)}%
                  </button>
                ))}
              </div>
              <span class="field-help">Shortcuts: Ctrl++ / Ctrl+- / Ctrl+0 or Ctrl + Mouse Wheel anywhere.</span>
            </div>
          </div>

          <div style={{ marginTop: '8px' }}>
            <div class="toggle-row">
              <div>
                <div class="field-label">Minimize &amp; close to system tray</div>
                <div class="field-help">Keep the watch ticking in the system tray when minimized or closed. Right-click tray icon to quit.</div>
              </div>
              <input type="checkbox" checked={form.minimizeToTray} onChange={(e) => set('minimizeToTray', (e.target as HTMLInputElement).checked)} />
            </div>
            <div class="toggle-row" style={{ paddingLeft: '1rem', opacity: form.minimizeToTray ? 1 : 0.72 }}>
              <div>
                <div class="field-label">Tray icon left-click action</div>
                <div class="field-help">Left-click runs this action (or open from your app launcher if set to Start / Pause); right-click opens timer controls and Quit.</div>
              </div>
              <select
                class="select"
                style={{ minWidth: '14rem' }}
                value={form.trayClickAction || 'toggle_window'}
                onChange={(e) => set('trayClickAction', (e.target as HTMLSelectElement).value as TrayClickAction)}
              >
                <option value="toggle_window">Show / Hide Window</option>
                <option value="toggle_timer">Start / Pause Timer</option>
              </select>
            </div>
            {glassPillSupported && (
              <>
                <div class="toggle-row">
                  <div>
                    <div class="field-label">Click-through glass timer pill</div>
                    <div class="field-help">Show a tiny translucent, view-only timer pill above other apps. Mouse clicks pass straight through.</div>
                  </div>
                  <input
                    type="checkbox"
                    checked={form.glassPillEnabled}
                    onChange={(e) => set('glassPillEnabled', (e.target as HTMLInputElement).checked)}
                  />
                </div>
                <div class="toggle-row" style={{ paddingLeft: '1rem', opacity: form.glassPillEnabled ? 1 : 0.72 }}>
                  <div>
                    <div class="field-label">Glass pill position</div>
                    <div class="field-help">Where the transparent glass pill sits along the top edge of your screen.</div>
                  </div>
                  <select
                    class="select"
                    style={{ minWidth: '14rem' }}
                    value={form.glassPillPosition || 'top_center'}
                    onChange={(e) => set('glassPillPosition', (e.target as HTMLSelectElement).value as GlassPillPosition)}
                  >
                    <option value="top_center">Top Center</option>
                    <option value="top_right">Top Right</option>
                    <option value="top_left">Top Left</option>
                  </select>
                </div>
              </>
            )}
          </div>
        </div>

        {/* 4. Alerts & Feedback */}
        <div class="card">
          <h3 class="card-title">Alerts &amp; Feedback</h3>
          <div>
            <div class="toggle-row">
              <div>
                <div class="field-label">Desktop notifications</div>
                <div class="field-help">Show native OS notification when countdown finishes or a problem is solved while hidden in tray.</div>
              </div>
              <input type="checkbox" checked={form.notificationsEnabled} onChange={(e) => set('notificationsEnabled', (e.target as HTMLInputElement).checked)} />
            </div>
            <div class="toggle-row">
              <div>
                <div class="field-label">Sound effects</div>
                <div class="field-help">Play chimes on countdown overtime (and every 30m in overtime), cues on timer &amp; status changes, and a fanfare on solves.</div>
              </div>
              <div style={{ display: 'flex', alignItems: 'center', gap: '0.55rem' }}>
                <button
                  type="button"
                  class="btn sm"
                  onClick={onPreviewOvertimeSound}
                >
                  🔔 Test Chime
                </button>
                <input type="checkbox" checked={form.soundEnabled} onChange={(e) => set('soundEnabled', (e.target as HTMLInputElement).checked)} />
              </div>
            </div>
            <div class="toggle-row">
              <div>
                <div class="field-label">Solve celebrations</div>
                <div class="field-help">Blast confetti and a congratulations banner whenever you solve a problem.</div>
              </div>
              <div style={{ display: 'flex', alignItems: 'center', gap: '0.55rem' }}>
                <button
                  type="button"
                  class="btn sm"
                  onClick={() => onPreviewCelebration(form.soundEnabled)}
                >
                  🎉 Preview
                </button>
                <input
                  type="checkbox"
                  checked={form.celebrationsEnabled}
                  onChange={(e) => set('celebrationsEnabled', (e.target as HTMLInputElement).checked)}
                />
              </div>
            </div>
          </div>
        </div>

        {/* 5. Phone Sync & Backup */}
        <div class="card">
          <h3 class="card-title">Phone Sync &amp; Backup</h3>
          <div class="toggle-row" style={{ marginBottom: '0.75rem' }}>
            <div>
              <div class="field-label" style={{ display: 'flex', alignItems: 'center', gap: '0.4rem', flexWrap: 'wrap' }}>
                <span>Phone &amp; Cloud Sync</span>
                <span class={`timer-badge ${cloudStatus?.connected ? 'running' : 'idle'}`}>
                  {cloudStatus?.connected
                    ? (cloudStatus.provider === 'gdrive' ? '☁ Google Drive' : '☁ GitHub Gist')
                    : '☁ Cloud Off'}
                </span>
                <span class={`timer-badge ${remoteStatus?.running ? 'running' : 'idle'}`}>
                  {remoteStatus?.running ? `● LAN :${remoteStatus.port}` : '○ LAN Off'}
                </span>
              </div>
              <div class="field-help">Offline mobile app, Google Drive or GitHub Gist cloud sync, and live LAN or Tailscale controls.</div>
            </div>
            <div style={{ display: 'flex', gap: '0.4rem' }}>
              {cloudStatus?.connected && (
                <button type="button" class="btn sm" onClick={() => void onSyncCloud()}>
                  ↻ Sync Cloud
                </button>
              )}
              <button type="button" class="btn sm" onClick={onOpenRemote}>
                📱 Configure &amp; QR Code
              </button>
            </div>
          </div>

          <div style={{ display: 'flex', gap: '8px', flexWrap: 'wrap' }}>
            <button
              type="button"
              class="btn"
              onClick={async () => {
                try {
                  const path = await api.exportBackupJSON();
                  if (path) notifyToast(`Saved to ${path}`, 'ok', 'Backup Exported');
                } catch (err: any) {
                  notifyToast(err?.message || String(err), 'err', 'Export Failed');
                }
              }}
            >
              💾 Export JSON Backup
            </button>

            <button
              type="button"
              class="btn"
              onClick={async () => {
                try {
                  const res = await api.importBackupJSON();
                  const warnings = res.warnings || [];
                  if (res.imported > 0 || res.settingsRestored || res.skipped > 0 || warnings.length > 0) {
                    const restored = [res.imported > 0 ? `${res.imported} records` : '', res.settingsRestored ? 'settings' : ''].filter(Boolean).join(' and ');
                    const message = [restored ? `Restored ${restored}` : 'No records restored', ...warnings].join(' · ');
                    notifyToast(message, warnings.length > 0 || res.skipped > 0 ? 'info' : 'ok', 'Backup Restore');
                  }
                } catch (err: any) {
                  notifyToast(err?.message || String(err), 'err', 'Restore Failed');
                }
              }}
            >
              📂 Restore JSON Backup
            </button>

            <button
              type="button"
              class="btn"
              onClick={async () => {
                try {
                  const res = await api.importProblemsCSV();
                  if (res.imported > 0 || res.skipped > 0) {
                    notifyToast(`Imported ${res.imported} problems (${res.skipped} skipped)`, 'ok', 'CSV Imported');
                  }
                } catch (err: any) {
                  notifyToast(err?.message || String(err), 'err', 'Import Failed');
                }
              }}
            >
              📥 Import Problems CSV
            </button>

            <button
              type="button"
              class="btn"
              onClick={async () => {
                try {
                  const path = await api.exportProblemsCSV();
                  if (path) notifyToast(`Saved to ${path}`, 'ok', 'CSV Exported');
                } catch (err: any) {
                  notifyToast(err?.message || String(err), 'err', 'Export Failed');
                }
              }}
            >
              📄 Export CSV
            </button>

            <button type="button" class="btn ghost" onClick={() => api.openDataFolder()}>
              📁 Open Data Folder
            </button>
          </div>
        </div>

        {isDirty && (
          <div class="settings-save-bar" role="region" aria-label="Unsaved settings">
            <span style={{ fontSize: '0.88rem', fontWeight: 600 }}>You have unsaved changes</span>
            <div style={{ display: 'flex', gap: '0.5rem' }}>
              <button
                type="button"
                class="btn"
                disabled={saving}
                onClick={() => {
                  setForm(settings);
                  document.documentElement.setAttribute('data-theme', settings.theme);
                }}
              >
                Discard
              </button>
              <button type="submit" class="btn primary" disabled={saving}>
                {saving ? 'Saving…' : 'Save Settings'}
              </button>
            </div>
          </div>
        )}
      </form>
    </div>
  );
}
