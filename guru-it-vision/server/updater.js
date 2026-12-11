'use strict';
// App-side software update: find a newer signed package, download and verify it, then hand it to
// the privileged applier (apply-update.js, runs as root/SYSTEM) which swaps the files and restarts
// the service. This process never writes its own code.
const fs = require('node:fs');
const path = require('node:path');
const crypto = require('node:crypto');
const store = require('./store');
const pkg = require('../package.json');

const MAX_BYTES = 300 * 1024 * 1024;
const UPDATE_DIR = path.join(store.DATA_DIR, 'update');
const KEY_FILE = process.env.GIV_UPDATE_KEY || path.join(store.DATA_DIR, '..', 'config', 'update-public.pem');
const st = { state: 'idle', latest: null, error: '', checkedAt: 0, result: null };

const sourceUrl = () => (store.settings().updateUrl || process.env.GIV_UPDATE_URL || '').trim().replace(/\/+$/, '');
const publicKey = () => { try { return crypto.createPublicKey(fs.readFileSync(KEY_FILE)); } catch { return null; } };
const canApply = () => process.env.GIV_SELF_UPDATE === '1' && !!publicKey();

function newer(a, b) { // is version a newer than b
  const pa = String(a).split('.').map(Number), pb = String(b).split('.').map(Number);
  for (let i = 0; i < 3; i++) if ((pa[i] || 0) !== (pb[i] || 0)) return (pa[i] || 0) > (pb[i] || 0);
  return false;
}

async function get(url, limit) {
  const r = await fetch(url, { signal: AbortSignal.timeout(limit ? 600000 : 15000), headers: { 'user-agent': 'GuruITVision-updater' } });
  if (!r.ok) throw new Error(`เซิร์ฟเวอร์อัปเดตตอบกลับ ${r.status}`);
  return r;
}

function readResult() {
  try { return JSON.parse(fs.readFileSync(path.join(UPDATE_DIR, 'result.json'), 'utf8')); } catch { return null; }
}

async function check() {
  const base = sourceUrl();
  if (!base) { st.state = 'error'; st.error = 'ยังไม่ได้ตั้งที่อยู่เซิร์ฟเวอร์อัปเดต'; return status(); }
  st.state = 'checking'; st.error = '';
  try {
    const m = await (await get(`${base}/latest.json`)).json();
    if (!m || !/^\d+\.\d+\.\d+$/.test(m.version) || !/^[\w.-]+\.tar\.gz$/.test(m.file || '') || !m.sha256 || !m.signature) throw new Error('ข้อมูลอัปเดตไม่ถูกต้อง');
    st.latest = { version: m.version, notes: String(m.notes || '').slice(0, 2000), date: m.date || '', size: m.size || 0, manifest: m };
    st.state = newer(m.version, pkg.version) ? 'available' : 'current';
  } catch (e) {
    st.state = 'error'; st.error = `เช็กอัปเดตไม่สำเร็จ: ${e.message}`;
  }
  st.checkedAt = Date.now();
  return status();
}

async function apply() {
  if (!canApply()) throw new Error('เครื่องนี้ไม่ได้ติดตั้งด้วยตัวติดตั้ง จึงอัปเดตอัตโนมัติไม่ได้');
  if (st.state !== 'available' || !st.latest) throw new Error('ไม่มีอัปเดตใหม่ให้ติดตั้ง');
  const m = st.latest.manifest;
  st.state = 'downloading'; st.error = '';
  try {
    const r = await get(`${sourceUrl()}/${m.file}`, true);
    const bytes = Buffer.from(await r.arrayBuffer());
    if (bytes.length > MAX_BYTES) throw new Error('ไฟล์อัปเดตใหญ่ผิดปกติ');
    if (crypto.createHash('sha256').update(bytes).digest('hex') !== m.sha256) throw new Error('ไฟล์อัปเดตเสียหาย (checksum ไม่ตรง)');
    if (!crypto.verify(null, bytes, publicKey(), Buffer.from(m.signature, 'base64'))) throw new Error('ลายเซ็นไม่ถูกต้อง ไฟล์นี้ไม่ได้มาจากผู้พัฒนา');
    fs.mkdirSync(UPDATE_DIR, { recursive: true });
    fs.rmSync(path.join(UPDATE_DIR, 'result.json'), { force: true });
    fs.writeFileSync(path.join(UPDATE_DIR, m.file), bytes);
    // pending.json is written last: it is what wakes the applier
    fs.writeFileSync(path.join(UPDATE_DIR, 'pending.json'), JSON.stringify({ file: m.file, version: m.version, signature: m.signature, sha256: m.sha256 }));
    st.state = 'installing';
  } catch (e) {
    st.state = 'error'; st.error = `อัปเดตไม่สำเร็จ: ${e.message}`;
  }
  return status();
}

function status() {
  const result = readResult();
  if (st.state === 'installing' && result && !fs.existsSync(path.join(UPDATE_DIR, 'pending.json'))) {
    if (!result.ok) { st.state = 'error'; st.error = `ติดตั้งไม่สำเร็จ: ${result.error}`; }
  }
  return {
    current: pkg.version, state: st.state, error: st.error, checkedAt: st.checkedAt,
    latest: st.latest && { version: st.latest.version, notes: st.latest.notes, date: st.latest.date, size: st.latest.size },
    source: sourceUrl(), canApply: canApply(), lastResult: result,
  };
}

/** Releases this server publishes for the sites that point their update source at it. */
const RELEASE_DIR = path.join(store.DATA_DIR, 'releases');
const releaseFile = name => (/^[\w.-]+$/.test(name) && !name.startsWith('.') ? path.join(RELEASE_DIR, name) : null);

module.exports = { check, apply, status, releaseFile, newer };
