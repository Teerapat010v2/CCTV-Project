'use strict';
// Guru IT Vision - web server. No external dependencies (Node >= 18).
//
// Every install is a "site" server (cameras on its own LAN). Any install can also act as the
// central hub: it lists remote sites (other installs, reached over VPN) and proxies their API and
// video under /s/<siteId>/..., authenticating to them with each site's hub token.
const http = require('node:http');
const https = require('node:https');
const net = require('node:net');
const tls = require('node:tls');
const fs = require('node:fs');
const path = require('node:path');
const crypto = require('node:crypto');

const store = require('./store');
const auth = require('./auth');
const brands = require('./brands');
const go2rtc = require('./go2rtc');
const audit = require('./audit');
const discovery = require('./discover');
const rtsp = require('./rtsp');
const deviceinfo = require('./deviceinfo');
const camctl = require('./camctl');
const recorder = require('./recorder');
const warmer = require('./warmer');
const detect = require('./detect');
const events = require('./events');
const updater = require('./updater');
const tunnel = require('./tunnel');
const os = require('node:os');
const { spawn } = require('node:child_process');
const pkg = require('../package.json');

const PORT = Number(process.env.GIV_PORT) || 18080;
const LISTEN = process.env.GIV_LISTEN || '0.0.0.0';
const TRUST_PROXY = process.env.GIV_TRUST_PROXY === '1';
const PUBLIC_DIR = path.join(__dirname, '..', 'public');
const MAX_BODY = 64 * 1024;
const LOCAL = 'local';
const SITE_RE = /^\/s\/([a-z0-9-]{1,40})(\/.*)$/;
const HUB = Object.freeze({ username: 'hub', role: 'admin', sites: ['*'], hub: true });

const MIME = {
  '.html': 'text/html; charset=utf-8', '.js': 'text/javascript; charset=utf-8', '.css': 'text/css; charset=utf-8',
  '.svg': 'image/svg+xml', '.png': 'image/png', '.ico': 'image/x-icon', '.json': 'application/json',
};

// ---------------------------------------------------------------- helpers
class HttpError extends Error {
  constructor(status, message) { super(message); this.status = status; }
}
const fail = (status, message) => { throw new HttpError(status, message); };

function send(res, status, body, headers = {}) {
  res.writeHead(status, { 'Content-Type': 'application/json; charset=utf-8', 'Cache-Control': 'no-store', ...headers });
  res.end(body === undefined ? '' : JSON.stringify(body));
}

function readJson(req) {
  return new Promise((resolve, reject) => {
    const chunks = [];
    let size = 0;
    req.on('data', c => {
      size += c.length;
      if (size > MAX_BODY) { reject(new HttpError(413, 'ข้อมูลใหญ่เกินไป')); req.destroy(); } else chunks.push(c);
    });
    req.on('end', () => {
      if (!chunks.length) return resolve({});
      try {
        const v = JSON.parse(Buffer.concat(chunks).toString('utf8'));
        resolve(v && typeof v === 'object' ? v : {});
      } catch { reject(new HttpError(400, 'รูปแบบข้อมูลไม่ถูกต้อง')); }
    });
    req.on('error', reject);
  });
}

function sameOrigin(req) {
  const origin = req.headers.origin;
  if (!origin) return true;
  try { return new URL(origin).host === req.headers.host; } catch { return false; }
}

// Forwarded headers are believed only when they come from the HTTPS proxy on this same machine
// (Caddy, see enable-https.sh); anyone on the LAN could otherwise fake them.
const fromLocalProxy = req => ['127.0.0.1', '::1', '::ffff:127.0.0.1'].includes(req.socket.remoteAddress);
const isSecure = req => (fromLocalProxy(req) && req.headers['x-forwarded-proto'] === 'https') || process.env.GIV_COOKIE_SECURE === '1';
function clientIp(req) {
  const xff = req.headers['x-forwarded-for'];
  if (xff && (TRUST_PROXY || fromLocalProxy(req))) {
    const ips = String(xff).split(',').map(s => s.trim()).filter(Boolean);
    if (ips.length) return ips[ips.length - 1].replace(/^::ffff:/, ''); // the address Caddy itself saw
  }
  return (req.socket.remoteAddress || '?').replace(/^::ffff:/, '');
}
const isMutating = req => req.method !== 'GET' && req.method !== 'HEAD';

function safeEqual(a, b) {
  const x = Buffer.from(String(a));
  const y = Buffer.from(String(b));
  return x.length === y.length && crypto.timingSafeEqual(x, y);
}

function securityHeaders(res) {
  res.setHeader('X-Content-Type-Options', 'nosniff');
  res.setHeader('X-Frame-Options', 'SAMEORIGIN');
  res.setHeader('Referrer-Policy', 'same-origin');
  res.setHeader('Content-Security-Policy',
    "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; " +
    "media-src 'self' blob:; connect-src 'self' ws: wss:; frame-ancestors 'self'");
}

// ---------------------------------------------------------------- who is calling
function principal(req) {
  const user = auth.userFromRequest(req);
  if (user) return user;
  const h = String(req.headers.authorization || '');
  if (h.startsWith('Bearer ')) {
    const token = store.hubToken();
    if (token && safeEqual(h.slice(7).trim(), token)) return HUB;
  }
  return null;
}

function siteAllowed(user, siteId) {
  if (user.role === 'admin') return true;
  const s = Array.isArray(user.sites) ? user.sites : [];
  return s.includes('*') || s.includes(siteId);
}

// Which site-scoped calls a role may make (same rule for this server and for remote sites).
function siteActionAllowed(method, pathname, role) {
  const viewerOk = method === 'GET' && (
    pathname === '/api/cameras' || pathname === '/api/health' ||
    pathname === '/api/stream.m3u8' || pathname.startsWith('/api/hls/') ||
    pathname === '/api/recordings' || pathname === '/api/recordings/file' || pathname === '/api/recordings/export' ||
    pathname === '/api/events' || pathname === '/api/events/thumb' || pathname === '/api/detect/live');
  if (viewerOk) return true;
  if (role !== 'admin') return false;
  return pathname === '/api/brands' || pathname === '/api/devices' || pathname === '/api/storage' || pathname === '/api/ai' || pathname === '/api/detect/zone' || pathname === '/api/update' || /^\/api\/update\/(check|apply)$/.test(pathname) || /^\/api\/devices\/(test|discover|set-ip|activate|[a-f0-9]{8}|[a-f0-9]{8}\/info|[a-f0-9]{8}\/(?:set-codec|camera))$/.test(pathname);
}

// ---------------------------------------------------------------- cameras on this server
const streamBase = (deviceId, ch) => `cam_${deviceId}_${ch}`;

function desiredStreams() {
  const out = {};
  for (const d of store.devices()) {
    if (d.enabled === false) continue;
    // Don't let go2rtc keep retrying a wrong password (it would lock the camera's account).
    if ((loginState.get(d.id) || {}).result === 'bad-password') continue;
    const n = brands.channelCount(d);
    for (let c = 1; c <= n; c++) {
      const b = streamBase(d.id, c);
      out[b + '_main'] = brands.viewSource(brands.url(d, c, 'main'));
      out[b + '_sub'] = brands.viewSource(brands.url(d, c, 'sub'));
      out[b + '_talk'] = brands.talkSources(d, c);
    }
  }
  return out;
}

const online = new Map(); // deviceId -> true/false

function cameraList() {
  const out = [];
  for (const d of store.devices()) {
    if (d.enabled === false) continue;
    const n = brands.channelCount(d);
    for (let c = 1; c <= n; c++) {
      out.push({
        id: streamBase(d.id, c), deviceId: d.id, channel: c,
        name: n > 1 ? `${d.name} · CH${c}` : d.name,
        site: d.site || '', online: online.has(d.id) ? online.get(d.id) : null,
        problem: deviceProblem(d),
        codecMain: (loginState.get(d.id) || {}).codecMain || '',
        codecSub: (loginState.get(d.id) || {}).codecSub || '',
      });
    }
  }
  return out;
}

function cameraName(stream) {
  const base = stream.replace(/_(main|sub|talk)$/, '');
  const c = cameraList().find(x => x.id === base);
  return c ? c.name : stream;
}

function publicDevice(d) {
  const { pass, ...rest } = d;
  return { ...rest, hasPassword: !!pass, online: online.has(d.id) ? online.get(d.id) : null, problem: deviceProblem(d) };
}

function tcpCheck(host, port, timeout = 3000) {
  return new Promise(resolve => {
    const s = net.connect({ host, port });
    const done = ok => { s.destroy(); resolve(ok); };
    s.setTimeout(timeout, () => done(false));
    s.once('connect', () => done(true));
    s.once('error', () => done(false));
  });
}

// Camera login state (RTSP). A wrong password is NOT retried automatically: repeated failures
// make many cameras lock their account. It is checked again only after the device is edited.
const loginState = new Map(); // deviceId -> { result, at }
const RECHECK_OK_MS = 10 * 60 * 1000;
const RECHECK_ERR_MS = 2 * 60 * 1000;

