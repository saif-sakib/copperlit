const assert = require('node:assert/strict');
const test = require('node:test');
const { clearLegacyLanSettings, mergeSnapshots } = require('../docs/sync.js');

test('upgrading a paired phone keeps saved history and its local timer', () => {
  const session = { clientId: 'phone', minutes: 30, studyDate: '2025-01-02' };
  const topic = { id: 'topic:custom', totalMinutes: 30 };
  const tombstone = { entityType: 'session', entityKey: 'deleted', deletedAt: '2025-01-02T12:00:00Z' };
  const timer = { kind: 'topic', key: topic.id, elapsedMs: 20000, startedAt: Date.now(), rev: 3 };
  const snapshot = { studyTopics: [topic], studySessions: [session], tombstones: [tombstone], timerState: timer };
  const db = {
    mode: 'lan',
    lanToken: 'legacy-token',
    lanTimerPending: true,
    pendingLanQueue: { sessions: [session], topics: [topic], deletedSessionClientIds: ['deleted'] },
    localTimer: { ...timer },
    snapshot,
    lastSyncSummary: 'Connected to PC',
  };

  clearLegacyLanSettings(db);

  assert.deepEqual(db, {
    setupDismissed: true,
    localTimer: timer,
    snapshot,
    lastSyncAt: '',
    lastSyncSummary: '',
    lastSyncError: '',
  });
});

test('cloud sync keeps phone history and respects desktop deletions', () => {
  const kept = { clientId: 'phone', minutes: 30, studyDate: '2025-01-02' };
  const deleted = { clientId: 'deleted', minutes: 20, studyDate: '2025-01-02' };
  const tombstone = { entityType: 'session', entityKey: 'deleted', deletedAt: new Date().toISOString() };
  const result = mergeSnapshots(
    { studySessions: [kept, deleted] },
    { studySessions: [kept], tombstones: [tombstone] },
    'phone',
  );
  assert.deepEqual(result.studySessions, [kept]);
  assert.deepEqual(result.tombstones, [tombstone]);
});
