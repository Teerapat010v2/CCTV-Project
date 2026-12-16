'use strict';
// Object detection for every camera that has it switched on.
//  - One light FFmpeg per camera decodes only the key frames of the SD stream (little CPU).
//  - The AI runs only when the picture changed (motion), one frame at a time.
//  - An object that stays in place (a parked car) makes one event, not one per frame.
const fs = require('node:fs');
const path = require('node:path');
const { spawn } = require('node:child_process');
const { Worker } = require('node:worker_threads');
const events = require('./events');
const recorder = require('./recorder');

const AI_DIR = process.env.GIV_AI_DIR || path.join(__dirname, '..', 'ai');
// Four speed/accuracy levels, all YOLOX (Apache-2.0, trained on the public COCO dataset).
// Published COCO accuracy (mAP): nano 25.8, tiny 32.8, s 40.5, m 46.9. Input size is fixed by each model.
const PROFILES = {
  fast: { file: 'yolox_nano.onnx', size: 416 },
  balanced: { file: 'yolox_tiny.onnx', size: 416 },
  accurate: { file: 'yolox_s.onnx', size: 640 },
  best: { file: 'yolox_m.onnx', size: 640 }, // same 85-column output as the others, so the worker needs no change
};
let profile = 'balanced';
const modelPath = () => process.env.GIV_AI_MODEL || path.join(AI_DIR, PROFILES[profile].file);
const profileInstalled = name => fs.existsSync(path.join(AI_DIR, PROFILES[name].file));
const RTSP_BASE = (process.env.GIV_RTSP_URL || 'rtsp://127.0.0.1:18554').replace(/\/+$/, '');
let SIZE = PROFILES[profile].size;
let FRAME = SIZE * SIZE * 3;
const MIN_GAP_MS = 1000; // at most one frame per second per camera
const FORCE_MS = 60000; // look at least once a minute even without motion
const FORGET_MS = 90000; // an object unseen this long counts as new when it returns

// Drop detections that are almost certainly wrong, and anything outside the camera's detection zone.
const MIN_CONF = Number(process.env.GIV_AI_MIN_CONF) || 0.5; // below this the AI is guessing
const MAX_AREA = Number(process.env.GIV_AI_MAX_AREA) || 0.35; // a box covering more of the picture than this is a mistake
const zones = new Map(); // camId -> [[x, y], ...] polygon in fractions of the picture

function setZones(obj) {
  zones.clear();
  for (const [id, z] of Object.entries(obj || {})) if (validZone(z)) zones.set(id, z);
}
function validZone(z) {
  return Array.isArray(z) && z.length >= 3 && z.length <= 24 && z.every(p => Array.isArray(p) && p.length === 2 && p.every(v => Number.isFinite(v) && v >= 0 && v <= 1));
}
function inside(poly, x, y) { // ray casting
  let c = false;
  for (let i = 0, j = poly.length - 1; i < poly.length; j = i++) {
    const [xi, yi] = poly[i], [xj, yj] = poly[j];
    if ((yi > y) !== (yj > y) && x < ((xj - xi) * (y - yi)) / (yj - yi) + xi) c = !c;
  }
  return c;
}
/** objects have boxes in pixels of a w x h picture. The point that must lie in the zone is the object's feet. */
function keep(camId, objects, w, h) {
  const poly = zones.get(camId);
  return objects.filter(o => {
    const [x1, y1, x2, y2] = o.box;
    if (o.score < MIN_CONF) return false;
    if (((x2 - x1) * (y2 - y1)) / (w * h) > MAX_AREA) return false;
    return !poly || inside(poly, (x1 + x2) / 2 / w, Math.min(1, y2 / h));
  });
}

const cams = new Map(); // camId -> { src, child, timer, tracks, ... }
let worker = null;
let ready = false;
let failure = '';
let busy = null; // camera being analysed
const pending = new Map(); // camId -> latest frame waiting for the AI
let seq = 0;
const stats = { frames: 0, analysed: 0, events: 0, lastMs: 0, avgMs: 0 };

function available() {
  return fs.existsSync(path.join(AI_DIR, 'node_modules', 'onnxruntime-node')) && fs.existsSync(modelPath());
}

