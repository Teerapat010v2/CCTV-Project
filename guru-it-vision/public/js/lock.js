'use strict';
/* ------------------------------------------------------------ screen lock (this device only)
   Locked: only the live picture stays; every other page asks for the code first (like an NVR). The code
   is kept in this browser, salted and hashed, so each machine has its own.
   shortcut: a lock for people who walk up to the screen, not a security boundary (the sign-in stays open
   and the browser's own storage can be cleared); move the lock to the server if it must hold against
   someone with the browser's tools. */

// SHA-256 in plain JS: crypto.subtle does not exist on http:// pages, which is how a LAN install is opened.
const sha256 = (() => {
  const primes = [];
  for (let n = 2; primes.length < 64; n++) if (primes.every(p => n % p)) primes.push(n);
  const frac = x => Math.floor((x - Math.floor(x)) * 4294967296);
  const K = primes.map(p => frac(Math.cbrt(p)));
  const H0 = primes.slice(0, 8).map(p => frac(Math.sqrt(p)));
  const rotr = (x, n) => (x >>> n) | (x << (32 - n));
  return bytes => { // Uint8Array in, Uint8Array(32) out; inputs here are a few bytes
    const len = bytes.length, size = ((len + 9 + 63) >> 6) << 6;
    const m = new Uint8Array(size);
    m.set(bytes);
    m[len] = 0x80;
    const dv = new DataView(m.buffer);
    dv.setUint32(size - 4, len * 8);
    const h = H0.slice(), w = new Uint32Array(64);
    for (let o = 0; o < size; o += 64) {
      for (let i = 0; i < 16; i++) w[i] = dv.getUint32(o + i * 4);
      for (let i = 16; i < 64; i++) {
        const a = w[i - 15], b = w[i - 2];
        w[i] = (w[i - 16] + (rotr(a, 7) ^ rotr(a, 18) ^ (a >>> 3)) + w[i - 7] + (rotr(b, 17) ^ rotr(b, 19) ^ (b >>> 10))) >>> 0;
      }
      let [a, b, c, d, e, f, g, x] = h;
      for (let i = 0; i < 64; i++) {
        const t1 = x + (rotr(e, 6) ^ rotr(e, 11) ^ rotr(e, 25)) + ((e & f) ^ (~e & g)) + K[i] + w[i];
        const t2 = (rotr(a, 2) ^ rotr(a, 13) ^ rotr(a, 22)) + ((a & b) ^ (a & c) ^ (b & c));
        x = g; g = f; f = e; e = (d + t1) >>> 0; d = c; c = b; b = a; a = (t1 + t2) >>> 0;
      }
      [a, b, c, d, e, f, g, x].forEach((v, i) => { h[i] = (h[i] + v) >>> 0; });
    }
    const out = new Uint8Array(32);
    h.forEach((v, i) => new DataView(out.buffer).setUint32(i * 4, v));
    return out;
  };
})();

const lockHex = bytes => [...bytes].map(x => x.toString(16).padStart(2, '0')).join('');
function lockHash(salt, pin) {
  let d = new TextEncoder().encode(salt + pin);
  for (let i = 0; i < 2000; i++) d = sha256(d); // slows down guessing a little
  return lockHex(d);
}
const hasPin = () => !!localStorage.giv_pin;
const isLocked = () => localStorage.giv_lock === '1' && hasPin();
function pinOk(pin) {
  const [salt, hash] = (localStorage.giv_pin || '').split(':');
  return !!hash && lockHash(salt, pin) === hash;
}
function savePin(pin) {
  const salt = lockHex(crypto.getRandomValues(new Uint8Array(8)));
  localStorage.giv_pin = salt + ':' + lockHash(salt, pin);
}

// shows or hides the locked layout (CSS: body.locked) and names the lock button for what it does now
function syncLock() {
  const on = isLocked();
  document.body.classList.toggle('locked', on);
  // the only control on a locked screen; every other bar is hidden by CSS
  let u = $('.unlock-btn');
  if (on && !u) {
    u = document.createElement('button');
    u.className = 'unlock-btn';
    u.type = 'button';
    u.textContent = 'ปลดล็อก';
    u.onclick = unlockSheet;
    document.body.append(u);
  } else if (!on && u) u.remove();
  const b = $('[data-act="lock"]');
  if (b) {
    const t = i18n.tr(on ? 'ปลดล็อกหน้าจอ' : 'ล็อกหน้าจอ');
    b.title = t;
    b.setAttribute('aria-label', t);
  }
}

