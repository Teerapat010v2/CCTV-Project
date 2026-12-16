'use strict';
/* Guru IT Vision — single-page app, plain JS, no build step. */

const $ = (s, el = document) => el.querySelector(s);
const esc = s => String(s ?? '').replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));

const ICON = {
  overview: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round"><rect x="3" y="3" width="7" height="9" rx="1"/><rect x="14" y="3" width="7" height="5" rx="1"/><rect x="14" y="12" width="7" height="9" rx="1"/><rect x="3" y="16" width="7" height="5" rx="1"/></svg>',
  live: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="3" y="3" width="7.5" height="7.5" rx="1.5"/><rect x="13.5" y="3" width="7.5" height="7.5" rx="1.5"/><rect x="3" y="13.5" width="7.5" height="7.5" rx="1.5"/><rect x="13.5" y="13.5" width="7.5" height="7.5" rx="1.5"/></svg>',
  devices: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round"><path d="M3 7h12v10H3z"/><path d="M15 10.5 21 7v10l-6-3.5"/></svg>',
  sites: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round"><path d="M12 21s-7-6.2-7-11.5a7 7 0 0 1 14 0C19 14.8 12 21 12 21z"/><circle cx="12" cy="9.5" r="2.5"/></svg>',
  users: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><circle cx="9" cy="8" r="3.5"/><path d="M2.5 20c.8-3.6 3.4-5.5 6.5-5.5s5.7 1.9 6.5 5.5"/><path d="M16 4.8a3.5 3.5 0 0 1 0 6.4M18.5 14.8c1.6.8 2.6 2.6 3 5.2"/></svg>',
  me: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><circle cx="12" cy="8" r="4"/><path d="M4 21c1-4.2 4.1-6.5 8-6.5s7 2.3 8 6.5"/></svg>',
  plus: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round"><path d="M12 5v14M5 12h14"/></svg>',
  back: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M15 5l-7 7 7 7"/></svg>',
  close: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round"><path d="M6 6l12 12M18 6 6 18"/></svg>',
  chev: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M9 5l7 7-7 7"/></svg>',
  prev: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M15 5l-7 7 7 7"/></svg>',
  full: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M4 9V4h5M20 9V4h-5M4 15v5h5M20 15v5h-5"/></svg>',
  events: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 8V5a1 1 0 0 1 1-1h3M16 4h3a1 1 0 0 1 1 1v3M20 16v3a1 1 0 0 1-1 1h-3M8 20H5a1 1 0 0 1-1-1v-3"/><circle cx="12" cy="10" r="2.5"/><path d="M8 17c.6-2.2 2.1-3.3 4-3.3s3.4 1.1 4 3.3"/></svg>',
  snap: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 8h3l1.5-2h7L17 8h3v11H4z"/><circle cx="12" cy="13" r="3.5"/></svg>',
  awake: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><circle cx="12" cy="12" r="4"/><path d="M12 3v2M12 19v2M3 12h2M19 12h2M5.6 5.6 7 7M17 17l1.4 1.4M18.4 5.6 17 7M7 17l-1.4 1.4"/></svg>',
  playback: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 12a9 9 0 1 0 3-6.7"/><path d="M3 4v5h5"/><path d="M12 7.5V12l3 2"/></svg>',
  disk: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round"><rect x="3" y="4" width="18" height="16" rx="2"/><path d="M3 14h18"/><circle cx="17" cy="17" r=".8" fill="currentColor"/></svg>',
  menu: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round"><path d="M4 7h16M4 12h16M4 17h16"/></svg>',
  theme: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="8"/><path d="M12 4v16" /><path d="M12 4a8 8 0 0 1 0 16z" fill="currentColor"/></svg>',
  down: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><path d="M5 9l7 7 7-7"/></svg>',
  lock: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><rect x="5" y="11" width="14" height="9" rx="2"/><path d="M8 11V8a4 4 0 0 1 8 0v3"/></svg>',
  search: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round"><circle cx="11" cy="11" r="6.5"/><path d="m16 16 4.5 4.5"/></svg>',
};

const state = {
  me: null,
  sites: [],
  siteId: localStorage.giv_site_id || 'local',
  cameras: [],
  layout: Number(localStorage.giv_layout) || 4,
  quality: localStorage.giv_quality === 'main' ? 'main' : 'sub',
  zone: localStorage.giv_zone || '',
  page: 0,
  brands: {},
};
let timers = [];

/* ------------------------------------------------------------ wall mode (whole page full screen) and keep-awake */
let wake = null;
async function syncWake() {
  const want = (localStorage.giv_awake === '1' || document.fullscreenElement) && !document.hidden && /^#\/(live|view)/.test(location.hash || '#/live');
  try {
    if (want && !wake && navigator.wakeLock) { wake = await navigator.wakeLock.request('screen'); wake.onrelease = () => { wake = null; }; }
    else if (!want && wake) { await wake.release(); wake = null; }
  } catch { /* denied (battery saver, or not https) */ }
}
function toggleWall() {
  if (document.fullscreenElement) document.exitFullscreen();
  else document.documentElement.requestFullscreen().catch(() => {});
}
document.addEventListener('fullscreenchange', () => { document.body.classList.toggle('wall', !!document.fullscreenElement); syncWake(); });
document.addEventListener('visibilitychange', syncWake);
window.addEventListener('hashchange', syncWake);
document.addEventListener('keydown', e => {
  if (!$('.single') || e.ctrlKey || e.metaKey || e.altKey || /^(INPUT|TEXTAREA|SELECT)$/.test(e.target.tagName)) return;
  const act = { ArrowLeft: 'prevcam', ArrowRight: 'nextcam', f: 'full', s: 'snap' }[e.key];
  const b = act && $(`.single [data-act="${act}"]`);
  if (b) { e.preventDefault(); b.click(); }
});

/* ------------------------------------------------------------ utilities */
function applyTheme() {
  document.documentElement.dataset.theme = localStorage.giv_theme || 'dark'; // monitoring apps default to dark
}
applyTheme();

let toastTimer;
function toast(msg) {
  const t = $('#toast');
  t.textContent = msg;
  t.classList.add('show');
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => t.classList.remove('show'), 2600);
}

async function api(path, { method = 'GET', body } = {}) {
  const opts = { method, headers: {}, credentials: 'same-origin' };
  if (body !== undefined) { opts.headers['Content-Type'] = 'application/json'; opts.body = JSON.stringify(body); }
  const res = await fetch(path, opts);
  let data = null;
  try { data = await res.json(); } catch { /* empty */ }
  if (res.status === 401 && !['/api/login', '/api/me', '/api/me/password'].includes(path)) {
    state.me = null;
    renderLogin();
    throw new Error('กรุณาเข้าสู่ระบบ');
  }
  if (!res.ok) throw new Error((data && data.error) || `เกิดข้อผิดพลาด (${res.status})`);
  return data;
}

// Base path for calls about the selected site's cameras (this server or a remote one).
const siteBase = (id = state.siteId) => `/s/${encodeURIComponent(id)}`;
const currentSite = () => state.sites.find(s => s.id === state.siteId);

function formData(form) {
  return Object.fromEntries(new FormData(form).entries());
}

// Alert settings: the secrets are never sent back, so an empty token field keeps the saved one.
async function drawNotify(f) {
  const msg = f.querySelector('[data-notify-msg]');
  const fill = n => {
    f.telegramChat.value = n.telegramChat || ''; f.lineTo.value = n.lineTo || '';
    f.labels.value = n.labels || ''; f.cooldown.value = n.cooldown || '';
    f.telegramToken.value = f.lineToken.value = '';
    f.telegramToken.placeholder = n.hasTelegramToken ? 'ตั้งไว้แล้ว (เว้นว่างเพื่อใช้ค่าเดิม)' : '';
    f.lineToken.placeholder = n.hasLineToken ? 'ตั้งไว้แล้ว (เว้นว่างเพื่อใช้ค่าเดิม)' : '';
  };
  try { fill(await api('/api/notify')); } catch (err) { msg.textContent = err.message; }
  f.onsubmit = async e => {
    e.preventDefault();
    try { fill(await api('/api/notify', { method: 'PUT', body: formData(f) })); toast('บันทึกแล้ว'); }
    catch (err) { toast(err.message); }
  };
  f.querySelector('[data-notify-test]').onclick = async () => {
    msg.textContent = 'กำลังส่ง…';
    try {
      const r = await api('/api/notify/test', { method: 'POST' });
      msg.textContent = Object.entries(r).map(([k, v]) => k + ': ' + (v === 'ok' ? 'ส่งแล้ว' : v)).join(' · ');
    } catch (err) { msg.textContent = err.message; }
  };
}

function clearTimers() {
  timers.forEach(clearInterval);
  timers = [];
}

const dotClass = (v, problem) => (problem ? 'off' : v === true ? 'on' : v === false ? 'off' : '');

