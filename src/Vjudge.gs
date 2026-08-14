/**
 * Vjudge.gs — signs in to Vjudge with your own account and reads your own
 * submission history, so problems you attempted there but never solved land in
 * the tracker.
 *
 * Vjudge publishes no official API. This drives the same endpoints the website
 * uses, so it can break if Vjudge changes them — when that happens the sync
 * reports it and carries on with Codeforces.
 *
 * Your password is kept in UserProperties: private to your Google account and
 * this script, never written into a cell, so sharing the spreadsheet does not
 * share your login. Anyone who can open the Apps Script editor as you can still
 * read it, so use a password you do not reuse elsewhere.
 */

const VJ_BASE = 'https://vjudge.net';

function showVjudgeLogin() {
  const html = HtmlService.createHtmlOutputFromFile('VjudgeLogin')
    .setWidth(360).setHeight(300);
  SpreadsheetApp.getUi().showModalDialog(html, 'Connect Vjudge account');
}

/** Called from the dialog. Verifies the login before storing anything. */
function vjudgeSaveCredentials(username, password) {
  const user = String(username || '').trim();
  const pass = String(password || '');
  if (!user || !pass) return { ok: false, message: 'Both fields are required.' };

  try {
    vjudgeLogin_(user, pass);                 // throws if Vjudge rejects it
  } catch (e) {
    return { ok: false, message: e.message };
  }

  const props = PropertiesService.getUserProperties();
  props.setProperty(PROP.VJ_USER, user);
  props.setProperty(PROP.VJ_PASS, pass);
  return { ok: true, message: 'Connected as ' + user + '.' };
}

function vjudgeDisconnect() {
  const props = PropertiesService.getUserProperties();
  props.deleteProperty(PROP.VJ_USER);
  props.deleteProperty(PROP.VJ_PASS);
  CacheService.getUserCache().remove('vjCookie');
  toast_('Vjudge account disconnected and password deleted.', 'Vjudge', 6);
}

function vjudgeStatusLine_() {
  const user = PropertiesService.getUserProperties().getProperty(PROP.VJ_USER);
  return user
    ? 'Vjudge: connected as ' + user + '.'
    : 'Vjudge: not connected (🚀 CF Tracker → Connect Vjudge account).';
}

function vjudgeHandle_() {
  return PropertiesService.getUserProperties().getProperty(PROP.VJ_USER) || '';
}

// ---------------------------------------------------------------------------

/** Signs in and returns the session cookie header. */
function vjudgeLogin_(user, pass) {
  const res = UrlFetchApp.fetch(VJ_BASE + '/user/login', {
    method: 'post',
    payload: { username: user, password: pass },
    followRedirects: false,
    muteHttpExceptions: true
  });

  const body = String(res.getContentText() || '').trim();
  if (res.getResponseCode() !== 200 || !/^success$/i.test(body)) {
    throw new Error(body && body.length < 120
      ? 'Vjudge said: ' + body
      : 'Vjudge rejected the login (HTTP ' + res.getResponseCode() + ').');
  }

  const raw = res.getAllHeaders()['Set-Cookie'];
  const cookies = (raw === undefined) ? [] : [].concat(raw);
  const jar = cookies.map(function (c) { return String(c).split(';')[0]; })
                     .filter(function (c) { return c.indexOf('=') > 0; });
  if (!jar.length) throw new Error('Vjudge returned no session cookie.');
  return jar.join('; ');
}

/** Cached session, so a sync does not log in over and over. */
function vjudgeSession_() {
  const cache = CacheService.getUserCache();
  const hit = cache.get('vjCookie');
  if (hit) return hit;

  const props = PropertiesService.getUserProperties();
  const user = props.getProperty(PROP.VJ_USER);
  const pass = props.getProperty(PROP.VJ_PASS);
  if (!user || !pass) throw new Error('no account connected');

  const cookie = vjudgeLogin_(user, pass);
  cache.put('vjCookie', cookie, 900);           // 15 minutes
  return cookie;
}

/**
 * Your Vjudge submissions, classified per row by their own verdict text, so a
 * change to the endpoint's filtering cannot turn "unsolved" into a false import.
 * @return {{solved: Object, tried: Object}} keyed by "contestId#INDEX"
 */
function vjudgeAttempts_() {
  const cookie = vjudgeSession_();
  const user = vjudgeHandle_();
  const solved = {}, tried = {};
  const PAGE = 500;

  for (let page = 0; page < 6; page++) {
    const url = VJ_BASE + '/status/data?draw=1&start=' + (page * PAGE) +
                '&length=' + PAGE + '&un=' + encodeURIComponent(user) +
                '&OJId=All&probNum=&res=0&language=&orderBy=run_id';
    const res = UrlFetchApp.fetch(url, {
      muteHttpExceptions: true,
      headers: { 'Cookie': cookie, 'Accept': 'application/json' }
    });
    if (res.getResponseCode() !== 200) throw new Error('HTTP ' + res.getResponseCode());

    let rows;
    try { rows = JSON.parse(res.getContentText()).data || []; }
    catch (e) { throw new Error('unexpected response'); }
    if (!rows.length) break;

    rows.forEach(function (r) {
      // Codeforces only: other judges have no rating to colour or chart.
      if (String(r.oj || '').toLowerCase() !== 'codeforces') return;
      const m = String(r.probNum || '').match(/^(\d+)([A-Z][0-9]?)$/i);
      if (!m) return;
      const key = m[1] + '#' + m[2].toUpperCase();
      tried[key] = true;
      if (/accepted/i.test(r.status || '')) solved[key] = true;
    });

    if (rows.length < PAGE) break;
    Utilities.sleep(300);
  }
  return { solved: solved, tried: tried };
}
