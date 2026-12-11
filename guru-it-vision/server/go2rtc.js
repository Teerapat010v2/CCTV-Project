'use strict';
// Keeps go2rtc's stream list in step with our devices, through go2rtc's local HTTP API.
const BASE = (process.env.GIV_GO2RTC_URL || 'http://127.0.0.1:11984').replace(/\/+$/, '');
const PREFIX = 'cam_';

const applied = new Map(); // stream name -> src we last pushed
let chain = Promise.resolve();

async function call(method, path) {
  const res = await fetch(BASE + path, { method, signal: AbortSignal.timeout(5000) });
  if (!res.ok) {
    const body = await res.text().catch(() => '');
    throw new Error(`${method} ${path.split('&src=')[0]} -> ${res.status} ${body.slice(0, 120)}`);
  }
  return res;
}

async function listStreams() {
  const res = await call('GET', '/api/streams');
  return (await res.json()) || {};
}

async function alive() {
  try { await listStreams(); return true; } catch { return false; }
}

const query = src => [].concat(src).map(s => '&src=' + encodeURIComponent(s)).join(''); // one or several sources

async function doSync(desired) {
  const existing = await listStreams();
  for (const name of Object.keys(existing)) {
    if (name.startsWith(PREFIX) && !(name in desired)) {
      await call('DELETE', '/api/streams?src=' + encodeURIComponent(name)).catch(e => console.error('[go2rtc]', e.message));
      applied.delete(name);
    }
  }
  for (const [name, src] of Object.entries(desired)) {
    const q = query(src);
    if (name in existing && applied.get(name) === q) continue;
    try {
      if (name in existing) await call('DELETE', '/api/streams?src=' + encodeURIComponent(name));
      await call('PUT', `/api/streams?name=${encodeURIComponent(name)}${q}`);
      applied.set(name, q);
    } catch (e) {
      // go2rtc may create the stream but fail to persist its config; accept it if it now exists.
      const now = await listStreams().catch(() => ({}));
      if (name in now) applied.set(name, q);
      else console.error('[go2rtc]', e.message);
    }
  }
}

// Serialised so overlapping saves never race each other.
function sync(desired) {
  chain = chain.then(() => doSync(desired)).catch(e => console.error('[go2rtc] sync failed:', e.message));
  return chain;
}

module.exports = { BASE, sync, alive };
