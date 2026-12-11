'use strict';
// Privileged half of the software update. Runs as root (systemd) / SYSTEM (Windows service), never
// as the web app's own account. It trusts nothing in the data folder except a package whose
// signature matches the public key installed at setup time (config/update-public.pem).
//   node apply-update.js            apply a pending package once
//   node apply-update.js --watch    poll for one every few seconds (Windows)
const fs = require('node:fs');
const path = require('node:path');
const crypto = require('node:crypto');
const { execFileSync } = require('node:child_process');

const APP_DIR = path.resolve(process.env.GIV_APP_DIR || path.join(__dirname, '..'));
const ROOT = path.dirname(APP_DIR);
const DATA_DIR = process.env.GIV_DATA_DIR || path.join(ROOT, 'data');
const UPDATE_DIR = path.join(DATA_DIR, 'update');
const KEY_FILE = process.env.GIV_UPDATE_KEY || path.join(ROOT, 'config', 'update-public.pem');
const SERVICE = process.env.GIV_SERVICE || 'guru-it-vision';
const WIN = process.platform === 'win32';
const log = m => console.log(`[update] ${m}`);

const newer = (a, b) => {
  const pa = a.split('.').map(Number), pb = b.split('.').map(Number);
  for (let i = 0; i < 3; i++) if ((pa[i] || 0) !== (pb[i] || 0)) return (pa[i] || 0) > (pb[i] || 0);
  return false;
};

function service(action) {
  if (process.env.GIV_NO_SERVICE) return; // tests
  if (WIN) execFileSync('net', [action, SERVICE], { stdio: 'ignore' });
  else execFileSync('systemctl', [action, SERVICE], { stdio: 'ignore' });
}

function finish(result) {
  const f = path.join(UPDATE_DIR, 'result.json');
  fs.writeFileSync(f, JSON.stringify({ ...result, at: new Date().toISOString() }));
  fs.rmSync(path.join(UPDATE_DIR, 'pending.json'), { force: true });
  if (!WIN) { // hand the files back to the web app's account
    try { const s = fs.statSync(DATA_DIR); fs.chownSync(f, s.uid, s.gid); fs.chownSync(UPDATE_DIR, s.uid, s.gid); } catch { /* best effort */ }
  }
  log(result.ok ? `ติดตั้งเวอร์ชัน ${result.version} แล้ว` : `ล้มเหลว: ${result.error}`);
}

function applyPending() {
  const pend = path.join(UPDATE_DIR, 'pending.json');
  if (!fs.existsSync(pend)) return;
  let info;
  try { info = JSON.parse(fs.readFileSync(pend, 'utf8')); } catch { return finish({ ok: false, error: 'pending.json อ่านไม่ได้' }); }
  const stage = path.join(ROOT, 'update-stage');
  let stopped = false;
  try {
    if (!/^[\w.-]+\.tar\.gz$/.test(info.file || '') || !/^\d+\.\d+\.\d+$/.test(info.version || '')) throw new Error('ข้อมูลแพ็กเกจไม่ถูกต้อง');
    const key = crypto.createPublicKey(fs.readFileSync(KEY_FILE));
    const bytes = fs.readFileSync(path.join(UPDATE_DIR, info.file)); // read once: what we verify is what we extract
    if (!crypto.verify(null, bytes, key, Buffer.from(String(info.signature), 'base64'))) throw new Error('ลายเซ็นไม่ถูกต้อง');

    fs.rmSync(stage, { recursive: true, force: true });
    fs.mkdirSync(stage, { recursive: true });
    const tarball = path.join(stage, 'pkg.tar.gz');
    fs.writeFileSync(tarball, bytes);
    const next = path.join(stage, 'app');
    fs.mkdirSync(next);
    execFileSync('tar', ['-xzf', '../pkg.tar.gz', ...(WIN ? [] : ['--no-same-owner'])], { cwd: next, stdio: 'ignore' });
    const nextPkg = JSON.parse(fs.readFileSync(path.join(next, 'package.json'), 'utf8'));
    const curPkg = JSON.parse(fs.readFileSync(path.join(APP_DIR, 'package.json'), 'utf8'));
    if (nextPkg.version !== info.version) throw new Error('เวอร์ชันในแพ็กเกจไม่ตรงกับที่ประกาศ');
    if (!newer(nextPkg.version, curPkg.version)) throw new Error(`เวอร์ชัน ${nextPkg.version} ไม่ใหม่กว่าที่ใช้อยู่ (${curPkg.version})`);
    if (!fs.existsSync(path.join(next, 'server', 'app.js')) || !fs.existsSync(path.join(next, 'public', 'index.html'))) throw new Error('แพ็กเกจไม่ครบ');
    if (!WIN) execFileSync('chmod', ['-R', 'u=rwX,go=rX', next]);

    log(`หยุดบริการและสลับเป็นเวอร์ชัน ${nextPkg.version}`);
    service('stop'); stopped = true;
    const prev = path.join(ROOT, 'app.prev');
    fs.rmSync(prev, { recursive: true, force: true });
    fs.renameSync(APP_DIR, prev);
    try { fs.renameSync(next, APP_DIR); } catch (e) { fs.renameSync(prev, APP_DIR); throw e; }
    service('start'); stopped = false;
    fs.rmSync(stage, { recursive: true, force: true });
    finish({ ok: true, version: nextPkg.version, from: curPkg.version });
  } catch (e) {
    if (stopped) { try { service('start'); } catch { /* leave it to the service manager */ } }
    fs.rmSync(stage, { recursive: true, force: true });
    finish({ ok: false, error: e.message });
  }
}

if (process.argv.includes('--watch')) {
  log('เฝ้ารอแพ็กเกจอัปเดต');
  setInterval(() => { try { applyPending(); } catch (e) { log(e.message); } }, 5000);
} else applyPending();
