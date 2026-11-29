const assert = require('node:assert/strict');
const test = require('node:test');
const { mergeLANSessionHistory } = require('../docs/sync.js');

test('a LAN refresh preserves phone history outside the desktop recent-session list', () => {
  const phoneSession = { clientId: 'phone', minutes: 30, studyDate: '2025-01-02' };
  const localCopy = { clientId: 'desktop', minutes: 14 };
  const desktopSession = { clientId: 'desktop', minutes: 15 };
  const result = mergeLANSessionHistory(
    { studySessions: [phoneSession, localCopy] },
    { stats: { recentSessions: [desktopSession] } },
  );
  assert.deepEqual(result.studySessions, [desktopSession, phoneSession]);
});

test('LAN applies desktop deletions and retains the markers for future sync', () => {
  const deleted = { clientId: 'deleted', minutes: 20 };
  const tombstone = { entityType: 'session', entityKey: 'deleted', deletedAt: '2025-01-02T12:00:00Z' };
  const result = mergeLANSessionHistory(
    { studySessions: [deleted] },
    { stats: { recentSessions: [] }, sessionTombstones: [tombstone] },
  );
  assert.deepEqual(result.studySessions, []);
  assert.deepEqual(result.tombstones, [tombstone]);
  const next = mergeLANSessionHistory(result, { stats: { recentSessions: [deleted] } });
  assert.deepEqual(next.studySessions, []);
});
