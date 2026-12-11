'use strict';
// Reverse tunnel, so a customer's server needs no VPN and no open ports.
//
// The customer's server (site) dials OUT to the central server (hub) and keeps a few idle sockets
// open. When the hub needs to talk to the site it takes one idle socket and speaks ordinary HTTP over
// it, exactly as if it had connected to the site. The site feeds each socket straight into its own web
// server, so everything the hub already does (API calls, video, WebSockets) works unchanged.
const net = require('node:net');
const http = require('node:http');
const https = require('node:https');

// ---------------------------------------------------------------- hub side
const idle = new Map(); // siteId -> Set<socket> waiting to be used
const waiting = new Map(); // siteId -> [callback] for requests that arrived before a socket did
const lastSeen = new Map();

function accept(socket, siteId) {
  socket.write('HTTP/1.1 101 Switching Protocols\r\nUpgrade: giv-tunnel\r\nConnection: Upgrade\r\n\r\n');
  socket.setKeepAlive(true, 30000);
  socket.setNoDelay(true);
  lastSeen.set(siteId, Date.now());
  const waiter = (waiting.get(siteId) || []).shift();
  if (waiter) return waiter(null, socket);
  const set = idle.get(siteId) || idle.set(siteId, new Set()).get(siteId);
  set.add(socket);
  socket.on('error', () => socket.destroy());
  socket.on('close', () => set.delete(socket));
}

/** Hand an idle socket to cb(err, socket); waits a few seconds if the site is still opening more. */
function take(siteId, cb) {
  const set = idle.get(siteId);
  while (set && set.size) {
    const s = set.values().next().value; // oldest first
    set.delete(s);
    if (!s.destroyed && s.writable) { s.removeAllListeners('error'); s.removeAllListeners('close'); lastSeen.set(siteId, Date.now()); return cb(null, s); }
  }
  const list = waiting.get(siteId) || waiting.set(siteId, []).get(siteId);
  const entry = (err, s) => { clearTimeout(timer); cb(err, s); };
  const timer = setTimeout(() => {
    const i = list.indexOf(entry);
    if (i >= 0) list.splice(i, 1);
    cb(new Error('tunnel offline'));
  }, 5000);
  list.push(entry);
}

const idleCount = siteId => (idle.get(siteId) || new Set()).size;
const seenAt = siteId => lastSeen.get(siteId) || 0;

// ---------------------------------------------------------------- site side
const POOL = 6; // idle sockets kept open towards the hub
const ROTATE_MS = 4 * 60 * 1000; // replace unused sockets so a silently dead one never lingers
const client = { server: null, cfg: null, token: '', idle: 0, pending: 0, error: '', since: 0, backoff: 0, timer: null };

function fill() {
  if (!client.cfg) return;
  while (client.idle + client.pending < POOL) open();
}

function retryLater() {
  if (client.timer || !client.cfg) return;
  client.backoff = Math.min(60000, (client.backoff || 2000) * 2);
  client.timer = setTimeout(() => { client.timer = null; fill(); }, client.backoff);
  client.timer.unref();
}

function open() {
  const cfg = client.cfg;
  let u;
  try { u = new URL(cfg.url); } catch { client.error = 'ที่อยู่เซิร์ฟเวอร์กลางไม่ถูกต้อง'; return; }
  const secure = u.protocol === 'https:';
  client.pending++;
  let settled = false;
  const done = () => { if (!settled) { settled = true; client.pending--; } };
  const rq = (secure ? https : http).request({
    hostname: u.hostname, port: Number(u.port) || (secure ? 443 : 80), method: 'GET',
    path: u.pathname.replace(/\/+$/, '') + '/api/tunnel', timeout: 15000,
    headers: { Connection: 'Upgrade', Upgrade: 'giv-tunnel', Authorization: 'Bearer ' + client.token },
  });
  rq.on('upgrade', (res, socket, head) => {
    done();
    client.idle++;
    client.error = ''; client.backoff = 0; client.since = client.since || Date.now();
    socket.setKeepAlive(true, 30000);
    socket.setNoDelay(true);
    let used = false;
    const release = () => { if (!used) { used = true; client.idle--; fill(); } };
    socket.once('data', release); // the hub is using it: open a replacement
    socket.on('close', () => { release(); if (!client.idle) { client.since = 0; retryLater(); } });
    socket.on('error', () => socket.destroy());
    setTimeout(() => { if (!used) socket.destroy(); }, ROTATE_MS).unref();
    client.server.emit('connection', socket); // from here on the site's own web server serves it
    if (head && head.length) socket.unshift(head);
  });
  rq.on('response', res => {
    done(); res.resume();
    client.error = res.statusCode === 401 || res.statusCode === 403 ? 'เซิร์ฟเวอร์กลางไม่รู้จักเครื่องนี้ (ถูกลบหรือกุญแจเปลี่ยน)' : `เซิร์ฟเวอร์กลางตอบ ${res.statusCode}`;
    retryLater();
  });
  rq.on('timeout', () => rq.destroy(new Error('timeout')));
  rq.on('error', e => { done(); client.error = `เชื่อมต่อเซิร์ฟเวอร์กลางไม่ได้ (${e.code || e.message})`; retryLater(); });
  rq.end();
}

/** (Re)start dialling the hub, or stop when cfg is null. cfg = { url } */
function connect(server, cfg, token) {
  client.server = server; client.cfg = cfg; client.token = token;
  client.error = ''; client.backoff = 0;
  if (client.timer) { clearTimeout(client.timer); client.timer = null; }
  if (cfg) fill();
}

const clientStatus = () => ({ url: client.cfg ? client.cfg.url : '', connected: client.idle > 0, error: client.error, since: client.since });

module.exports = { accept, take, idleCount, seenAt, connect, clientStatus };
