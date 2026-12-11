'use strict';
// Keeps the live (SD) stream of every camera connected inside go2rtc, so opening Live view does not
// have to wait for go2rtc to dial the camera first. It reads go2rtc's local MP4 stream and throws
// the bytes away: no extra process, almost no CPU, traffic stays inside this machine.
const http = require('node:http');

const workers = new Map(); // stream name -> { req, timer, stopped }

function start(base, name, w) {
  if (w.stopped) return;
  const u = new URL(`${base}/api/stream.mp4?src=${encodeURIComponent(name)}`);
  const req = http.get({ host: u.hostname, port: u.port, path: u.pathname + u.search }, res => {
    if (res.statusCode !== 200) { res.resume(); return retry(base, name, w, 30000); }
    res.on('data', () => {}); // discard
    res.on('end', () => retry(base, name, w, 5000));
    res.on('error', () => retry(base, name, w, 10000));
  });
  req.on('error', () => retry(base, name, w, 15000));
  w.req = req;
}

function retry(base, name, w, ms) {
  if (w.stopped) return;
  clearTimeout(w.timer);
  w.timer = setTimeout(() => start(base, name, w), ms);
  w.timer.unref();
}

function sync(base, names) {
  const want = new Set(names);
  for (const [name, w] of workers) {
    if (want.has(name)) continue;
    w.stopped = true;
    clearTimeout(w.timer);
    if (w.req) w.req.destroy();
    workers.delete(name);
  }
  for (const name of want) {
    if (workers.has(name)) continue;
    const w = { stopped: false };
    workers.set(name, w);
    start(base, name, w);
  }
}

function stopAll() { sync('', []); }

module.exports = { sync, stopAll };
