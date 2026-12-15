'use strict';
// NVR-style continuous recording.
//  - One FFmpeg per camera channel copies the stream (no re-encoding, very low CPU) into 5-minute
//    MP4 files: <REC_DIR>/<camera>/<YYYYMMDD-HHMMSS>.mp4 (UTC start time).
//  - FFmpeg reads from go2rtc's local RTSP re-stream, so the camera is connected only once and no
//    camera password ever appears in a process list.
//  - Crashed or stalled recorders restart by themselves; old footage is deleted after the retention
//    period, and the oldest footage is overwritten when the disk is nearly full (like an NVR).
const fs = require('node:fs');
const path = require('node:path');
const { spawn, spawnSync } = require('node:child_process');

const REC_DIR = process.env.GIV_REC_DIR || path.join(__dirname, '..', 'recordings');
const FFMPEG = process.env.GIV_FFMPEG || 'ffmpeg';
const RTSP_BASE = (process.env.GIV_RTSP_URL || 'rtsp://127.0.0.1:18554').replace(/\/+$/, '');
const ALLOW_ROOT_DISK = process.env.GIV_REC_ALLOW_ROOT_DISK === '1';
const SEGMENT_SEC = 300;
const FILE_RE = /^(\d{4})(\d{2})(\d{2})-(\d{2})(\d{2})(\d{2})\.mp4$/;
const CAM_RE = /^cam_[a-f0-9]{8}_\d{1,2}$/;

const jobs = new Map(); // camId -> { src, codec, child, state, error, since, restarts, timer, stopped }

// ---------------------------------------------------------------- environment checks
let ffmpegOk = null;
function ffmpegAvailable() {
  if (ffmpegOk === null) {
    try { ffmpegOk = spawnSync(FFMPEG, ['-version'], { timeout: 5000 }).status === 0; } catch { ffmpegOk = false; }
  }
  return ffmpegOk;
}

// Is this folder on the disk the operating system lives on? (Linux: same device as /; Windows: same drive letter)
function onSystemDisk(dir) {
  if (process.platform === 'win32') {
    const drive = p => path.parse(path.resolve(p)).root.toUpperCase();
    return drive(dir) === drive((process.env.SystemDrive || 'C:') + path.sep);
  }
  return fs.statSync(dir).dev === fs.statSync('/').dev;
}

// Recording must go to its own disk, never fill the system disk.
function diskCheck() {
  try {
    fs.mkdirSync(REC_DIR, { recursive: true });
    fs.accessSync(REC_DIR, fs.constants.W_OK);
  } catch {
    return { ok: false, reason: `เขียนโฟลเดอร์บันทึก ${REC_DIR} ไม่ได้` };
  }
  if (!ALLOW_ROOT_DISK) {
    try {
      if (onSystemDisk(REC_DIR)) {
        return { ok: false, reason: 'ยังไม่ได้ต่อฮาร์ดดิสก์สำหรับบันทึก (โฟลเดอร์บันทึกอยู่บนดิสก์ระบบ) — ระบบจะไม่บันทึกเพื่อป้องกันดิสก์ระบบเต็ม' };
      }
    } catch { /* ignore */ }
  }
  return { ok: true };
}

function diskSpace() {
  try {
    const s = fs.statfsSync(REC_DIR);
    return { total: s.blocks * s.bsize, free: s.bavail * s.bsize };
  } catch {
    return { total: 0, free: 0 };
  }
}

// ---------------------------------------------------------------- files
const camDir = camId => path.join(REC_DIR, camId);

function parseStart(name) {
  const m = name.match(FILE_RE);
  return m ? Date.UTC(+m[1], +m[2] - 1, +m[3], +m[4], +m[5], +m[6]) : null;
}

function listFiles(camId) {
  let names = [];
  try { names = fs.readdirSync(camDir(camId)); } catch { return []; }
  return names.filter(n => FILE_RE.test(n)).sort();
}

