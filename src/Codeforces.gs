/**
 * Codeforces.gs — the public Codeforces API. Retries on rate limits, pages
 * through submissions, and never swallows a real error.
 */

function cfGet_(path) {
  let lastErr = 'unknown error';
  for (let attempt = 0; attempt < 4; attempt++) {
    if (attempt > 0) Utilities.sleep(1200 * attempt);

    let code = 0, body = '';
    try {
      const res = UrlFetchApp.fetch(CF_BASE + path, { muteHttpExceptions: true });
      code = res.getResponseCode();
      body = res.getContentText();
    } catch (e) {
      lastErr = 'network: ' + e.message;
      continue;                                   // transient — worth another go
    }

    let json = null;
    try { json = JSON.parse(body); } catch (e) { json = null; }
    if (code === 200 && json && json.status === 'OK') return json.result;

    lastErr = (json && json.comment) ? json.comment : ('HTTP ' + code);
    // Rate limits and 5xx are worth retrying; a wrong handle never is.
    if (!/limit exceeded|^HTTP 5|temporarily/i.test(lastErr)) break;
  }
  throw new Error('Codeforces API: ' + lastErr);
}

/** user.status is paginated — pull it all so old submissions are not missed. */
function cfSubmissions_(handle) {
  const PAGE = 5000;
  let all = [], from = 1;
  while (from <= 100000) {
    const batch = cfGet_('/api/user.status?handle=' + encodeURIComponent(handle) +
                         '&from=' + from + '&count=' + PAGE);
    all = all.concat(batch);
    if (batch.length < PAGE) break;
    from += PAGE;
    Utilities.sleep(400);
  }
  return all;
}

/** Contest name must match the include list and dodge the exclude list. */
function contestMatches_(name, cfg) {
  for (let i = 0; i < cfg.exclude.length; i++) {
    if (name.indexOf(cfg.exclude[i]) !== -1) return false;
  }
  for (let j = 0; j < cfg.include.length; j++) {
    if (name.indexOf(cfg.include[j]) !== -1) return true;
  }
  return false;
}