async function checkLogin(d) {
  const src = brands.url(d, 1, 'main');
  if (!/^rtsps?:/i.test(src)) return;
  const prev = loginState.get(d.id);
  const age = prev ? Date.now() - prev.at : Infinity;
  if (prev && (prev.result === 'bad-password' || prev.result === 'not-found')) return;
  if (prev && prev.result === 'ok' && age < RECHECK_OK_MS) return;
  if (prev && age < RECHECK_ERR_MS) return;
  const r = await rtsp.check(src);
  const state = { result: r.result, at: Date.now(), codecMain: r.codec || '', codecSub: r.codec || '' };
  const subSrc = brands.url(d, 1, 'sub');
  if (r.result === 'ok' && subSrc !== src) {
    const s = await rtsp.check(subSrc);
    if (s.result === 'ok') state.codecSub = s.codec || '';
  }
  loginState.set(d.id, state);
  if (!prev || prev.result !== r.result) resync(); // a bad-password camera is left out of go2rtc
}

// Reads model/serial/firmware/stream settings from the camera and keeps them on the device record.
// Only runs after an RTSP login with the same credentials worked, to avoid failed-login lockouts.
async function refreshInfo(id) {
  const d = store.devices().find(x => x.id === id);
  if (!d || !d.host) return null;
  const login = loginState.get(id);
  if (!login || login.result !== 'ok') return null;
  const info = await deviceinfo.read(d, { hint: d.pathMain || '' });
  const fresh = store.devices().find(x => x.id === id); // may have changed meanwhile
  if (!fresh) return null;
  const merged = {
    ...fresh,
    info: { ...(fresh.info || {}), ...info, codecMain: login.codecMain || '', codecSub: login.codecSub || '', fetchedAt: new Date().toISOString() },
  };
  store.setDevices(store.devices().map(x => (x.id === id ? merged : x)));
  return merged;
}

// Moves a camera to a new fixed IP, then follows it: the saved device address is updated once the
// camera answers at the new address.
async function changeCameraIp(d, b, who) {
  const ip = String(b.ip || '').trim();
  if (!discovery.localRanges().some(r => (discovery.hostsOf(r.cidr) || []).includes(ip))) {
    fail(400, 'IP ใหม่ต้องอยู่ในวงเดียวกับเซิร์ฟเวอร์ (' + discovery.localRanges().map(r => r.cidr).join(', ') + ')');
  }
  if (ip === d.host) fail(400, 'กล้องใช้ IP นี้อยู่แล้ว');
  if (store.devices().some(x => x.id !== d.id && x.host === ip)) fail(409, 'มีอุปกรณ์อื่นในระบบใช้ IP นี้แล้ว');
  if (await tcpCheck(ip, 80) || await tcpCheck(ip, 554)) fail(409, 'มีเครื่องอื่นในเครือข่ายใช้ IP นี้อยู่ — เลือก IP อื่น');
  await cameraAct(d, 'network', b);
  let up = false;
  for (let i = 0; i < 20 && !up; i++) { // up to ~60 s for the camera to come back
    await new Promise(r => setTimeout(r, 3000));
    up = await tcpCheck(ip, d.port || 554) || await tcpCheck(ip, 80);
  }
  audit.log({ type: 'settings', ...who, action: `camera ip ${d.host} -> ${ip} ${up ? 'ok' : 'no answer'}` });
  if (!up) fail(502, 'สั่งเปลี่ยน IP แล้ว แต่กล้องยังไม่ตอบที่ ' + ip + ' — รอสักครู่แล้วลองสแกนหากล้องใหม่');
  const moved = { ...d, host: ip };
  store.setDevices(store.devices().map(x => (x.id === d.id ? moved : x)));
  await checkDevice(moved);
  resync();
  return { ok: true, ip };
}

// Runs a camera-control action (server/camctl.js) with the camera's saved login; errors become HTTP 502.
async function cameraAct(d, action, body) {
  try { return await camctl.act(d, action, body); } catch (e) { return fail(502, e.message); }
}

// After a stream change the camera restarts its encoder: wait, then recheck the login, restart the
// stream and re-read the camera information.
async function afterCameraChange(d) {
  await new Promise(r => setTimeout(r, 2500));
  await checkDevice(d);
  resync();
  return (await refreshInfo(d.id)) || d;
}

// For "auto" devices without a known path yet, find it now (one login attempt per path at most,
// and it stops at the first wrong-password answer).
async function autoDetect(d) {
  if (d.brand !== 'auto' || d.pathMain) return null;
  const parts = brands.rtspParts(d);
  const r = await rtsp.detect(parts.base);
  if (r.result === 'ok') {
    d.pathMain = r.pathMain;
    d.pathSub = r.pathSub;
    loginState.set(d.id, { result: 'ok', at: Date.now(), codecMain: r.codecMain, codecSub: r.codecSub });
  } else if (r.result === 'bad-password' || r.result === 'not-found') {
    loginState.set(d.id, { result: r.result, at: Date.now() });
  }
  return r;
}

async function checkDevice(d) {
  const t = brands.target(d);
  online.set(d.id, t ? await tcpCheck(t.host, t.port) : false);
  if (online.get(d.id) && d.enabled !== false) await checkLogin(d).catch(() => {});
  // Cameras added before details were collected get them once, automatically.
  if ((loginState.get(d.id) || {}).result === 'ok' && !(d.info && d.info.fetchedAt)) await refreshInfo(d.id).catch(() => {});
}

function deviceProblem(d) {
  if (online.get(d.id) === false) return 'offline';
  const l = loginState.get(d.id);
  if (l && (l.result === 'bad-password' || l.result === 'not-found')) return l.result;
  return null;
}

// Cameras to record: every enabled channel with recording on (not ones with a wrong password).
// FFmpeg reads go2rtc's local re-stream of the chosen quality.
function recordWanted() {
  const out = new Map();
  for (const d of store.devices()) {
    if (d.enabled === false || d.record === false) continue;
    const ls = loginState.get(d.id) || {};
    if (ls.result === 'bad-password') continue;
    const q = d.recordQuality === 'sub' ? 'sub' : 'main';
    const n = brands.channelCount(d);
    for (let c = 1; c <= n; c++) {
      const camId = streamBase(d.id, c);
      out.set(camId, { src: `${camId}_${q}`, codec: n === 1 ? (q === 'sub' ? ls.codecSub : ls.codecMain) || '' : '' });
    }
  }
  return out;
}

// Live SD streams kept connected for instant Live view (single cameras; NVR channels are left
// on-demand to spare the recorder's uplink). Turn off with GIV_KEEP_WARM=0.
function warmWanted() {
  if (process.env.GIV_KEEP_WARM === '0') return [];
  const out = [];
  for (const d of store.devices()) {
    if (d.enabled === false || brands.channelCount(d) !== 1) continue;
    if ((loginState.get(d.id) || {}).result === 'bad-password') continue;
    out.push(`${streamBase(d.id, 1)}_sub`);
  }
  return out;
}

// Cameras the AI watches (SD stream).
function detectWanted() {
  const out = new Map();
  for (const d of store.devices()) {
    if (d.enabled === false || d.detect === false || (loginState.get(d.id) || {}).result === 'bad-password') continue;
    for (let c = 1; c <= brands.channelCount(d); c++) out.set(streamBase(d.id, c), `${streamBase(d.id, c)}_sub`);
  }
  return out;
}

const resync = () => go2rtc.sync(desiredStreams()).then(() => {
  detect.sync(detectWanted());
  recorder.sync(recordWanted());
  warmer.sync(go2rtc.BASE, warmWanted());
}).catch(e => console.error('[resync]', e.message));

// ---------------------------------------------------------------- remote sites
const siteOnline = new Map(); // siteId -> true/false
const SITE_ID_RE = /^[a-f0-9]{8}$/;

// Agent whose sockets come from the site's reverse tunnel (one socket per request, no pooling).
const tunnelAgents = new Map();
function tunnelAgent(siteId) {
  if (!tunnelAgents.has(siteId)) {
    const agent = new http.Agent({ keepAlive: false });
    agent.createConnection = (_o, done) => tunnel.take(siteId, done);
    tunnelAgents.set(siteId, agent);
  }
  return tunnelAgents.get(siteId);
}

// A site is reached directly (URL over VPN / LAN) or, when it dialled in, through its reverse tunnel.
function remoteReq(site, o, cb) {
  const { u, secure, port, prefix } = remoteTarget(site);
  const opts = { hostname: u.hostname, port, method: o.method, path: prefix + o.path, headers: o.headers, timeout: o.timeout };
  if (site.tunnel) return http.request({ ...opts, agent: tunnelAgent(site.id) }, cb);
  return (secure ? https : http).request(opts, cb);
}

// fetch-like GET returning { ok, status, json() }
function siteFetch(site, p, timeout = 5000) {
  return new Promise((resolve, reject) => {
    const rq = remoteReq(site, { method: 'GET', path: p, headers: { authorization: 'Bearer ' + site.token }, timeout }, r => {
      const chunks = [];
      r.on('data', c => chunks.push(c));
      r.on('end', () => {
        const body = Buffer.concat(chunks);
        resolve({ ok: r.statusCode >= 200 && r.statusCode < 300, status: r.statusCode, json: async () => JSON.parse(body.toString('utf8')) });
      });
      r.on('error', reject);
    });
    rq.on('timeout', () => rq.destroy(new Error('timeout')));
    rq.on('error', reject);
    rq.end();
  });
}

async function checkSite(site) {
  if (site.tunnel && !tunnel.idleCount(site.id)) { siteOnline.set(site.id, false); return; }
  try {
    const r = await siteFetch(site, '/api/health', 4000);
    siteOnline.set(site.id, r.ok);
  } catch {
    siteOnline.set(site.id, false);
  }
}