// Segments overlapping [fromMs, toMs): { name, start, end, size }
function segments(camId, fromMs, toMs) {
  if (!CAM_RE.test(camId)) return [];
  const out = [];
  for (const name of listFiles(camId)) {
    const start = parseStart(name);
    if (start >= toMs || start < fromMs - (SEGMENT_SEC + 120) * 1000) continue;
    let st;
    try { st = fs.statSync(path.join(camDir(camId), name)); } catch { continue; }
    const end = Math.min(st.mtimeMs, start + (SEGMENT_SEC + 60) * 1000);
    if (end <= fromMs || st.size < 1024) continue;
    out.push({ name, start, end: Math.max(end, start + 1000), size: st.size });
  }
  return out;
}

function filePath(camId, name) {
  if (!CAM_RE.test(camId) || !FILE_RE.test(name)) return null;
  return path.join(camDir(camId), name);
}

// ---------------------------------------------------------------- recorders
function setState(job, state, error = '') {
  if (job.state !== state) job.since = Date.now();
  job.state = state;
  job.error = error;
}

function startJob(camId, job) {
  if (job.stopped) return;
  const dc = diskCheck();
  if (!dc.ok) { setState(job, 'waiting', dc.reason); return scheduleRestart(camId, job, 60000); }
  if (!ffmpegAvailable()) { setState(job, 'waiting', 'ยังไม่ได้ติดตั้ง FFmpeg (sudo apt install ffmpeg)'); return scheduleRestart(camId, job, 60000); }
  try { fs.mkdirSync(camDir(camId), { recursive: true }); } catch (e) { setState(job, 'error', e.message); return scheduleRestart(camId, job, 60000); }
  const args = [
    '-hide_banner', '-loglevel', 'error', '-nostdin',
    '-rtsp_transport', 'tcp', '-timeout', '15000000',
    '-i', `${RTSP_BASE}/${job.src}`,
    '-map', '0:v:0', '-c', 'copy', ...(job.codec === 'H265' ? ['-tag:v', 'hvc1'] : []), '-an',
    '-f', 'segment', '-segment_time', String(SEGMENT_SEC), '-segment_atclocktime', '1',
    '-reset_timestamps', '1', '-strftime', '1', '-segment_format', 'mp4',
    '-segment_format_options', 'movflags=+frag_keyframe+empty_moov+default_base_moof',
    path.join(camDir(camId), '%Y%m%d-%H%M%S.mp4'),
  ];
  const child = spawn(FFMPEG, args, { env: { ...process.env, TZ: 'UTC' }, stdio: ['ignore', 'ignore', 'pipe'] });
  job.child = child;
  job.startedAt = Date.now();
  setState(job, 'recording');
  let lastErr = '';
  child.stderr.on('data', d => { lastErr = String(d).trim().split('\n').pop().slice(0, 200); });
  child.on('error', e => { lastErr = e.message; });
  child.on('exit', code => {
    job.child = null;
    if (job.stopped) return;
    job.restarts = (job.restarts || 0) + 1;
    setState(job, 'error', lastErr || `FFmpeg หยุดทำงาน (code ${code})`);
    // 5 s, 10 s, 20 s ... up to 60 s between retries
    scheduleRestart(camId, job, Math.min(60000, 5000 * 2 ** Math.min(job.restarts - 1, 4)));
  });
}

function scheduleRestart(camId, job, ms) {
  clearTimeout(job.timer);
  job.timer = setTimeout(() => { if (jobs.get(camId) === job) startJob(camId, job); }, ms);
  job.timer.unref();
}

function stopJob(camId) {
  const job = jobs.get(camId);
  if (!job) return;
  job.stopped = true;
  clearTimeout(job.timer);
  if (job.child) job.child.kill('SIGTERM');
  jobs.delete(camId);
}

/**
 * @param wanted Map camId -> { src: go2rtc stream name, codec }
 */