function startWorker() {
  if (worker || failure || !available()) return;
  const w = worker = new Worker(path.join(__dirname, 'detect-worker.js'), {
    workerData: { aiDir: AI_DIR, model: modelPath(), size: SIZE, threads: Number(process.env.GIV_AI_THREADS) || 2, minScore: Number(process.env.GIV_AI_SCORE) || 0.45 },
  });
  w.on('message', m => { if (worker === w) onMessage(m); });
  w.on('error', e => { if (worker === w) failure = e.message; });
  w.on('exit', () => { if (worker === w) { worker = null; ready = false; busy = null; } });
  w.unref();
}

function onMessage(m) {
  if (m.type === 'ready') { ready = true; return next(); }
  if (m.type === 'failed') { failure = m.error; console.error('[detect]', m.error); return; }
  const job = busy;
  busy = null;
  if (job && job.id === m.id) {
    stats.lastMs = Date.now() - job.started;
    stats.avgMs = stats.avgMs ? stats.avgMs * 0.8 + stats.lastMs * 0.2 : stats.lastMs;
    if (job.live) publish(job.camId, m.objects, job.frame);
    else handle(job.camId, job.frame, m.objects, job.at);
  }
  next();
}

function next() {
  if (!ready || busy || !pending.size) return;
  // someone watching live goes first
  const key = [...pending.keys()].find(k => k.startsWith('live:')) || pending.keys().next().value;
  const item = pending.get(key);
  pending.delete(key);
  busy = { id: ++seq, camId: key.replace('live:', ''), live: key.startsWith('live:'), frame: item.frame, at: item.at, started: Date.now() };
  stats.analysed++;
  worker.postMessage({ id: busy.id, frame: item.frame });
}

// Cheap motion test on a coarse grid of the green channel.
function changed(cam, frame) {
  const grid = new Uint8Array(52 * 52);
  for (let y = 0; y < 52; y++) for (let x = 0; x < 52; x++) grid[y * 52 + x] = frame[((Math.floor((y + 0.5) * SIZE / 52)) * SIZE + Math.floor((x + 0.5) * SIZE / 52)) * 3 + 1];
  const prev = cam.grid;
  cam.grid = grid;
  if (!prev) return true;
  let n = 0;
  for (let i = 0; i < grid.length; i++) if (Math.abs(grid[i] - prev[i]) > 22) n++;
  return n > 8;
}

function onFrame(camId, frame) {
  const cam = cams.get(camId);
  if (!cam) return;
  const now = Date.now();
  stats.frames++;
  cam.lastFrame = now;
  if (now - (cam.lastLook || 0) < MIN_GAP_MS) return;
  const moved = changed(cam, frame);
  if (!moved && now - (cam.lastLook || 0) < FORCE_MS) {
    for (const t of cam.tracks) t.seen = now; // nothing moved: what was there is still there
    return;
  }
  cam.lastLook = now;
  startWorker();
  pending.set(camId, { frame, at: now });
  next();
}

function overlap(a, b) {
  const w = Math.max(0, Math.min(a[2], b[2]) - Math.max(a[0], b[0]));
  const h = Math.max(0, Math.min(a[3], b[3]) - Math.max(a[1], b[1]));
  return (w * h) / ((a[2] - a[0]) * (a[3] - a[1]) + (b[2] - b[0]) * (b[3] - b[1]) - w * h || 1);
}

function handle(camId, frame, found, at) {
  const cam = cams.get(camId);
  if (!cam) return;
  const [cw, ch] = contentSize(frame);
  const objects = keep(camId, found, cw, ch);
  cam.tracks = cam.tracks.filter(t => at - t.seen < FORGET_MS);
  const fresh = [];
  const used = new Set();
  for (const o of objects) {
    // same kind near the same place (or moved a little since the last look) = same object
    const t = cam.tracks.find(k => !used.has(k) && k.label === o.label && (overlap(k.box, o.box) > 0.3 || (at - k.seen < 5000)));
    if (t) { t.box = o.box; t.seen = at; used.add(t); continue; }
    const track = { label: o.label, box: o.box, seen: at };
    cam.tracks.push(track);
    used.add(track);
    fresh.push(o);
  }
  if (!fresh.length) return;
  const counts = {};
  for (const o of objects) counts[o.label] = (counts[o.label] || 0) + 1;
  const event = {
    t: at,
    labels: [...new Set(fresh.map(o => o.label))],
    counts,
    score: Math.round(Math.max(...fresh.map(o => o.score)) * 100),
    boxes: objects.slice(0, 12).map(o => ({ l: o.label, b: o.box.map(v => Math.round((v / SIZE) * 1000) / 1000) })),
    thumb: `${at}.jpg`,
  };
  events.add(camId, event);
  stats.events++;
  saveThumb(camId, frame, event.thumb);
}