// Camera names of remote sites, for readable audit entries (cached 60 s).
const remoteCams = new Map(); // siteId -> { at, list }
async function remoteCameraName(site, stream) {
  let c = remoteCams.get(site.id);
  if (!c || Date.now() - c.at > 60000) {
    const r = await siteFetch(site, '/api/cameras', 4000);
    c = { at: Date.now(), list: r.ok ? await r.json() : [] };
    remoteCams.set(site.id, c);
  }
  const base = stream.replace(/_(main|sub)$/, '');
  const cam = (c.list || []).find(x => x.id === base);
  return cam ? cam.name : stream;
}

function siteSummary(s) {
  return { id: s.id, name: s.name, local: false, online: siteOnline.has(s.id) ? siteOnline.get(s.id) : null };
}

function normalizeSite(input, prev) {
  const name = String(input.name || '').trim().slice(0, 60);
  if (!name) fail(400, 'กรุณาใส่ชื่อพื้นที่');
  if (prev && prev.tunnel) return { ...prev, name };
  let url;
  try { url = new URL(String(input.url || '').trim()); } catch { fail(400, 'URL ไม่ถูกต้อง เช่น http://10.77.0.2:18080'); }
  if (!/^https?:$/.test(url.protocol) || url.username || url.password) fail(400, 'URL ต้องขึ้นต้นด้วย http:// หรือ https://');
  const token = String(input.token || '').trim() || (prev && prev.token) || '';
  if (!/^giv_[A-Za-z0-9_-]{20,}$/.test(token)) fail(400, 'กุญแจเชื่อมต่อไม่ถูกต้อง (ขึ้นต้นด้วย giv_)');
  return {
    id: prev ? prev.id : crypto.randomBytes(4).toString('hex'),
    name,
    url: url.origin + url.pathname.replace(/\/+$/, ''),
    token,
    ...(prev && prev.tunnel ? { tunnel: true, url: prev.url } : {}),
  };
}

function remoteTarget(site) {
  const u = new URL(site.tunnel ? 'http://tunnel.invalid' : site.url);
  const secure = u.protocol === 'https:';
  return { u, secure, port: Number(u.port) || (secure ? 443 : 80), prefix: u.pathname.replace(/\/+$/, '') };
}

function proxyRemote(req, res, site, pathAndQuery) {
  const headers = { authorization: 'Bearer ' + site.token, accept: req.headers.accept || '*/*' };
  for (const k of ['content-type', 'content-length', 'range']) if (req.headers[k]) headers[k] = req.headers[k];
  const up = remoteReq(site, { method: req.method, path: pathAndQuery, headers, timeout: 15000 }, r => {
    if (r.statusCode === 401) { // never pass a remote 401 through: it would log the user out here
      r.resume();
      return send(res, 502, { error: 'กุญแจเชื่อมต่อพื้นที่นี้ไม่ถูกต้อง' });
    }
    const h = {};
    for (const k of ['content-type', 'content-length', 'cache-control', 'content-range', 'accept-ranges', 'content-disposition']) {
      if (r.headers[k]) h[k] = r.headers[k];
    }
    res.writeHead(r.statusCode || 502, h);
    r.pipe(res);
  });
  up.on('timeout', () => up.destroy(new Error('timeout')));
  res.on('close', () => up.destroy());
  up.on('error', () => {
    if (!res.headersSent) send(res, 502, { error: `เชื่อมต่อ "${site.name}" ไม่ได้ (ออฟไลน์?)` });
    else res.destroy();
  });
  req.pipe(up);
}

// ---------------------------------------------------------------- go2rtc (this server)
function proxyLocalStream(req, res, targetPath) {
  const u = new URL(go2rtc.BASE);
  const up = http.request({
    host: u.hostname, port: u.port || 80, method: 'GET', path: targetPath,
    headers: { accept: req.headers.accept || '*/*' },
  }, r => {
    const h = {};
    for (const k of ['content-type', 'content-length', 'cache-control']) if (r.headers[k]) h[k] = r.headers[k];
    res.writeHead(r.statusCode || 502, h);
    r.pipe(res);
  });
  up.on('error', () => {
    if (!res.headersSent) send(res, 502, { error: 'เชื่อมต่อระบบสตรีมไม่ได้' });
    else res.destroy();
  });
  res.on('close', () => up.destroy());
  up.end();
}

// ---------------------------------------------------------------- websocket (live video)
function pipeUpgrade(req, socket, head, target) {
  if (target.tunnelSite) { // already-connected socket from the site's reverse tunnel
    return tunnel.take(target.tunnelSite, (err, up) => {
      if (err) return socket.destroy();
      up.on('error', () => socket.destroy());
      socket.on('close', () => up.destroy());
      up.on('close', () => socket.destroy());
      start(up);
    });
  }
  const up = target.secure
    ? tls.connect({ host: target.host, port: target.port, servername: target.host })
    : net.connect(target.port, target.host);
  const close = () => { up.destroy(); socket.destroy(); };
  up.on('error', close);
  up.on('close', close);
  socket.on('close', close);
  up.once(target.secure ? 'secureConnect' : 'connect', () => start(up));
  function start(up) {
    const lines = [`GET ${target.path} HTTP/1.1`, `Host: ${target.hostHeader}`];
    if (target.authorization) lines.push(`Authorization: ${target.authorization}`);
    for (const k of ['upgrade', 'connection', 'sec-websocket-key', 'sec-websocket-version', 'sec-websocket-extensions', 'sec-websocket-protocol']) {
      if (req.headers[k]) lines.push(`${k}: ${req.headers[k]}`);
    }
    up.write(lines.join('\r\n') + '\r\n\r\n');
    if (head && head.length) up.write(head);
    up.pipe(socket);
    socket.pipe(up);
  }
}

function handleUpgrade(req, socket, head) {
  const reject = (code, text) => socket.end(`HTTP/1.1 ${code} ${text}\r\nConnection: close\r\nContent-Length: 0\r\n\r\n`);
  socket.on('error', () => socket.destroy());
  let url;
  try { url = new URL(req.url, 'http://local'); } catch { return reject(400, 'Bad Request'); }
  const m = url.pathname.match(SITE_RE);
  if (url.pathname === '/api/tunnel') { // a customer server dialling in
    const h = String(req.headers.authorization || '');
    const tok = h.startsWith('Bearer ') ? h.slice(7).trim() : '';
    const site = tok && store.sites().find(s => s.tunnel && safeEqual(s.token, tok));
    if (!site) return reject(401, 'Unauthorized');
    return tunnel.accept(socket, site.id);
  }
  const siteId = m ? m[1] : LOCAL;
  const rest = m ? m[2] : url.pathname;
  if (rest !== '/api/ws') return reject(404, 'Not Found');
  if (!sameOrigin(req)) return reject(403, 'Forbidden');
  const me = principal(req);
  if (!me) return reject(401, 'Unauthorized');
  if (!siteAllowed(me, siteId)) return reject(403, 'Forbidden');
  const src = url.searchParams.get('src') || '';
  const path = `/api/ws?src=${encodeURIComponent(src)}`;
  // speaking through a camera is for administrators
  const talk = src.endsWith('_talk');
  if (talk && me.role !== 'admin') return reject(403, 'Forbidden');

  if (siteId === LOCAL) {
    if (!Object.hasOwn(desiredStreams(), src)) return reject(404, 'Not Found');
    if (!me.hub) audit.log({ type: talk ? 'talk' : 'view', user: me.username, ip: clientIp(req), site: LOCAL, siteName: store.settings().siteName, stream: src, camera: cameraName(src) });
    const u = new URL(go2rtc.BASE);
    return pipeUpgrade(req, socket, head, { host: u.hostname, port: Number(u.port) || 80, hostHeader: u.host, path, secure: false });
  }

  const site = store.sites().find(s => s.id === siteId);
  if (!site) return reject(404, 'Not Found');
  if (!/^cam_[a-f0-9]{8}_\d{1,2}_(main|sub|talk)$/.test(src)) return reject(404, 'Not Found');
  const entry = { type: talk ? 'talk' : 'view', user: me.username, ip: clientIp(req), site: site.id, siteName: site.name, stream: src };
  remoteCameraName(site, src).then(camera => audit.log({ ...entry, camera }), () => audit.log(entry));
  const t = remoteTarget(site);
  pipeUpgrade(req, socket, head, {
    host: t.u.hostname, port: t.port, hostHeader: t.u.host, path: t.prefix + path, secure: t.secure,
    authorization: 'Bearer ' + site.token, tunnelSite: site.tunnel ? site.id : null,
  });
}

// ---------------------------------------------------------------- API
async function login(req, res) {
  const ip = clientIp(req);
  const body = await readJson(req);
  if (auth.isLocked(ip)) fail(429, 'ใส่รหัสผิดหลายครั้ง กรุณารอ 5 นาที');
  auth.recordFail(ip); // counted before the slow check so a burst of parallel tries cannot all slip through; cleared on success
  const username = String(body.username || '').trim().toLowerCase().slice(0, 32);
  const user = store.findUser(username);
  const ok = await auth.verifyPassword(String(body.password || ''), user && user.hash);
  if (!user || !ok) {
    audit.log({ type: 'login-failed', user: username, ip });
    fail(401, 'ชื่อผู้ใช้หรือรหัสผ่านไม่ถูกต้อง');
  }
  auth.clearFails(ip);
  audit.log({ type: 'login', user: user.username, ip });
  send(res, 200, { ok: true }, { 'Set-Cookie': auth.sessionCookie(user, isSecure(req)) });
}

const adminCount = list => list.filter(u => u.role === 'admin').length;

