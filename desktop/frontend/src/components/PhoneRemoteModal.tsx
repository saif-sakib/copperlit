import { useEffect, useState } from 'preact/hooks';
import { api } from '../api';
import type { CloudSyncStatus, RemoteStatus } from '../types';
import { formatRelativeTime } from '../utils/format';

export function PhoneRemoteModal({
  open,
  status,
  cloudStatus,
  onStatusChange,
  onCloudStatusChange,
  onClose,
  notifyToast,
}: {
  open: boolean;
  status: RemoteStatus | null;
  cloudStatus: CloudSyncStatus | null;
  onStatusChange: (next: RemoteStatus) => void;
  onCloudStatusChange: (next: CloudSyncStatus) => void;
  onClose: () => void;
  notifyToast: (msg: string, kind?: 'info' | 'ok' | 'err', title?: string) => void;
}) {
  const [tab, setTab] = useState<'cloud' | 'lan'>('cloud');
  const [port, setPort] = useState(18421);
  const [busy, setBusy] = useState(false);

  const [cloudProvider, setCloudProvider] = useState<'gdrive' | 'gist'>('gdrive');
  const [googleClientId, setGoogleClientId] = useState('');
  const [googleClientSecret, setGoogleClientSecret] = useState('');
  const [ghToken, setGhToken] = useState('');
  const [gistId, setGistId] = useState('');
  const [pwaUrl, setPwaUrl] = useState('');
  const [cloudBusy, setCloudBusy] = useState(false);

  useEffect(() => {
    if (!open) return;
    void api.getRemoteStatus().then((st) => {
      onStatusChange(st);
      if (st.port) setPort(st.port);
    }).catch(() => {});
    void api.getCloudSyncStatus().then((cs) => {
      onCloudStatusChange(cs);
      if (cs.pwaUrl) setPwaUrl(cs.pwaUrl);
      if (cs.gistId) setGistId(cs.gistId);
      if (cs.googleClientId) setGoogleClientId(cs.googleClientId);
      if (cs.provider === 'gist' || (!cs.provider && cs.connected && cs.gistId)) {
        setCloudProvider('gist');
      } else if (cs.provider === 'gdrive') {
        setCloudProvider('gdrive');
      }
    }).catch(() => {});
  }, [open, onCloudStatusChange, onStatusChange]);

  if (!open) return null;

  const running = Boolean(status?.running);
  const token = status?.token || '';
  const pairUrl = status?.pairUrl || '';
  const cloudConnected = Boolean(cloudStatus?.connected);
  const connectedProvider = cloudStatus?.provider === 'gist' ? 'gist' : cloudStatus?.provider === 'gdrive' ? 'gdrive' : (cloudStatus?.gistId && cloudConnected ? 'gist' : '');
  const hasBuiltinGoogle = Boolean(cloudStatus?.hasBuiltinGoogleAuth);
  const appLink = cloudStatus?.pwaUrl || '';

  const copyText = async (val: string, label: string) => {
    if (!val) return;
    try {
      await navigator.clipboard.writeText(val);
      notifyToast(`${label} copied to clipboard.`, 'ok');
    } catch {
      notifyToast(val, 'info', label);
    }
  };

  const applyConfig = async (enabled: boolean, targetPort: number) => {
    const cleanPort = Math.max(1024, Math.min(65535, Math.round(Number(targetPort) || 18421)));
    setPort(cleanPort);
    setBusy(true);
    try {
      const next = await api.setRemoteConfig(enabled, cleanPort);
      onStatusChange(next);
      if (next.lastError) {
        notifyToast(next.lastError, 'err', 'Phone Remote Error');
      } else if (enabled) {
        notifyToast(`Listening on port ${next.port}`, 'ok', 'LAN Remote Enabled');
      } else {
        notifyToast('LAN Remote turned off.', 'info', 'Phone Remote');
      }
    } catch (err: any) {
      notifyToast(err?.message || String(err), 'err', 'Phone Remote');
    } finally {
      setBusy(false);
    }
  };

  const handleRegenerateToken = async () => {
    setBusy(true);
    try {
      const next = await api.regenerateRemoteToken();
      onStatusChange(next);
      notifyToast('Generated a new pairing token & QR code.', 'ok', 'Token Rotated');
    } catch (err: any) {
      notifyToast(err?.message || String(err), 'err');
    } finally {
      setBusy(false);
    }
  };

  const handleConnectGoogleDrive = async (e: Event) => {
    e.preventDefault();
    setCloudBusy(true);
    try {
      const next = await api.connectGoogleDrive(googleClientId.trim(), googleClientSecret.trim());
      onCloudStatusChange(next);
      if (next.googleClientId) setGoogleClientId(next.googleClientId);
      setGoogleClientSecret('');
      notifyToast(next.lastSyncSummary || 'Connected to Google Drive.', 'ok', 'Google Drive Sync Ready');
    } catch (err: any) {
      notifyToast(err?.message || String(err), 'err', 'Google Drive Sign-In');
    } finally {
      setCloudBusy(false);
    }
  };

  const handleConnectCloud = async (e: Event) => {
    e.preventDefault();
    if (!ghToken.trim()) {
      notifyToast('Paste a GitHub Personal Access Token with gist permission.', 'err', 'Token Required');
      return;
    }
    setCloudBusy(true);
    try {
      const next = await api.connectCloudSync(ghToken.trim(), gistId.trim(), pwaUrl.trim());
      onCloudStatusChange(next);
      setGhToken('');
      if (next.gistId) setGistId(next.gistId);
      notifyToast(next.lastSyncSummary || 'Connected to GitHub Gist.', 'ok', 'Cloud Sync Ready');
    } catch (err: any) {
      notifyToast(err?.message || String(err), 'err', 'Cloud Sync Error');
    } finally {
      setCloudBusy(false);
    }
  };

  const handleSyncCloudNow = async () => {
    setCloudBusy(true);
    try {
      const res = await api.syncCloudNow();
      const next = await api.getCloudSyncStatus();
      onCloudStatusChange(next);
      notifyToast(res.summary || 'Cloud sync finished.', 'ok', 'Cloud Sync');
    } catch (err: any) {
      notifyToast(err?.message || String(err), 'err', 'Cloud Sync Failed');
    } finally {
      setCloudBusy(false);
    }
  };

  const handleDisconnectCloud = async () => {
    setCloudBusy(true);
    try {
      const next = await api.disconnectCloudSync();
      onCloudStatusChange(next);
      notifyToast('Disconnected Cloud Sync (local SQLite data untouched).', 'info', 'Cloud Sync');
    } catch (err: any) {
      notifyToast(err?.message || String(err), 'err');
    } finally {
      setCloudBusy(false);
    }
  };

  const handleSavePWAURL = async () => {
    setCloudBusy(true);
    try {
      const next = await api.updateCloudPwaUrl(pwaUrl.trim());
      onCloudStatusChange(next);
      setPwaUrl(next.pwaUrl);
      notifyToast('Updated Mobile App URL & QR code.', 'ok', 'Mobile URL');
    } catch (err: any) {
      notifyToast(err?.message || String(err), 'err');
    } finally {
      setCloudBusy(false);
    }
  };

  return (
    <div class="modal-backdrop" onClick={onClose}>
      <div class="modal" style={{ width: '37rem' }} onClick={(e) => e.stopPropagation()}>
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: '0.5rem' }}>
          <div style={{ display: 'flex', alignItems: 'center', gap: '0.55rem', flexWrap: 'wrap' }}>
            <h3 style={{ margin: 0, fontSize: '1.1rem' }}>Phone &amp; Multi-Device Sync</h3>
            {cloudConnected && <span class="timer-badge running">☁ CLOUD ON</span>}
            {running && <span class="timer-badge running">● LAN :{status?.port}</span>}
          </div>
          <button type="button" class="btn ghost sm" onClick={onClose}>✕</button>
        </div>

        <div class="seg-mini" style={{ display: 'flex', width: '100%' }}>
          <button
            type="button"
            class={tab === 'cloud' ? 'active' : ''}
            style={{ flex: 1, padding: '0.42rem 0.6rem', fontSize: '0.84rem' }}
            onClick={() => setTab('cloud')}
          >
            ☁ Offline Mobile App &amp; Cloud Sync
          </button>
          <button
            type="button"
            class={tab === 'lan' ? 'active' : ''}
            style={{ flex: 1, padding: '0.42rem 0.6rem', fontSize: '0.84rem' }}
            onClick={() => setTab('lan')}
          >
            📡 LAN Live PC Remote
          </button>
        </div>

        {tab === 'cloud' && (
          <div style={{ display: 'flex', flexDirection: 'column', gap: '0.75rem' }}>
            <div class="field-help" style={{ lineHeight: 1.45 }}>
              Sync privately using <strong>your own Google Drive</strong> (recommended for desktop + Android app) or <strong>your own GitHub secret Gist</strong> (also works with the hosted web app). Zero user data is ever stored on Copperlit servers.
            </div>

            {cloudConnected && cloudStatus ? (
              connectedProvider === 'gdrive' ? (
                <>
                  <div style={{ padding: '0.8rem 0.9rem', borderRadius: '0.75rem', background: 'var(--surface-2)', border: '1px solid var(--border-subtle)', display: 'flex', flexDirection: 'column', gap: '0.6rem' }}>
                    <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: '0.5rem', flexWrap: 'wrap' }}>
                      <div style={{ fontSize: '0.84rem' }}>
                        <strong>Google Drive (AppData):</strong>{' '}
                        <span class="mono" style={{ color: 'var(--accent-fg)' }}>
                          {cloudStatus.accountEmail || 'Connected Google Account'}
                        </span>
                        <div style={{ fontSize: '0.78rem', color: 'var(--ink-secondary)', marginTop: '0.15rem' }}>
                          {cloudStatus.lastSyncAt
                            ? `Synced ${formatRelativeTime(cloudStatus.lastSyncAt)} · ${cloudStatus.lastSyncSummary || 'OK'}`
                            : 'Ready to sync'}
                        </div>
                      </div>
                      <div style={{ display: 'flex', gap: '0.4rem' }}>
                        <button type="button" class="btn primary sm" disabled={cloudBusy} onClick={() => void handleSyncCloudNow()}>
                          {cloudBusy ? 'Syncing…' : '↻ Sync Now'}
                        </button>
                        <button type="button" class="btn danger sm" disabled={cloudBusy} onClick={() => void handleDisconnectCloud()}>
                          Disconnect
                        </button>
                      </div>
                    </div>
                    <div class="field-help" style={{ lineHeight: 1.4 }}>
                      Sign in with the same Google account inside the <strong>Copperlit Android app</strong> to sync automatically across phone and desktop. Data lives privately in your hidden Drive app folder (<code style={{ color: 'var(--ink)' }}>copperlit-sync.json</code>).
                    </div>
                    {cloudStatus.lastError && (
                      <div style={{ fontSize: '0.8rem', color: 'var(--overdue-fg)' }}>{cloudStatus.lastError}</div>
                    )}
                  </div>
                </>
              ) : (
                <>
                  {appLink.startsWith('https://') && (
                    <div class="field">
                      <label class="field-label" for="mobile-app-link">Shareable app link</label>
                      <div style={{ display: 'flex', gap: '0.45rem' }}>
                        <input
                          id="mobile-app-link"
                          class="input mono"
                          readOnly
                          value={appLink}
                          style={{ flex: 1, minWidth: 0 }}
                          onClick={(e) => e.currentTarget.select()}
                        />
                        <button type="button" class="btn sm" onClick={() => void copyText(appLink, 'App link')}>Copy link</button>
                        <button type="button" class="btn sm" onClick={() => void api.openExternalURL(appLink)}>Open app ↗</button>
                      </div>
                    </div>
                  )}

                  <div style={{ padding: '0.75rem 0.85rem', borderRadius: '0.7rem', background: 'var(--surface-2)', border: '1px solid var(--border-subtle)', display: 'flex', flexDirection: 'column', gap: '0.55rem' }}>
                    <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: '0.5rem', flexWrap: 'wrap' }}>
                      <div style={{ fontSize: '0.84rem' }}>
                        <strong>Secret Gist:</strong>{' '}
                        <span class="mono" style={{ color: 'var(--accent-fg)' }}>{cloudStatus.gistId.slice(0, 14)}…</span>
                        <div style={{ fontSize: '0.78rem', color: 'var(--ink-secondary)', marginTop: '0.15rem' }}>
                          {cloudStatus.lastSyncAt
                            ? `Synced ${formatRelativeTime(cloudStatus.lastSyncAt)} · ${cloudStatus.lastSyncSummary || 'OK'}`
                            : 'Ready to sync'}
                        </div>
                      </div>
                      <div style={{ display: 'flex', gap: '0.4rem' }}>
                        <button type="button" class="btn primary sm" disabled={cloudBusy} onClick={() => void handleSyncCloudNow()}>
                          {cloudBusy ? 'Syncing…' : '↻ Sync Now'}
                        </button>
                        <button
                          type="button"
                          class="btn sm"
                          onClick={() => cloudStatus.gistUrl && void api.openExternalURL(cloudStatus.gistUrl)}
                        >
                          Gist ↗
                        </button>
                        <button type="button" class="btn danger sm" disabled={cloudBusy} onClick={() => void handleDisconnectCloud()}>
                          Disconnect
                        </button>
                      </div>
                    </div>
                    {cloudStatus.lastError && (
                      <div style={{ fontSize: '0.8rem', color: 'var(--overdue-fg)' }}>{cloudStatus.lastError}</div>
                    )}
                  </div>

                  {cloudStatus.qrDataUrl && (
                    <div style={{ display: 'flex', flexDirection: 'column', gap: '0.7rem', alignItems: 'center', padding: '0.85rem', borderRadius: '0.75rem', background: 'var(--surface-2)', border: '1px solid var(--border-subtle)' }}>
                      <img
                        src={cloudStatus.qrDataUrl}
                        alt="Scan to pair your phone for cloud sync"
                        style={{
                          width: '13rem',
                          height: '13rem',
                          borderRadius: '0.65rem',
                          background: '#ffffff',
                          padding: '0.45rem',
                        }}
                      />
                      <div style={{ fontSize: '0.81rem', color: 'var(--ink-secondary)', textAlign: 'center', lineHeight: 1.4 }}>
                        Scan with your phone camera, then tap Connect Cloud Sync. Keep this QR code and link private because they contain your GitHub token.
                      </div>
                      <div style={{ display: 'flex', gap: '0.45rem', width: '100%' }}>
                        <input
                          class="input mono"
                          readOnly
                          value={cloudStatus.pairUrl}
                          style={{ flex: 1, fontSize: '0.76rem' }}
                          onClick={(e) => (e.target as HTMLInputElement).select()}
                        />
                        <button type="button" class="btn sm" onClick={() => void copyText(cloudStatus.pairUrl, 'Phone Cloud Pair URL')}>
                          Copy
                        </button>
                      </div>
                    </div>
                  )}

                  <details class="disclosure-inline">
                    <summary>Advanced: custom hosted app URL</summary>
                    <div style={{ display: 'flex', gap: '0.45rem', alignItems: 'flex-end', marginTop: '0.6rem' }}>
                      <div class="field" style={{ flex: 1 }}>
                        <label class="field-label" for="cloud-pwa-url">Hosted Mobile App URL</label>
                        <input
                          id="cloud-pwa-url"
                          class="input mono"
                          type="url"
                          style={{ fontSize: '0.8rem' }}
                          value={pwaUrl}
                          onInput={(e) => setPwaUrl((e.target as HTMLInputElement).value)}
                        />
                      </div>
                      <button type="button" class="btn sm" disabled={cloudBusy} onClick={() => void handleSavePWAURL()}>
                        Save URL
                      </button>
                    </div>

                    <div class="field-help" style={{ lineHeight: 1.4, marginTop: '0.35rem' }}>
                      Use the default Copperlit site or a trusted HTTPS copy that you host.
                    </div>
                  </details>
                </>
              )
            ) : (
              <>
                <div class="seg-mini" style={{ display: 'flex', width: '100%' }}>
                  <button
                    type="button"
                    class={cloudProvider === 'gdrive' ? 'active' : ''}
                    style={{ flex: 1, padding: '0.36rem 0.55rem', fontSize: '0.8rem' }}
                    onClick={() => setCloudProvider('gdrive')}
                  >
                    Google Drive (Recommended)
                  </button>
                  <button
                    type="button"
                    class={cloudProvider === 'gist' ? 'active' : ''}
                    style={{ flex: 1, padding: '0.36rem 0.55rem', fontSize: '0.8rem' }}
                    onClick={() => setCloudProvider('gist')}
                  >
                    GitHub Gist + Web PWA
                  </button>
                </div>

                {cloudProvider === 'gdrive' ? (
                  <form onSubmit={handleConnectGoogleDrive} style={{ display: 'flex', flexDirection: 'column', gap: '0.65rem' }}>
                    {!hasBuiltinGoogle && (
                      <div class="field">
                        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: '0.4rem', flexWrap: 'wrap' }}>
                          <label class="field-label" for="cloud-google-cid">Google OAuth Client ID (Desktop app)</label>
                          <button
                            type="button"
                            class="btn ghost sm"
                            style={{ fontSize: '0.78rem', color: 'var(--accent-fg)' }}
                            onClick={() => void api.openExternalURL('https://console.cloud.google.com/apis/credentials')}
                          >
                            Google Cloud Console ↗
                          </button>
                        </div>
                        <input
                          id="cloud-google-cid"
                          class="input mono"
                          placeholder="1234567890-abcdef.apps.googleusercontent.com"
                          value={googleClientId}
                          onInput={(e) => setGoogleClientId((e.target as HTMLInputElement).value)}
                        />
                        <label class="field-label" for="cloud-google-sec" style={{ marginTop: '0.35rem' }}>Client Secret (if issued by Google Cloud)</label>
                        <input
                          id="cloud-google-sec"
                          class="input mono"
                          type="password"
                          placeholder="Optional / Desktop OAuth client secret"
                          value={googleClientSecret}
                          onInput={(e) => setGoogleClientSecret((e.target as HTMLInputElement).value)}
                        />
                        <span class="field-help">
                          Create one free "Desktop app" OAuth client with Drive API enabled (<code style={{ color: 'var(--ink)' }}>drive.appdata</code> scope). Reuse the same Client ID in the Android app.
                        </span>
                      </div>
                    )}

                    {hasBuiltinGoogle && (
                      <details class="disclosure-inline">
                        <summary>Advanced: custom Google OAuth Client ID</summary>
                        <div class="field" style={{ marginTop: '0.55rem' }}>
                          <label class="field-label" for="cloud-google-cid-opt">Google OAuth Client ID</label>
                          <input
                            id="cloud-google-cid-opt"
                            class="input mono"
                            placeholder="Leave blank to use Copperlit default"
                            value={googleClientId}
                            onInput={(e) => setGoogleClientId((e.target as HTMLInputElement).value)}
                          />
                          <label class="field-label" for="cloud-google-sec-opt" style={{ marginTop: '0.35rem' }}>Client Secret (optional)</label>
                          <input
                            id="cloud-google-sec-opt"
                            class="input mono"
                            type="password"
                            placeholder="Optional client secret"
                            value={googleClientSecret}
                            onInput={(e) => setGoogleClientSecret((e.target as HTMLInputElement).value)}
                          />
                        </div>
                      </details>
                    )}

                    {cloudStatus?.lastError && (
                      <div style={{ padding: '0.55rem 0.7rem', borderRadius: '0.5rem', background: 'var(--overdue-bg)', color: 'var(--overdue-fg)', fontSize: '0.82rem' }}>
                        {cloudStatus.lastError}
                      </div>
                    )}

                    <button
                      type="submit"
                      class="btn primary"
                      disabled={cloudBusy || (!hasBuiltinGoogle && !googleClientId.trim() && !cloudStatus?.googleClientId)}
                    >
                      {cloudBusy ? 'Waiting for Google Sign-In…' : 'Sign in with Google Drive'}
                    </button>
                  </form>
                ) : (
                  <>
                    {appLink.startsWith('https://') && (
                      <div class="field">
                        <label class="field-label" for="mobile-app-link">Shareable web PWA link</label>
                        <div style={{ display: 'flex', gap: '0.45rem' }}>
                          <input
                            id="mobile-app-link"
                            class="input mono"
                            readOnly
                            value={appLink}
                            style={{ flex: 1, minWidth: 0 }}
                            onClick={(e) => e.currentTarget.select()}
                          />
                          <button type="button" class="btn sm" onClick={() => void copyText(appLink, 'App link')}>Copy link</button>
                          <button type="button" class="btn sm" onClick={() => void api.openExternalURL(appLink)}>Open app ↗</button>
                        </div>
                      </div>
                    )}
                    <form onSubmit={handleConnectCloud} style={{ display: 'flex', flexDirection: 'column', gap: '0.65rem' }}>
                      <div class="field">
                        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                          <label class="field-label" for="cloud-github-token">GitHub Personal Access Token (PAT)</label>
                          <button
                            type="button"
                            class="btn ghost sm"
                            style={{ fontSize: '0.78rem', color: 'var(--accent-fg)' }}
                            onClick={() => void api.openExternalURL('https://github.com/settings/tokens/new?scopes=gist&description=Copperlit+Sync')}
                          >
                            Create GitHub Token (gist) ↗
                          </button>
                        </div>
                        <input
                          id="cloud-github-token"
                          class="input mono"
                          type="password"
                          placeholder="ghp_... or github_pat_... (gist permission only)"
                          value={ghToken}
                          onInput={(e) => setGhToken((e.target as HTMLInputElement).value)}
                        />
                        <span class="field-help">Stored in the system keyring when available, with a local file as a fallback.</span>
                      </div>

                      <details class="disclosure-inline">
                        <summary>Advanced options (existing Gist or self-hosted URL)</summary>
                        <div class="form-grid" style={{ marginTop: '0.6rem' }}>
                          <div class="field">
                            <label class="field-label" for="cloud-gist-id">Existing Gist ID (optional)</label>
                            <input
                              id="cloud-gist-id"
                              class="input mono"
                              placeholder="Leave blank to auto-create/find"
                              value={gistId}
                              onInput={(e) => setGistId((e.target as HTMLInputElement).value)}
                            />
                          </div>
                          <div class="field">
                            <label class="field-label" for="cloud-pwa-url">Hosted Mobile App URL</label>
                            <input
                              id="cloud-pwa-url"
                              class="input mono"
                              type="url"
                              value={pwaUrl}
                              onInput={(e) => setPwaUrl((e.target as HTMLInputElement).value)}
                            />
                          </div>
                        </div>
                      </details>

                      {cloudStatus?.lastError && (
                        <div style={{ padding: '0.55rem 0.7rem', borderRadius: '0.5rem', background: 'var(--overdue-bg)', color: 'var(--overdue-fg)', fontSize: '0.82rem' }}>
                          {cloudStatus.lastError}
                        </div>
                      )}

                      <button type="submit" class="btn primary" disabled={cloudBusy}>
                        {cloudBusy ? 'Connecting & Syncing…' : 'Connect GitHub Gist Sync'}
                      </button>
                    </form>
                  </>
                )}
              </>
            )}
          </div>
        )}

        {tab === 'lan' && (
          <div style={{ display: 'flex', flexDirection: 'column', gap: '0.75rem' }}>
            <div class="toggle-row" style={{ paddingTop: '0.1rem' }}>
              <div>
                <div class="field-label">Enable LAN / Tailscale Live PC Server</div>
                <div class="field-help">Live remote control over local Wi-Fi or Tailscale. Queues offline changes automatically if connection drops.</div>
              </div>
              <input
                type="checkbox"
                checked={running}
                disabled={busy}
                onChange={(e) => void applyConfig((e.target as HTMLInputElement).checked, port)}
              />
            </div>

            <div style={{ display: 'flex', gap: '0.55rem', alignItems: 'flex-end' }}>
              <div class="field" style={{ flex: 1 }}>
                <label class="field-label">Port</label>
                <input
                  class="input mono"
                  type="number"
                  min={1024}
                  max={65535}
                  value={port}
                  onInput={(e) => setPort(Number((e.target as HTMLInputElement).value) || 18421)}
                />
              </div>
              <button
                type="button"
                class="btn"
                disabled={busy || (running && Math.max(1024, Math.min(65535, Math.round(Number(port) || 18421))) === status?.port)}
                onClick={() => void applyConfig(true, port)}
              >
                {running ? 'Apply Port' : 'Start on Port'}
              </button>
            </div>

            {status?.firewallActive && status.firewallCmd && (
              <div style={{ padding: '0.7rem 0.85rem', borderRadius: '0.65rem', background: 'var(--soon-bg)', border: '1px solid rgba(245, 158, 11, 0.35)', display: 'flex', flexDirection: 'column', gap: '0.45rem' }}>
                <div style={{ fontSize: '0.82rem', fontWeight: 700, color: 'var(--soon-fg)' }}>
                  ⚠ {status.firewallName} Detected
                </div>
                <div style={{ fontSize: '0.8rem', color: 'var(--ink-secondary)', lineHeight: 1.4 }}>
                  {status.firewallHint}
                </div>
                <div style={{ display: 'flex', gap: '0.4rem', alignItems: 'center' }}>
                  <input
                    class="input mono"
                    readOnly
                    value={status.firewallCmd}
                    style={{ flex: 1, fontSize: '0.78rem' }}
                    onClick={(e) => (e.target as HTMLInputElement).select()}
                  />
                  <button type="button" class="btn sm" onClick={() => void copyText(status.firewallCmd, `${status.firewallName} command`)}>
                    Copy
                  </button>
                </div>
              </div>
            )}

            {status?.lastError && (
              <div style={{ padding: '0.6rem 0.75rem', borderRadius: '0.55rem', background: 'var(--overdue-bg)', color: 'var(--overdue-fg)', fontSize: '0.84rem' }}>
                {status.lastError}
              </div>
            )}

            {running && status?.qrDataUrl ? (
              <div style={{ display: 'flex', flexDirection: 'column', gap: '0.75rem', alignItems: 'center', padding: '0.9rem', borderRadius: '0.75rem', background: 'var(--surface-2)', border: '1px solid var(--border-subtle)' }}>
                <img
                  src={status.qrDataUrl}
                  alt="Scan to open Copperlit Remote on phone"
                  style={{
                    width: '12.5rem',
                    height: '12.5rem',
                    borderRadius: '0.65rem',
                    background: '#ffffff',
                    padding: '0.45rem',
                  }}
                />
                <div style={{ fontSize: '0.82rem', color: 'var(--ink-secondary)', textAlign: 'center' }}>
                  Point your phone camera at this QR code to pair &amp; open directly on Wi-Fi / Tailscale.
                </div>

                <div style={{ width: '100%', display: 'flex', flexDirection: 'column', gap: '0.45rem' }}>
                  <div style={{ display: 'flex', gap: '0.4rem', alignItems: 'center' }}>
                    <input
                      class="input mono"
                      readOnly
                      value={pairUrl}
                      style={{ flex: 1, fontSize: '0.8rem' }}
                      onClick={(e) => (e.target as HTMLInputElement).select()}
                    />
                    <button type="button" class="btn sm" onClick={() => void copyText(pairUrl, 'Pair URL')}>
                      Copy Link
                    </button>
                  </div>

                  <div style={{ display: 'flex', gap: '0.4rem', alignItems: 'center', justifyContent: 'space-between', flexWrap: 'wrap' }}>
                    <span style={{ fontSize: '0.82rem', color: 'var(--ink-secondary)' }}>
                      Token: <strong class="mono" style={{ color: 'var(--ink)' }}>{token}</strong>
                    </span>
                    <div style={{ display: 'flex', gap: '0.35rem' }}>
                      <button type="button" class="btn sm" onClick={() => void copyText(token, 'Pairing Token')}>
                        Copy Token
                      </button>
                      <button type="button" class="btn sm" disabled={busy} onClick={() => void handleRegenerateToken()}>
                        ↻ New Token
                      </button>
                    </div>
                  </div>

                  {status.altUrls && status.altUrls.length > 0 && (
                    <div style={{ fontSize: '0.76rem', color: 'var(--ink-muted)', marginTop: '0.15rem' }}>
                      Other network IPs (e.g. Tailscale / secondary Wi-Fi):
                      <div style={{ display: 'flex', gap: '0.35rem', flexWrap: 'wrap', marginTop: '0.25rem' }}>
                        {status.altUrls.map((u) => (
                          <button
                            key={u}
                            type="button"
                            class="btn sm"
                            style={{ fontSize: '0.72rem', fontFamily: 'var(--font-mono)' }}
                            onClick={() => void copyText(u, 'Alternate URL')}
                            title="Copy alternate pair link"
                          >
                            {u.replace('http://', '').split('/?')[0]} ⧉
                          </button>
                        ))}
                      </div>
                    </div>
                  )}
                </div>
              </div>
            ) : (
              <div style={{ padding: '1rem', borderRadius: '0.7rem', background: 'var(--surface-2)', border: '1px solid var(--border-subtle)', color: 'var(--ink-secondary)', fontSize: '0.85rem', textAlign: 'center' }}>
                Turn on the LAN server above to generate a live Wi-Fi / Tailscale QR code.
              </div>
            )}
          </div>
        )}
      </div>
    </div>
  );
}