function saveThumb(camId, frame, name) {
  const ff = spawn(recorder.FFMPEG, ['-hide_banner', '-loglevel', 'error', '-f', 'rawvideo', '-pix_fmt', 'bgr24', '-s', `${SIZE}x${SIZE}`,
    '-i', 'pipe:0', '-frames:v', '1', '-q:v', '6', '-y', path.join(events.camDir(camId), name)], { stdio: ['pipe', 'ignore', 'ignore'] });
  ff.on('error', () => {});
  ff.stdin.on('error', () => {});
  ff.stdin.end(frame);
}

function readFrames(ff, onFull) {
  let buf = Buffer.alloc(FRAME);
  let have = 0;
  ff.stdout.on('data', chunk => {
    let off = 0;
    while (off < chunk.length) {
      const n = chunk.copy(buf, have, off, off + (FRAME - have));
      have += n;
      off += n;
      if (have === FRAME) { onFull(buf); buf = Buffer.alloc(FRAME); have = 0; }
    }
  });
}

// ---------------------------------------------------------------- live boxes
// While someone has AI mode open, decode that camera at a few frames per second and push every
// result to the viewers. Limited to a few cameras at once to protect the CPU.
const live = new Map(); // camId -> { src, child, timer, listeners }
const MAX_LIVE = Number(process.env.GIV_AI_LIVE_MAX) || 2;
const LIVE_FPS = Number(process.env.GIV_AI_LIVE_FPS) || 10; // frames the AI cannot keep up with are simply dropped

// The picture sits top-left in the square AI input; the rest is flat grey. Returns its size.
function contentSize(frame) {
  const grey = (x, y) => Math.abs(frame[(y * SIZE + x) * 3 + 1] - 114) <= 3;
  const flat = point => { for (let i = 0; i < SIZE; i += 4) if (!grey(...point(i))) return false; return true; };
  let w = SIZE;
  let h = SIZE;
  while (w > SIZE / 4 && flat(i => [w - 1, i])) w--;
  while (h > SIZE / 4 && flat(i => [i, h - 1])) h--;
  return [w, h];
}

// Boxes go out as fractions of the picture itself, so they fit whichever stream (SD or HD) is on screen.
function publish(camId, objects, frame) {
  const s = live.get(camId);
  if (!s) return;
  const size = contentSize(frame);
  objects = keep(camId, objects, size[0], size[1]);
  const msg = { objects: objects.map(o => ({ l: o.label, s: Math.round(o.score * 100), b: o.box.map((v, i) => Math.round(Math.min(1, v / size[i % 2]) * 10000) / 10000) })) };
  for (const fn of s.listeners) fn(msg);
}

function startLive(camId, s) {
  const ff = spawn(recorder.FFMPEG, [
    '-hide_banner', '-loglevel', 'error', '-nostdin',
    '-rtsp_transport', 'tcp', '-timeout', '15000000', '-fflags', 'nobuffer', '-flags', 'low_delay',
    '-i', `${RTSP_BASE}/${s.src}`, '-an',
    '-vf', `fps=${LIVE_FPS},scale=${SIZE}:${SIZE}:force_original_aspect_ratio=decrease,pad=${SIZE}:${SIZE}:0:0:color=0x727272`,
    '-pix_fmt', 'bgr24', '-f', 'rawvideo', 'pipe:1',
  ], { stdio: ['ignore', 'pipe', 'ignore'] });
  s.child = ff;
  // only the newest frame waits for the AI, so boxes never fall further behind
  readFrames(ff, frame => { startWorker(); pending.set('live:' + camId, { frame, at: Date.now() }); next(); });
  const again = () => {
    if (live.get(camId) !== s || s.timer) return;
    s.timer = setTimeout(() => { s.timer = null; if (live.get(camId) === s) startLive(camId, s); }, 3000);
  };
  ff.on('error', again);
  ff.on('exit', again);
}

function stopLive(camId) {
  const s = live.get(camId);
  if (!s) return;
  live.delete(camId);
  pending.delete('live:' + camId);
  clearTimeout(s.timer);
  if (s.child) s.child.kill('SIGKILL');
}