function normalizeUserSites(input) {
  if (!Array.isArray(input)) return [];
  const known = new Set([LOCAL, ...store.sites().map(s => s.id)]);
  if (input.includes('*')) return ['*'];
  return [...new Set(input.map(String).filter(id => known.has(id)))];
}
const publicUser = u => ({ username: u.username, role: u.role, sites: u.role === 'admin' ? ['*'] : (u.sites || []) });

// ---------------------------------------------------------------- joining a hub (pairing)
const PAIR_ALPHABET = 'ABCDEFGHJKLMNPQRSTUVWXYZ23456789'; // no 0/O/1/I
const pairFails = new Map(); // ip -> { n, until }
const newPairCode = () => Array.from(crypto.randomBytes(8), b => PAIR_ALPHABET[b % 32]).join('').replace(/^(.{4})/, '$1-');
const cleanCode = s => String(s || '').toUpperCase().replace(/[^A-Z0-9]/g, '').replace(/^(.{4})/, '$1-');

// A customer server presents the one-time code and its own key; the hub adds it as a tunnel site.
async function pairSite(req, res) {
  const ip = clientIp(req);
  const f = pairFails.get(ip);
  if (f && f.n >= 10 && Date.now() < f.until) fail(429, 'ใส่รหัสผิดหลายครั้ง กรุณารอ 5 นาที');
  const b = await readJson(req);
  const code = cleanCode(b.code);
  const list = store.pairs().filter(c => c.expires > Date.now());
  const hit = list.find(c => safeEqual(c.code, code));
  const token = String(b.token || '').trim();
  if (!hit || !/^giv_[A-Za-z0-9_-]{20,}$/.test(token)) {
    pairFails.set(ip, { n: (f && Date.now() < f.until ? f.n : 0) + 1, until: Date.now() + 5 * 60 * 1000 });
    fail(400, 'รหัสเชื่อมต่อไม่ถูกต้องหรือหมดอายุ');
  }
  pairFails.delete(ip);
  const site = { id: crypto.randomBytes(4).toString('hex'), name: hit.name, url: 'http://tunnel.invalid', token, tunnel: true };
  store.setSites([...store.sites().filter(s => s.token !== token), site]);
  store.setPairs(list.filter(c => c !== hit));
  audit.log({ type: 'site-add', user: 'pairing', ip, site: site.id, siteName: site.name });
  return send(res, 200, { ok: true, name: site.name });
}

// Is there really a camera behind this device? Reachable port, then a real RTSP login. For single cameras,
// if the brand's own stream path is not found, try other brands' paths and suggest the one that works.
async function probeDevice(d) {
  const t = brands.target(d);
  const reachable = t ? await tcpCheck(t.host, t.port) : false;
  // Log in for real so a wrong password shows up now. For single cameras, if the brand's own
  // stream path is not found, try the known paths of other brands and suggest the one that works.
  let login = 'skipped';
  let fix = null;
  let codecMain = '';
  let codecSub = '';
  const parts = brands.rtspParts(d);
  if (reachable && parts && d.channels === 1) {
    const r = await rtsp.detect(parts.base, d.brand === 'auto' ? d.pathMain : parts.main, d.brand === 'auto' ? d.pathSub : parts.sub);
    login = r.result;
    if (r.result === 'ok') {
      codecMain = r.codecMain;
      codecSub = r.codecSub;
      const brandPathOk = d.brand !== 'auto' && r.pathMain === parts.main;
      if (!brandPathOk) fix = { brand: 'auto', pathMain: r.pathMain, pathSub: r.pathSub, label: r.label };
    }
  } else if (reachable) {
    const src = brands.url(d, 1, 'main');
    if (/^rtsps?:/i.test(src)) {
      const r = await rtsp.check(src);
      login = r.result;
      codecMain = r.codec || '';
    }
  }
  return { reachable, login, fix, codecMain, codecSub, host: t && t.host, port: t && t.port };
}

// Refuse to save an address that is not a camera: it could not record or show anything.
async function requireCamera(d) {
  const pr = await probeDevice(d);
  const where = `${pr.host}:${pr.port}`;
  if (!pr.reachable) fail(422, `เชื่อมต่อ ${where} ไม่ได้ — IP นี้อาจไม่ใช่กล้อง หรือกล้องปิดอยู่ (ยังไม่บันทึก)`);
  if (pr.login === 'bad-password') fail(422, 'ชื่อผู้ใช้หรือรหัสผ่านกล้องไม่ถูกต้อง');
  if (['not-found', 'error', 'unreachable'].includes(pr.login)) fail(422, `${where} ตอบกลับแต่ไม่ใช่กล้อง (หาช่องภาพ RTSP ไม่เจอ) จึงไม่บันทึก`);
}