function lockNow() {
  if (!hasPin()) return pinSheet(lockNow);
  localStorage.giv_lock = '1';
  closeSheet();
  syncLock();
  if (!/^#\/(live|view)(\/|$)/.test(location.hash)) location.hash = '#/live'; // stay on the camera being watched
  // fill the whole monitor (a page reload cannot do this by itself; the bars stay hidden either way)
  if (document.fullscreenElement) return;
  // the desktop app can cover the monitor without a click (an automatic lock has none); a browser cannot
  if (window.givFullscreen) { if (!lockWentFull) { lockWentFull = true; window.givFullscreen(true); } }
  else if (document.documentElement.requestFullscreen) document.documentElement.requestFullscreen().then(() => { lockWentFull = true; }).catch(() => {});
}
let lockWentFull = false;

function unlock() {
  delete localStorage.giv_lock;
  closeSheet();
  syncLock();
  if (lockWentFull) { // back the way it was
    if (document.fullscreenElement) document.exitFullscreen();
    else if (window.givFullscreen) window.givFullscreen(false);
  }
  lockWentFull = false;
  lastActive = Date.now();
  toast('ปลดล็อกหน้าจอแล้ว');
}

let lockFails = 0, lockWaitUntil = 0;
function unlockSheet() {
  const sheet = openSheet(`${sheetHeader('ปลดล็อกหน้าจอ')}
    <div class="note hidden" data-note></div>
    <form data-pin style="display:grid;gap:10px" novalidate>
      <label class="field"><span>รหัสล็อก</span><input class="input" name="pin" type="password" autocomplete="off"></label>
      <div><button class="btn" type="submit">ปลดล็อก</button></div>
    </form>
    <form data-acct style="display:grid;gap:10px" novalidate>
      <b>ลืมรหัส?</b>
      <div class="muted" style="font-size:12px">ใส่รหัสผ่านของบัญชีที่ใช้อยู่ เพื่อปลดล็อกและลบรหัสล็อกของเครื่องนี้</div>
      <label class="field"><span>รหัสผ่านบัญชีของคุณ</span><input class="input" name="password" type="password" autocomplete="current-password"></label>
      <div><button class="btn ghost" type="submit">ปลดล็อกด้วยรหัสบัญชี</button></div>
    </form>`);
  const say = noteSetter(sheet);
  $('[data-pin]', sheet).onsubmit = e => {
    e.preventDefault();
    const f = e.target;
    if (Date.now() < lockWaitUntil) return say('ใส่รหัสผิดหลายครั้ง กรุณารอสักครู่', 'bad');
    if (pinOk(f.pin.value)) { lockFails = 0; return unlock(); }
    if (++lockFails >= 5) { lockFails = 0; lockWaitUntil = Date.now() + 30000; }
    f.pin.value = '';
    say('รหัสไม่ถูกต้อง', 'bad');
  };
  $('[data-acct]', sheet).onsubmit = async e => {
    e.preventDefault();
    try {
      await api('/api/login', { method: 'POST', body: { username: state.me.username, password: e.target.password.value } });
      delete localStorage.giv_pin;
      unlock();
    } catch (err) { say(err.message, 'bad'); }
  };
  sheet.querySelector('[name="pin"]').focus();
}

// set, change or remove the code; `after` runs once it is saved
function pinSheet(after) {
  const had = hasPin();
  const sheet = openSheet(`${sheetHeader('รหัสล็อกหน้าจอ')}
    <div class="muted" style="font-size:13px">ใช้เฉพาะเครื่องนี้ เมื่อล็อกแล้วดูภาพสดได้อย่างเดียว ถ้าจะเปิดหน้าอื่นต้องใส่รหัสนี้ ใช้กันคนที่เดินมากดเล่น ไม่ใช่การป้องกันขั้นสูง</div>
    <form data-pin style="display:grid;gap:10px" novalidate>
      ${had ? '<label class="field"><span>รหัสปัจจุบัน</span><input class="input" name="old" type="password" autocomplete="off"></label>' : ''}
      <label class="field"><span>รหัสใหม่</span><input class="input" name="pin" type="password" autocomplete="off" placeholder="อย่างน้อย 4 ตัว"></label>
      <label class="field"><span>ยืนยันรหัสใหม่</span><input class="input" name="pin2" type="password" autocomplete="off"></label>
      <div class="note hidden" data-note></div>
      <div class="actions">${had ? '<button class="btn ghost left" type="button" data-remove>ลบรหัส</button>' : ''}<button class="btn" type="submit">บันทึก</button></div>
    </form>`);
  const say = noteSetter(sheet);
  const form = $('[data-pin]', sheet);
  const oldOk = () => !had || pinOk(form.old.value);
  form.onsubmit = e => {
    e.preventDefault();
    if (!oldOk()) return say('รหัสปัจจุบันไม่ถูกต้อง', 'bad');
    if (form.pin.value.length < 4) return say('รหัสสั้นเกินไป (อย่างน้อย 4 ตัว)', 'bad');
    if (form.pin.value !== form.pin2.value) return say('รหัสสองช่องไม่ตรงกัน', 'bad');
    savePin(form.pin.value);
    closeSheet();
    toast('บันทึกรหัสล็อกแล้ว');
    if (after) after();
  };
  const rm = $('[data-remove]', sheet);
  if (rm) rm.onclick = () => {
    if (!oldOk()) return say('รหัสปัจจุบันไม่ถูกต้อง', 'bad');
    delete localStorage.giv_pin;
    delete localStorage.giv_lock;
    closeSheet();
    syncLock();
    toast('ลบรหัสล็อกแล้ว');
    if (after) after();
  };
  sheet.querySelector(had ? '[name="old"]' : '[name="pin"]').focus();
}

// the "screen lock" card on the settings page
function drawLockCard(box) {
  box.innerHTML = `<div class="muted">${hasPin() ? 'ตั้งรหัสล็อกแล้ว' : 'ยังไม่ได้ตั้งรหัสล็อก'}</div>
    <div style="display:flex;flex-wrap:wrap;gap:8px;margin-top:10px">
      <button class="btn" type="button" data-lock-now>ล็อกตอนนี้</button>
      <button class="btn ghost" type="button" data-lock-set>${hasPin() ? 'เปลี่ยนหรือลบรหัส' : 'ตั้งรหัส'}</button>
    </div>
    <label style="display:flex;gap:10px;align-items:center;margin-top:12px"><input type="checkbox" data-lock-auto ${autoLockOn() ? 'checked' : ''}><span>ล็อกอัตโนมัติเมื่อไม่ใช้งาน 30 วินาที (ต้องตั้งรหัสก่อน)</span></label>`;
  $('[data-lock-auto]', box).onchange = e => { localStorage.giv_autolock = e.target.checked ? '1' : '0'; lastActive = Date.now(); };
  $('[data-lock-now]', box).onclick = lockNow;
  $('[data-lock-set]', box).onclick = () => pinSheet(() => drawLockCard(box));
}

/* ------------------------------------------------------------ automatic lock: nobody touches the screen */
const AUTO_LOCK_MS = 30000;
let lastActive = Date.now();
for (const ev of ['pointermove', 'pointerdown', 'keydown', 'wheel', 'touchstart']) {
  document.addEventListener(ev, () => { lastActive = Date.now(); }, { capture: true, passive: true });
}
const autoLockOn = () => localStorage.giv_autolock !== '0';
setInterval(() => {
  if (!autoLockOn() || !hasPin() || isLocked() || Date.now() - lastActive < AUTO_LOCK_MS) return;
  if (!state.me || !$('.shell')) return; // sign-in or renewal page: nothing to lock
  const v = document.querySelector('#view video');
  if (talking || (/^#\/playback/.test(location.hash) && v && !v.paused)) return; // being watched or spoken into
  lockNow();
}, 1000);