/** @returns a function that stops watching, or a string saying why live detection can't start */
function watch(camId, src, listener) {
  if (!available()) return 'เซิร์ฟเวอร์นี้ยังไม่ได้ติดตั้งส่วน AI (รัน install.sh อีกครั้ง)';
  if (!recorder.ffmpegAvailable()) return 'ยังไม่ได้ติดตั้ง FFmpeg';
  if (failure) return 'AI ทำงานไม่ได้: ' + failure;
  let s = live.get(camId);
  if (!s) {
    if (live.size >= MAX_LIVE) return `เปิด AI สดพร้อมกันได้ ${MAX_LIVE} กล้อง ปิดกล้องอื่นก่อน`;
    s = { src, listeners: new Set() };
    live.set(camId, s);
    startLive(camId, s);
  }
  s.listeners.add(listener);
  return () => {
    s.listeners.delete(listener);
    if (!s.listeners.size && live.get(camId) === s) stopLive(camId);
  };
}

function startCam(camId) {
  const cam = cams.get(camId);
  if (!cam) return;
  const ff = spawn(recorder.FFMPEG, [
    '-hide_banner', '-loglevel', 'error', '-nostdin',
    '-rtsp_transport', 'tcp', '-timeout', '15000000', '-skip_frame', 'nokey',
    '-i', `${RTSP_BASE}/${cam.src}`, '-an',
    '-vf', `scale=${SIZE}:${SIZE}:force_original_aspect_ratio=decrease,pad=${SIZE}:${SIZE}:0:0:color=0x727272`,
    '-fps_mode', 'passthrough', '-pix_fmt', 'bgr24', '-f', 'rawvideo', 'pipe:1',
  ], { stdio: ['ignore', 'pipe', 'ignore'] });
  cam.child = ff;
  readFrames(ff, frame => onFrame(camId, frame));
  const again = () => {
    if (cams.get(camId) !== cam || cam.timer) return;
    cam.child = null;
    cam.timer = setTimeout(() => { cam.timer = null; if (cams.get(camId) === cam) startCam(camId); }, 15000);
    cam.timer.unref();
  };
  ff.on('error', again);
  ff.on('exit', again);
}

function stopCam(camId) {
  const cam = cams.get(camId);
  if (!cam) return;
  cams.delete(camId);
  pending.delete(camId);
  clearTimeout(cam.timer);
  if (cam.child) cam.child.kill('SIGKILL');
}

/** @param wanted Map camId -> go2rtc stream name */
function sync(wanted) {
  if (!available() || !recorder.ffmpegAvailable()) wanted = new Map();
  for (const [camId, cam] of cams) if (wanted.get(camId) !== cam.src) stopCam(camId);
  for (const [camId, src] of wanted) {
    if (cams.has(camId)) continue;
    cams.set(camId, { src, tracks: [] });
    startCam(camId);
  }
}

/** @returns '' when done, otherwise the reason it could not switch */
function setProfile(name) {
  if (!PROFILES[name]) return 'ไม่รู้จักระดับนี้';
  if (!profileInstalled(name)) return 'ยังไม่ได้ติดตั้งโมเดลระดับนี้ — รันตัวติดตั้งอีกครั้งเพื่อดาวน์โหลด';
  if (name === profile) return '';
  profile = name;
  SIZE = PROFILES[name].size;
  FRAME = SIZE * SIZE * 3;
  failure = '';
  for (const camId of [...cams.keys()]) stopCam(camId);
  pending.clear();
  if (worker) { const w = worker; worker = null; w.postMessage({ type: 'stop' }); } // finishes its current job first
  ready = false;
  busy = null;
  stats.avgMs = 0;
  // live viewers: FFmpeg restarts by itself (see startLive) with the new picture size
  for (const s of live.values()) if (s.child) s.child.kill('SIGKILL');
  return '';
}

function status() {
  return {
    profile, size: SIZE,
    profiles: Object.fromEntries(Object.keys(PROFILES).map(k => [k, profileInstalled(k)])),
    installed: available(), ffmpeg: recorder.ffmpegAvailable(), error: failure, cameras: cams.size,
    running: [...cams.values()].filter(c => c.lastFrame && Date.now() - c.lastFrame < 90000).length, ...stats, avgMs: Math.round(stats.avgMs),
  };
}

function stopAll() {
  for (const camId of [...cams.keys()]) stopCam(camId);
  for (const camId of [...live.keys()]) stopLive(camId);
  if (worker) worker.postMessage({ type: 'stop' });
}

module.exports = {
  setZones, validZone, keep, setProfile, sync, watch, status, stopAll, handle, _cams: cams };