async function api(req, res, url, me) {
  const p = url.pathname;
  const m = req.method;

  if (!me) {
    if (p === '/api/public' && m === 'GET') return send(res, 200, { appName: store.settings().appName, version: pkg.version });
    if (p === '/api/login' && m === 'POST') return login(req, res);
    if (p === '/api/pair' && m === 'POST') return pairSite(req, res);
    if (p === '/api/logout' && m === 'POST') return send(res, 200, { ok: true }, { 'Set-Cookie': auth.clearCookie() });
    me = principal(req);
    if (!me) fail(401, 'กรุณาเข้าสู่ระบบ');
  }
  const who = { user: me.username, ip: clientIp(req) };

  // ---- this server's cameras (also what a hub calls on us)
  const localScoped = p === '/api/cameras' || p === '/api/stream.m3u8' || p.startsWith('/api/hls/') ||
    p === '/api/brands' || p.startsWith('/api/devices') || p.startsWith('/api/recordings') || p === '/api/storage' || p.startsWith('/api/events') || p === '/api/detect/live' || p === '/api/ai' || p === '/api/detect/zone';
  if (localScoped) {
    if (!siteAllowed(me, LOCAL)) fail(403, 'ไม่มีสิทธิ์ดูพื้นที่นี้');
    if (!siteActionAllowed(m, p, me.role)) fail(403, 'เฉพาะผู้ดูแลระบบ');
  }
  if (p === '/api/cameras' && m === 'GET') return send(res, 200, cameraList());
  if (p === '/api/health' && m === 'GET') return send(res, 200, { ok: true, streamEngine: await go2rtc.alive(), version: pkg.version });
  if (p === '/api/stream.m3u8' && m === 'GET') {
    if (!Object.hasOwn(desiredStreams(), url.searchParams.get('src') || '')) fail(404, 'ไม่พบกล้อง');
    return proxyLocalStream(req, res, p + url.search);
  }
  if (p.startsWith('/api/hls/') && m === 'GET') return proxyLocalStream(req, res, p + url.search);
  if ((p === '/go2rtc/video-stream.js' || p === '/go2rtc/video-rtc.js') && m === 'GET') {
    return proxyLocalStream(req, res, p.replace('/go2rtc', ''));
  }

  // ---- real-time detection boxes (server-sent events)
  if (p === '/api/detect/live' && m === 'GET') {
    const cam = url.searchParams.get('cam') || '';
    if (!cameraList().some(c => c.id === cam)) fail(404, 'ไม่พบกล้อง');
    res.writeHead(200, { 'Content-Type': 'text/event-stream', 'Cache-Control': 'no-store', 'X-Accel-Buffering': 'no' });
    const push = msg => res.write(`data: ${JSON.stringify(msg)}\n\n`);
    const stop = detect.watch(cam, `${cam}_sub`, push);
    if (typeof stop === 'string') { push({ error: stop }); return res.end(); }
    const keepAlive = setInterval(() => res.write(': ping\n\n'), 5000);
    res.on('close', () => { clearInterval(keepAlive); stop(); });
    return;
  }

  // ---- detection zone of one camera (admin): polygon in fractions of the picture, null = whole picture
  if (p === '/api/detect/zone') {
    const zones = { ...(store.settings().aiZones || {}) };
    if (m === 'GET') {
      const cam = url.searchParams.get('cam') || '';
      return send(res, 200, { zone: zones[cam] || null });
    }
    if (m !== 'PUT') fail(405, 'Method Not Allowed');
    const b = await readJson(req);
    const cam = String(b.cam || '');
    if (!cameraList().some(c => c.id === cam)) fail(404, 'ไม่พบกล้อง');
    if (b.zone === null) delete zones[cam];
    else if (detect.validZone(b.zone)) zones[cam] = b.zone.map(([x, y]) => [Math.round(x * 10000) / 10000, Math.round(y * 10000) / 10000]);
    else fail(400, 'โซนไม่ถูกต้อง ต้องมี 3 จุดขึ้นไป');
    store.setSettings({ aiZones: zones });
    detect.setZones(zones);
    audit.log({ type: 'settings', ...who, action: `ai zone ${cam}` });
    return send(res, 200, { zone: zones[cam] || null });
  }

  // ---- AI model level (admin): fast / balanced / accurate
  if (p === '/api/ai') {
    if (m === 'PUT') {
      const b = await readJson(req);
      const err = detect.setProfile(String(b.profile || ''));
      if (err) fail(400, err);
      store.setSettings({ aiProfile: String(b.profile) });
      audit.log({ type: 'settings', ...who, action: `ai ${b.profile}` });
      detect.sync(detectWanted());
    } else if (m !== 'GET') fail(405, 'Method Not Allowed');
    return send(res, 200, detect.status());
  }

  // ---- AI detection events
  if (p === '/api/events' && m === 'GET') {
    const from = Date.parse(url.searchParams.get('from'));
    const to = Date.parse(url.searchParams.get('to'));
    if (!from || !to || to <= from || to - from > 8 * 86400000) fail(400, 'ช่วงเวลาไม่ถูกต้อง');
    const cam = url.searchParams.get('cam');
    const labels = String(url.searchParams.get('labels') || '').split(',').filter(Boolean);
    const all = cameraList();
    const names = Object.fromEntries(all.map(c => [c.id, c.name]));
    const list = events.search(cam ? [cam] : all.map(c => c.id), from, to, labels)
      .map(e => ({ ...e, camera: names[e.cam] || e.cam }));
    return send(res, 200, { events: list, ai: detect.status() });
  }
  if (p === '/api/events/thumb' && m === 'GET') {
    const file = events.thumbPath(url.searchParams.get('cam') || '', url.searchParams.get('name') || '');
    if (!file) fail(400, 'ไฟล์ไม่ถูกต้อง');
    return serveFileRange(req, res, file, 'image/jpeg');
  }

  // ---- recordings (playback) and storage
  if (p.startsWith('/api/recordings') || p === '/api/storage') return recordingsApi(req, res, url, me, who);

  if (p === '/api/brands' && m === 'GET') return send(res, 200, brands.list());
  if (p === '/api/devices' && m === 'GET') return send(res, 200, store.devices().map(publicDevice));
  if (p === '/api/devices' && m === 'POST') {
    const body = await readJson(req);
    const d = brands.normalize(body, null);
    if (d.host && store.devices().some(x => x.host === d.host && x.port === d.port)) fail(409, `มีกล้อง ${d.host} อยู่ในระบบแล้ว`);
    // Never save an address that is not a camera: it could not record or show anything.
    await requireCamera(d);
    await autoDetect(d);
    store.setDevices([...store.devices(), d]);
    audit.log({ type: 'device-add', ...who, site: LOCAL, device: d.name });
    await checkDevice(d);
    resync();
    let withInfo = await refreshInfo(d.id).catch(() => null);
    // Bulk add: use the name set inside the camera (e.g. "Front Gate") when there is one.
    const camName = withInfo && withInfo.info && String(withInfo.info.deviceName || '').trim().slice(0, 60);
    if (body.autoName && camName && !/^(ip ?camera|ipc|camera ?0*1|nvr|dvr)$/i.test(camName)) {
      withInfo = { ...withInfo, name: camName };
      store.setDevices(store.devices().map(x => (x.id === d.id ? { ...x, name: camName } : x)));
    }
    return send(res, 201, publicDevice(withInfo || d));
  }
  if (p === '/api/devices/test' && m === 'POST') {
    const b = await readJson(req);
    const prev = b.id ? store.devices().find(x => x.id === b.id) : null;
    return send(res, 200, await probeDevice(brands.normalize(b, prev)));
  }
  // set the first password of a factory-fresh Hikvision camera (admin)
  if (p === '/api/devices/activate' && m === 'POST') {
    const b = await readJson(req);
    const ip = String(b.ip || '').trim();
    const pw = String(b.password || '');
    if (!discovery.localRanges().some(r => (discovery.hostsOf(r.cidr) || []).includes(ip))) {
      fail(400, 'เซิร์ฟเวอร์เข้าถึง IP นี้ไม่ได้ (กล้องต้องอยู่วงเดียวกับเซิร์ฟเวอร์) — ใช้โปรแกรม SADP ของ Hikvision ตั้งรหัสแทน');
    }
    if (!/^(?=.*[A-Za-z])(?=.*\d)[\x21-\x7e]{8,16}$/.test(pw)) fail(400, 'รหัสผ่านต้องยาว 8–16 ตัว มีตัวอักษรและตัวเลข (ห้ามเว้นวรรค)');
    const r = await deviceinfo.activateHikvision(ip, pw);
    audit.log({ type: 'settings', ...who, action: `camera activate ${ip} ${r}` });
    if (r === 'already') fail(409, 'กล้องนี้ตั้งรหัสผ่านไปแล้ว — ถ้าลืมรหัสต้องรีเซ็ตที่ตัวกล้อง');
    if (r !== 'ok' && !(await camctl.createFirstUser(ip, pw))) {
      if (r === 'unreachable') fail(502, 'ติดต่อกล้องที่ IP นี้ไม่ได้');
      fail(502, 'กล้องรุ่นนี้ไม่ยอมให้ตั้งรหัสแรกจากภายนอก — ใช้โปรแกรมตั้งรหัสของยี่ห้อ (Hikvision: SADP, Dahua: ConfigTool, UNV: EZTools) หรือหน้าเว็บของกล้อง แล้วค่อยเพิ่มกล้องที่นี่');
    }
    return send(res, 200, { ok: true });
  }
  // change a Dahua camera's IP into this server's network (admin)
  if (p === '/api/devices/set-ip' && m === 'POST') {
    const b = await readJson(req);
    const mac = String(b.mac || '').trim();
    const ip = String(b.ip || '').trim();
    const gateway = String(b.gateway || '').trim();
    if (!/^([0-9a-f]{2}[:-]){5}[0-9a-f]{2}$/i.test(mac)) fail(400, 'MAC ของกล้องไม่ถูกต้อง');
    if (!b.password) fail(400, 'กรุณาใส่รหัสผ่านกล้อง');
    const range = discovery.localRanges().find(r => (discovery.hostsOf(r.cidr) || []).includes(ip));
    if (!range) fail(400, 'IP ใหม่ต้องอยู่ในวงเดียวกับเซิร์ฟเวอร์ (' + discovery.localRanges().map(r => r.cidr).join(', ') + ')');
    if (!/^\d+\.\d+\.\d+\.\d+$/.test(gateway)) fail(400, 'Gateway ไม่ถูกต้อง');
    const bits = Number(range.cidr.split('/')[1]);
    const mask = [24, 16, 8, 0].map(s => ((0xffffffff << (32 - bits)) >>> s) & 255).join('.');
    const ok = await discovery.dhipSetIp({ mac: mac.replace(/-/g, ':'), ip, mask, gateway, user: String(b.user || 'admin'), password: String(b.password) });
    audit.log({ type: 'settings', ...who, action: `camera ip ${mac} -> ${ip} ${ok ? 'ok' : 'failed'}` });
    if (!ok) fail(502, 'กล้องไม่เปลี่ยน IP — เช็กรหัสผ่าน (ถ้ากล้องยังไม่ตั้งรหัสผ่านครั้งแรกให้ตั้งก่อน) หรือเปลี่ยนด้วย ConfigTool ของ Dahua');
    return send(res, 200, { ok: true, ip });
  }
  if (p === '/api/devices/discover' && m === 'POST') {
    const b = await readJson(req);
    const found = await discovery.discover({ cidr: b.cidr ? String(b.cidr) : undefined });
    const added = new Set(store.devices().map(d => d.host).filter(Boolean));
    return send(res, 200, {
      ranges: b.cidr ? [String(b.cidr)] : discovery.localRanges().map(r => r.cidr),
      devices: found.map(x => ({ ...x, added: added.has(x.ip) })),
    });
  }
  let mm = p.match(/^\/api\/devices\/([a-f0-9]{8})\/info$/);
  if (mm && m === 'POST') {
    const d = store.devices().find(x => x.id === mm[1]);
    if (!d) fail(404, 'ไม่พบอุปกรณ์');
    await checkDevice(d);
    const login = loginState.get(d.id);
    if (!login || login.result !== 'ok') {
      fail(409, login && login.result === 'bad-password'
        ? 'อ่านข้อมูลไม่ได้: รหัสผ่านกล้องไม่ถูกต้อง'
        : 'อ่านข้อมูลไม่ได้: ยังเข้าสู่ระบบกล้องไม่ได้ (กล้องออฟไลน์?)');
    }
    const updated = await refreshInfo(d.id);
    return send(res, 200, publicDevice(updated || d));
  }
  mm = p.match(/^\/api\/devices\/([a-f0-9]{8})\/set-codec$/);
  if (mm && m === 'POST') {
    const d = store.devices().find(x => x.id === mm[1]);
    if (!d) fail(404, 'ไม่พบอุปกรณ์');
    await checkDevice(d);
    const login = loginState.get(d.id);
    if (!login || login.result !== 'ok') fail(409, 'ตั้งค่าไม่ได้: ยังเข้าสู่ระบบกล้องไม่ได้ (รหัสผ่านผิดหรือกล้องออฟไลน์)');
    const done = await cameraAct(d, 'h264');
    return send(res, 200, { ...done, device: publicDevice(await afterCameraChange(d)) });
  }
  mm = p.match(/^\/api\/devices\/([a-f0-9]{8})\/camera$/);
  if (mm) {
    const d = store.devices().find(x => x.id === mm[1]);
    if (!d) fail(404, 'ไม่พบอุปกรณ์');
    if (m === 'GET') {
      try { return send(res, 200, await camctl.getAll(d)); } catch (e) { fail(502, e.message); }
    }
    if (m === 'POST') {
      const b = await readJson(req);
      const act = String(b.action || '');
      if (act === 'network') return send(res, 200, await changeCameraIp(d, b, who));
      await cameraAct(d, act, b);
      if (act === 'password') {
        // the server logs in with the saved password: keep it in step with the camera
        store.setDevices(store.devices().map(x => (x.id === d.id ? { ...x, pass: String(b.password) } : x)));
        audit.log({ type: 'settings', ...who, action: `camera password changed ${d.name || d.id}` });
        await checkDevice({ ...d, pass: String(b.password) });
        resync();
      }
      // a stream change restarts the encoder; reboot and PTZ do not need a refresh
      if (act === 'stream') return send(res, 200, { ok: true, device: publicDevice(await afterCameraChange(d)) });
      return send(res, 200, { ok: true });
    }
  }
  mm = p.match(/^\/api\/devices\/([a-f0-9]{8})$/);
  if (mm) {
    const list = store.devices();
    const prev = list.find(x => x.id === mm[1]);
    if (!prev) fail(404, 'ไม่พบอุปกรณ์');
    if (m === 'PUT') {
      const d = brands.normalize(await readJson(req), prev);
      if (d.host !== prev.host || d.port !== prev.port) await requireCamera(d); // moved to another address
      if (prev.info && prev.host === d.host) d.info = prev.info;
      loginState.delete(d.id); // edited: check the (maybe new) password again
      await autoDetect(d);
      store.setDevices(store.devices().map(x => (x.id === d.id ? d : x))); // re-read: the list may have changed during the awaits above
      audit.log({ type: 'device-edit', ...who, site: LOCAL, device: d.name });
      await checkDevice(d);
      resync();
      const withInfo = await refreshInfo(d.id).catch(() => null);
      return send(res, 200, publicDevice(withInfo || d));
    }
    if (m === 'DELETE') {
      store.setDevices(list.filter(x => x.id !== prev.id));
      audit.log({ type: 'device-delete', ...who, site: LOCAL, device: prev.name });
      online.delete(prev.id);
      loginState.delete(prev.id);
      resync();
      return send(res, 200, { ok: true });
    }
  }

  // Everything below is for people signed in to this server, not for a hub calling in.
  if (me.hub) fail(403, 'ไม่อนุญาต');

  if (p === '/api/me' && m === 'GET') {
    const s = store.settings();
    return send(res, 200, { username: me.username, role: me.role, appName: s.appName, siteName: s.siteName, version: pkg.version });
  }
  if (p === '/api/me/password' && m === 'POST') {
    const b = await readJson(req);
    if (!(await auth.verifyPassword(String(b.current || ''), me.hash))) fail(400, 'รหัสผ่านเดิมไม่ถูกต้อง');
    const hash = await auth.hashPassword(auth.validatePassword(b.password));
    store.setUsers(store.users().map(u => (u.username === me.username ? { ...u, hash, ver: (u.ver || 0) + 1 } : u)));
    audit.log({ type: 'password-change', ...who });
    return send(res, 200, { ok: true }, { 'Set-Cookie': auth.sessionCookie(store.findUser(me.username), isSecure(req)) });
  }

  // Sites the user may open: this server first, then remote sites.
  if (p === '/api/sites' && m === 'GET') {
    const all = [{ id: LOCAL, name: store.settings().siteName, local: true, online: true }, ...store.sites().map(siteSummary)];
    return send(res, 200, all.filter(s => siteAllowed(me, s.id)));
  }

  // ---- admin only
  if (me.role !== 'admin') fail(403, 'เฉพาะผู้ดูแลระบบ');

  // ---- hub: one-time codes for customers to join (admin)
  if (p === '/api/pair-codes' && m === 'GET') return send(res, 200, store.pairs().filter(c => c.expires > Date.now()));
  if (p === '/api/pair-codes' && m === 'POST') {
    const name = String((await readJson(req)).name || '').trim().slice(0, 60);
    if (!name) fail(400, 'กรุณาใส่ชื่อพื้นที่');
    const c = { code: newPairCode(), name, expires: Date.now() + 7 * 24 * 3600 * 1000 };
    store.setPairs([...store.pairs().filter(x => x.expires > Date.now()), c]);
    audit.log({ type: 'site-add', ...who, siteName: name });
    return send(res, 201, c);
  }
  let pc = p.match(/^\/api\/pair-codes\/([A-Z0-9-]{9})$/);
  if (pc && m === 'DELETE') { store.setPairs(store.pairs().filter(c => c.code !== pc[1])); return send(res, 200, { ok: true }); }

  // ---- customer server: join a hub (admin)
  if (p === '/api/connect' && m === 'GET') {
    const h = store.settings().hub;
    return send(res, 200, { hub: h ? h.url : '', name: h ? h.name : '', ...tunnel.clientStatus() });
  }
  if (p === '/api/connect' && m === 'POST') {
    const b = await readJson(req);
    let u;
    try { u = new URL(String(b.hub || '').trim()); } catch { fail(400, 'ที่อยู่เซิร์ฟเวอร์กลางไม่ถูกต้อง เช่น https://cctv.example.com'); }
    if (!/^https?:$/.test(u.protocol) || u.username || u.password) fail(400, 'ที่อยู่เซิร์ฟเวอร์กลางต้องขึ้นต้นด้วย http:// หรือ https://');
    const base = u.origin + u.pathname.replace(/\/+$/, '');
    const token = store.hubToken() || store.newHubToken();
    let r;
    try {
      r = await fetch(base + '/api/pair', {
        method: 'POST', headers: { 'content-type': 'application/json' }, signal: AbortSignal.timeout(10000),
        body: JSON.stringify({ code: b.code, token }),
      });
    } catch { fail(502, 'เชื่อมต่อเซิร์ฟเวอร์กลางไม่ได้ — เช็กที่อยู่และอินเทอร์เน็ต'); }
    const j = await r.json().catch(() => ({}));
    if (!r.ok) fail(400, j.error || 'รหัสเชื่อมต่อไม่ถูกต้องหรือหมดอายุ');
    store.setSettings({ hub: { url: base, name: j.name || '' } });
    tunnel.connect(server, { url: base }, token);
    audit.log({ type: 'settings', ...who, action: 'hub-connect' });
    return send(res, 200, { hub: base, name: j.name || '', ...tunnel.clientStatus() });
  }
  if (p === '/api/connect' && m === 'DELETE') {
    store.setSettings({ hub: null });
    tunnel.connect(server, null, '');
    audit.log({ type: 'settings', ...who, action: 'hub-disconnect' });
    return send(res, 200, { ok: true });
  }

  // ---- overview of every site (admin)
  if (p === '/api/overview' && m === 'GET') {
    const self = { id: LOCAL, name: store.settings().siteName, url: `http://127.0.0.1:${PORT}`, token: store.hubToken() || store.newHubToken(), local: true };
    const rows = await Promise.all([self, ...store.sites()].map(async s => {
      const row = { id: s.id, name: s.name, local: !!s.local, tunnel: !!s.tunnel, online: false };
      if (s.tunnel && !tunnel.idleCount(s.id)) return { ...row, lastSeen: tunnel.seenAt(s.id) };
      try {
        const [h, c, st] = await Promise.all(['/api/health', '/api/cameras', '/api/storage'].map(x => siteFetch(s, x, 6000).then(r => (r.ok ? r.json() : null)).catch(() => null)));
        if (!h) return row;
        const cams = Array.isArray(c) ? c : [];
        return {
          ...row, online: true, version: h.version, streamEngine: !!h.streamEngine,
          cameras: cams.length, camerasOnline: cams.filter(x => x.online).length, camerasProblem: cams.filter(x => x.problem).length,
          disk: st && st.total ? { free: st.free, total: st.total } : null,
          retentionDays: st ? st.retentionDays : null,
        };
      } catch { return row; }
    }));
    return send(res, 200, rows);
  }

  // ---- software update (admin)
  if (p === '/api/update' && m === 'GET') return send(res, 200, updater.status());
  if (p === '/api/update/check' && m === 'POST') return send(res, 200, await updater.check());
  if (p === '/api/update/apply' && m === 'POST') {
    try { await updater.apply(); } catch (e) { fail(400, e.message); }
    audit.log({ type: 'settings', ...who, action: 'update' });
    return send(res, 200, updater.status());
  }

  if (p === '/api/settings' && m === 'PUT') {
    const b = await readJson(req);
    const patch = {};
    if (b.updateUrl !== undefined) {
      const u = String(b.updateUrl).trim().replace(/\/+$/, '');
      if (u && !/^https?:\/\/[^\s]+$/.test(u)) fail(400, 'ที่อยู่เซิร์ฟเวอร์อัปเดตต้องขึ้นต้นด้วย http:// หรือ https://');
      patch.updateUrl = u.slice(0, 200);
    }
    if (b.appName !== undefined) {
      patch.appName = String(b.appName).trim().slice(0, 40);
      if (!patch.appName) fail(400, 'กรุณาใส่ชื่อระบบ');
    }
    if (b.siteName !== undefined) {
      patch.siteName = String(b.siteName).trim().slice(0, 60);
      if (!patch.siteName) fail(400, 'กรุณาใส่ชื่อพื้นที่ของเซิร์ฟเวอร์นี้');
    }
    store.setSettings(patch);
    audit.log({ type: 'settings', ...who });
    const s = store.settings();
    return send(res, 200, { appName: s.appName, siteName: s.siteName, updateUrl: s.updateUrl || '' });
  }

  // This server's key for a central hub.
  if (p === '/api/hub-token' && m === 'GET') return send(res, 200, { token: store.hubToken() });
  if (p === '/api/hub-token' && m === 'POST') {
    const token = store.newHubToken();
    audit.log({ type: 'hub-token-new', ...who });
    return send(res, 200, { token });
  }

  // Remote sites (hub role).
  if (p === '/api/sites/admin' && m === 'GET') {
    return send(res, 200, store.sites().map(s => ({ ...siteSummary(s), url: s.url, tunnel: !!s.tunnel, hasToken: !!s.token })));
  }
  if (p === '/api/sites/test' && m === 'POST') {
    const b = await readJson(req);
    const prev = SITE_ID_RE.test(b.id || '') ? store.sites().find(s => s.id === b.id) : null;
    const site = normalizeSite(b, prev);
    try {
      const r = await siteFetch(site, '/api/cameras', 6000);
      if (r.status === 401) return send(res, 200, { ok: false, error: 'กุญแจเชื่อมต่อไม่ถูกต้อง' });
      if (!r.ok) return send(res, 200, { ok: false, error: `ปลายทางตอบกลับ ${r.status}` });
      const cams = await r.json();
      return send(res, 200, { ok: true, cameras: Array.isArray(cams) ? cams.length : 0 });
    } catch {
      return send(res, 200, { ok: false, error: 'เชื่อมต่อไม่ได้ — เช็ก URL, VPN และว่าเซิร์ฟเวอร์ปลายทางเปิดอยู่' });
    }
  }
  if (p === '/api/sites' && m === 'POST') {
    const site = normalizeSite(await readJson(req), null);
    store.setSites([...store.sites(), site]);
    audit.log({ type: 'site-add', ...who, site: site.id, siteName: site.name });
    checkSite(site);
    return send(res, 201, siteSummary(site));
  }
  mm = p.match(/^\/api\/sites\/([a-f0-9]{8})$/);
  if (mm) {
    const list = store.sites();
    const prev = list.find(s => s.id === mm[1]);
    if (!prev) fail(404, 'ไม่พบพื้นที่');
    if (m === 'PUT') {
      const site = normalizeSite(await readJson(req), prev);
      store.setSites(list.map(s => (s.id === site.id ? site : s)));
      audit.log({ type: 'site-edit', ...who, site: site.id, siteName: site.name });
      checkSite(site);
      return send(res, 200, siteSummary(site));
    }
    if (m === 'DELETE') {
      store.setSites(list.filter(s => s.id !== prev.id));
      siteOnline.delete(prev.id);
      store.setUsers(store.users().map(u => (u.sites ? { ...u, sites: u.sites.filter(id => id !== prev.id) } : u)));
      audit.log({ type: 'site-delete', ...who, site: prev.id, siteName: prev.name });
      return send(res, 200, { ok: true });
    }
  }

  if (p === '/api/users' && m === 'GET') return send(res, 200, store.users().map(publicUser));
  if (p === '/api/users' && m === 'POST') {
    const b = await readJson(req);
    const username = auth.validateUsername(b.username);
    if (store.findUser(username)) fail(409, 'มีชื่อผู้ใช้นี้แล้ว');
    const role = b.role === 'admin' ? 'admin' : 'viewer';
    const hash = await auth.hashPassword(auth.validatePassword(b.password));
    if (store.findUser(username)) fail(409, 'มีชื่อผู้ใช้นี้แล้ว'); // a parallel request may have added it while hashing
    const user = { username, role, sites: normalizeUserSites(b.sites), hash, ver: 0 };
    store.setUsers([...store.users(), user]);
    audit.log({ type: 'user-add', ...who, target: username, role });
    return send(res, 201, publicUser(user));
  }
  mm = p.match(/^\/api\/users\/([a-z0-9._-]{3,32})$/);
  if (mm) {
    const list = store.users();
    const target = list.find(u => u.username === mm[1]);
    if (!target) fail(404, 'ไม่พบผู้ใช้');
    if (m === 'PUT') {
      const b = await readJson(req);
      const newHash = b.password ? await auth.hashPassword(auth.validatePassword(b.password)) : null;
      const list = store.users(); // re-read after the slow hash
      const cur = list.find(u => u.username === target.username);
      if (!cur) fail(404, 'ไม่พบผู้ใช้');
      const next = { ...cur };
      if (b.role) next.role = b.role === 'admin' ? 'admin' : 'viewer';
      if (b.sites !== undefined) next.sites = normalizeUserSites(b.sites);
      if (newHash) { next.hash = newHash; next.ver = (next.ver || 0) + 1; }
      const updated = list.map(u => (u.username === target.username ? next : u));
      if (adminCount(updated) < 1) fail(400, 'ต้องมีผู้ดูแลระบบอย่างน้อย 1 คน');
      store.setUsers(updated);
      audit.log({ type: 'user-edit', ...who, target: next.username, role: next.role });
      return send(res, 200, publicUser(next));
    }
    if (m === 'DELETE') {
      if (target.username === me.username) fail(400, 'ลบบัญชีของตัวเองไม่ได้');
      const updated = list.filter(u => u.username !== target.username);
      if (adminCount(updated) < 1) fail(400, 'ต้องมีผู้ดูแลระบบอย่างน้อย 1 คน');
      store.setUsers(updated);
      audit.log({ type: 'user-delete', ...who, target: target.username });
      return send(res, 200, { ok: true });
    }
  }

  if (p === '/api/audit' && m === 'GET') {
    const limit = Math.min(1000, Math.max(1, Number(url.searchParams.get('limit')) || 300));
    return send(res, 200, audit.tail(limit));
  }

  fail(404, 'ไม่พบ');
}