function sync(wanted) {
  for (const camId of [...jobs.keys()]) {
    const w = wanted.get(camId);
    const j = jobs.get(camId);
    if (!w || w.src !== j.src || w.codec !== j.codec) stopJob(camId);
  }
  for (const [camId, w] of wanted) {
    if (jobs.has(camId)) continue;
    const job = { src: w.src, codec: w.codec, state: 'starting', error: '', since: Date.now(), restarts: 0 };
    jobs.set(camId, job);
    startJob(camId, job);
  }
}

// A recorder that is "running" but has not written for 2 minutes is stuck: restart it.
function watchdog() {
  for (const [camId, job] of jobs) {
    if (!job.child || Date.now() - job.startedAt < 120000) continue;
    const files = listFiles(camId);
    let newest = 0;
    if (files.length) {
      try { newest = fs.statSync(path.join(camDir(camId), files[files.length - 1])).mtimeMs; } catch { /* gone */ }
    }
    if (Date.now() - newest > 120000) job.child.kill('SIGKILL');
    else if (job.state === 'recording') job.restarts = 0;
  }
}

// ---------------------------------------------------------------- retention / overwrite
function allCamDirs() {
  try { return fs.readdirSync(REC_DIR).filter(n => CAM_RE.test(n)); } catch { return []; }
}

function cleanup(retentionDays, reserveBytesMin = 10 * 1024 ** 3) {
  const cutoff = Date.now() - retentionDays * 86400000;
  let removed = 0;
  for (const cam of allCamDirs()) {
    for (const name of listFiles(cam)) {
      if (parseStart(name) >= cutoff) break; // sorted: the rest are newer
      try { fs.unlinkSync(path.join(camDir(cam), name)); removed++; } catch { /* ignore */ }
    }
  }
  // Disk nearly full: overwrite the oldest footage first (all cameras), like an NVR.
  const { total, free } = diskSpace();
  const reserve = Math.max(reserveBytesMin, total * 0.05);
  if (total && free < reserve) {
    const all = [];
    for (const cam of allCamDirs()) for (const name of listFiles(cam)) all.push({ cam, name, start: parseStart(name) });
    all.sort((a, b) => a.start - b.start);
    let need = reserve - free;
    for (const f of all.slice(0, Math.max(0, all.length - 2))) {
      if (need <= 0) break;
      const p = path.join(camDir(f.cam), f.name);
      try { const s = fs.statSync(p).size; fs.unlinkSync(p); need -= s; removed++; } catch { /* ignore */ }
    }
  }
  return removed;
}

// ---------------------------------------------------------------- status
let usageCache = { at: 0, data: {} };
function usage() {
  if (Date.now() - usageCache.at < 60000) return usageCache.data;
  const data = {};
  for (const cam of allCamDirs()) {
    const files = listFiles(cam);
    let bytes = 0;
    for (const n of files) { try { bytes += fs.statSync(path.join(camDir(cam), n)).size; } catch { /* ignore */ } }
    data[cam] = { bytes, files: files.length, oldest: files.length ? parseStart(files[0]) : null, newest: files.length ? parseStart(files[files.length - 1]) : null };
  }
  usageCache = { at: Date.now(), data };
  return data;
}

function status() {
  const disk = diskCheck();
  const space = diskSpace();
  const use = usage();
  const recBytes = Object.values(use).reduce((a, b) => a + b.bytes, 0);
  const cams = {};
  for (const [camId, j] of jobs) cams[camId] = { state: j.state, error: j.error, since: j.since };
  return {
    dir: REC_DIR, ffmpeg: ffmpegAvailable(), disk, total: space.total, free: space.free,
    recordingBytes: recBytes, segmentSeconds: SEGMENT_SEC, recorders: cams, usage: use,
  };
}

function stopAll() { for (const camId of [...jobs.keys()]) stopJob(camId); }

module.exports = {
  REC_DIR, sync, segments, filePath, cleanup, status, watchdog, stopAll, diskSpace, FFMPEG, CAM_RE,
  ffmpegAvailable,
};