function fmtTime(iso) {
  const d = new Date(iso);
  return d.toLocaleString(i18n.locale, { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit', second: '2-digit' });
}

/* ------------------------------------------------------------ player (go2rtc web component) */
let playerReady = null;
function loadPlayer() {
  if (!playerReady) {
    playerReady = import('/go2rtc/video-stream.js')
      .then(() => customElements.whenDefined('video-stream'))
      .catch(e => { playerReady = null; throw e; });
  }
  return playerReady;
}

const PROBLEM_TEXT = {
  'bad-password': 'รหัสผ่านกล้องไม่ถูกต้อง',
  'not-found': 'ไม่พบช่องภาพ — เช็กยี่ห้อหรือจำนวนช่อง',
  offline: 'กล้องออฟไลน์ / เชื่อมต่อไม่ได้',
};
const NO_VIDEO_TEXT = 'ยังไม่มีภาพ — ถ้ากล้องตั้งเป็น H.265 ให้กด SD หรือตั้งกล้องเป็น H.264';

// Can this browser play H.265? (Safari and some Chrome/Edge builds can; most Windows browsers can't.)
const CAN_HEVC = (() => {
  const t = 'video/mp4; codecs="hvc1.1.6.L153.B0"';
  try {
    return !!((window.ManagedMediaSource && window.ManagedMediaSource.isTypeSupported(t)) ||
      (window.MediaSource && window.MediaSource.isTypeSupported(t)));
  } catch { return false; }
})();

// Picks the stream to play: an H.265 main stream falls back to the H.264 sub stream when needed.
function pickStream(cam, quality) {
  const codec = k => (k === 'main' ? cam.codecMain : cam.codecSub) || '';
  let q = quality;
  if (q === 'main' && codec('main') === 'H265' && !CAN_HEVC && codec('sub') && codec('sub') !== 'H265') q = 'sub';
  return { q, unplayable: codec(q) === 'H265' && !CAN_HEVC };
}
const HEVC_TEXT = 'กล้องส่งภาพแบบ H.265 ซึ่งเบราว์เซอร์นี้เล่นไม่ได้ — ตั้งกล้องเป็น H.264 หรือดูผ่าน Safari / iPhone';

function playIn(container, cam, quality) {
  const { q, unplayable } = pickStream(cam, quality);
  if (unplayable) {
    container.insertAdjacentHTML('beforeend', `<div class="tile-msg bad"><div>⚠ ${HEVC_TEXT}</div></div>`);
    return Promise.resolve();
  }
  return mountPlayer(container, `${cam.id}_${q}`);
}

function problemHtml(problem) {
  const fix = state.me && state.me.role === 'admin' && problem !== 'offline' ? '<br><small>แก้ไขได้ที่แท็บอุปกรณ์</small>' : '';
  return `<div class="tile-msg bad"><div>⚠ ${PROBLEM_TEXT[problem] || problem}${fix}</div></div>`;
}

// If no picture arrives within 12 s, say so instead of leaving a black box.
function watchVideo(container, el) {
  setTimeout(() => {
    if (!el.isConnected) return;
    const v = el.querySelector('video') || el.video;
    if (v && v.readyState >= 2) return;
    if (!container.querySelector('.tile-msg')) container.insertAdjacentHTML('beforeend', `<div class="tile-msg" data-novideo>${NO_VIDEO_TEXT}</div>`);
    if (v) v.addEventListener('playing', () => container.querySelector('[data-novideo]')?.remove(), { once: true });
  }, 12000);
}

function mountPlayer(container, streamName, siteId = state.siteId) {
  return loadPlayer().then(() => {
    const el = document.createElement('video-stream');
    el.mode = siteId === 'local' ? 'webrtc,mse,hls,mjpeg' : 'mse,hls,mjpeg'; // WebRTC media cannot cross the hub
    el.background = false;
    el.src = new URL(`${siteBase(siteId)}/api/ws?src=${encodeURIComponent(streamName)}`, location.href).toString();
    container.prepend(el);
    requestAnimationFrame(() => {
      if (el.video) { el.video.controls = false; el.video.muted = true; el.video.playsInline = true; }
    });
    watchVideo(container, el);
    return el;
  }).catch(() => {
    container.insertAdjacentHTML('afterbegin', '<div class="tile-msg">เชื่อมต่อระบบสตรีมไม่ได้</div>');
  });
}

/* ------------------------------------------------------------ login */
/* language: Thai / English (see i18n.js) */
function langLinks() {
  return ['th', 'en'].map(l => `<button type="button" class="link-btn ${i18n.lang === l ? 'on' : ''}" data-lang="${l}">${l === 'th' ? 'ไทย' : 'English'}</button>`).join(' · ');
}
function bindLang(root) {
  root.querySelectorAll('[data-lang]').forEach(b => b.onclick = () => { if (b.dataset.lang !== i18n.lang) i18n.set(b.dataset.lang); });
}

async function renderLogin() {
  clearTimers();
  let appName = 'Guru IT Vision';
  try { appName = (await fetch('/api/public').then(r => r.json())).appName; } catch { /* offline */ }
  document.title = appName;
  $('#root').innerHTML = `
    <div class="login">
      <aside class="login-hero">
        <img src="/icon.svg" alt="">
        <h1>${esc(appName)}</h1>
        <p>ดูกล้องวงจรปิดทุกยี่ห้อจากที่เดียว ทั้งในเครือข่ายภายในและออนไลน์</p>
        <ul><li>ดูสด ย้อนหลัง และบันทึกอัตโนมัติ</li><li>AI ตรวจจับคน รถ สัตว์</li><li>หลายพื้นที่ หลายเซิร์ฟเวอร์ กำหนดสิทธิ์ได้</li></ul>
      </aside>
      <form autocomplete="on">
        <div class="brand"><h2>เข้าสู่ระบบ</h2><div class="muted">ใช้บัญชีที่ผู้ดูแลระบบสร้างให้</div></div>
        <label class="field"><span>ชื่อผู้ใช้</span>
          <input class="input" name="username" autocomplete="username" autocapitalize="none" required></label>
        <label class="field"><span>รหัสผ่าน</span>
          <input class="input" name="password" type="password" autocomplete="current-password" required></label>
        <div class="err"></div>
        <button class="btn" type="submit">เข้าสู่ระบบ</button>
        <div class="lang-switch">${langLinks()}</div>
      </form>
    </div>`;
  const form = $('.login form');
  bindLang(form);
  form.username.focus();
  form.onsubmit = async e => {
    e.preventDefault();
    const btn = form.querySelector('button');
    btn.disabled = true;
    $('.err', form).textContent = '';
    try {
      await api('/api/login', { method: 'POST', body: formData(form) });
      await boot();
    } catch (err) {
      $('.err', form).textContent = err.message;
      btn.disabled = false;
    }
  };
}

/* ------------------------------------------------------------ shell + router */
function tabs() {
  const t = [{ id: 'live', icon: ICON.live, label: 'ดูสด' }, { id: 'playback', icon: ICON.playback, label: 'ย้อนหลัง' }, { id: 'events', icon: ICON.events, label: 'เหตุการณ์' }];
  if (state.me.role === 'admin') {
    t.push({ id: 'overview', icon: ICON.overview, label: 'ภาพรวม' });
    t.push({ id: 'devices', icon: ICON.devices, label: 'อุปกรณ์' });
    t.push({ id: 'sites', icon: ICON.sites, label: 'พื้นที่' });
    t.push({ id: 'users', icon: ICON.users, label: 'ผู้ใช้' });
  }
  t.push({ id: 'me', icon: ICON.me, label: 'ตั้งค่า' });
  return t;
}

/* Layout (like Outlook): app bar on top, module rail on the left, a folder-style pane (areas and
   cameras), a command bar with the page's actions, the content, and a status bar at the bottom. */
const THEME_NEXT = { auto: 'light', light: 'dark', dark: 'auto' };
const THEME_NAME = { auto: 'ตามเครื่อง', light: 'สว่าง', dark: 'มืด' };

function connectionInfo() {
  const h = location.hostname;
  const lan = h === 'localhost' || h === '[::1]' || /^(127\.|10\.|192\.168\.|172\.(1[6-9]|2\d|3[01])\.|169\.254\.)/.test(h) || !h.includes('.');
  const secure = location.protocol === 'https:';
  return { lan, secure, text: lan ? 'ในเครือข่าย (LAN)' : 'ออนไลน์', hint: secure ? 'เชื่อมต่อแบบเข้ารหัส (HTTPS)' : 'ยังไม่เข้ารหัส (HTTP) — ปุ่มพูดต้องใช้ HTTPS' };
}

function renderShell() {
  document.title = state.me.appName;
  const theme = localStorage.giv_theme || 'dark';
  $('#root').innerHTML = `
    <div class="shell">
      <header class="appbar">
        <button class="icon-btn menu-btn" data-act="pane" aria-label="เมนูพื้นที่และกล้อง">${ICON.menu}</button>
        <img class="logo" src="/icon.svg" alt="">
        <span class="brand">${esc(state.me.appName)}</span>
        <div class="spacer"></div>
        <button class="icon-btn" data-act="theme" title="โหมดสี: ${THEME_NAME[theme]} (กดเพื่อเปลี่ยน)" aria-label="เปลี่ยนโหมดสี">${ICON.theme}</button>
        <a class="userchip" href="#/me" title="บัญชีของฉัน"><span class="avatar">${esc((state.me.username || '?').slice(0, 1).toUpperCase())}</span><span class="uname">${esc(state.me.username)}</span></a>
      </header>
      <nav class="nav">
        ${tabs().map(t => `<a href="#/${t.id}" data-tab="${t.id}" title="${t.label}" aria-label="${t.label}">${t.icon}<span>${t.label}</span></a>`).join('')}
      </nav>
      <aside class="pane" id="pane">
        <div class="pane-head"><b>พื้นที่และกล้อง</b></div>
        <div class="pane-search"><input class="input" id="tree-q" type="search" placeholder="ค้นหากล้อง…" autocomplete="off"></div>
        <div class="tree" id="tree"></div>
      </aside>
      <section class="main">
        <div class="cmdbar"><h1 id="title"></h1><div id="top-actions"></div></div>
        <main class="view" id="view"></main>
      </section>
      <footer class="statusbar" id="status"></footer>
      <div class="scrim" data-act="pane-close"></div>
    </div>
    <div id="layer"></div>`;
  const shell = $('.shell');
  const closePane = () => shell.classList.remove('pane-open');
  // wide screen: hide / show the folder pane (remembered); narrow screen: slide-in drawer
  const syncPane = () => document.body.classList.toggle('pane-hidden', localStorage.giv_pane === '0');
  syncPane();
  $('[data-act="pane"]').onclick = () => {
    if (innerWidth > 1000) { localStorage.giv_pane = localStorage.giv_pane === '0' ? '1' : '0'; syncPane(); }
    else shell.classList.toggle('pane-open');
  };
  $('[data-act="pane-close"]').onclick = closePane;
  $('#pane').addEventListener('click', e => { if (e.target.closest('a')) closePane(); });
  $('[data-act="theme"]').onclick = e => {
    const next = THEME_NEXT[localStorage.giv_theme || 'dark'];
    localStorage.giv_theme = next; applyTheme();
    e.currentTarget.title = `โหมดสี: ${THEME_NAME[next]} (กดเพื่อเปลี่ยน)`;
    toast(`โหมดสี: ${THEME_NAME[next]}`);
  };
  $('#tree-q').oninput = drawTree;
}

/* ---- folder pane: areas (sites) and their cameras ---- */
function selectedCameraId() {
  const [, page, arg] = (location.hash || '').split('/');
  return (page === 'view' || page === 'playback') && arg ? decodeURIComponent(arg) : '';
}

const foldState = () => { try { return JSON.parse(localStorage.giv_fold || '{}'); } catch { return {}; } };

function drawTree() {
  const box = $('#tree');
  if (!box) return;
  const q = ($('#tree-q').value || '').trim().toLowerCase();
  const fold = q ? {} : foldState(); // a search shows every match
  const sel = selectedCameraId();
  const mode = (location.hash || '').startsWith('#/playback') ? 'playback' : 'view';
  const cams = (state.treeCams || []).filter(c => !q || c.name.toLowerCase().includes(q) || String(c.site || '').toLowerCase().includes(q));
  const zones = [...new Set(cams.map(c => c.site || 'ทั่วไป'))];
  const camHtml = c => `<a class="tree-cam ${c.id === sel ? 'on' : ''}" href="#/${mode}/${encodeURIComponent(c.id)}" title="${esc(c.name)}">
      <span class="dot ${dotClass(c.online, c.problem)}"></span><span class="n">${esc(c.name)}</span></a>`;
  const body = zones.map(z => `<button type="button" class="tree-zone" data-fold="z:${esc(z)}" aria-expanded="${!fold['z:' + z]}"><span class="caret">${fold['z:' + z] ? ICON.chev : ICON.down}</span>${esc(z)}</button>${fold['z:' + z] ? '' : cams.filter(c => (c.site || 'ทั่วไป') === z).map(camHtml).join('')}`).join('')
    || `<div class="tree-empty">${q ? 'ไม่พบกล้องที่ค้นหา' : 'ยังไม่มีกล้องในพื้นที่นี้'}</div>`;
  const sites = state.sites.length ? state.sites : [{ id: state.siteId, name: 'พื้นที่นี้', online: true }];
  box.innerHTML = sites.map(s => {
    const here = s.id === state.siteId;
    return `<a class="tree-site ${here ? 'on' : ''}" href="#/live/${encodeURIComponent(s.id)}" title="${esc(s.name)}">
        <span class="caret" ${here ? `data-fold="s:${esc(s.id)}"` : ''}>${here && !fold['s:' + s.id] ? ICON.down : ICON.chev}</span>${ICON.sites}<span class="n">${esc(s.name)}</span><span class="dot ${dotClass(s.online)}"></span></a>${here && !fold['s:' + s.id] ? `<div class="tree-kids">${body}</div>` : ''}`;
  }).join('');
  box.onclick = e => {
    const f = e.target.closest('[data-fold]');
    if (!f) return;
    e.preventDefault(); // the caret of the open area folds it instead of reloading the page
    const st = foldState();
    st[f.dataset.fold] = !st[f.dataset.fold];
    localStorage.giv_fold = JSON.stringify(st);
    drawTree();
  };
}

function drawStatus() {
  const bar = $('#status');
  if (!bar) return;
  const c = connectionInfo();
  const cams = state.treeCams || [];
  const on = cams.filter(x => x.online === true).length;
  const site = currentSite();
  bar.innerHTML = `
    <span class="conn ${c.lan ? 'lan' : 'online'}" title="${esc(c.hint)}">${c.secure ? ICON.lock : '<span class="dot on"></span>'} ${c.text}</span>
    <span>พื้นที่: ${esc(site ? site.name : '-')}${site && site.id !== 'local' ? ' (ผ่านศูนย์กลาง)' : ''}</span>
    <span>กล้อง ${cams.length} ตัว · ออนไลน์ ${on}</span>
    <span class="spacer"></span>
    <span>${esc(state.me.role === 'admin' ? 'ผู้ดูแลระบบ' : 'ผู้ดู')} · v${esc(state.me.version)}</span>`;
}

async function refreshTree() {
  if (!$('#tree')) return;
  const site = state.siteId;
  try { state.treeCams = await api(`${siteBase()}/api/cameras`); } catch { state.treeCams = []; }
  if (site !== state.siteId) return;
  state.treeSite = site;
  drawTree();
  drawStatus();
}

// called after every navigation: reload the camera list only when the area changed
function syncPane() {
  if (!$('#tree')) return;
  if (state.treeSite !== state.siteId || !state.treeCams) refreshTree();
  else { drawTree(); drawStatus(); }
}

function setTitle(text, actions = '') {
  $('#title').textContent = text;
  $('#top-actions').innerHTML = actions;
}

function route() {
  const r = routeInner();
  syncPane();
  return r;
}

function routeInner() {
  if (!state.me) return;
  stopLiveAI();
  stopTalk();
  clearTimers();
  closeSheet();
  $('#layer').innerHTML = '';
  const [, page = 'live', arg] = (location.hash || '#/live').split('/');
  const allowed = tabs().map(t => t.id);
  const tab = page === 'view' ? 'live' : (page === 'audit' || page === 'storage') ? 'me' : (allowed.includes(page) ? page : 'live');
  document.querySelectorAll('.nav a').forEach(a => a.classList.toggle('on', a.dataset.tab === tab));
  $('#view').innerHTML = '';
  if (page === 'view' && arg) return renderLive().then(() => openSingle(decodeURIComponent(arg)));
  if (page === 'live' && arg) {
    state.siteId = decodeURIComponent(arg);
    localStorage.giv_site_id = state.siteId;
    state.zone = '';
    state.page = 0;
    return renderLive();
  }
  if (page === 'audit' && state.me.role === 'admin') return renderAudit();
  if (page === 'storage' && state.me.role === 'admin') return renderStorage();
  if (tab === 'playback') return renderPlayback(arg ? decodeURIComponent(arg) : '');
  if (tab === 'events') return renderEvents();
  if (tab === 'overview') return renderOverview();
  if (tab === 'devices') return renderDevices();
  if (tab === 'sites') return renderSites();
  if (tab === 'users') return renderUsers();
  if (tab === 'me') return renderMe();
  return renderLiveHome();
}
window.addEventListener('hashchange', route);
// A link to the page that is already open does not fire "hashchange": re-render it instead of doing nothing.
document.addEventListener('click', e => {
  const a = e.target.closest && e.target.closest('a[href^="#"]');
  if (a && a.getAttribute('href') === location.hash && !e.defaultPrevented) {
    e.preventDefault();
    route();
  }
});

async function loadSites() {
  state.sites = await api('/api/sites');
  if (!state.sites.some(s => s.id === state.siteId)) state.siteId = state.sites[0] ? state.sites[0].id : 'local';
}

let bootTimer = 0;
async function boot() {
  try {
    state.me = await api('/api/me');
  } catch {
    return;
  }
  try { await loadSites(); } catch { state.sites = []; }
  renderShell();
  route();
  if (!bootTimer) bootTimer = setInterval(() => { if (state.me) refreshTree(); }, 30000);
}

/* ------------------------------------------------------------ site picker */
function sitePicker() {
  if (state.sites.length < 2) return '';
  return `<div class="chips site-chips">${state.sites.map(s =>
    `<button class="pill ${s.id === state.siteId ? 'on' : ''}" data-site-id="${esc(s.id)}">
      <span class="dot ${dotClass(s.online)}"></span>${esc(s.name)}</button>`).join('')}</div>`;
}

function bindSitePicker(view, onChange) {
  view.querySelectorAll('[data-site-id]').forEach(b => b.onclick = () => {
    state.siteId = b.dataset.siteId;
    localStorage.giv_site_id = state.siteId;
    state.zone = '';
    state.page = 0;
    onChange();
  });
}

/* ------------------------------------------------------------ live view */
function layoutButtons() {
  return [1, 4, 9, 16].map(n => `<button data-layout="${n}" class="${state.layout === n ? 'on' : ''}">${n}</button>`).join('');
}

// Live home: one card per site (each site is its own server). With a single site, go straight in.
async function renderLiveHome() {
  await loadSites().catch(() => {});
  const view = $('#view');
  if (!state.sites.length) {
    setTitle('ดูสด');
    view.innerHTML = '<div class="empty-state">บัญชีนี้ยังไม่ได้รับสิทธิ์ดูพื้นที่ใด ติดต่อผู้ดูแลระบบ</div>';
    return;
  }
  if (state.sites.length === 1) {
    state.siteId = state.sites[0].id;
    return renderLive();
  }
  setTitle('ดูสด');
  view.innerHTML = `<div class="muted" style="margin:2px 4px 12px">เลือกพื้นที่ที่ต้องการดู</div>
    <div class="site-cards">${state.sites.map(s => `
      <a class="site-card" href="#/live/${encodeURIComponent(s.id)}" data-card="${esc(s.id)}">
        <div class="site-card-top">${ICON.sites}<span class="dot ${dotClass(s.online)}"></span></div>
        <div class="name">${esc(s.name)}</div>
        <div class="meta" data-count>${s.online === false ? 'ออฟไลน์' : 'กำลังโหลด…'}</div>
      </a>`).join('')}</div>`;
  // Fill in camera counts per site as each server answers.
  state.sites.forEach(async s => {
    const el = view.querySelector(`[data-card="${CSS.escape(s.id)}"] [data-count]`);
    try {
      const cams = await api(`${siteBase(s.id)}/api/cameras`);
      const on = cams.filter(c => c.online === true).length;
      if (el) el.textContent = cams.length ? `กล้อง ${cams.length} ตัว · ออนไลน์ ${on}` : 'ยังไม่มีกล้อง';
    } catch {
      if (el) el.textContent = 'เชื่อมต่อไม่ได้';
      const dot = view.querySelector(`[data-card="${CSS.escape(s.id)}"] .dot`);
      if (dot) dot.className = 'dot off';
    }
  });
}

async function renderLive() {
  await loadSites().catch(() => {});
  const multi = state.sites.length > 1;
  setTitle(multi && currentSite() ? currentSite().name : 'ดูสด', multi ? `<a class="pill" href="#/live">${ICON.prev} ทุกพื้นที่</a>` : '');
  const view = $('#view');
  if (!state.sites.length) {
    view.innerHTML = '<div class="empty-state">บัญชีนี้ยังไม่ได้รับสิทธิ์ดูพื้นที่ใด ติดต่อผู้ดูแลระบบ</div>';
    return;
  }
  try {
    state.cameras = await api(`${siteBase()}/api/cameras`);
  } catch (e) {
    view.innerHTML = `<div class="empty-state">${esc(e.message)}</div>`;
    return;
  }
  drawLive();
  timers.push(setInterval(refreshDots, 30000));
}

function drawLive() {
  const view = $('#view');
  if (!state.cameras.length) {
    view.innerHTML = `<div class="empty-state">
      <div>ยังไม่มีกล้องในพื้นที่นี้</div>
      ${state.me.role === 'admin' ? '<a class="btn" href="#/devices">เพิ่มกล้อง (ระบบค้นหาให้อัตโนมัติ)</a>' : '<div>ติดต่อผู้ดูแลระบบเพื่อเพิ่มกล้อง</div>'}
    </div>`;
    return;
  }
  const zones = [...new Set(state.cameras.map(c => c.site))];
  if (state.zone && !zones.includes(state.zone)) state.zone = '';
  const cams = state.cameras.filter(c => !state.zone || c.site === state.zone);
  const per = state.layout;
  const pages = Math.max(1, Math.ceil(cams.length / per));
  state.page = Math.min(state.page, pages - 1);
  const visible = cams.slice(state.page * per, state.page * per + per);

  view.innerHTML = `
    ${zones.length > 1 ? `<div class="chips site-chips">${['', ...zones].map(z =>
      `<button class="pill ${state.zone === z ? 'on' : ''}" data-zone="${esc(z)}">${z ? esc(z) : 'ทุกโซน'}</button>`).join('')}</div>` : ''}
    <div class="grid g${per}"></div>
    <div class="livebar">
      <div class="seg" title="จำนวนช่องต่อหน้า">${layoutButtons()}</div>
      <div class="spacer"></div>
      ${pages > 1 ? `<button class="icon-btn" data-page="-1" aria-label="หน้าก่อน">${ICON.prev}</button>
        <span class="muted">${state.page + 1}/${pages}</span>
        <button class="icon-btn" data-page="1" aria-label="หน้าถัดไป">${ICON.chev}</button>` : ''}
      <div class="seg" title="คุณภาพภาพ">
        <button data-q="sub" class="${state.quality === 'sub' ? 'on' : ''}">SD</button>
        <button data-q="main" class="${state.quality === 'main' ? 'on' : ''}">HD</button>
      </div>
      ${navigator.wakeLock ? `<button class="icon-btn ${localStorage.giv_awake === '1' ? 'on' : ''}" data-act="awake" title="ไม่ดับหน้าจอ" aria-label="ไม่ดับหน้าจอ">${ICON.awake}</button>` : ''}
      ${document.documentElement.requestFullscreen ? `<button class="icon-btn" data-act="wall" title="เต็มจอ" aria-label="เต็มจอ">${ICON.full}</button>` : ''}
    </div>`;

  const grid = $('.grid', view);
  for (const cam of visible) {
    const t = document.createElement('div');
    t.className = 'tile';
    t.dataset.id = cam.id;
    t.innerHTML = `<div class="tile-label"><span class="dot ${dotClass(cam.online, cam.problem)}"></span>${esc(cam.name)}</div><span class="tile-badge">${pickStream(cam, state.quality).q === 'main' ? 'HD' : 'SD'}</span>`;
    t.onclick = () => { location.hash = '#/view/' + encodeURIComponent(cam.id); };
    grid.append(t);
    if (cam.problem) t.insertAdjacentHTML('beforeend', problemHtml(cam.problem));
    else playIn(t, cam, state.quality);
  }
  for (let i = visible.length; i < per; i++) {
    const e = document.createElement('div');
    e.className = 'tile empty';
    grid.append(e);
  }

  view.querySelectorAll('[data-layout]').forEach(b => b.onclick = () => {
    state.layout = Number(b.dataset.layout); localStorage.giv_layout = state.layout; state.page = 0; drawLive();
  });
  view.querySelectorAll('[data-q]').forEach(b => b.onclick = () => {
    state.quality = b.dataset.q; localStorage.giv_quality = state.quality; drawLive();
  });
  view.querySelectorAll('[data-zone]').forEach(b => b.onclick = () => {
    state.zone = b.dataset.zone; localStorage.giv_zone = state.zone; state.page = 0; drawLive();
  });
  const awakeBtn = $('[data-act="awake"]', view);
  if (awakeBtn) awakeBtn.onclick = () => { localStorage.giv_awake = localStorage.giv_awake === '1' ? '0' : '1'; awakeBtn.classList.toggle('on', localStorage.giv_awake === '1'); syncWake(); };
  const wallBtn = $('[data-act="wall"]', view);
  if (wallBtn) wallBtn.onclick = toggleWall;
  syncWake();
  view.querySelectorAll('[data-page]').forEach(b => b.onclick = () => {
    state.page = (state.page + Number(b.dataset.page) + pages) % pages; drawLive();
  });
}

async function refreshDots() {
  try {
    const cams = await api(`${siteBase()}/api/cameras`);
    const before = new Map(state.cameras.map(c => [c.id, c.problem || null]));
    if (cams.some(c => before.get(c.id) !== (c.problem || null))) {
      state.cameras = cams; // a camera's problem appeared or was fixed: redraw the grid
      return drawLive();
    }
    for (const c of cams) {
      const dot = document.querySelector(`.tile[data-id="${CSS.escape(c.id)}"] .dot`);
      if (dot) dot.className = 'dot ' + dotClass(c.online, c.problem);
    }
  } catch { /* ignore */ }
}

function openSingle(id) {
  const cam = state.cameras.find(c => c.id === id);
  if (!cam) { location.hash = '#/live'; return; }
  // the modes stay as the user left them (also after closing the browser)
  let q = localStorage.giv_s_q === 'sub' ? 'sub' : 'main';
  let ai = localStorage.giv_s_ai === '1';
  let sound = localStorage.giv_s_sound === '1' && (navigator.userActivation ? navigator.userActivation.hasBeenActive : true); // browsers refuse sound before the first click
  const layer = $('#layer');
  const list = state.cameras.filter(c => !state.zone || c.site === state.zone);
  const cams = list.some(c => c.id === id) ? list : state.cameras;
  const step = d => {
    const n = cams[(cams.findIndex(c => c.id === id) + d + cams.length) % cams.length];
    stopLiveAI(); stopTalk();
    history.replaceState(null, '', '#/view/' + encodeURIComponent(n.id));
    openSingle(n.id);
  };
  const draw = () => {
    layer.innerHTML = `
      <div class="single">
        <header>
          <button class="icon-btn" data-act="back" aria-label="กลับ">${ICON.back}</button>
          <span class="dot ${dotClass(cam.online, cam.problem)}"></span>
          <h2>${esc(cam.name)}</h2>
          ${cams.length > 1 ? `<button class="icon-btn" data-act="prevcam" title="กล้องก่อนหน้า (←)" aria-label="กล้องก่อนหน้า">${ICON.prev}</button>
          <button class="icon-btn" data-act="nextcam" title="กล้องถัดไป (→)" aria-label="กล้องถัดไป">${ICON.chev}</button>` : ''}
        </header>
        <div class="stage"></div>
        <div class="singlebar">
          <div class="seg" title="คุณภาพภาพ">
            <button data-q="sub" class="${q === 'sub' ? 'on' : ''}">SD</button>
            <button data-q="main" class="${q === 'main' ? 'on' : ''}">HD</button>
          </div>
          <button class="pill ${sound ? 'on' : ''}" data-act="sound" title="ฟังเสียงจากกล้อง">ฟังเสียง</button>
          ${state.me.role === 'admin' ? '<button class="pill" data-act="talk" title="พูดผ่านลำโพงกล้อง (กล้อง 2 ทาง)">พูด</button>' : ''}
          <button class="pill ${ai ? 'on' : ''}" data-act="ai" title="ตรวจจับวัตถุแบบเรียลไทม์">AI สด</button>
          ${ai && state.me.role === 'admin' ? '<button class="pill" data-act="zone" title="ระบุพื้นที่ที่ต้องการตรวจจับ">โซนตรวจจับ</button>' : ''}
          <span class="spacer"></span>
          <button class="icon-btn" data-act="snap" title="ถ่ายภาพ (S)" aria-label="ถ่ายภาพ">${ICON.snap}</button>
          <a class="icon-btn" href="#/playback/${encodeURIComponent(cam.id)}" title="ดูย้อนหลัง" aria-label="ดูย้อนหลัง">${ICON.playback}</a>
          <button class="icon-btn" data-act="full" title="เต็มจอ (F)" aria-label="เต็มจอ">${ICON.full}</button>
        </div>
      </div>`;
    const stage = $('.stage', layer);
    stopLiveAI();
    stopTalk();
    const hear = () => requestAnimationFrame(() => requestAnimationFrame(() => {
      const v = stage.querySelector('video');
      if (v) v.muted = !sound;
    }));
    if (cam.problem) stage.innerHTML = problemHtml(cam.problem);
    else playIn(stage, cam, q).then(hear);
    // changing mute directly keeps the picture running
    $('[data-act="sound"]', layer).onclick = e => {
      sound = !sound;
      localStorage.giv_s_sound = sound ? '1' : '0';
      e.currentTarget.classList.toggle('on', sound);
      const v = stage.querySelector('video');
      if (v) { v.muted = !sound; if (sound) v.play().catch(() => {}); }
    };
    const talkButton = $('[data-act="talk"]', layer);
    if (talkButton) talkButton.onclick = () => {
      if (talking) return stopTalk();
      if (cam.problem) return;
      // you hear the camera while you talk to it
      if (!sound) $('[data-act="sound"]', layer).click();
      startTalk(stage, cam.id, talkButton);
    };
    if (ai && !cam.problem) startLiveAI(stage, cam.id);
    const zoneButton = $('[data-act="zone"]', layer);
    if (zoneButton) zoneButton.onclick = () => zoneEditor(stage, cam.id);
    $('[data-act="ai"]', layer).onclick = () => { ai = !ai; localStorage.giv_s_ai = ai ? '1' : '0'; draw(); };
    const prevcam = $('[data-act="prevcam"]', layer);
    if (prevcam) { prevcam.onclick = () => step(-1); $('[data-act="nextcam"]', layer).onclick = () => step(1); }
    $('[data-act="snap"]', layer).onclick = () => {
      const v = stage.querySelector('video');
      if (!v || !v.videoWidth) return toast('ยังไม่มีภาพให้บันทึก');
      const c = document.createElement('canvas');
      c.width = v.videoWidth; c.height = v.videoHeight;
      c.getContext('2d').drawImage(v, 0, 0);
      c.toBlob(blob => {
        if (!blob) return toast('บันทึกภาพไม่ได้');
        const a = document.createElement('a');
        a.href = URL.createObjectURL(blob);
        a.download = `${cam.name.replace(/[\\/:*?"<>|]/g, '_')}_${new Date().toISOString().slice(0, 19).replace(/[:T]/g, '-')}.jpg`;
        a.click();
        setTimeout(() => URL.revokeObjectURL(a.href), 5000);
        toast('บันทึกภาพแล้ว');
      }, 'image/jpeg', 0.92);
    };
    // digital zoom: wheel / pinch, drag to pan, double-click toggles. Off while AI boxes are shown (they are drawn unscaled).
    if (!ai) {
      const zs = { z: 1, x: 0, y: 0 }, ptr = new Map();
      const setZ = (z, x = zs.x, y = zs.y) => {
        zs.z = Math.min(8, Math.max(1, z));
        const mx = (zs.z - 1) * stage.clientWidth / 2, my = (zs.z - 1) * stage.clientHeight / 2;
        zs.x = zs.z === 1 ? 0 : Math.max(-mx, Math.min(mx, x));
        zs.y = zs.z === 1 ? 0 : Math.max(-my, Math.min(my, y));
        stage.style.setProperty('--z', zs.z); stage.style.setProperty('--x', zs.x + 'px'); stage.style.setProperty('--y', zs.y + 'px');
        stage.classList.toggle('zoomed', zs.z > 1);
      };
      const gap = () => { const [a, b] = [...ptr.values()]; return Math.hypot(a.clientX - b.clientX, a.clientY - b.clientY); };
      stage.addEventListener('wheel', e => { e.preventDefault(); setZ(zs.z * (e.deltaY < 0 ? 1.25 : 0.8)); }, { passive: false });
      stage.addEventListener('dblclick', () => setZ(zs.z > 1 ? 1 : 3));
      stage.addEventListener('pointerdown', e => { ptr.set(e.pointerId, e); });
      stage.addEventListener('pointermove', e => {
        const p = ptr.get(e.pointerId);
        if (!p) return;
        if (ptr.size === 2) { const d0 = gap(); ptr.set(e.pointerId, e); if (d0) setZ(zs.z * gap() / d0); }
        else { ptr.set(e.pointerId, e); if (zs.z > 1) setZ(zs.z, zs.x + e.clientX - p.clientX, zs.y + e.clientY - p.clientY); }
      });
      for (const ev of ['pointerup', 'pointercancel', 'pointerleave']) stage.addEventListener(ev, e => ptr.delete(e.pointerId));
    }
    $('[data-act="back"]', layer).onclick = () => (history.length > 1 ? history.back() : (location.hash = '#/live'));
    $('[data-act="full"]', layer).onclick = () => {
      const v = stage.querySelector('video');
      if (document.documentElement.requestFullscreen) toggleWall(); // whole page, so the app chrome hides (body.wall)
      else if (v && v.webkitEnterFullscreen) v.webkitEnterFullscreen(); // iPhone
    };
    layer.querySelectorAll('[data-q]').forEach(b => b.onclick = () => { q = b.dataset.q; localStorage.giv_s_q = q; draw(); });
  };
  draw();
  syncWake();
}

/* ------------------------------------------------------------ 2-way audio: speak through the camera */
let talking = null;

function stopTalk() {
  if (!talking) return;
  const t = talking;
  talking = null;
  // close now: the element alone would keep the microphone open for a few more seconds
  if (t.el) { t.el.ondisconnect(); t.el.remove(); }
  t.button.classList.remove('on');
  t.button.textContent = 'พูด';
  t.note.remove();
}

async function startTalk(stage, camId, button) {
  const note = document.createElement('div');
  note.className = 'talk-note';
  stage.append(note);
  const me = talking = { button, note, el: null };
  const fail = text => { note.textContent = '⚠ ' + text; setTimeout(() => { if (talking === me) stopTalk(); }, 6000); };
  // browsers only allow the microphone on https:// (or localhost)
  if (!window.isSecureContext || !navigator.mediaDevices) return fail('การพูดต้องเปิดเว็บผ่าน https:// เบราว์เซอร์จึงจะยอมให้ใช้ไมค์');
  note.textContent = 'กำลังเปิดไมค์…';
  try {
    (await navigator.mediaDevices.getUserMedia({ audio: true })).getTracks().forEach(t => t.stop());
  } catch {
    return fail('ใช้ไมค์ไม่ได้ — กดอนุญาตไมโครโฟนในเบราว์เซอร์ และเช็กว่าเครื่องมีไมค์');
  }
  await loadPlayer();
  if (talking !== me) return;
  const el = document.createElement('video-stream');
  el.mode = 'webrtc';
  el.media = 'audio,microphone';
  el.background = true;
  el.style.display = 'none';
  el.src = new URL(`${siteBase()}/api/ws?src=${encodeURIComponent(camId + '_talk')}`, location.href).toString();
  stage.append(el);
  me.el = el;
  if (el.video) el.video.muted = true; // the picture's player already plays the sound
  button.classList.add('on');
  button.textContent = 'หยุดพูด';
  note.textContent = 'ไมค์เปิดอยู่ — พูดได้เลย';
  setTimeout(() => {
    if (talking === me && !(el.pc && el.pc.connectionState === 'connected')) fail('ต่อลำโพงกล้องไม่ได้ — กล้องรุ่นนี้อาจไม่รองรับเสียง 2 ทาง');
  }, 10000);
}

/* ------------------------------------------------------------ real-time AI boxes */
let liveAI = null;

function stopLiveAI() {
  if (!liveAI) return;
  liveAI.source.close();
  clearTimeout(liveAI.fade);
  liveAI.canvas.remove();
  liveAI.status.remove();
  liveAI = null;
}

// A box missing from one result (a score dipping under the threshold) stays for one more result,
// so borderline objects do not blink. Boxes are [x1, y1, x2, y2] fractions.
function holdBoxes(prev, next) {
  const iou = (a, b) => {
    const w = Math.max(0, Math.min(a[2], b[2]) - Math.max(a[0], b[0])), h = Math.max(0, Math.min(a[3], b[3]) - Math.max(a[1], b[1]));
    return (w * h) / ((a[2] - a[0]) * (a[3] - a[1]) + (b[2] - b[0]) * (b[3] - b[1]) - w * h || 1);
  };
  return next.concat(prev.filter(p => !p.held && !next.some(n => n.l === p.l && iou(n.b, p.b) > 0.3)).map(p => ({ ...p, held: true })));
}

function startLiveAI(stage, camId) {
  const canvas = document.createElement('canvas');
  canvas.className = 'ai-canvas';
  const status = document.createElement('div');
  status.className = 'ai-status';
  status.textContent = 'AI กำลังเริ่ม…';
  stage.append(canvas, status);
  const source = new EventSource(`${siteBase()}/api/detect/live?cam=${encodeURIComponent(camId)}`);
  const me = liveAI = { source, canvas, status, fade: 0, last: 0, gap: 0, objects: [] };
  source.onmessage = e => {
    if (liveAI !== me) return;
    const msg = JSON.parse(e.data);
    if (msg.error) { source.close(); status.textContent = '⚠ ' + msg.error; return; }
    me.objects = holdBoxes(me.objects, msg.objects);
    drawBoxes(stage, canvas, me.objects);
    const counts = {};
    for (const o of me.objects) counts[o.l] = (counts[o.l] || 0) + 1;
    status.textContent = Object.entries(counts).map(([l, n]) => `${OBJECTS[l] || l} ${n}`).join(' · ') || 'ไม่พบวัตถุ';
    // results come every 1-3 s on a busy CPU: clear only after three missed results (at least 4 s)
    const now = Date.now();
    if (me.last) me.gap = me.gap ? me.gap * 0.7 + (now - me.last) * 0.3 : now - me.last;
    me.last = now;
    clearTimeout(me.fade);
    me.fade = setTimeout(() => { me.objects = []; drawBoxes(stage, canvas, []); }, Math.max(4000, 3 * me.gap));
  };
}

/* Detection zone: click points over the picture to outline where objects should be detected. */
async function zoneEditor(stage, camId) {
  if (stage.querySelector('.zone-edit')) return;
  const v = stage.querySelector('video');
  if (!v || !v.videoWidth) return toast('รอให้ภาพขึ้นก่อน');
  let pts = [];
  try { pts = ((await api(`${siteBase()}/api/detect/zone?cam=${encodeURIComponent(camId)}`)).zone) || []; } catch (e) { return toast(e.message); }
  const box = document.createElement('div');
  box.className = 'zone-edit';
  box.style.cssText = 'position:absolute;inset:0;z-index:5;cursor:crosshair';
  const canvas = document.createElement('canvas');
  canvas.style.cssText = 'position:absolute;inset:0;width:100%;height:100%';
  const bar = document.createElement('div');
  bar.style.cssText = 'position:absolute;left:8px;bottom:8px;right:8px;display:flex;gap:8px;flex-wrap:wrap;align-items:center;background:rgba(0,0,0,.7);color:#fff;padding:8px;border-radius:8px;font-size:13px';
  bar.innerHTML = '<span style="flex:1">คลิกบนภาพเพื่อวางจุดมุมของพื้นที่ที่ต้องการตรวจจับ (อย่างน้อย 3 จุด)</span><button class="pill" data-undo>ลบจุดล่าสุด</button><button class="pill" data-clear>ล้าง (ทั้งภาพ)</button><button class="pill on" data-save>บันทึก</button><button class="pill" data-cancel>ยกเลิก</button>';
  box.append(canvas, bar);
  stage.append(box);
  const rect = () => {
    const w = stage.clientWidth, h = stage.clientHeight, fit = Math.min(w / v.videoWidth, h / v.videoHeight);
    const vw = v.videoWidth * fit, vh = v.videoHeight * fit;
    return { w, h, vw, vh, x0: (w - vw) / 2, y0: (h - vh) / 2 };
  };
  const paint = () => {
    const r = rect(), ratio = window.devicePixelRatio || 1;
    canvas.width = r.w * ratio; canvas.height = r.h * ratio;
    const g = canvas.getContext('2d');
    g.scale(ratio, ratio);
    const xy = p => [r.x0 + p[0] * r.vw, r.y0 + p[1] * r.vh];
    if (pts.length) {
      g.beginPath(); pts.forEach((p, i) => g[i ? 'lineTo' : 'moveTo'](...xy(p)));
      if (pts.length >= 3) { g.closePath(); g.fillStyle = 'rgba(40,160,255,.25)'; g.fill(); }
      g.lineWidth = 2; g.strokeStyle = '#28a0ff'; g.stroke();
      g.fillStyle = '#fff'; pts.forEach(p => { const [x, y] = xy(p); g.beginPath(); g.arc(x, y, 4, 0, 7); g.fill(); });
    }
  };
  paint();
  canvas.onclick = e => {
    const r = rect(), b = canvas.getBoundingClientRect();
    const x = (e.clientX - b.left - r.x0) / r.vw, y = (e.clientY - b.top - r.y0) / r.vh;
    if (x < 0 || x > 1 || y < 0 || y > 1) return;
    pts.push([x, y]);
    paint();
  };
  $('[data-undo]', bar).onclick = () => { pts.pop(); paint(); };
  $('[data-clear]', bar).onclick = () => { pts = []; paint(); };
  $('[data-cancel]', bar).onclick = () => box.remove();
  $('[data-save]', bar).onclick = async () => {
    if (pts.length && pts.length < 3) return toast('ต้องมีอย่างน้อย 3 จุด');
    try {
      await api(`${siteBase()}/api/detect/zone`, { method: 'PUT', body: { cam: camId, zone: pts.length ? pts : null } });
      box.remove();
      toast(pts.length ? 'บันทึกโซนแล้ว' : 'ตรวจจับทั้งภาพ');
    } catch (e) { toast(e.message); }
  };
}

// Boxes arrive as fractions of the camera picture, whatever its resolution.
function drawBoxes(stage, canvas, objects) {
  const w = stage.clientWidth;
  const h = stage.clientHeight;
  const ratio = window.devicePixelRatio || 1;
  canvas.width = w * ratio;
  canvas.height = h * ratio;
  const g = canvas.getContext('2d');
  g.scale(ratio, ratio);
  const v = stage.querySelector('video');
  if (!v || !v.videoWidth) return;
  // where the video actually sits inside the stage (object-fit: contain)
  const fit = Math.min(w / v.videoWidth, h / v.videoHeight);
  const vw = v.videoWidth * fit;
  const vh = v.videoHeight * fit;
  const x0 = (w - vw) / 2;
  const y0 = (h - vh) / 2;
  g.font = '600 13px system-ui, sans-serif';
  g.textBaseline = 'top';
  g.lineWidth = 2;
  for (const o of objects) {
    const x = x0 + o.b[0] * vw;
    const y = y0 + o.b[1] * vh;
    const bw = (o.b[2] - o.b[0]) * vw;
    const bh = (o.b[3] - o.b[1]) * vh;
    g.strokeStyle = '#ffb020';
    g.strokeRect(x, y, bw, bh);
    const text = `${OBJECTS[o.l] || o.l} ${o.s}%`;
    const ty = y > y0 + 20 ? y - 20 : y;
    g.fillStyle = '#ffb020';
    g.fillRect(x - 1, ty, g.measureText(text).width + 10, 19);
    g.fillStyle = '#111';
    g.fillText(i18n.tr(text), x + 4, ty + 3);
  }
}

/* ------------------------------------------------------------ playback (NVR-style timeline) */
const pad = n => String(n).padStart(2, '0');
const localDate = d => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
const fmtClock = ms => { const d = new Date(ms); return `${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`; };

const pb = { cam: '', date: localDate(new Date()), segs: [], cur: null, speed: 1 };

async function renderPlayback(camArg) {
  await loadSites().catch(() => {});
  setTitle('ดูย้อนหลัง');
  const view = $('#view');
  if (!state.sites.length) { view.innerHTML = '<div class="empty-state">บัญชีนี้ยังไม่ได้รับสิทธิ์ดูพื้นที่ใด</div>'; return; }
  try { state.cameras = await api(`${siteBase()}/api/cameras`); } catch (e) {
    view.innerHTML = `${sitePicker()}<div class="empty-state">${esc(e.message)}</div>`;
    bindSitePicker(view, () => renderPlayback(''));
    return;
  }
  if (camArg && state.cameras.some(c => c.id === camArg)) pb.cam = camArg;
  if (!state.cameras.some(c => c.id === pb.cam)) pb.cam = state.cameras[0] ? state.cameras[0].id : '';
  if (!pb.cam) {
    view.innerHTML = `${sitePicker()}<div class="empty-state">ยังไม่มีกล้องในพื้นที่นี้</div>`;
    bindSitePicker(view, () => renderPlayback(''));
    return;
  }
  const hours = Array.from({ length: 25 }, (_, h) => h);
  view.innerHTML = `
    ${sitePicker()}
    <div class="toolbar">
      <select class="input pb-cam" data-cam>${state.cameras.map(c => `<option value="${esc(c.id)}" ${c.id === pb.cam ? 'selected' : ''}>${esc(c.name)}</option>`).join('')}</select>
      <div class="spacer"></div>
      <button class="icon-btn" data-day="-1" aria-label="วันก่อน">${ICON.prev}</button>
      <input class="input pb-date" type="date" data-date value="${pb.date}" max="${localDate(new Date())}">
      <button class="icon-btn" data-day="1" aria-label="วันถัดไป">${ICON.chev}</button>
    </div>
    <div class="pb-stage">
      <video playsinline muted data-video></video>
      <div class="pb-clock" data-clock>--:--:--</div>
      <div class="tile-msg hidden" data-msg></div>
    </div>
    <div class="pb-controls">
      <button class="pill" data-act="back30">−30 วิ</button>
      <button class="pill on" data-act="play">เล่น</button>
      <button class="pill" data-act="fwd30">+30 วิ</button>
      <div class="seg">${[1, 2, 4, 8].map(s => `<button data-speed="${s}" class="${pb.speed === s ? 'on' : ''}">${s}x</button>`).join('')}</div>
      <div class="spacer"></div>
      <button class="pill" data-act="export">ตัดคลิป / ดาวน์โหลด</button>
    </div>
    <div class="timeline" data-timeline>
      <div class="tl-bar" data-bar><div class="tl-head hidden" data-head></div></div>
      <div class="tl-hours">${hours.filter(h => h % 3 === 0).map(h => `<span style="left:${(h / 24) * 100}%">${pad(h % 24)}:00</span>`).join('')}</div>
    </div>
    <div class="muted" data-summary style="margin-top:8px;font-size:13px"></div>`;

  bindSitePicker(view, () => { pb.cam = ''; renderPlayback(''); });
  const video = $('[data-video]', view);
  video.playbackRate = pb.speed;
  $('[data-cam]', view).onchange = e => { pb.cam = e.target.value; loadDay(); };
  $('[data-date]', view).onchange = e => { if (e.target.value) { pb.date = e.target.value; loadDay(); } };
  view.querySelectorAll('[data-day]').forEach(b => b.onclick = () => {
    const d = new Date(`${pb.date}T00:00:00`);
    d.setDate(d.getDate() + Number(b.dataset.day));
    if (d > new Date()) return;
    pb.date = localDate(d);
    $('[data-date]', view).value = pb.date;
    loadDay();
  });
  view.querySelectorAll('[data-speed]').forEach(b => b.onclick = () => {
    pb.speed = Number(b.dataset.speed);
    video.playbackRate = pb.speed;
    view.querySelectorAll('[data-speed]').forEach(x => x.classList.toggle('on', x === b));
  });
  $('[data-act="play"]', view).onclick = e => {
    if (!pb.cur) return playAt(dayStart());
    if (video.paused) video.play().catch(() => {}); else video.pause();
  };
  $('[data-act="back30"]', view).onclick = () => playAt(currentMs() - 30000);
  $('[data-act="fwd30"]', view).onclick = () => playAt(currentMs() + 30000);
  $('[data-act="export"]', view).onclick = () => exportSheet();
  $('[data-bar]', view).onclick = e => {
    const r = e.currentTarget.getBoundingClientRect();
    playAt(dayStart() + ((e.clientX - r.left) / r.width) * 86400000);
  };
  $('[data-bar]', view).onmousemove = e => {
    const r = e.currentTarget.getBoundingClientRect();
    e.currentTarget.title = fmtClock(dayStart() + ((e.clientX - r.left) / r.width) * 86400000).slice(0, 5);
  };
  video.addEventListener('play', () => { $('[data-act="play"]', view).textContent = 'หยุด'; });
  video.addEventListener('pause', () => { $('[data-act="play"]', view).textContent = 'เล่น'; });
  video.addEventListener('timeupdate', updateHead);
  video.addEventListener('ended', () => {
    const i = pb.segs.indexOf(pb.cur);
    const next = pb.segs[i + 1];
    if (next) startSegment(next, 0);
  });
  video.addEventListener('error', () => showMsg('เล่นไฟล์นี้ไม่ได้'));
  loadDay();
}

const dayStart = () => new Date(`${pb.date}T00:00:00`).getTime();
const currentMs = () => (pb.cur ? pb.cur.start + ($('[data-video]').currentTime || 0) * 1000 : dayStart());

function showMsg(text) {
  const m = $('[data-msg]');
  if (!m) return;
  m.classList.toggle('hidden', !text);
  m.innerHTML = text ? `<div>${esc(text)}</div>` : '';
}

let dayReq = 0;
async function loadDay() {
  const from = dayStart();
  const req = ++dayReq;
  const video = $('[data-video]');
  video.removeAttribute('src');
  video.load();
  pb.cur = null;
  pb.segs = [];
  showMsg('กำลังโหลด…');
  const bar = $('[data-bar]');
  bar.querySelectorAll('.tl-seg').forEach(x => x.remove());
  let r;
  try {
    r = await api(`${siteBase()}/api/recordings?cam=${encodeURIComponent(pb.cam)}&from=${new Date(from).toISOString()}&to=${new Date(from + 86400000).toISOString()}`);
  } catch (e) { if (req === dayReq) showMsg(e.message); return; }
  if (req !== dayReq || !$('[data-bar]')) return; // a newer camera/date was picked meanwhile
  pb.segs = r.segments;
  // Merge touching segments into blocks for the timeline.
  const blocks = [];
  for (const s of pb.segs) {
    const last = blocks[blocks.length - 1];
    if (last && s.start - last.end < 15000) last.end = Math.max(last.end, s.end);
    else blocks.push({ start: s.start, end: s.end });
  }
  for (const b of blocks) {
    const el = document.createElement('div');
    el.className = 'tl-seg';
    el.style.left = `${Math.max(0, (b.start - from) / 864000)}%`;
    el.style.width = `${Math.max(0.15, (Math.min(b.end, from + 86400000) - Math.max(b.start, from)) / 864000)}%`;
    bar.prepend(el);
  }
  loadMarkers(from);
  const total = pb.segs.reduce((a, s) => a + (s.end - s.start), 0);
  $('[data-summary]').textContent = pb.segs.length
    ? `มีภาพบันทึกรวม ${(total / 3600000).toFixed(1)} ชั่วโมงในวันนี้ — กดบนแถบเวลาเพื่อเลือกช่วงที่ต้องการดู`
    : 'ไม่มีภาพบันทึกในวันนี้';
  const cam = state.cameras.find(c => c.id === pb.cam) || {};
  if (cam.codecMain === 'H265' && !CAN_HEVC) showMsg('ภาพบันทึกของกล้องนี้เป็น H.265 ซึ่งเบราว์เซอร์นี้เล่นไม่ได้ — ตั้งกล้องเป็น H.264 หรือดาวน์โหลดคลิปไปเปิดด้วย VLC');
  else showMsg(pb.segs.length ? '' : 'ไม่มีภาพบันทึกในวันนี้');
  updateHead();
  if (pb.jump) { const t = pb.jump; pb.jump = 0; playAt(t); }
}

function startSegment(seg, offsetSec) {
  const video = $('[data-video]');
  pb.cur = seg;
  video.src = `${siteBase()}/api/recordings/file?cam=${encodeURIComponent(pb.cam)}&name=${encodeURIComponent(seg.name)}`;
  video.addEventListener('loadedmetadata', () => {
    video.currentTime = Math.max(0, offsetSec);
    video.playbackRate = pb.speed;
    video.play().catch(() => {});
  }, { once: true });
}

function playAt(ms) {
  if (!pb.segs.length) return;
  let seg = pb.segs.find(s => s.start <= ms && ms < s.end);
  if (!seg) seg = pb.segs.find(s => s.start > ms); // jump to the next recording
  if (!seg) { toast('ไม่มีภาพบันทึกหลังเวลานี้'); return; }
  showMsg('');
  const offset = Math.max(0, (ms - seg.start) / 1000);
  if (pb.cur === seg) { $('[data-video]').currentTime = offset; $('[data-video]').play().catch(() => {}); }
  else startSegment(seg, offset);
}

function updateHead() {
  const head = $('[data-head]');
  const clock = $('[data-clock]');
  if (!head) return;
  if (!pb.cur) { head.classList.add('hidden'); if (clock) clock.textContent = '--:--:--'; return; }
  const ms = currentMs();
  head.classList.remove('hidden');
  head.style.left = `${Math.min(100, Math.max(0, (ms - dayStart()) / 864000))}%`;
  if (clock) clock.textContent = `${pb.date.split('-').reverse().join('/')} ${fmtClock(ms)}`;
}

function exportSheet() {
  const startMs = pb.cur ? currentMs() : dayStart() + 12 * 3600000;
  const d = new Date(startMs);
  const sheet = openSheet(`
    <form novalidate>
      ${sheetHeader('ตัดคลิป / ดาวน์โหลด')}
      <div style="display:grid;gap:14px">
        <div class="row2">
          <label class="field"><span>เริ่มเวลา (${esc(pb.date.split('-').reverse().join('/'))})</span><input class="input" type="time" step="1" name="start" value="${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}"></label>
          <label class="field"><span>ความยาว</span><select class="input" name="len">
            ${[[1, '1 นาที'], [5, '5 นาที'], [10, '10 นาที'], [30, '30 นาที'], [60, '1 ชั่วโมง'], [120, '2 ชั่วโมง']].map(([v, t]) => `<option value="${v}" ${v === 5 ? 'selected' : ''}>${t}</option>`).join('')}
          </select></label>
        </div>
        <div class="muted" style="font-size:13px">ได้ไฟล์ MP4 คุณภาพเดียวกับที่บันทึก (ไม่แปลงไฟล์) เปิดได้ด้วย VLC หรือโปรแกรมทั่วไป</div>
        <div class="note hidden" data-note></div>
      </div>
      <div class="actions"><button type="submit" class="btn">ดาวน์โหลด</button></div>
    </form>`);
  const form = $('form', sheet);
  form.onsubmit = e => {
    e.preventDefault();
    const [h, m, s] = form.start.value.split(':').map(Number);
    const from = new Date(`${pb.date}T00:00:00`);
    from.setHours(h || 0, m || 0, s || 0);
    const to = new Date(from.getTime() + Number(form.len.value) * 60000);
    const a = document.createElement('a');
    a.href = `${siteBase()}/api/recordings/export?cam=${encodeURIComponent(pb.cam)}&from=${from.toISOString()}&to=${to.toISOString()}`;
    a.download = '';
    document.body.append(a);
    a.click();
    a.remove();
    toast('กำลังเตรียมไฟล์ ดาวน์โหลดจะเริ่มเอง');
    closeSheet();
  };
}

/* ------------------------------------------------------------ AI detection events */
const OBJECTS = {
  person: 'คน', car: 'รถยนต์', motorcycle: 'มอเตอร์ไซค์', truck: 'รถกระบะ/บรรทุก', bus: 'รถบัส', bicycle: 'จักรยาน',
  dog: 'หมา', cat: 'แมว', bird: 'นก', cow: 'วัว', horse: 'ม้า', sheep: 'แกะ', elephant: 'ช้าง',
};
const OBJECT_GROUPS = [
  ['', 'ทั้งหมด'], ['person', 'คน'], ['car', 'รถยนต์'], ['motorcycle', 'มอเตอร์ไซค์'], ['truck', 'รถกระบะ/บรรทุก'],
  ['bus', 'รถบัส'], ['bicycle', 'จักรยาน'], ['dog,cat,bird,cow,horse,sheep,elephant', 'สัตว์'],
];
const ev = { date: localDate(new Date()), cam: '', labels: '' };

function eventsUrl(from, cam, labels) {
  return `${siteBase()}/api/events?from=${new Date(from).toISOString()}&to=${new Date(from + 86400000).toISOString()}` +
    (cam ? `&cam=${encodeURIComponent(cam)}` : '') + (labels ? `&labels=${labels}` : '');
}
const eventText = e => e.labels.map(l => `${OBJECTS[l] || l}${e.counts && e.counts[l] > 1 ? ' ×' + e.counts[l] : ''}`).join(', ');

async function loadMarkers(from) {
  const bar = $('[data-bar]');
  if (!bar) return;
  bar.querySelectorAll('.tl-ev').forEach(x => x.remove());
  let r;
  try { r = await api(eventsUrl(from, pb.cam, '')); } catch { return; }
  for (const e of r.events) {
    const m = document.createElement('div');
    m.className = 'tl-ev';
    m.style.left = `${(e.t - from) / 864000}%`;
    m.title = `${fmtClock(e.t)} ${eventText(e)}`;
    bar.append(m);
  }
}

/* ---- AI model level: faster or more accurate (all free YOLOX models, COCO dataset) ---- */
const AI_LEVELS = [
  { id: 'fast', name: 'เร็ว', model: 'YOLOX-nano', note: 'เบาที่สุด เหมาะเครื่องแรงน้อยหรือกล้องหลายตัว แม่นน้อยกว่า' },
  { id: 'balanced', name: 'สมดุล', model: 'YOLOX-tiny', note: 'ค่าเริ่มต้น เร็วและแม่นพอดี' },
  { id: 'accurate', name: 'แม่นยำ', model: 'YOLOX-s (640 px)', note: 'จับวัตถุเล็กและไกลได้ดีที่สุด ใช้ CPU มากกว่า ~3 เท่า' },
  { id: 'best', name: 'แม่นยำที่สุด', model: 'YOLOX-m (640 px)', note: 'แม่นกว่าระดับแม่นยำอีกขั้น ใช้ CPU มากกว่าระดับแม่นยำราว 2–3 เท่า เหมาะเครื่องแรงหรือกล้องไม่กี่ตัว' },
];

function aiLevelCard(ai) {
  const cur = AI_LEVELS.find(l => l.id === ai.profile) || AI_LEVELS[1];
  return `<details class="card ai-level" style="margin-bottom:12px">
    <summary><b>โมเดล AI: ${cur.name}</b> <span class="muted">· ${cur.model}${ai.avgMs ? ` · เฉลี่ย ${ai.avgMs} มิลลิวินาที/ภาพ` : ''}</span></summary>
    <div class="seg ai-seg" style="margin:10px 0 6px">${AI_LEVELS.map(l =>
      `<button data-ai="${l.id}" class="${l.id === ai.profile ? 'on' : ''}" ${ai.profiles && ai.profiles[l.id] ? '' : 'disabled title="ยังไม่ได้ติดตั้ง — รันตัวติดตั้งอีกครั้ง"'}>${l.name}</button>`).join('')}</div>
    <div class="muted" style="font-size:13px">${AI_LEVELS.map(l => `<div><b>${l.name}</b> (${l.model}) — ${l.note}</div>`).join('')}
      <div style="margin-top:6px">เปลี่ยนแล้วระบบเริ่ม AI ใหม่ทันที ค่าความเร็วที่เห็นเป็นของเครื่องนี้จริง</div></div>
  </details>`;
}

function bindAiLevel(view) {
  view.querySelectorAll('[data-ai]').forEach(b => b.onclick = async () => {
    if (b.classList.contains('on')) return;
    b.disabled = true;
    try {
      await api(`${siteBase()}/api/ai`, { method: 'PUT', body: { profile: b.dataset.ai } });
      toast('เปลี่ยนโมเดล AI แล้ว');
      renderEvents();
    } catch (err) { toast(err.message); b.disabled = false; }
  });
}

async function renderEvents() {
  await loadSites().catch(() => {});
  setTitle('เหตุการณ์');
  const view = $('#view');
  if (!state.sites.length) { view.innerHTML = '<div class="empty-state">บัญชีนี้ยังไม่ได้รับสิทธิ์ดูพื้นที่ใด</div>'; return; }
  let cams = [];
  let r;
  const from = new Date(`${ev.date}T00:00:00`).getTime();
  try {
    cams = await api(`${siteBase()}/api/cameras`);
    if (!cams.some(c => c.id === ev.cam)) ev.cam = '';
    r = await api(eventsUrl(from, ev.cam, ev.labels));
  } catch (e) {
    view.innerHTML = `${sitePicker()}<div class="empty-state">${esc(e.message)}</div>`;
    bindSitePicker(view, renderEvents);
    return;
  }
  const ai = r.ai || {};
  const aiCard = state.me.role === 'admin' && ai.installed ? aiLevelCard(ai) : '';
  const warn = !ai.installed ? 'เซิร์ฟเวอร์นี้ยังไม่ได้ติดตั้งส่วน AI — รัน install.sh อีกครั้งแล้วตอบ Y ที่คำถามติดตั้ง AI'
    : !ai.ffmpeg ? 'ยังไม่ได้ติดตั้ง FFmpeg' : ai.error ? 'AI ทำงานไม่ได้: ' + ai.error : '';
  view.innerHTML = `
    ${sitePicker()}
    ${warn ? `<div class="note bad" style="margin-bottom:8px">⚠ ${esc(warn)}</div>` : ''}
    ${aiCard}
    <div class="toolbar">
      <select class="input pb-cam" data-cam><option value="">ทุกกล้อง</option>${cams.map(c => `<option value="${esc(c.id)}" ${c.id === ev.cam ? 'selected' : ''}>${esc(c.name)}</option>`).join('')}</select>
      <input class="input pb-date" type="date" data-date value="${ev.date}" max="${localDate(new Date())}">
      <div class="spacer"></div>
      <button class="pill" data-reload>รีเฟรช</button>
    </div>
    <div class="chips" style="padding-bottom:10px">${OBJECT_GROUPS.map(([k, v]) => `<button class="pill ${ev.labels === k ? 'on' : ''}" data-obj="${k}">${v}</button>`).join('')}</div>
    ${r.events.length ? `<div class="ev-grid">${r.events.map((e, i) => `
      <button class="ev-card" data-ev="${i}">
        <img loading="lazy" alt="" src="${siteBase()}/api/events/thumb?cam=${encodeURIComponent(e.cam)}&name=${encodeURIComponent(e.thumb)}">
        <div class="name">${esc(eventText(e))}</div>
        <div class="meta">${fmtClock(e.t)} · ${esc(e.camera)}</div>
      </button>`).join('')}</div>` : '<div class="empty-state">ไม่พบเหตุการณ์ตามที่เลือก</div>'}`;
  bindAiLevel(view);
  bindSitePicker(view, () => { ev.cam = ''; renderEvents(); });
  $('[data-cam]', view).onchange = e => { ev.cam = e.target.value; renderEvents(); };
  $('[data-date]', view).onchange = e => { if (e.target.value) { ev.date = e.target.value; renderEvents(); } };
  $('[data-reload]', view).onclick = renderEvents;
  view.querySelectorAll('[data-obj]').forEach(b => b.onclick = () => { ev.labels = b.dataset.obj; renderEvents(); });
  view.querySelectorAll('[data-ev]').forEach(b => b.onclick = () => {
    const e = r.events[Number(b.dataset.ev)];
    pb.date = localDate(new Date(e.t));
    pb.jump = e.t - 5000; // start 5 seconds before the object appeared
    location.hash = '#/playback/' + encodeURIComponent(e.cam);
  });
}

/* ------------------------------------------------------------ storage (admin) */
function fmtBytes(b) {
  if (!b) return '0 GB';
  const tb = b / 1024 ** 4;
  return tb >= 1 ? `${tb.toFixed(2)} TB` : `${(b / 1024 ** 3).toFixed(1)} GB`;
}
const REC_STATE = { recording: ['on', 'กำลังบันทึก'], starting: ['', 'กำลังเริ่ม'], waiting: ['', 'รอ'], error: ['off', 'มีปัญหา'], off: ['', 'ไม่ได้บันทึก'] };

async function renderStorage() {
  await loadSites().catch(() => {});
  setTitle('ฮาร์ดดิสก์และการบันทึก', '<a class="pill" href="#/me">กลับ</a>');
  const view = $('#view');
  let s;
  try { s = await api(`${siteBase()}/api/storage`); } catch (e) {
    view.innerHTML = `${sitePicker()}<div class="empty-state">${esc(e.message)}</div>`;
    bindSitePicker(view, renderStorage);
    return;
  }
  const used = s.total ? s.total - s.free : 0;
  const pct = s.total ? Math.round((used / s.total) * 100) : 0;
  // Daily usage from what has been recorded so far.
  const oldest = Math.min(...s.cameras.map(c => c.oldest || Infinity));
  const daysRecorded = Number.isFinite(oldest) ? Math.max(1 / 24, (Date.now() - oldest) / 86400000) : 0;
  const perDay = daysRecorded ? s.recordingBytes / daysRecorded : 0;
  const fitDays = perDay ? Math.floor((s.recordingBytes + s.free - Math.max(s.reserveGB * 1024 ** 3, s.total * 0.05)) / perDay) : 0;
  view.innerHTML = `
    ${sitePicker()}
    ${!s.disk.ok ? `<div class="note bad" style="margin-bottom:10px">⚠ ${esc(s.disk.reason)}</div>` : ''}
    ${!s.ffmpeg ? '<div class="note bad" style="margin-bottom:10px">⚠ ยังไม่ได้ติดตั้ง FFmpeg (ใช้บันทึกวิดีโอ) — รันบนเซิร์ฟเวอร์: sudo apt install ffmpeg</div>' : ''}
    <div class="card">
      <div class="info-head"><b>${ICON.disk} ฮาร์ดดิสก์บันทึก</b><span class="muted" style="font-size:13px">${esc(s.dir)}</span></div>
      <div class="meter"><div style="width:${pct}%"></div></div>
      <dl class="info-grid">
        <dt>ความจุ</dt><dd>${fmtBytes(s.total)}</dd>
        <dt>ใช้ไป</dt><dd>${fmtBytes(used)} (${pct}%) · วิดีโอ ${fmtBytes(s.recordingBytes)}</dd>
        <dt>ว่าง</dt><dd>${fmtBytes(s.free)}</dd>
        <dt>ใช้ต่อวัน (ประมาณ)</dt><dd>${perDay ? fmtBytes(perDay) + '/วัน' : 'รอข้อมูลการบันทึก'}</dd>
        <dt>พื้นที่พอเก็บได้</dt><dd>${fitDays ? `ประมาณ ${fitDays} วัน` + (fitDays < s.retentionDays ? ` ⚠ น้อยกว่าที่ตั้งไว้ (${s.retentionDays} วัน) ภาพเก่าจะถูกเขียนทับก่อนครบ` : '') : '-'}</dd>
      </dl>
    </div>
    <div class="section"><h3>การเก็บภาพ</h3>
      <form class="card" data-ret>
        <div class="row2">
          <label class="field"><span>เก็บย้อนหลัง (วัน)</span><input class="input" name="retentionDays" inputmode="numeric" value="${esc(s.retentionDays)}"></label>
          <label class="field"><span>เว้นพื้นที่ว่างอย่างน้อย (GB)</span><input class="input" name="reserveGB" inputmode="numeric" value="${esc(s.reserveGB)}"></label>
        </div>
        <div class="muted" style="font-size:13px">ภาพที่เก่ากว่าจำนวนวันจะถูกลบ และถ้าดิสก์ใกล้เต็ม ภาพเก่าที่สุดจะถูกเขียนทับก่อน (เหมือน NVR)</div>
        <div><button class="btn" type="submit">บันทึก</button></div>
      </form>
    </div>
    <div class="section"><h3>สถานะการบันทึกรายกล้อง</h3>
      <div class="list">${s.cameras.length ? s.cameras.map(c => {
        const [cls, label] = REC_STATE[c.state] || ['', c.state];
        return `<div class="item" style="cursor:default">
          <span class="dot ${cls}"></span>
          <span class="main"><div class="name">${esc(c.name)}</div>
            <div class="meta">${label}${c.oldest ? ` · มีภาพตั้งแต่ ${esc(fmtTime(new Date(c.oldest).toISOString()))}` : ''}${c.bytes ? ' · ' + fmtBytes(c.bytes) : ''}</div>
            ${c.error ? `<div class="meta bad-text">${esc(c.error)}</div>` : ''}</span>
          ${c.oldest ? `<a class="pill" href="#/playback/${encodeURIComponent(c.id)}">ดูย้อนหลัง</a>` : ''}
        </div>`;
      }).join('') : '<div class="card muted">ยังไม่มีกล้องที่ตั้งให้บันทึก</div>'}</div>
    </div>`;
  bindSitePicker(view, renderStorage);
  $('[data-ret]', view).onsubmit = async e => {
    e.preventDefault();
    const v = formData(e.target);
    try {
      await api(`${siteBase()}/api/storage`, { method: 'PUT', body: { retentionDays: Number(v.retentionDays), reserveGB: Number(v.reserveGB) } });
      toast('บันทึกแล้ว');
      renderStorage();
    } catch (err) { toast(err.message); }
  };
}

/* ------------------------------------------------------------ sheet helper */
function openSheet(html) {
  closeSheet();
  const o = document.createElement('div');
  o.className = 'overlay';
  o.innerHTML = `<div class="sheet" role="dialog" aria-modal="true">${html}</div>`;
  o.addEventListener('click', e => { if (e.target === o) closeSheet(); });
  document.body.append(o);
  o.querySelector('[data-close]')?.addEventListener('click', closeSheet);
  return o.querySelector('.sheet');
}
function closeSheet() {
  document.querySelectorAll('.overlay').forEach(o => o.remove());
}
document.addEventListener('keydown', e => { if (e.key === 'Escape') closeSheet(); });

function sheetHeader(title) {
  return `<header><h2>${esc(title)}</h2><button type="button" class="icon-btn" data-close aria-label="ปิด">${ICON.close}</button></header>`;
}

function noteSetter(sheet) {
  const note = $('[data-note]', sheet);
  return (text, cls) => { note.textContent = text; note.className = 'note ' + (cls || ''); };
}

/* ------------------------------------------------------------ devices (admin, per site) */
async function renderDevices() {
  setTitle('อุปกรณ์');
  await loadSites().catch(() => {});
  const view = $('#view');
  const base = siteBase();
  let list;
  let brands;
  try {
    [list, brands] = await Promise.all([api(`${base}/api/devices`), state.brands[state.siteId] || api(`${base}/api/brands`)]);
    state.brands[state.siteId] = brands;
  } catch (e) {
    view.innerHTML = `${sitePicker()}<div class="empty-state">${esc(e.message)}</div>`;
    bindSitePicker(view, renderDevices);
    return;
  }
  const brandLabel = id => (brands.find(b => b.id === id) || {}).label || id;

  const byZone = {};
  for (const d of list) (byZone[d.site] ||= []).push(d);
  const scanBar = list.length
    ? `<div class="toolbar"><div class="spacer"></div><button class="pill on" data-scan>${ICON.search} สแกนหากล้อง</button></div>`
    : '';
  view.innerHTML = sitePicker() + scanBar + '<div data-found></div>' + (list.length ? Object.entries(byZone).map(([zone, ds]) => `
      <div class="group-title">${esc(zone)}</div>
      <div class="list">${ds.map(d => `
        <button class="item" data-id="${d.id}">
          <span class="dot ${dotClass(d.online, d.problem)}"></span>
          <span class="main">
            <div class="name">${esc(d.name)}</div>
            <div class="meta">${esc(brandLabel(d.brand))} · ${esc(d.host || 'URL กำหนดเอง')}${d.channels > 1 ? ` · ${d.channels} ช่อง` : ''}${d.enabled === false ? ' · ปิดใช้งาน' : ''}</div>
            ${d.info && (d.info.model || d.info.serial) ? `<div class="meta">${esc([d.info.manufacturer, d.info.model].filter(Boolean).join(' '))}${d.info.serial ? ' · S/N ' + esc(d.info.serial) : ''}</div>` : ''}
            ${d.problem && d.problem !== 'offline' ? `<div class="meta bad-text">⚠ ${esc(PROBLEM_TEXT[d.problem])} — กดเพื่อแก้ไข</div>` : ''}
          </span>
          <span class="chev">${ICON.chev}</span>
        </button>`).join('')}
      </div>`).join('')
    : `<div class="empty-state"><div>ยังไม่มีอุปกรณ์${currentSite() && state.sites.length > 1 ? 'ใน ' + esc(currentSite().name) : ''}</div>
        <button class="btn" data-scan>${ICON.search} สแกนหากล้องในเครือข่าย</button>
        <div>หรือกดปุ่ม + เพื่อใส่ข้อมูลกล้องเอง</div></div>`);
  view.insertAdjacentHTML('beforeend', `<button class="fab" aria-label="เพิ่มอุปกรณ์เอง">${ICON.plus}</button>`);
  bindSitePicker(view, renderDevices);
  $('.fab', view).onclick = () => deviceForm(null, list, brands);
  view.querySelectorAll('[data-scan]').forEach(b => b.onclick = () => scanSheet(list, brands));
  autoScan($('[data-found]', view), list, brands);
  view.querySelectorAll('.item').forEach(b => b.onclick = () => deviceForm(list.find(d => d.id === b.dataset.id), list, brands));
}

function testMessage(r) {
  if (!r.reachable) return [`เชื่อมต่อ ${r.host}:${r.port} ไม่ได้ — เช็ก IP, พอร์ต และว่ากล้องเปิดอยู่`, 'bad'];
  if (r.login === 'ok') {
    const found = r.fix ? ` · ตรวจพบรูปแบบสตรีม${r.fix.label ? ': ' + r.fix.label : ''}` : '';
    const codec = r.codecMain ? ` · ภาพหลัก ${r.codecMain}${r.codecSub && r.codecSub !== r.codecMain ? ' / ภาพย่อย ' + r.codecSub : ''}` : '';
    const hevc = r.codecMain === 'H265' && !CAN_HEVC
      ? (r.codecSub && r.codecSub !== 'H265' ? ' (เบราว์เซอร์นี้จะใช้ภาพ SD แทนอัตโนมัติ)' : ' — เบราว์เซอร์นี้เล่น H.265 ไม่ได้ แนะนำตั้งกล้องเป็น H.264')
      : '';
    return [`เชื่อมต่อและเข้าสู่ระบบกล้องได้ ✓${found}${codec}${hevc}`, 'ok'];
  }
  if (r.login === 'bad-password') return ['ชื่อผู้ใช้หรือรหัสผ่านกล้องไม่ถูกต้อง (ถ้าใส่ผิดหลายครั้ง กล้องบางรุ่นจะล็อกชั่วคราว)', 'bad'];
  if (r.login === 'not-found') return ['เข้าสู่ระบบได้ แต่หาช่องภาพไม่เจอ (ลองครบทุกรูปแบบที่รู้จักแล้ว) — เลือกยี่ห้อ ONVIF หรือใส่ URL เอง', 'bad'];
  if (r.login === 'skipped') return [`เชื่อมต่อ ${r.host}:${r.port} ได้ ✓`, 'ok'];
  return ['เชื่อมต่อได้ แต่กล้องตอบกลับผิดปกติ — ลองเปลี่ยนยี่ห้อเป็น ONVIF', 'bad'];
}

const BRAND_SHORT = { hikvision: 'Hikvision', dahua: 'Dahua', uniview: 'Uniview', reolink: 'Reolink', tplink: 'TP-Link', axis: 'Axis', onvif: 'ONVIF' };

function foundRows(devs) {
  return devs.map((x, i) => `
      <div class="item" style="cursor:default">
        <span class="dot ${x.added ? '' : x.otherSubnet ? 'off' : 'on'}"></span>
        <span class="main">
          <div class="name">${esc(BRAND_SHORT[x.brand] || 'ไม่ทราบยี่ห้อ')}${x.model ? ' ' + esc(x.model) : ''}
            ${x.nvr ? '<span class="tag">NVR</span>' : ''}${x.added ? '<span class="tag">เพิ่มแล้ว</span>' : ''}${!x.activated ? '<span class="tag">ยังไม่ Activate</span>' : ''}${x.otherSubnet ? '<span class="tag">คนละวง IP</span>' : ''}</div>
          <div class="meta">${esc(x.ip)} · พบผ่าน ${esc(x.via.join(', '))}</div>
          ${x.serial || x.mac || x.firmware ? `<div class="meta">${esc([x.serial && 'S/N ' + x.serial, x.mac && 'MAC ' + x.mac, x.firmware && 'FW ' + x.firmware].filter(Boolean).join(' · '))}</div>` : ''}
          ${x.otherSubnet ? `<div class="meta bad-text">${x.factoryIp ? 'กล้องยังใช้ IP ค่าโรงงาน' : 'กล้องอยู่คนละวง IP กับเซิร์ฟเวอร์'} — เปลี่ยน IP กล้องให้อยู่วงเดียวกับเซิร์ฟเวอร์ก่อน ด้วยโปรแกรม ${x.brand === 'dahua' ? 'ConfigTool ของ Dahua' : x.brand === 'hikvision' ? 'SADP ของ Hikvision' : 'ของผู้ผลิต'} (ฟรี) แล้วสแกนใหม่</div>` : ''}
        </span>
        ${x.otherSubnet && x.brand === 'dahua' && x.mac ? `<button class="pill on" data-setip="${i}">เปลี่ยน IP</button>` : ''}
        ${x.added || x.otherSubnet ? '' : x.activated
          ? `<button class="pill on" data-add="${i}">เพิ่ม</button>`
          : `<button class="pill on" data-activate="${i}">ตั้งรหัสผ่าน</button>`}
      </div>`).join('');
}

// Move a Dahua camera that is still on its factory IP into this server's network.
function setIpSheet(x, list, brands) {
  const prefix = ((state.scanRanges || [])[0] || '').split('/')[0].split('.').slice(0, 3).join('.');
  const last = x.ip.split('.').pop();
  const sheet = openSheet(`
    <form novalidate>
      ${sheetHeader('เปลี่ยน IP กล้อง')}
      <div style="display:grid;gap:14px">
        <div class="note">กล้อง ${esc(x.model || 'Dahua')} (S/N ${esc(x.serial || '-')}) ตอนนี้ใช้ <b>${esc(x.ip)}</b> ซึ่งอยู่คนละวงกับเซิร์ฟเวอร์ ระบบจะเปลี่ยน IP ให้เป็นวงเดียวกัน</div>
        <div class="row2">
          <label class="field"><span>IP ใหม่ของกล้อง</span><input class="input" name="ip" value="${esc(prefix ? prefix + '.' + last : '')}" inputmode="decimal" autocapitalize="none"></label>
          <label class="field"><span>Gateway (เราเตอร์)</span><input class="input" name="gateway" value="${esc(prefix ? prefix + '.1' : '')}" inputmode="decimal" autocapitalize="none"></label>
        </div>
        <div class="row2">
          <label class="field"><span>ชื่อผู้ใช้กล้อง</span><input class="input" name="user" value="admin" autocapitalize="none" autocomplete="off"></label>
          <label class="field"><span>รหัสผ่านกล้อง</span><input class="input" name="password" type="password" autocomplete="new-password"></label>
        </div>
        <div class="muted" style="font-size:13px">เลือก IP ที่ยังไม่มีเครื่องอื่นใช้ รหัสผ่านผิดหลายครั้งกล้องอาจล็อก ถ้ากล้องยังไม่ได้ตั้งรหัสผ่านครั้งแรก ให้ตั้งก่อนด้วยหน้าเว็บของกล้อง</div>
        <div class="note hidden" data-note></div>
      </div>
      <div class="actions"><button type="submit" class="btn">เปลี่ยน IP</button></div>
    </form>`);
  const form = $('form', sheet);
  const showNote = noteSetter(sheet);
  form.onsubmit = async e => {
    e.preventDefault();
    const btn = form.querySelector('[type="submit"]');
    btn.disabled = true;
    showNote('กำลังส่งคำสั่งไปที่กล้อง… (ประมาณ 10 วินาที)');
    try {
      const r = await api(`${siteBase()}/api/devices/set-ip`, { method: 'POST', body: { ...formData(form), mac: x.mac } });
      delete scanCache[state.siteId];
      showNote(`เปลี่ยนเป็น ${r.ip} แล้ว ✓ กลับไปกด "เพิ่ม" ได้เลย`, 'ok');
      btn.textContent = 'เสร็จ';
      btn.disabled = false;
      btn.onclick = ev => { ev.preventDefault(); closeSheet(); renderDevices(); };
    } catch (err) { showNote(err.message, 'bad'); btn.disabled = false; }
  };
}

// A camera still on factory settings has no password yet ("not activated"). The manufacturer's own
// web page sets the first password; we open it and add the camera once that is done.
function activateSheet(x, list, brands) {
  const tool = x.brand === 'dahua' ? 'Device Initialization' : 'Activation';
  const sheet = openSheet(`
    ${sheetHeader('ตั้งรหัสผ่านกล้องครั้งแรก')}
    <div style="display:grid;gap:12px">
      <div class="note">กล้อง ${esc(BRAND_SHORT[x.brand] || '')} ${esc(x.model || '')} ที่ <b>${esc(x.ip)}</b> ยังไม่ได้ตั้งรหัสผ่าน (ค่าโรงงาน) จึงยังดูภาพไม่ได้</div>
      <ol style="margin:0;padding-left:20px;display:grid;gap:6px;font-size:14px">
        <li>กดปุ่ม <b>เปิดหน้าตั้งรหัสของกล้อง</b> ด้านล่าง หน้าจอ ${tool} ของกล้องจะเปิดขึ้น</li>
        <li>ตั้งรหัสผ่านที่แข็งแรง (อย่างน้อย 8 ตัว มีทั้งตัวอักษรและตัวเลข) แล้วกดยืนยัน</li>
        <li>กลับมาที่หน้านี้ แล้วกด <b>ตั้งรหัสแล้ว — เพิ่มกล้อง</b> จากนั้นใส่รหัสเดียวกัน</li>
      </ol>
      <div class="muted" style="font-size:12px">ต้องเปิดจากคอมหรือมือถือที่อยู่ในเครือข่ายเดียวกับกล้อง</div>
      ${!x.otherSubnet ? `<form data-setpw style="display:grid;gap:10px" novalidate>
        <b>หรือให้ระบบตั้งรหัสให้เลย</b><div class="muted" style="font-size:12px">ระบบจะลองตั้งผ่าน Hikvision และ ONVIF ถ้ากล้องไม่ยอม ให้ใช้โปรแกรมของยี่ห้อหรือหน้าเว็บกล้องตามขั้นตอนด้านบน</div>
        <div class="row2">
          <label class="field"><span>รหัสผ่านใหม่ของกล้อง</span><input class="input" name="pw" type="password" autocomplete="new-password" placeholder="8–16 ตัว มีตัวอักษรและตัวเลข"></label>
          <label class="field"><span>ยืนยันรหัสผ่าน</span><input class="input" name="pw2" type="password" autocomplete="new-password"></label>
        </div>
        <div class="note hidden" data-note></div>
        <div><button type="submit" class="btn">ตั้งรหัสผ่านให้กล้อง</button></div>
      </form>` : ''}
    </div>
    <div class="actions">
      <a class="btn ghost" href="http://${esc(x.ip)}/" target="_blank" rel="noopener noreferrer">เปิดหน้าตั้งรหัสของกล้อง</a>
      <button type="button" class="btn" data-next>ตั้งรหัสแล้ว — เพิ่มกล้อง</button>
    </div>`);
  $('[data-next]', sheet).onclick = () => openAddFromScan({ ...x, activated: true }, list, brands);
  const pwForm = $('[data-setpw]', sheet);
  if (pwForm) {
    const showNote = noteSetter(sheet);
    pwForm.onsubmit = async e => {
      e.preventDefault();
      const f = formData(pwForm);
      if (f.pw !== f.pw2) return showNote('รหัสผ่านสองช่องไม่ตรงกัน', 'bad');
      const btn = pwForm.querySelector('[type="submit"]');
      btn.disabled = true;
      showNote('กำลังตั้งรหัสผ่านให้กล้อง…');
      try {
        await api(`${siteBase()}/api/devices/activate`, { method: 'POST', body: { ip: x.ip, password: f.pw } });
        openAddFromScan({ ...x, activated: true }, list, brands, f.pw);
      } catch (err) { showNote(err.message, 'bad'); btn.disabled = false; }
    };
  }
}

function openAddFromScan(x, list, brands, pass) {
  const brand = x.brand || 'onvif';
  const bInfo = brands.find(v => v.id === brand) || {};
  deviceForm(null, list, brands, {
    brand,
    host: x.ip,
    port: brand === 'onvif' ? x.onvifPort : bInfo.port,
    name: x.model || x.name || `กล้อง ${x.ip.split('.').pop()}`,
    channels: x.channels || 1,
    ...(pass ? { pass } : {}),
  });
}

// Bulk add: one username/password tried on every found camera; each camera gets one login attempt.
function bulkAddSheet(devs, list, brands, onDone) {
  const zones = [...new Set(list.map(d => d.site))];
  const sheet = openSheet(`
    <form novalidate>
      ${sheetHeader(`เพิ่มกล้องทั้งหมด (${devs.length} ตัว)`)}
      <div style="display:grid;gap:14px">
        <div class="muted" style="font-size:13px">ใส่ชื่อผู้ใช้และรหัสผ่านกล้องครั้งเดียว ระบบจะลองกับทุกตัว (ตัวละ 1 ครั้ง กล้องไม่ล็อก) ตัวที่รหัสตรงจะถูกเพิ่มพร้อมอ่านรุ่น ชื่อ และซีเรียลให้อัตโนมัติ</div>
        <div class="row2">
          <label class="field"><span>ชื่อผู้ใช้กล้อง</span><input class="input" name="user" value="admin" autocapitalize="none" autocomplete="off"></label>
          <label class="field"><span>รหัสผ่านกล้อง</span><input class="input" name="pass" type="password" autocomplete="new-password"></label>
        </div>
        <label class="field"><span>โซน / จุดติดตั้ง</span><input class="input" name="site" value="${esc(zones[0] || '')}" list="bulk-zones" placeholder="เช่น สำนักงาน">
          <datalist id="bulk-zones">${zones.map(s => `<option value="${esc(s)}">`).join('')}</datalist></label>
        <label class="check"><input type="checkbox" name="record" checked> บันทึกวิดีโอ 24 ชม. (HD)</label>
        <label class="check"><input type="checkbox" name="detect" checked> ตรวจจับคน / รถ / สัตว์ (AI)</label>
        <div class="list" data-rows>${devs.map((x, i) => `
          <label class="item" style="cursor:pointer">
            <input type="checkbox" data-pick="${i}" checked>
            <span class="main"><div class="name">${esc(x.ip)} · ${esc(BRAND_SHORT[x.brand] || 'ไม่ทราบยี่ห้อ')} ${esc(x.model || '')}</div>
              <div class="meta" data-res="${i}">${x.serial ? 'S/N ' + esc(x.serial) : 'รอเพิ่ม'}</div></span>
          </label>`).join('')}</div>
        <div class="note hidden" data-note></div>
      </div>
      <div class="actions"><button type="submit" class="btn">เพิ่มกล้องที่เลือก</button></div>
    </form>`);
  const form = $('form', sheet);
  const showNote = noteSetter(sheet);
  const base = siteBase();
  setTimeout(() => form.pass.focus(), 50);
  form.onsubmit = async e => {
    e.preventDefault();
    const btn = form.querySelector('[type="submit"]');
    if (!form.pass.value) return showNote('กรุณาใส่รหัสผ่านกล้อง', 'bad');
    btn.disabled = true;
    let ok = 0;
    let bad = 0;
    for (const [i, x] of devs.entries()) {
      if (!$(`[data-pick="${i}"]`, sheet).checked) continue;
      const res = $(`[data-res="${i}"]`, sheet);
      res.className = 'meta';
      res.textContent = 'กำลังเชื่อมต่อ…';
      const multi = x.nvr || (x.channels || 0) > 1;
      const body = {
        name: x.model ? `${x.model} (.${x.ip.split('.').pop()})` : `กล้อง ${x.ip.split('.').pop()}`,
        site: form.site.value, brand: multi ? (x.brand || 'hikvision') : 'auto', host: x.ip, port: x.rtspPort || 554,
        channels: x.channels || 1, user: form.user.value, pass: form.pass.value,
        enabled: true, record: form.record.checked, detect: form.detect.checked, recordQuality: 'main', autoName: true,
      };
      try {
        const t = await api(`${base}/api/devices/test`, { method: 'POST', body });
        if (t.login === 'ok' || t.login === 'skipped') {
          if (t.fix) Object.assign(body, { brand: 'auto', pathMain: t.fix.pathMain, pathSub: t.fix.pathSub });
          const d = await api(`${base}/api/devices`, { method: 'POST', body });
          const i2 = d.info || {};
          res.className = 'meta ok-text';
          res.textContent = `✓ เพิ่มแล้ว: ${d.name}${i2.model ? ' · ' + i2.model : ''}${i2.serial ? ' · S/N ' + i2.serial : ''}`;
          $(`[data-pick="${i}"]`, sheet).checked = false;
          ok++;
        } else {
          res.className = 'meta bad-text';
          res.textContent = '✗ ' + testMessage(t)[0];
          bad++;
        }
      } catch (err) {
        res.className = 'meta bad-text';
        res.textContent = '✗ ' + err.message;
        bad++;
      }
    }
    delete scanCache[state.siteId];
    showNote(`เพิ่มสำเร็จ ${ok} ตัว${bad ? ` · ไม่สำเร็จ ${bad} ตัว (รหัสอาจต่างกัน ให้เปลี่ยนรหัสแล้วกดอีกครั้ง หรือเพิ่มทีละตัว)` : ''}`, bad ? 'bad' : 'ok');
    btn.disabled = false;
    btn.textContent = bad ? 'ลองตัวที่เหลืออีกครั้ง' : 'เสร็จ';
    if (!bad) btn.onclick = ev => { ev.preventDefault(); closeSheet(); onDone && onDone(); };
  };
}

function bindFoundRows(container, devs, list, brands) {
  container.querySelectorAll('[data-setip]').forEach(b => b.onclick = () => setIpSheet(devs[Number(b.dataset.setip)], list, brands));
  container.querySelectorAll('[data-activate]').forEach(b => b.onclick = () => activateSheet(devs[Number(b.dataset.activate)], list, brands));
  const addable = devs.filter(x => !x.added && !x.otherSubnet && x.activated !== false);
  container.querySelectorAll('[data-add-all]').forEach(b => b.onclick = () => bulkAddSheet(addable, list, brands, renderDevices));
  container.querySelectorAll('[data-add]').forEach(b => b.onclick = () => {
    const x = devs[Number(b.dataset.add)];
    const brand = x.brand || 'onvif';
    const bInfo = brands.find(v => v.id === brand) || {};
    deviceForm(null, list, brands, {
      brand,
      host: x.ip,
      port: brand === 'onvif' ? x.onvifPort : bInfo.port,
      name: x.model || x.name || `กล้อง ${x.ip.split('.').pop()}`,
      channels: x.channels || 1,
    });
  });
}

// Each site scans its own network as soon as its Devices page opens (cached for 3 minutes).
const scanCache = {};
async function autoScan(box, list, brands) {
  if (!box) return;
  const siteId = state.siteId;
  let c = scanCache[siteId];
  if (!c || Date.now() - c.at > 180000) {
    box.innerHTML = '<div class="note" style="margin-bottom:8px">กำลังค้นหากล้องในเครือข่ายเดียวกับเซิร์ฟเวอร์…</div>';
    try {
      c = { at: Date.now(), data: await api(`${siteBase(siteId)}/api/devices/discover`, { method: 'POST', body: {} }) };
      scanCache[siteId] = c;
    } catch {
      box.innerHTML = '';
      return;
    }
  }
  if (!document.contains(box) || state.siteId !== siteId) return;
  state.scanRanges = c.data.ranges;
  const fresh = c.data.devices.filter(d => !d.added);
  if (!fresh.length) {
    box.innerHTML = list.length ? '' : `<div class="note" style="margin-bottom:8px">ไม่พบกล้องในวง ${esc(c.data.ranges.join(', '))} — เช็กว่ากล้องเสียบสายและอยู่วงเดียวกับเซิร์ฟเวอร์</div>`;
    return;
  }
  const addable = fresh.filter(x => !x.otherSubnet && x.activated !== false).length;
  box.innerHTML = `<div class="section" style="margin-top:4px">
    <div class="info-head" style="margin:0 4px 8px"><h3 style="margin:0">พบกล้องใหม่ ${fresh.length} ตัวในเครือข่าย</h3>
      ${addable ? `<button class="pill on" data-add-all>เพิ่มทั้งหมด (${addable})</button>` : ''}</div>
    <div class="list">${foundRows(fresh)}</div></div>`;
  bindFoundRows(box, fresh, list, brands);
}

function scanSheet(list, brands) {
  const base = siteBase();
  const where = state.sites.length > 1 && currentSite() ? ` · ${currentSite().name}` : '';
  const sheet = openSheet(`
    ${sheetHeader('ค้นหากล้อง' + where)}
    <div class="note" data-status>กำลังสแกนเครือข่าย… (ประมาณ 10 วินาที)</div>
    <div class="list" data-results></div>
    <form class="row2" data-cidr style="align-items:end">
      <label class="field"><span>ไม่เจอ? สแกนช่วง IP อื่น</span><input class="input" name="cidr" placeholder="เช่น 192.168.1.0/24" autocapitalize="none"></label>
      <button class="btn ghost" type="submit">สแกน</button>
    </form>
    <div class="actions"><button type="button" class="btn ghost" data-manual>ใส่ข้อมูลกล้องเอง</button></div>`);
  const status = $('[data-status]', sheet);
  const results = $('[data-results]', sheet);

  const run = async cidr => {
    status.className = 'note';
    status.textContent = `กำลังสแกน${cidr ? ' ' + cidr : 'เครือข่าย'}… (ประมาณ 10 วินาที)`;
    results.innerHTML = '';
    let r;
    try { r = await api(`${base}/api/devices/discover`, { method: 'POST', body: cidr ? { cidr } : {} }); }
    catch (e) { status.className = 'note bad'; status.textContent = e.message; return; }
    const devs = r.devices;
    state.scanRanges = r.ranges;
    status.textContent = devs.length
      ? `พบ ${devs.length} อุปกรณ์ในวง ${r.ranges.join(', ')} — กด "เพิ่ม" แล้วใส่รหัสผ่านกล้อง`
      : `ไม่พบกล้องในวง ${r.ranges.join(', ')} — เช็กว่ากล้องเสียบสายและอยู่วงเดียวกับเซิร์ฟเวอร์ หรือสแกนช่วง IP อื่นด้านล่าง`;
    const addable = devs.filter(x => !x.added && !x.otherSubnet && x.activated !== false).length;
    results.innerHTML = (addable > 1 ? `<div style="text-align:right;margin-bottom:6px"><button class="pill on" data-add-all>เพิ่มทั้งหมด (${addable})</button></div>` : '') + foundRows(devs);
    bindFoundRows(results, devs, list, brands);
    if (!cidr) scanCache[state.siteId] = { at: Date.now(), data: r };
  };
  $('[data-cidr]', sheet).onsubmit = e => { e.preventDefault(); run(e.target.cidr.value.trim()); };
  $('[data-manual]', sheet).onclick = () => deviceForm(null, list, brands);
  run();
}

// ---- camera details (model, serial, firmware, stream settings)
function fmtBitrate(kbps) {
  if (!kbps) return '';
  return kbps >= 1000 ? `${(kbps / 1000).toFixed(1)} Mbps` : `${kbps} kbps`;
}
function streamText(s = {}, codec = '') {
  const gop = s.gop ? `I-Frame ทุก ${s.gop} เฟรม` : '';
  return [s.resolution, s.fps && `${s.fps} fps`, s.codec || codec, fmtBitrate(s.bitrateKbps), s.bitrateMode, gop].filter(Boolean).join(' · ');
}

// Live view can only start on a key frame; a long I-Frame interval makes every camera open slowly.
function gopTip(i) {
  const slow = ['main', 'sub'].map(k => i[k]).filter(s => s && s.gop && s.fps && s.gop / s.fps > 2.5);
  if (!slow.length) return '';
  const worst = Math.max(...slow.map(s => s.gop / s.fps));
  return `ภาพสดจะเริ่มช้าได้ถึง ${worst.toFixed(0)} วินาที — แนะนำตั้ง I-Frame Interval ในกล้องให้เท่ากับค่า fps (ภาพเริ่มภายใน ~1 วินาที)`;
}

function infoBlock(d) {
  const i = d.info || {};
  // Rough recording space for 24 h of the main stream: Mbps × 10.8 GB.
  const perDay = i.main && i.main.bitrateKbps ? `≈ ${Math.round((i.main.bitrateKbps / 1000) * 10.8)} GB/วัน (ภาพหลัก, บันทึก 24 ชม.)` : '';
  const rows = [
    ['ผู้ผลิต', i.manufacturer], ['รุ่น', i.model], ['ซีเรียล (S/N)', i.serial], ['เฟิร์มแวร์', i.firmware],
    ['MAC', i.mac], ['ชื่อในตัวกล้อง', i.deviceName], ['ประเภท', i.deviceType], ['ฮาร์ดแวร์', i.hardware],
    ['ภาพหลัก (HD)', streamText(i.main, i.codecMain)], ['ภาพย่อย (SD)', streamText(i.sub, i.codecSub)],
    ['พื้นที่บันทึกโดยประมาณ', perDay],
    ['⚠ ความเร็วเปิดภาพ', gopTip(i)],
    ['IP : พอร์ต', d.host ? `${d.host}:${d.port}` : ''], ['รูปแบบสตรีม', d.pathMain || ''],
  ].filter(r => r[1]);
  const when = i.fetchedAt ? `อ่านจากกล้องเมื่อ ${fmtTime(i.fetchedAt)}${i.source ? ' ผ่าน ' + i.source : ''}` : 'ยังไม่มีข้อมูลจากกล้อง';
  return `
    <div class="info-head"><b>ข้อมูลกล้อง</b><span>${[i.codecMain, i.codecSub, i.main && i.main.codec, i.sub && i.sub.codec].includes('H265') ? '<button type="button" class="pill" data-set-h264>ตั้งกล้องเป็น H.264</button> ' : ''}<button type="button" class="pill" data-cam-settings>ตั้งค่ากล้อง</button> <button type="button" class="pill" data-refresh-info>อ่านจากกล้องอีกครั้ง</button></span></div>
    ${rows.length ? `<dl class="info-grid">${rows.map(([k, v]) => `<dt>${k}</dt><dd>${esc(v)}</dd>`).join('')}</dl>` : ''}
    <div class="meta muted" style="font-size:12px">${esc(when)}${i.fetchedAt && !i.model ? ' — กล้องรุ่นนี้ไม่เปิดเผยรุ่น/ซีเรียลผ่านเครือข่าย' : ''}</div>`;
}

function bindInfoBlock(sheet, dev, base) {
  const box = $('[data-info]', sheet);
  if (!box) return;
  const bind = () => {
    $('[data-cam-settings]', box).onclick = () => cameraSheet(dev);
    const h264 = $('[data-set-h264]', box);
    if (h264) h264.onclick = async e => {
      if (!confirm('ตั้งกล้องนี้เป็น H.264 ตอนนี้เลยไหม? ภาพจะสะดุดประมาณ 3–5 วินาที ความละเอียดและบิตเรตเดิมจะคงไว้ และภาพที่บันทึกต่อจากนี้จะเป็น H.264')) return;
      e.target.disabled = true;
      e.target.textContent = 'กำลังตั้งค่า…';
      try {
        const r = await api(`${base}/api/devices/${dev.id}/set-codec`, { method: 'POST' });
        Object.assign(dev, r.device);
        box.innerHTML = infoBlock(dev);
        bind();
        toast(r.changed ? 'ตั้งกล้องเป็น H.264 แล้ว' : 'กล้องเป็น H.264 อยู่แล้ว');
      } catch (err) {
        toast(err.message);
        e.target.disabled = false;
        e.target.textContent = 'ตั้งกล้องเป็น H.264';
      }
    };
    $('[data-refresh-info]', box).onclick = async e => {
      e.target.disabled = true;
      e.target.textContent = 'กำลังอ่าน…';
      try {
        const updated = await api(`${base}/api/devices/${dev.id}/info`, { method: 'POST' });
        Object.assign(dev, updated);
        box.innerHTML = infoBlock(dev);
        bind();
        toast('อ่านข้อมูลจากกล้องแล้ว');
      } catch (err) {
        toast(err.message);
        e.target.disabled = false;
        e.target.textContent = 'อ่านจากกล้องอีกครั้ง';
      }
    };
  };
  bind();
}

// Camera settings page: stream (codec, resolution, fps, bitrate), image, clock, PTZ and reboot,
// all sent to the camera through the server over ONVIF.
const IRCUT_LABEL = { ON: 'กลางวัน (ภาพสี)', OFF: 'กลางคืน (ขาวดำ/IR)', AUTO: 'อัตโนมัติ' };
const IMG_LABEL = { Brightness: 'ความสว่าง', Contrast: 'คอนทราสต์', ColorSaturation: 'ความอิ่มสี', Sharpness: 'ความคมชัด' };

function cameraSheet(dev) {
  const url = `${siteBase()}/api/devices/${dev.id}/camera`;
  const sheet = openSheet(`${sheetHeader('ตั้งค่ากล้อง · ' + (dev.name || ''))}<div data-cam><div class="note">กำลังอ่านค่าจากกล้อง…</div></div>`);
  const box = $('[data-cam]', sheet);
  const vals = el => Object.fromEntries([...el.querySelectorAll('[name]')].map(i => [i.name, i.value]));
  const post = body => api(url, { method: 'POST', body });
  const run = async (btn, body, ok, reload) => {
    btn.disabled = true;
    try { await post(body); toast(ok); if (reload) return load(); } catch (e) { toast(e.message); }
    btn.disabled = false;
  };
  const fill = card => { // resolution list follows the chosen codec
    const s = card._s;
    const enc = $('[name=encoding]', card).value;
    const o = (s.options || []).find(x => x.encoding === enc);
    const list = o && o.resolutions.length ? o.resolutions : [[s.width, s.height]];
    const cur = `${s.width}x${s.height}`;
    $('[name=res]', card).innerHTML = (list.some(r => r.join('x') === cur) ? list : [[s.width, s.height], ...list])
      .map(r => `<option value="${r.join('x')}"${r.join('x') === cur ? ' selected' : ''}>${r.join(' × ')}</option>`).join('');
  };
  const streamCard = (s, i) => {
    const encs = [...new Set([s.encoding, ...(s.options || []).map(o => o.encoding)])].filter(Boolean);
    const o = (s.options || []).find(x => x.encoding === s.encoding) || {};
    const hint = r => (r ? ` placeholder="${r[0]}–${r[1]}"` : '');
    return `<div class="card" data-stream="${esc(s.token)}" style="display:grid;gap:10px">
      <b>${i === 0 ? 'ภาพหลัก (HD)' : 'ภาพย่อย (SD)'} <span class="muted" style="font-weight:400">${esc(s.name)}</span></b>
      <div class="row2">
        <label class="field"><span>รูปแบบภาพ (Codec)</span><select class="input" name="encoding">${encs.map(e => `<option${e === s.encoding ? ' selected' : ''}>${esc(e)}</option>`).join('')}</select></label>
        <label class="field"><span>ความละเอียด</span><select class="input" name="res"></select></label>
      </div>
      <div class="row2">
        <label class="field"><span>เฟรมต่อวินาที (fps)</span><input class="input" name="fps" type="number" value="${s.fps}"${hint(o.fps)}></label>
        <label class="field"><span>บิตเรต (kbps)</span><input class="input" name="bitrate" type="number" value="${s.bitrate}"${hint(o.bitrate)}></label>
      </div>
      <label class="field"><span>I-Frame ทุกกี่เฟรม (แนะนำเท่า fps)</span><input class="input" name="gop" type="number" value="${s.gop}"${hint(o.gop)}></label>
      <div><button type="button" class="btn" data-apply-stream>ใช้ค่านี้</button></div>
    </div>`;
  };
  const render = c => {
    const img = c.image;
    const t = c.time;
    box.innerHTML = `<div style="display:grid;gap:16px">
      ${c.streams.length ? c.streams.map(streamCard).join('') : `<div class="note bad">${esc(c.streamsError || 'ไม่พบข้อมูลภาพจากกล้อง')}</div>`}
      ${img ? `<div class="card" data-image style="display:grid;gap:10px"><b>ปรับภาพ</b>
        ${Object.keys(IMG_LABEL).filter(k => k in img.values).map(k => {
          const r = img.ranges[k] || [0, 100];
          return `<label class="field"><span>${IMG_LABEL[k]} <b data-val="${k}">${img.values[k]}</b></span><input type="range" name="${k}" min="${r[0]}" max="${r[1]}" value="${img.values[k]}"></label>`;
        }).join('')}
        ${img.irCutModes.length ? `<label class="field"><span>โหมดกลางวัน/กลางคืน</span><select class="input" name="IrCutFilter">${img.irCutModes.map(m => `<option value="${m}"${m === img.irCut ? ' selected' : ''}>${IRCUT_LABEL[m] || m}</option>`).join('')}</select></label>` : ''}
        <div><button type="button" class="btn" data-apply-image>ใช้ค่านี้</button></div></div>`
        : (c.imageError ? `<div class="note bad">ปรับภาพไม่ได้: ${esc(c.imageError)}</div>` : '')}
      <div class="card" style="display:grid;gap:10px"><b>นาฬิกาในกล้อง</b>
        <div class="muted">${t ? `เวลาในกล้อง ${esc(fmtTime(t.cameraUtc))} · ต่างจากเซิร์ฟเวอร์ ${Math.abs(t.driftSec)} วินาที` : 'อ่านเวลาจากกล้องไม่ได้'}</div>
        <div><button type="button" class="btn ghost" data-sync-time>ตั้งเวลากล้องให้ตรงกับเซิร์ฟเวอร์</button></div></div>
      ${c.ptz ? `<div class="card" style="display:grid;gap:10px"><b>หมุน / ซูม (PTZ)</b>
        <div style="display:flex;flex-wrap:wrap;gap:8px">${[['up', '▲ ขึ้น'], ['down', '▼ ลง'], ['left', '◀ ซ้าย'], ['right', '▶ ขวา'], ['in', '＋ ซูมเข้า'], ['out', '－ ซูมออก']].map(([k, l]) => `<button type="button" class="pill" data-ptz="${k}">${l}</button>`).join('')}</div>
        <div class="muted" style="font-size:12px">กดค้างไว้เพื่อหมุน ปล่อยเพื่อหยุด</div></div>` : ''}
      ${c.network ? `<div class="card" data-net style="display:grid;gap:10px"><b>เครือข่าย (IP)</b>
        <div class="muted">ตอนนี้ ${esc(c.network.ip || '-')}/${c.network.prefix} · Gateway ${esc(c.network.gateway || '-')}${c.network.dhcp ? ' · ใช้ DHCP' : ''}</div>
        <div class="row2">
          <label class="field"><span>IP ใหม่</span><input class="input" name="ip" value="${esc(c.network.ip)}" inputmode="decimal" autocapitalize="none"></label>
          <label class="field"><span>Gateway (เราเตอร์)</span><input class="input" name="gateway" value="${esc(c.network.gateway)}" inputmode="decimal" autocapitalize="none"></label>
        </div>
        <label class="field"><span>ขนาดวง (prefix, 24 = 255.255.255.0)</span><input class="input" name="prefix" type="number" min="8" max="30" value="${c.network.prefix}"></label>
        <div class="muted" style="font-size:12px">ใช้ IP ที่ยังไม่มีเครื่องอื่นใช้ และอยู่วงเดียวกับเซิร์ฟเวอร์ กล้องจะย้ายไป IP ใหม่และภาพหายราว 1 นาที</div>
        <div><button type="button" class="btn" data-apply-net>เปลี่ยน IP</button></div></div>` : ''}
      <div class="card" data-pw style="display:grid;gap:10px"><b>รหัสผ่านกล้อง</b>
        <div class="row2">
          <label class="field"><span>รหัสผ่านใหม่</span><input class="input" name="password" type="password" autocomplete="new-password" placeholder="8–16 ตัว มีตัวอักษรและตัวเลข"></label>
          <label class="field"><span>ยืนยันรหัสผ่าน</span><input class="input" name="password2" type="password" autocomplete="new-password"></label>
        </div>
        <div><button type="button" class="btn" data-apply-pw>เปลี่ยนรหัสผ่าน</button></div></div>
      <div class="card" style="display:grid;gap:10px"><b>เครื่องกล้อง</b>
        <div><button type="button" class="btn ghost" data-reboot>รีสตาร์ทกล้อง</button></div></div>
      <div class="muted" style="font-size:12px">ตั้งค่าผ่าน ONVIF — ใช้ได้กับกล้องส่วนใหญ่ ส่วนระบบเฉพาะยี่ห้อ (เช่น ตรวจจับความเคลื่อนไหวในกล้อง, OSD) ยังตั้งที่หน้าเว็บของกล้อง</div>
    </div>`;
    box.querySelectorAll('[data-stream]').forEach((card, i) => {
      card._s = c.streams[i];
      fill(card);
      $('[name=encoding]', card).onchange = () => fill(card);
      $('[data-apply-stream]', card).onclick = e => {
        const f = vals(card);
        const [width, height] = String(f.res).split('x');
        run(e.target, { action: 'stream', token: card.dataset.stream, encoding: f.encoding, width, height, fps: f.fps, bitrate: f.bitrate, gop: f.gop }, 'ตั้งค่าภาพแล้ว (ภาพอาจสะดุดสักครู่)', true);
      };
    });
    const im = $('[data-image]', box);
    if (im) {
      im.querySelectorAll('input[type=range]').forEach(r => { r.oninput = () => { $(`[data-val="${r.name}"]`, im).textContent = r.value; }; });
      $('[data-apply-image]', im).onclick = e => run(e.target, { action: 'image', ...vals(im) }, 'ปรับภาพแล้ว');
    }
    const net = $('[data-net]', box);
    if (net) $('[data-apply-net]', net).onclick = e => {
      if (!confirm('ย้ายกล้องไปใช้ IP ใหม่ตอนนี้ไหม? ภาพจะหายราว 1 นาที ระบบจะเปลี่ยนที่อยู่ของกล้องในรายการให้เอง')) return;
      const v = vals(net);
      const orig = e.target.textContent;
      e.target.textContent = 'กำลังเปลี่ยน IP… (สูงสุด 1 นาที)';
      run(e.target, { action: 'network', ip: v.ip, gateway: v.gateway, prefix: v.prefix }, 'เปลี่ยน IP แล้ว', true).then(() => { dev.host = v.ip; e.target.textContent = orig; });
    };
    $('[data-apply-pw]', box).onclick = e => {
      const v = vals($('[data-pw]', box));
      if (v.password !== v.password2) return toast('รหัสผ่านสองช่องไม่ตรงกัน');
      run(e.target, { action: 'password', password: v.password }, 'เปลี่ยนรหัสผ่านกล้องแล้ว (ระบบบันทึกรหัสใหม่ให้อัตโนมัติ)', true);
    };
    $('[data-sync-time]', box).onclick = e => run(e.target, { action: 'time' }, 'ตั้งเวลากล้องแล้ว', true);
    box.querySelectorAll('[data-ptz]').forEach(b => {
      b.onpointerdown = () => { post({ action: 'ptz', dir: b.dataset.ptz }).catch(e => toast(e.message)); };
      const stop = () => post({ action: 'ptz', dir: 'stop' }).catch(() => {});
      b.onpointerup = stop;
      b.onpointerleave = stop;
    });
    $('[data-reboot]', box).onclick = e => {
      if (confirm('รีสตาร์ทกล้องตอนนี้ไหม? ภาพจะหายประมาณ 1–2 นาที และการบันทึกจะขาดช่วงนั้น')) run(e.target, { action: 'reboot' }, 'สั่งรีสตาร์ทกล้องแล้ว');
    };
  };
  const load = async () => {
    try { render(await api(url)); } catch (e) { box.innerHTML = `<div class="note bad">${esc(e.message)}</div>`; }
  };
  load();
}

function deviceForm(dev, list, brands, prefill = null) {
  const base = siteBase();
  const zones = [...new Set(list.map(d => d.site))];
  const d = dev || { brand: 'auto', site: zones[0] || '', channels: 1, user: 'admin', enabled: true, ...(prefill || {}) };
  const where = state.sites.length > 1 && currentSite() ? ` · ${currentSite().name}` : '';
  const sheet = openSheet(`
    <form novalidate>
      ${sheetHeader((dev ? 'แก้ไขอุปกรณ์' : 'เพิ่มอุปกรณ์') + where)}
      <div style="display:grid;gap:14px">
        ${dev ? `<div class="card info-card" data-info>${infoBlock(dev)}</div>` : ''}
        <label class="field"><span>ชื่อ</span><input class="input" name="name" value="${esc(d.name)}" placeholder="เช่น หน้าประตู, NVR ชั้น 1" required></label>
        <label class="field"><span>โซน / จุดติดตั้ง</span><input class="input" name="site" value="${esc(d.site)}" list="zones" placeholder="เช่น ถนนหน้าเทศบาล">
          <datalist id="zones">${zones.map(s => `<option value="${esc(s)}">`).join('')}</datalist></label>
        <label class="field"><span>ยี่ห้อ</span><select class="input" name="brand">
          ${brands.map(b => `<option value="${b.id}" ${b.id === d.brand ? 'selected' : ''}>${esc(b.label)}</option>`).join('')}
        </select></label>
        <div class="row2" data-show="host">
          <label class="field"><span>IP หรือชื่อโฮสต์</span><input class="input" name="host" value="${esc(d.host)}" placeholder="192.168.1.64" inputmode="url" autocapitalize="none"></label>
          <label class="field"><span data-port-label>พอร์ต RTSP</span><input class="input" name="port" value="${esc(d.port)}" inputmode="numeric"></label>
        </div>
        <label class="field" data-show="multi"><span>จำนวนช่อง</span><input class="input" name="channels" value="${esc(d.channels || 1)}" inputmode="numeric">
          <small>กล้องตัวเดียว = 1 · เครื่องบันทึก NVR/DVR = จำนวนช่องที่ใช้</small></label>
        <label class="field" data-show="custom"><span>URL ภาพหลัก</span><input class="input" name="urlMain" value="${esc(d.urlMain)}" placeholder="rtsp://{user}:{pass}@192.168.1.10:554/stream1" autocapitalize="none">
          <small>ใช้ {user} และ {pass} แทนชื่อผู้ใช้และรหัสผ่านด้านล่าง</small></label>
        <label class="field" data-show="custom"><span>URL ภาพย่อย (ไม่บังคับ)</span><input class="input" name="urlSub" value="${esc(d.urlSub)}" autocapitalize="none"></label>
        <div class="row2">
          <label class="field"><span>ชื่อผู้ใช้กล้อง</span><input class="input" name="user" value="${esc(d.user)}" autocomplete="off" autocapitalize="none"></label>
          <label class="field"><span>รหัสผ่านกล้อง</span><input class="input" name="pass" type="password" autocomplete="new-password" value="${esc(!dev && d.pass || '')}" placeholder="${dev && dev.hasPassword ? 'เว้นว่าง = ใช้รหัสเดิม' : ''}"></label>
        </div>
        <label class="check"><input type="checkbox" name="enabled" ${d.enabled !== false ? 'checked' : ''}> เปิดใช้งาน</label>
        <div class="row2" style="align-items:end">
          <label class="check"><input type="checkbox" name="record" ${d.record !== false ? 'checked' : ''}> บันทึกวิดีโอ 24 ชม.</label>
          <label class="field"><span>คุณภาพที่บันทึก</span><select class="input" name="recordQuality">
            <option value="main" ${d.recordQuality !== 'sub' ? 'selected' : ''}>HD (ภาพหลัก)</option>
            <option value="sub" ${d.recordQuality === 'sub' ? 'selected' : ''}>SD (ประหยัดพื้นที่)</option>
          </select></label>
        </div>
        <label class="check"><input type="checkbox" name="detect" ${d.detect !== false ? 'checked' : ''}> ตรวจจับคน / รถ / สัตว์ (AI)</label>
        <div class="note hidden" data-note></div>
      </div>
      <div class="actions">
        ${dev ? '<button type="button" class="btn danger left" data-del>ลบ</button>' : ''}
        <button type="button" class="btn ghost" data-test>ทดสอบเชื่อมต่อ</button>
        <button type="submit" class="btn">บันทึก</button>
      </div>
    </form>`);
  const form = $('form', sheet);
  const showNote = noteSetter(sheet);

  let lastDefault = (brands.find(x => x.id === d.brand) || {}).port;
  const syncBrand = () => {
    const b = brands.find(x => x.id === form.brand.value);
    sheet.querySelectorAll('[data-show="host"]').forEach(el => el.classList.toggle('hidden', b.custom));
    sheet.querySelectorAll('[data-show="multi"]').forEach(el => el.classList.toggle('hidden', !b.multi));
    sheet.querySelectorAll('[data-show="custom"]').forEach(el => el.classList.toggle('hidden', !b.custom));
    $('[data-port-label]', sheet).textContent = b.portLabel;
    if (!form.port.value || form.port.value === String(lastDefault)) form.port.value = b.port || '';
    lastDefault = b.port;
  };
  form.brand.onchange = syncBrand;
  syncBrand();

  // Stream path found by the camera test; switches the device to "auto" with that path.
  let detected = null;
  const payload = () => {
    const v = formData(form);
    v.enabled = form.enabled.checked;
    v.record = form.record.checked;
    v.detect = form.detect.checked;
    if (dev) v.id = dev.id;
    if (detected && v.brand === 'auto') { v.pathMain = detected.pathMain; v.pathSub = detected.pathSub; }
    return v;
  };

  const runTest = async () => {
    detected = null;
    const r = await api(`${base}/api/devices/test`, { method: 'POST', body: payload() });
    if (r.fix) {
      detected = r.fix;
      form.brand.value = 'auto';
      syncBrand();
    }
    return r;
  };

  $('[data-test]', sheet).onclick = async () => {
    showNote('กำลังทดสอบ (ระบบจะลองรูปแบบของทุกยี่ห้อให้อัตโนมัติ)…');
    try { showNote(...testMessage(await runTest())); } catch (e) { showNote(e.message, 'bad'); }
  };

  if (prefill) setTimeout(() => form.pass.focus(), 50);
  if (dev) bindInfoBlock(sheet, dev, base);

  // Saving checks the camera first: a wrong password or channel is caught before it is stored.
  form.onsubmit = async e => {
    e.preventDefault();
    const btn = form.querySelector('[type="submit"]');
    btn.disabled = true;
    try {
      showNote('กำลังตรวจสอบกล้อง…');
      const r = await runTest();
      const [msg, cls] = testMessage(r);
      if (r.reachable && cls === 'bad') { showNote(msg, 'bad'); btn.disabled = false; return; }
      const moved = !dev || String(payload().host) !== String(dev.host) || Number(payload().port || 0) !== Number(dev.port || 0);
      if (!r.reachable && moved) { showNote(msg, 'bad'); btn.disabled = false; return; }
      if (dev) await api(`${base}/api/devices/${dev.id}`, { method: 'PUT', body: payload() });
      else await api(`${base}/api/devices`, { method: 'POST', body: payload() });
      delete scanCache[state.siteId];
      closeSheet();
      toast('บันทึกแล้ว');
      renderDevices();
    } catch (err) { showNote(err.message, 'bad'); btn.disabled = false; }
  };

  const del = $('[data-del]', sheet);
  if (del) del.onclick = async () => {
    if (!confirm(`ลบ "${dev.name}" ออกจากระบบ?`)) return;
    try {
      await api(`${base}/api/devices/${dev.id}`, { method: 'DELETE' });
      delete scanCache[state.siteId];
      closeSheet(); toast('ลบแล้ว'); renderDevices();
    } catch (err) { showNote(err.message, 'bad'); }
  };
}

/* ------------------------------------------------------------ sites (admin) */
async function renderSites() {
  setTitle('พื้นที่');
  const view = $('#view');
  let remote;
  let codes = [];
  try { remote = await api('/api/sites/admin'); codes = await api('/api/pair-codes'); } catch (e) { view.innerHTML = `<div class="empty-state">${esc(e.message)}</div>`; return; }
  await loadSites().catch(() => {});
  view.innerHTML = `
    <div class="section"><h3>เซิร์ฟเวอร์นี้</h3>
      <div class="list">
        <button class="item" data-local>
          <span class="dot on"></span>
          <span class="main"><div class="name">${esc(state.me.siteName)}</div><div class="meta">กล้องที่ต่อกับเซิร์ฟเวอร์นี้โดยตรง</div></span>
          <span class="chev">${ICON.chev}</span>
        </button>
      </div>
    </div>
    ${codes.length ? `<div class="section"><h3>รหัสเชื่อมต่อที่ยังไม่ได้ใช้</h3><div class="list">${codes.map(c => `
      <div class="item" style="cursor:default"><span class="main"><div class="name" style="font-family:monospace;letter-spacing:1px">${esc(c.code)}</div>
        <div class="meta">${esc(c.name)} · หมดอายุ ${new Date(c.expires).toLocaleDateString(i18n.locale)}</div></span>
        <button class="pill" data-code-del="${esc(c.code)}">ลบ</button></div>`).join('')}</div></div>` : ''}
    <div class="section"><h3>พื้นที่ของลูกค้า</h3>
      ${remote.length ? `<div class="list">${remote.map(s => `
        <button class="item" data-id="${s.id}">
          <span class="dot ${dotClass(s.online)}"></span>
          <span class="main"><div class="name">${esc(s.name)}</div><div class="meta">${s.tunnel ? 'เชื่อมออนไลน์' : esc(s.url)} · ${s.online === false ? 'ออฟไลน์' : s.online ? 'ออนไลน์' : 'กำลังตรวจสอบ'}</div></span>
          <span class="chev">${ICON.chev}</span>
        </button>`).join('')}</div>`
      : '<div class="card muted">ยังไม่มีพื้นที่ของลูกค้า กดปุ่ม + เพื่อสร้างรหัสเชื่อมต่อให้ลูกค้าไปกรอกบนเครื่องของเขา</div>'}
    </div>
    <button class="fab" aria-label="เพิ่มพื้นที่">${ICON.plus}</button>`;
  $('.fab', view).onclick = () => inviteSheet();
  view.querySelectorAll('[data-code-del]').forEach(b => b.onclick = async () => {
    try { await api('/api/pair-codes/' + b.dataset.codeDel, { method: 'DELETE' }); renderSites(); } catch (e) { toast(e.message); }
  });
  $('[data-local]', view).onclick = localSiteForm;
  view.querySelectorAll('[data-id]').forEach(b => b.onclick = () => siteForm(remote.find(s => s.id === b.dataset.id)));
}

/* Add a customer site: a one-time code the customer enters on their own server (no VPN, no router setup). */
function inviteSheet() {
  const sheet = openSheet(`
    <form novalidate>
      ${sheetHeader('เพิ่มพื้นที่')}
      <div style="display:grid;gap:14px">
        <label class="field"><span>ชื่อพื้นที่ / ชื่อลูกค้า</span><input class="input" name="name" placeholder="เช่น ร้านกาแฟสาขา 1" maxlength="60"></label>
        <div class="note" data-result style="display:none"></div>
        <div class="muted" style="font-size:13px">ระบบจะสร้างรหัสเชื่อมต่อ ให้ลูกค้ากรอกรหัสนี้ที่ ตั้งค่า > เชื่อมต่อบริการ บนเครื่อง Guru IT Vision ของเขา เสร็จแล้วพื้นที่จะโผล่ที่นี่เอง</div>
        <div class="note hidden" data-note></div>
      </div>
      <div class="actions">
        <button type="button" class="btn ghost" data-url>เชื่อมต่อด้วย URL (VPN)</button>
        <button type="submit" class="btn">สร้างรหัสเชื่อมต่อ</button>
      </div>
    </form>`);
  const form = $('form', sheet);
  const showNote = noteSetter(sheet);
  $('[data-url]', sheet).onclick = () => { closeSheet(); siteForm(null); };
  form.onsubmit = async e => {
    e.preventDefault();
    try {
      const c = await api('/api/pair-codes', { method: 'POST', body: { name: form.name.value } });
      const box = $('[data-result]', sheet);
      box.style.display = 'block';
      box.innerHTML = `<div class="muted">รหัสเชื่อมต่อของ ${esc(c.name)}</div><div style="font:600 28px monospace;letter-spacing:3px;margin:6px 0">${esc(c.code)}</div><div class="muted">ใช้ได้ 7 วัน ครั้งเดียว</div>`;
      form.querySelector('[type=submit]').style.display = 'none';
      form.name.disabled = true;
      toast('สร้างรหัสแล้ว');
    } catch (err) { showNote(err.message, 'bad'); }
  };
  sheet.addEventListener('click', e => { if (e.target.closest('[data-close]')) renderSites(); });
}

function siteForm(site) {
  const sheet = openSheet(`
    <form novalidate>
      ${sheetHeader(site ? site.name : 'เพิ่มพื้นที่')}
      <div style="display:grid;gap:14px">
        <label class="field"><span>ชื่อพื้นที่</span><input class="input" name="name" value="${esc(site && site.name)}" placeholder="เช่น เทศบาลตำบลบ้านใหม่"></label>
        ${site && site.tunnel ? '<div class="muted">พื้นที่นี้เชื่อมเข้ามาเองด้วยรหัสเชื่อมต่อ ไม่ต้องตั้งค่าเพิ่ม</div>' : `
        <label class="field"><span>ที่อยู่เซิร์ฟเวอร์ (URL)</span><input class="input" name="url" value="${esc(site && site.url)}" placeholder="http://10.77.0.2:18080" autocapitalize="none" inputmode="url">
          <small>ปกติเป็น IP ใน VPN ของเซิร์ฟเวอร์พื้นที่นั้น</small></label>
        <label class="field"><span>กุญแจเชื่อมต่อ</span><input class="input" name="token" type="password" autocomplete="off" placeholder="${site && site.hasToken ? 'เว้นว่าง = ใช้กุญแจเดิม' : 'giv_…'}">
          <small>ดูได้ที่เซิร์ฟเวอร์พื้นที่นั้น: แท็บ "พื้นที่" → กุญแจเชื่อมต่อ หรือคำสั่ง hub-token</small></label>`}
        <div class="note hidden" data-note></div>
      </div>
      <div class="actions">
        ${site ? '<button type="button" class="btn danger left" data-del>ลบ</button>' : ''}
        ${site && site.tunnel ? '' : '<button type="button" class="btn ghost" data-test>ทดสอบเชื่อมต่อ</button>'}
        <button type="submit" class="btn">บันทึก</button>
      </div>
    </form>`);
  const form = $('form', sheet);
  const showNote = noteSetter(sheet);
  const payload = () => ({ ...formData(form), id: site ? site.id : undefined });

  const testBtn = $('[data-test]', sheet);
  if (testBtn) testBtn.onclick = async () => {
    showNote('กำลังทดสอบ…');
    try {
      const r = await api('/api/sites/test', { method: 'POST', body: payload() });
      if (r.ok) showNote(`เชื่อมต่อได้ ✓ พบกล้อง ${r.cameras} ตัว`, 'ok');
      else showNote(r.error, 'bad');
    } catch (e) { showNote(e.message, 'bad'); }
  };
  form.onsubmit = async e => {
    e.preventDefault();
    try {
      if (site) await api('/api/sites/' + site.id, { method: 'PUT', body: payload() });
      else await api('/api/sites', { method: 'POST', body: payload() });
      closeSheet(); toast('บันทึกแล้ว'); renderSites();
    } catch (err) { showNote(err.message, 'bad'); }
  };
  const del = $('[data-del]', sheet);
  if (del) del.onclick = async () => {
    if (!confirm(`เลิกเชื่อมต่อ "${site.name}"? (ข้อมูลบนเซิร์ฟเวอร์พื้นที่นั้นไม่ถูกลบ)`)) return;
    try { await api('/api/sites/' + site.id, { method: 'DELETE' }); closeSheet(); toast('ลบแล้ว'); renderSites(); }
    catch (err) { showNote(err.message, 'bad'); }
  };
}

async function localSiteForm() {
  let token = null;
  try { token = (await api('/api/hub-token')).token; } catch { /* ignore */ }
  const sheet = openSheet(`
    <form novalidate>
      ${sheetHeader('เซิร์ฟเวอร์นี้')}
      <div style="display:grid;gap:14px">
        <label class="field"><span>ชื่อพื้นที่ของเซิร์ฟเวอร์นี้</span><input class="input" name="siteName" value="${esc(state.me.siteName)}" maxlength="60"></label>
        <div class="field"><span>กุญแจเชื่อมต่อ (ให้เซิร์ฟเวอร์กลางใช้ดูกล้องของเครื่องนี้)</span>
          <input class="input" data-token readonly value="${esc(token || '')}" placeholder="ยังไม่ได้สร้าง">
          <small>เก็บเป็นความลับ ใครมีกุญแจนี้และเข้าถึงเครื่องนี้ได้ จะจัดการกล้องของเครื่องนี้ได้ทั้งหมด</small></div>
        <div style="display:flex;gap:8px;flex-wrap:wrap">
          <button type="button" class="pill" data-copy ${token ? '' : 'disabled'}>คัดลอก</button>
          <button type="button" class="pill" data-new>${token ? 'สร้างกุญแจใหม่' : 'สร้างกุญแจ'}</button>
        </div>
        <div class="note hidden" data-note></div>
      </div>
      <div class="actions"><button type="submit" class="btn">บันทึกชื่อ</button></div>
    </form>`);
  const form = $('form', sheet);
  const showNote = noteSetter(sheet);
  $('[data-copy]', sheet).onclick = async () => {
    try { await navigator.clipboard.writeText($('[data-token]', sheet).value); toast('คัดลอกแล้ว'); }
    catch { $('[data-token]', sheet).select(); showNote('กด Ctrl+C เพื่อคัดลอก'); }
  };
  $('[data-new]', sheet).onclick = async () => {
    if (token && !confirm('สร้างกุญแจใหม่? เซิร์ฟเวอร์กลางที่ใช้กุญแจเดิมจะเชื่อมต่อไม่ได้จนกว่าจะใส่กุญแจใหม่')) return;
    try {
      token = (await api('/api/hub-token', { method: 'POST' })).token;
      $('[data-token]', sheet).value = token;
      $('[data-copy]', sheet).disabled = false;
      showNote('สร้างกุญแจแล้ว', 'ok');
    } catch (e) { showNote(e.message, 'bad'); }
  };
  form.onsubmit = async e => {
    e.preventDefault();
    try {
      const r = await api('/api/settings', { method: 'PUT', body: { siteName: form.siteName.value } });
      state.me.siteName = r.siteName;
      closeSheet(); toast('บันทึกแล้ว'); renderSites();
    } catch (err) { showNote(err.message, 'bad'); }
  };
}

/* ------------------------------------------------------------ users (admin) */
const ROLE = { admin: 'ผู้ดูแลระบบ (ทุกพื้นที่)', viewer: 'ดูภาพอย่างเดียว' };

function siteNames(ids) {
  if (!ids || !ids.length) return 'ยังไม่ได้รับสิทธิ์พื้นที่ใด';
  if (ids.includes('*')) return 'ทุกพื้นที่';
  return ids.map(id => (state.sites.find(s => s.id === id) || {}).name || '?').join(', ');
}

async function renderUsers() {
  setTitle('ผู้ใช้');
  const view = $('#view');
  let list;
  try { [list] = await Promise.all([api('/api/users'), loadSites()]); } catch (e) { view.innerHTML = `<div class="empty-state">${esc(e.message)}</div>`; return; }
  view.innerHTML = `<div class="list" style="margin-top:8px">${list.map(u => `
      <button class="item" data-u="${esc(u.username)}">
        <span class="main"><div class="name">${esc(u.username)}${u.username === state.me.username ? ' <span class="tag">คุณ</span>' : ''}</div>
        <div class="meta">${u.role === 'admin' ? ROLE.admin : 'ดูภาพ: ' + esc(siteNames(u.sites))}</div></span>
        <span class="chev">${ICON.chev}</span>
      </button>`).join('')}</div>
    <button class="fab" aria-label="เพิ่มผู้ใช้">${ICON.plus}</button>`;
  $('.fab', view).onclick = () => userForm(null);
  view.querySelectorAll('.item').forEach(b => b.onclick = () => userForm(list.find(u => u.username === b.dataset.u)));
}

function userForm(u) {
  const sites = (u && u.sites) || [];
  const all = sites.includes('*');
  const sheet = openSheet(`
    <form novalidate>
      ${sheetHeader(u ? u.username : 'เพิ่มผู้ใช้')}
      <div style="display:grid;gap:14px">
        ${u ? '' : '<label class="field"><span>ชื่อผู้ใช้</span><input class="input" name="username" autocapitalize="none" autocomplete="off" placeholder="a-z, 0-9"></label>'}
        <label class="field"><span>สิทธิ์</span><select class="input" name="role">
          ${Object.entries(ROLE).map(([k, v]) => `<option value="${k}" ${(u ? u.role : 'viewer') === k ? 'selected' : ''}>${v}</option>`).join('')}
        </select></label>
        <div class="field" data-sites><span>ดูภาพได้ที่พื้นที่</span>
          <label class="check"><input type="checkbox" value="*" ${all ? 'checked' : ''}> ทุกพื้นที่ (รวมพื้นที่ที่เพิ่มในอนาคต)</label>
          ${state.sites.map(s => `<label class="check"><input type="checkbox" value="${esc(s.id)}" ${all || sites.includes(s.id) ? 'checked' : ''}> ${esc(s.name)}</label>`).join('')}
        </div>
        <label class="field"><span>${u ? 'ตั้งรหัสผ่านใหม่ (เว้นว่าง = ไม่เปลี่ยน)' : 'รหัสผ่าน'}</span>
          <input class="input" name="password" type="password" autocomplete="new-password" placeholder="อย่างน้อย 8 ตัว"></label>
        <div class="note hidden" data-note></div>
      </div>
      <div class="actions">
        ${u && u.username !== state.me.username ? '<button type="button" class="btn danger left" data-del>ลบ</button>' : ''}
        <button type="submit" class="btn">บันทึก</button>
      </div>
    </form>`);
  const form = $('form', sheet);
  const showErr = m => noteSetter(sheet)(m, 'bad');
  const box = $('[data-sites]', sheet);
  const allBox = box.querySelector('input[value="*"]');
  const syncRole = () => box.classList.toggle('hidden', form.role.value === 'admin');
  const syncAll = () => box.querySelectorAll('input:not([value="*"])').forEach(i => { i.disabled = allBox.checked; if (allBox.checked) i.checked = true; });
  form.role.onchange = syncRole;
  allBox.onchange = syncAll;
  syncRole();
  syncAll();

  form.onsubmit = async e => {
    e.preventDefault();
    const v = formData(form);
    const picked = allBox.checked ? ['*'] : [...box.querySelectorAll('input:checked')].map(i => i.value);
    if (v.role === 'viewer' && !picked.length) return showErr('เลือกพื้นที่ที่ให้ดูได้อย่างน้อย 1 แห่ง');
    try {
      if (u) await api('/api/users/' + encodeURIComponent(u.username), { method: 'PUT', body: { role: v.role, sites: picked, password: v.password || undefined } });
      else await api('/api/users', { method: 'POST', body: { ...v, sites: picked } });
      closeSheet(); toast('บันทึกแล้ว'); renderUsers();
    } catch (err) { showErr(err.message); }
  };
  const del = $('[data-del]', sheet);
  if (del) del.onclick = async () => {
    if (!confirm(`ลบผู้ใช้ "${u.username}"?`)) return;
    try { await api('/api/users/' + encodeURIComponent(u.username), { method: 'DELETE' }); closeSheet(); toast('ลบแล้ว'); renderUsers(); }
    catch (err) { showErr(err.message); }
  };
}

/* ------------------------------------------------------------ audit (admin) */
const AUDIT_LABEL = {
  'login': 'เข้าสู่ระบบ', 'login-failed': 'เข้าสู่ระบบไม่สำเร็จ', 'view': 'ดูกล้อง', 'talk': 'พูดผ่านกล้อง',
  'device-add': 'เพิ่มอุปกรณ์', 'device-edit': 'แก้ไขอุปกรณ์', 'device-delete': 'ลบอุปกรณ์',
  'site-add': 'เพิ่มพื้นที่', 'site-edit': 'แก้ไขพื้นที่', 'site-delete': 'ลบพื้นที่',
  'user-add': 'เพิ่มผู้ใช้', 'user-edit': 'แก้ไขผู้ใช้', 'user-delete': 'ลบผู้ใช้',
  'password-change': 'เปลี่ยนรหัสผ่าน', 'settings': 'แก้ไขการตั้งค่า', 'hub-token-new': 'สร้างกุญแจเชื่อมต่อใหม่',
  'remote-admin': 'จัดการอุปกรณ์ในพื้นที่อื่น', 'playback': 'ดูย้อนหลัง', 'export': 'ดาวน์โหลดคลิป',
};

async function renderAudit() {
  setTitle('ประวัติการใช้งาน', `<a class="pill" href="#/me">กลับ</a>`);
  const view = $('#view');
  let rows;
  try { rows = await api('/api/audit?limit=500'); } catch (e) { view.innerHTML = `<div class="empty-state">${esc(e.message)}</div>`; return; }
  if (!rows.length) { view.innerHTML = '<div class="empty-state">ยังไม่มีประวัติ</div>'; return; }
  view.innerHTML = `<div class="list" style="margin-top:8px">${rows.map(r => {
    const what = r.camera || r.device || r.target || r.action || (r.type === 'view' ? r.stream : '') || '';
    const where = r.siteName ? ` · ${r.siteName}` : '';
    return `<div class="item" style="cursor:default">
      <span class="dot ${r.type === 'login-failed' ? 'off' : r.type === 'view' ? '' : 'on'}"></span>
      <span class="main">
        <div class="name">${esc(r.user || '-')} · ${esc(AUDIT_LABEL[r.type] || r.type)}${what ? ' · ' + esc(what) : ''}</div>
        <div class="meta">${esc(fmtTime(r.t))}${esc(where)}${r.ip ? ' · ' + esc(r.ip) : ''}</div>
      </span></div>`;
  }).join('')}</div>`;
}

/* ------------------------------------------------------------ me / settings */
async function renderMe() {
  setTitle('ตั้งค่า');
  const view = $('#view');
  const theme = localStorage.giv_theme || 'dark';
  const isAdmin = state.me.role === 'admin';
  view.innerHTML = `
    <div class="section">
      <div class="item" style="cursor:default">
        <span class="main"><div class="name">${esc(state.me.username)}</div><div class="meta">${isAdmin ? ROLE.admin : ROLE.viewer}</div></span>
        <button class="pill" data-logout>ออกจากระบบ</button>
      </div>
    </div>
    <div class="section"><h3>ภาษา</h3>
      <div class="seg">${[['th', 'ไทย'], ['en', 'English']].map(([k, v]) => `<button data-lang="${k}" class="${i18n.lang === k ? 'on' : ''}">${v}</button>`).join('')}</div>
    </div>
    <div class="section"><h3>การแสดงผล</h3>
      <div class="seg">${[['auto', 'อัตโนมัติ'], ['light', 'กลางวัน'], ['dark', 'กลางคืน']].map(([k, v]) =>
        `<button data-theme="${k}" class="${theme === k ? 'on' : ''}">${v}</button>`).join('')}</div>
    </div>
    ${isAdmin ? `<div class="section"><h3>ความปลอดภัย</h3>
      <div class="list"><a class="item" href="#/storage" style="color:inherit;text-decoration:none">
        <span class="main"><div class="name">ฮาร์ดดิสก์และการบันทึก</div><div class="meta">ความจุ, เก็บได้กี่วัน, สถานะการบันทึกของแต่ละกล้อง</div></span>
        <span class="chev">${ICON.chev}</span></a>
      <a class="item" href="#/audit" style="color:inherit;text-decoration:none">
        <span class="main"><div class="name">ประวัติการใช้งาน</div><div class="meta">ใครเข้าระบบ ดูกล้องไหน ดูย้อนหลัง/ดาวน์โหลดอะไร และแก้ไขอะไร เมื่อไหร่</div></span>
        <span class="chev">${ICON.chev}</span></a></div></div>` : ''}
    <div class="section"><h3>เปลี่ยนรหัสผ่าน</h3>
      <form class="card" data-pw>
        <label class="field"><span>รหัสผ่านเดิม</span><input class="input" type="password" name="current" autocomplete="current-password"></label>
        <label class="field"><span>รหัสผ่านใหม่</span><input class="input" type="password" name="password" autocomplete="new-password" placeholder="อย่างน้อย 8 ตัว"></label>
        <div><button class="btn" type="submit">เปลี่ยนรหัสผ่าน</button></div>
      </form>
    </div>
    ${isAdmin ? `
    <div class="section"><h3>ระบบ</h3>
      <form class="card" data-settings>
        <label class="field"><span>ชื่อระบบ (แสดงบนหน้าเว็บและแอป)</span><input class="input" name="appName" value="${esc(state.me.appName)}" maxlength="40"></label>
        <label class="field"><span>ที่อยู่เซิร์ฟเวอร์อัปเดต</span><input class="input" name="updateUrl" value="${esc(state.me.updateUrl || '')}" placeholder="http://192.168.1.10:18080/updates" maxlength="200"></label>
        <div><button class="btn" type="submit">บันทึก</button></div>
        <div class="muted" data-health>ระบบสตรีม: กำลังตรวจสอบ…</div>
      </form>
    </div>
    <div class="section"><h3>แจ้งเตือนเหตุการณ์ AI</h3>
      <form class="card" data-notify>
        <div class="muted">เมื่อ AI พบสิ่งใหม่ ระบบส่งข้อความไปที่ Telegram (พร้อมภาพ) หรือ LINE (ข้อความอย่างเดียว) ตั้งอย่างน้อยหนึ่งช่องทาง</div>
        <label class="field"><span>Telegram bot token</span><input class="input" name="telegramToken" type="password" autocomplete="off"></label>
        <label class="field"><span>Telegram chat ID</span><input class="input" name="telegramChat" inputmode="numeric"></label>
        <label class="field"><span>LINE channel access token</span><input class="input" name="lineToken" type="password" autocomplete="off"></label>
        <label class="field"><span>LINE user หรือ group ID</span><input class="input" name="lineTo"></label>
        <label class="field"><span>แจ้งเมื่อพบ (person, car, dog … คั่นด้วยจุลภาค)</span><input class="input" name="labels"></label>
        <label class="field"><span>ช่วงห่างต่อกล้อง (วินาที)</span><input class="input" name="cooldown" inputmode="numeric"></label>
        <div class="actions"><button class="btn" type="submit">บันทึก</button><button class="btn ghost" type="button" data-notify-test>ส่งข้อความทดสอบ</button></div>
        <div class="muted" data-notify-msg></div>
      </form>
    </div>
    <div class="section"><h3>เชื่อมต่อบริการ</h3><div class="card" data-hub>กำลังตรวจสอบ…</div></div>
    <div class="section"><h3>อัปเดตซอฟต์แวร์</h3><div class="card" data-update>กำลังตรวจสอบ…</div></div>` : ''}
    <div class="section muted" style="text-align:center;font-size:13px">${esc(state.me.appName)} · v${esc(state.me.version)}</div>`;

  $('[data-logout]', view).onclick = async () => {
    await api('/api/logout', { method: 'POST' }).catch(() => {});
    state.me = null;
    location.hash = '';
    renderLogin();
  };
  bindLang(view);
  view.querySelectorAll('[data-theme]').forEach(b => b.onclick = () => {
    localStorage.giv_theme = b.dataset.theme; applyTheme(); renderMe();
  });
  $('[data-pw]', view).onsubmit = async e => {
    e.preventDefault();
    try { await api('/api/me/password', { method: 'POST', body: formData(e.target) }); e.target.reset(); toast('เปลี่ยนรหัสผ่านแล้ว'); }
    catch (err) { toast(err.message); }
  };
  const sf = $('[data-settings]', view);
  if (sf) {
    sf.onsubmit = async e => {
      e.preventDefault();
      try {
        const r = await api('/api/settings', { method: 'PUT', body: { appName: sf.appName.value, updateUrl: sf.updateUrl.value } });
        state.me.appName = r.appName; state.me.updateUrl = r.updateUrl; document.title = r.appName; toast('บันทึกแล้ว');
        drawUpdate($('[data-update]', view), null);
      } catch (err) { toast(err.message); }
    };
    drawUpdate($('[data-update]', view), null);
    drawNotify($('[data-notify]', view));
    drawHub($('[data-hub]', view));
    api('/api/health').then(h => {
      $('[data-health]', view).innerHTML = h.streamEngine
        ? '<span class="dot on"></span> ระบบสตรีม (go2rtc) ทำงานปกติ'
        : '<span class="dot off"></span> ระบบสตรีม (go2rtc) ไม่ตอบสนอง';
    }).catch(() => {});
  }
}

/* ---- overview of every site (admin) ---- */
async function renderOverview() {
  setTitle('ภาพรวม');
  const view = $('#view');
  view.innerHTML = '<div class="empty-state">กำลังโหลด…</div>';
  let rows;
  try { rows = await api('/api/overview'); } catch (e) { view.innerHTML = `<div class="empty-state">${esc(e.message)}</div>`; return; }
  const gb = b => (b / 1073741824).toFixed(0);
  const bad = rows.filter(r => !r.online || r.camerasProblem || (r.cameras && r.camerasOnline < r.cameras)).length;
  view.innerHTML = `
    <div class="section"><div class="muted"><span>${rows.length} พื้นที่</span> · <span>${rows.filter(r => r.online).length} ออนไลน์</span> · ${bad ? `<b style="color:var(--bad,#d13438)">${bad} <span>ต้องดูแล</span></b>` : '<span>ปกติทั้งหมด</span>'}</div></div>
    <div class="list">${rows.map(r => {
      const pct = r.disk ? Math.round(100 - (r.disk.free / r.disk.total) * 100) : null;
      const camTxt = r.online ? `<span>กล้อง ${r.camerasOnline}/${r.cameras} ออนไลน์</span>` : (r.lastSeen ? `<span>เห็นล่าสุด</span> ${new Date(r.lastSeen).toLocaleString(i18n.locale)}` : '<span>ออฟไลน์</span>');
      const warn = r.online && (r.camerasOnline < r.cameras || (pct !== null && pct > 90));
      return `<button class="item" data-site="${esc(r.id)}">
        <span class="dot ${r.online ? (warn ? 'off' : 'on') : 'off'}"></span>
        <span class="main"><div class="name">${esc(r.name)}</div>
          <div class="meta">${camTxt}${pct !== null ? ` · <span>ดิสก์ใช้ ${pct}%</span> <span>(ว่าง ${gb(r.disk.free)} GB)</span>` : ''}${r.version ? ` · v${esc(r.version)}` : ''}${r.tunnel ? ' · <span>เชื่อมออนไลน์</span>' : ''}</div></span>
        <span class="chev">${ICON.chev}</span></button>`;
    }).join('')}</div>`;
  view.querySelectorAll('[data-site]').forEach(b => b.onclick = () => { location.hash = '#/live/' + encodeURIComponent(b.dataset.site); });
}

/* ---- connect this server to the provider's central server (Settings) ---- */
async function drawHub(box) {
  if (!box || !box.isConnected) return;
  let st;
  try { st = await api('/api/connect'); } catch (err) { box.textContent = err.message; return; }
  if (st.hub) {
    box.innerHTML = `<div style="display:flex;flex-wrap:wrap;gap:8px;align-items:center;justify-content:space-between">
      <div><div><b>${esc(st.name || 'เชื่อมต่อแล้ว')}</b></div><div class="muted">${esc(st.hub)}</div>
        <div class="${st.connected ? 'muted' : ''}" ${st.connected ? '' : 'style="color:var(--bad,#d13438)"'}>${st.connected ? '<span class="dot on"></span> เชื่อมต่ออยู่ ผู้ให้บริการดูแลและคุณดูกล้องออนไลน์ได้' : esc(st.error || 'กำลังเชื่อมต่อ…')}</div></div>
      <button class="pill" data-hub-off>ยกเลิกการเชื่อมต่อ</button></div>`;
    $('[data-hub-off]', box).onclick = async () => {
      if (!confirm('ยกเลิกการเชื่อมต่อกับเซิร์ฟเวอร์กลาง? จะดูกล้องออนไลน์ผ่านบริการไม่ได้จนกว่าจะเชื่อมใหม่')) return;
      try { await api('/api/connect', { method: 'DELETE' }); drawHub(box); } catch (err) { toast(err.message); }
    };
    if (!st.connected) setTimeout(() => drawHub(box), 4000);
    return;
  }
  box.innerHTML = `<form novalidate style="display:grid;gap:12px">
    <div class="muted" style="font-size:13px">ให้ผู้ให้บริการดูแลระบบและดูกล้องนี้ออนไลน์ได้ โดยไม่ต้องตั้งค่า router หรือ VPN กรอกที่อยู่และรหัสที่ผู้ให้บริการให้มา</div>
    <label class="field"><span>ที่อยู่เซิร์ฟเวอร์กลาง</span><input class="input" name="hub" placeholder="https://cctv.example.com" autocapitalize="none" inputmode="url"></label>
    <label class="field"><span>รหัสเชื่อมต่อ</span><input class="input" name="code" placeholder="XXXX-XXXX" autocapitalize="characters" autocomplete="off"></label>
    <div class="note hidden" data-note></div>
    <div><button class="btn" type="submit">เชื่อมต่อ</button></div></form>`;
  const form = $('form', box);
  form.onsubmit = async e => {
    e.preventDefault();
    const note = $('[data-note]', box);
    note.classList.remove('hidden'); note.textContent = 'กำลังเชื่อมต่อ…';
    try { await api('/api/connect', { method: 'POST', body: formData(form) }); drawHub(box); toast('เชื่อมต่อแล้ว'); }
    catch (err) { note.textContent = err.message; note.classList.add('bad'); }
  };
}

/* ---- software update (Settings) ---- */
async function drawUpdate(box, st) {
  if (!box || !box.isConnected) return;
  try { st = st || await api('/api/update'); } catch (err) { box.textContent = err.message; return; }
  state.me.updateUrl = st.source;
  const busy = ['checking', 'downloading', 'installing'].includes(st.state);
  const line = {
    idle: 'ยังไม่ได้ตรวจสอบ',
    checking: 'กำลังตรวจสอบ…',
    current: 'เป็นเวอร์ชันล่าสุดแล้ว',
    available: `มีเวอร์ชันใหม่ ${st.latest ? st.latest.version : ''}`,
    downloading: 'กำลังดาวน์โหลดและตรวจสอบไฟล์…',
    installing: 'กำลังติดตั้ง ระบบจะรีสตาร์ตเองสักครู่…',
    error: st.error,
  }[st.state] || '';
  box.innerHTML = `<div style="display:flex;flex-wrap:wrap;gap:8px;align-items:center;justify-content:space-between">
      <div><div><b>เวอร์ชันที่ใช้อยู่ ${esc(st.current)}</b></div>
      <div class="${st.state === 'error' ? '' : 'muted'}" ${st.state === 'error' ? 'style="color:var(--bad,#d13438)"' : ''}>${esc(line)}</div></div>
      <div style="display:flex;gap:8px">
        <button class="pill" data-check ${busy ? 'disabled' : ''}>ตรวจสอบอัปเดต</button>
        ${st.state === 'available' && st.canApply ? '<button class="btn" data-apply>อัปเดตตอนนี้</button>' : ''}
      </div></div>
    ${st.state === 'available' && st.latest && st.latest.notes ? `<div class="muted" style="margin-top:8px;white-space:pre-wrap">${esc(st.latest.notes)}</div>` : ''}
    ${st.state === 'available' && !st.canApply ? '<div class="muted" style="margin-top:8px">เครื่องนี้ไม่ได้ติดตั้งด้วยตัวติดตั้ง จึงอัปเดตเองไม่ได้ — ติดตั้งเวอร์ชันใหม่ทับด้วยตัวติดตั้งแทน</div>' : ''}
    ${st.checkedAt ? `<div class="muted" style="margin-top:6px;font-size:12px">ตรวจล่าสุด ${new Date(st.checkedAt).toLocaleString()}</div>` : ''}`;
  $('[data-check]', box).onclick = async () => {
    box.querySelector('[data-check]').disabled = true;
    try { drawUpdate(box, await api('/api/update/check', { method: 'POST' })); } catch (err) { toast(err.message); }
  };
  const ap = $('[data-apply]', box);
  if (ap) ap.onclick = async () => {
    ap.disabled = true;
    try { drawUpdate(box, await api('/api/update/apply', { method: 'POST' })); watchUpdate(box, st.current); } catch (err) { toast(err.message); ap.disabled = false; }
  };
  if (st.state === 'installing' && !box.dataset.watch) watchUpdate(box, st.current);
}

// After "update now" the server restarts: wait until it answers with a different version, then reload.
function watchUpdate(box, from) {
  box.dataset.watch = '1';
  const started = Date.now();
  const tick = async () => {
    if (!box.isConnected) return;
    if (Date.now() - started > 180000) { delete box.dataset.watch; drawUpdate(box, null); return; }
    try {
      const r = await fetch('/api/public', { cache: 'no-store' });
      if (r.ok && (await r.json()).version !== from) { location.reload(); return; }
      const st = await api('/api/update');
      if (st.state === 'error') { delete box.dataset.watch; drawUpdate(box, st); return; }
    } catch { /* server restarting */ }
    setTimeout(tick, 3000);
  };
  setTimeout(tick, 4000);
}

/* ------------------------------------------------------------ start */
boot().then(() => { if (!state.me) renderLogin(); });