// ---------------------------------------------------------------- recordings
function serveFileRange(req, res, file, contentType = 'video/mp4') {
  let st;
  try { st = fs.statSync(file); } catch { return send(res, 404, { error: 'ไม่พบไฟล์' }); }
  const size = st.size;
  const m = String(req.headers.range || '').match(/^bytes=(\d*)-(\d*)$/);
  const headers = { 'Content-Type': contentType, 'Accept-Ranges': 'bytes', 'Cache-Control': 'no-store' };
  if (!m || (m[1] === '' && m[2] === '')) {
    res.writeHead(200, { ...headers, 'Content-Length': size });
    return pipeFile(fs.createReadStream(file), res);
  }
  let start = m[1] === '' ? size - Number(m[2]) : Number(m[1]);
  let end = m[1] !== '' && m[2] !== '' ? Number(m[2]) : size - 1;
  start = Math.max(0, start);
  end = Math.min(size - 1, end);
  if (start > end) { res.writeHead(416, { 'Content-Range': `bytes */${size}` }); return res.end(); }
  res.writeHead(206, { ...headers, 'Content-Range': `bytes ${start}-${end}/${size}`, 'Content-Length': end - start + 1 });
  pipeFile(fs.createReadStream(file, { start, end }), res);
}

// pipe() alone leaks the file handle when the client leaves and crashes on a read error
function pipeFile(src, res) { require('node:stream').pipeline(src, res, () => {}); }

function camLabel(camId) {
  const c = cameraList().find(x => x.id === camId);
  return c ? c.name : camId;
}

async function recordingsApi(req, res, url, me, who) {
  const p = url.pathname;
  const m = req.method;
  const q = k => url.searchParams.get(k) || '';

  if (p === '/api/recordings' && m === 'GET') {
    const cam = q('cam');
    const from = Date.parse(q('from'));
    const to = Date.parse(q('to'));
    if (!recorder.CAM_RE.test(cam) || !from || !to || to <= from || to - from > 2 * 86400000) fail(400, 'ช่วงเวลาไม่ถูกต้อง');
    if (!me.hub) audit.log({ type: 'playback', ...who, site: LOCAL, camera: camLabel(cam), from: q('from') });
    return send(res, 200, { segments: recorder.segments(cam, from, to), segmentSeconds: recorder.status().segmentSeconds });
  }

  if (p === '/api/recordings/file' && m === 'GET') {
    const file = recorder.filePath(q('cam'), q('name'));
    if (!file) fail(400, 'ไฟล์ไม่ถูกต้อง');
    return serveFileRange(req, res, file);
  }

  if (p === '/api/recordings/export' && m === 'GET') {
    const cam = q('cam');
    const from = Date.parse(q('from'));
    const to = Date.parse(q('to'));
    if (!recorder.CAM_RE.test(cam) || !from || !to || to <= from) fail(400, 'ช่วงเวลาไม่ถูกต้อง');
    if (to - from > 2 * 3600000) fail(400, 'ตัดคลิปได้ครั้งละไม่เกิน 2 ชั่วโมง');
    if (!recorder.ffmpegAvailable()) fail(503, 'ยังไม่ได้ติดตั้ง FFmpeg');
    const segs = recorder.segments(cam, from, to);
    if (!segs.length) fail(404, 'ไม่มีภาพบันทึกในช่วงเวลานี้');
    // FFmpeg concat list with in/out points, then a stream copy into one MP4 (no re-encoding).
    const lines = ['ffconcat version 1.0'];
    for (const s of segs) {
      lines.push(`file '${recorder.filePath(cam, s.name).replace(/'/g, "'\\''")}'`);
      if (s.start < from) lines.push(`inpoint ${((from - s.start) / 1000).toFixed(3)}`);
      if (s.end > to) lines.push(`outpoint ${((to - s.start) / 1000).toFixed(3)}`);
    }
    const list = path.join(os.tmpdir(), `giv-export-${crypto.randomBytes(6).toString('hex')}.txt`);
    fs.writeFileSync(list, lines.join('\n') + '\n', { mode: 0o600 });
    const stamp = new Date(from).toISOString().replace(/[-:]/g, '').slice(0, 15);
    audit.log({ type: 'export', ...who, site: LOCAL, camera: camLabel(cam), from: q('from'), to: q('to') });
    res.writeHead(200, {
      'Content-Type': 'video/mp4',
      'Content-Disposition': `attachment; filename="${cam}_${stamp}Z.mp4"`,
      'Cache-Control': 'no-store',
    });
    const ff = spawn(recorder.FFMPEG, ['-hide_banner', '-loglevel', 'error', '-nostdin', '-f', 'concat', '-safe', '0', '-i', list,
      '-c', 'copy', '-movflags', 'frag_keyframe+empty_moov', '-f', 'mp4', 'pipe:1'], { stdio: ['ignore', 'pipe', 'ignore'] });
    ff.on('error', () => res.destroy());
    ff.stdout.pipe(res);
    const done = () => { fs.rm(list, () => {}); };
    ff.on('close', done);
    res.on('close', () => { if (ff.exitCode === null) ff.kill('SIGKILL'); });
    return;
  }

  if (p === '/api/storage') {
    if (me.role !== 'admin') fail(403, 'เฉพาะผู้ดูแลระบบ');
    if (m === 'PUT') {
      const b = await readJson(req);
      const days = Number(b.retentionDays);
      const reserve = Number(b.reserveGB);
      if (!Number.isInteger(days) || days < 1 || days > 365) fail(400, 'จำนวนวันต้องเป็น 1–365');
      if (!Number.isFinite(reserve) || reserve < 1 || reserve > 1000) fail(400, 'พื้นที่สำรองต้องเป็น 1–1000 GB');
      store.setSettings({ retentionDays: days, reserveGB: reserve });
      audit.log({ type: 'settings', ...who, action: `retention ${days} days` });
      runCleanup();
    } else if (m !== 'GET') fail(405, 'Method Not Allowed');
    const s = store.settings();
    const st = recorder.status();
    const names = Object.fromEntries(cameraList().map(c => [c.id, c.name]));
    return send(res, 200, {
      ...st,
      retentionDays: s.retentionDays, reserveGB: s.reserveGB,
      cameras: Object.keys({ ...st.recorders, ...st.usage }).map(id => ({
        id, name: names[id] || `${id} (ลบแล้ว)`, ...(st.recorders[id] || { state: 'off' }), ...(st.usage[id] || {}),
      })),
    });
  }
  fail(404, 'ไม่พบ');
}

function runCleanup() {
  const s = store.settings();
  try { events.cleanup(Number(s.retentionDays) || 30); } catch (e) { console.error('[events]', e.message); }
  try { recorder.cleanup(Number(s.retentionDays) || 30, (Number(s.reserveGB) || 10) * 1024 ** 3); } catch (e) { console.error('[cleanup]', e.message); }
}

// /s/<siteId>/api/... : a site-scoped call, for this server ("local") or proxied to a remote site.
async function siteRequest(req, res, siteId, rest, search) {
  const me = principal(req);
  if (!me) fail(401, 'กรุณาเข้าสู่ระบบ');
  if (me.hub) fail(403, 'ไม่อนุญาต'); // a hub never chains through another hub
  if (!siteAllowed(me, siteId)) fail(403, 'ไม่มีสิทธิ์ดูพื้นที่นี้');
  if (!siteActionAllowed(req.method, rest, me.role)) fail(403, 'ไม่อนุญาต');
  if (siteId === LOCAL) return api(req, res, new URL(rest + search, 'http://local'), me);
  const site = store.sites().find(s => s.id === siteId);
  if (!site) fail(404, 'ไม่พบพื้นที่');
  if (isMutating(req)) audit.log({ type: 'remote-admin', user: me.username, ip: clientIp(req), site: site.id, siteName: site.name, action: `${req.method} ${rest}` });
  return proxyRemote(req, res, site, rest + search);
}

// ---------------------------------------------------------------- static files
function manifest(res) {
  const name = store.settings().appName;
  send(res, 200, {
    name, short_name: name, start_url: '/', display: 'standalone',
    background_color: '#0b0d10', theme_color: '#0b0d10',
    icons: [{ src: '/icon.svg', sizes: 'any', type: 'image/svg+xml', purpose: 'any' }],
  }, { 'Content-Type': 'application/manifest+json; charset=utf-8' });
}

function serveStatic(req, res, pathname) {
  if (req.method !== 'GET' && req.method !== 'HEAD') return send(res, 405, { error: 'Method Not Allowed' });
  // the LAN HTTPS certificate authority (enable-https.sh --lan); a public certificate, safe to hand out
  if (pathname === '/ca.crt') {
    return fs.readFile(path.join(store.DATA_DIR, 'lan-ca.crt'), (err, data) => {
      if (err) return send(res, 404, { error: 'ยังไม่ได้เปิด HTTPS ในวง LAN' });
      res.writeHead(200, { 'Content-Type': 'application/x-x509-ca-cert', 'Content-Disposition': 'attachment; filename="guru-it-vision-ca.crt"', 'Content-Length': data.length });
      res.end(req.method === 'HEAD' ? undefined : data);
    });
  }
  // update packages this server publishes (signed; every site checks the bytes again)
  if (pathname.startsWith('/updates/')) {
    const f = updater.releaseFile(pathname.slice(9));
    if (!f) return send(res, 404, { error: 'Not Found' });
    return fs.stat(f, (err, st) => {
      if (err || !st.isFile()) return send(res, 404, { error: 'Not Found' });
      res.writeHead(200, { 'Content-Type': f.endsWith('.json') ? 'application/json' : 'application/gzip', 'Content-Length': st.size, 'Cache-Control': 'no-cache' });
      if (req.method === 'HEAD') return res.end();
      pipeFile(fs.createReadStream(f), res);
    });
  }
  let rel;
  try { rel = decodeURIComponent(pathname); } catch { return send(res, 400, { error: 'Bad Request' }); }
  if (rel === '/' || rel === '') rel = '/index.html';
  const file = path.normalize(path.join(PUBLIC_DIR, rel));
  if (!file.startsWith(PUBLIC_DIR + path.sep)) return send(res, 403, { error: 'Forbidden' });
  fs.stat(file, (err, st) => {
    if (err || !st.isFile()) return send(res, 404, { error: 'Not Found' });
    const ext = path.extname(file).toLowerCase();
    res.writeHead(200, {
      'Content-Type': MIME[ext] || 'application/octet-stream',
      'Content-Length': st.size,
      'Cache-Control': 'no-cache', // small files on a LAN; always fresh after an upgrade
    });
    if (req.method === 'HEAD') return res.end();
    pipeFile(fs.createReadStream(file), res);
  });
}

// ---------------------------------------------------------------- server
const server = http.createServer(async (req, res) => {
  securityHeaders(res);
  try {
    const url = new URL(req.url, 'http://local');
    const p = url.pathname;
    const site = p.match(SITE_RE);
    if (site || p.startsWith('/api/') || p.startsWith('/go2rtc/')) {
      if (isMutating(req) && !sameOrigin(req)) fail(403, 'ไม่อนุญาต');
      if (site) return await siteRequest(req, res, site[1], site[2], url.search);
      return await api(req, res, url, null);
    }
    if (p === '/manifest.webmanifest') return manifest(res);
    return serveStatic(req, res, p);
  } catch (e) {
    const status = e.status || 500;
    if (status >= 500) console.error(e);
    if (!res.headersSent) send(res, status, { error: status >= 500 ? 'เกิดข้อผิดพลาดในระบบ' : e.message });
    else res.destroy();
  }
});
server.on('upgrade', handleUpgrade);

// a stray rejection in one camera job must not take every camera down
process.on('unhandledRejection', e => console.error('[unhandled]', e && e.message));
process.on('uncaughtException', e => console.error('[uncaught]', e && e.stack));

server.listen(PORT, LISTEN, () => {
  console.log(`${store.settings().appName} v${pkg.version} listening on http://${LISTEN}:${PORT}`);
  console.log(`data dir: ${store.DATA_DIR} | stream engine: ${go2rtc.BASE}`);
  if (!store.users().length) console.warn('No users yet. Create one with: node server/cli.js set-user admin admin');
});

let checking = false;
const checkAll = () => {
  if (checking) return Promise.resolve(); // the last round is still running (a camera may be slow)
  checking = true;
  return Promise.all([...store.devices().map(checkDevice), ...store.sites().map(checkSite)]).finally(() => { checking = false; });
};
{ const hub = store.settings().hub; if (hub && hub.url && store.hubToken()) tunnel.connect(server, { url: hub.url }, store.hubToken()); }
detect.setZones(store.settings().aiZones);
const savedProfile = store.settings().aiProfile;
if (savedProfile) detect.setProfile(savedProfile); // ignored if that model is not installed
checkAll();
resync();
// look for new versions once a day (only when an update server is set)
const autoCheck = () => { if (store.settings().updateUrl || process.env.GIV_UPDATE_URL) updater.check().catch(() => {}); };
setTimeout(autoCheck, 60000).unref();
setInterval(autoCheck, 24 * 3600 * 1000).unref();
setInterval(checkAll, 30 * 1000).unref();
setInterval(resync, 60 * 1000).unref(); // re-adds streams if go2rtc restarted
setInterval(() => recorder.watchdog(), 30 * 1000).unref();
setInterval(runCleanup, 10 * 60 * 1000).unref();
setTimeout(runCleanup, 20 * 1000).unref();
for (const sig of ['SIGTERM', 'SIGINT']) {
  process.on(sig, () => { recorder.stopAll(); warmer.stopAll(); detect.stopAll(); server.close(); setTimeout(() => process.exit(0), 1500).unref(); });
}
