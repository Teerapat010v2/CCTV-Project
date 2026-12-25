'use strict';
/* GuruView — single-page app, plain JS, no build step. */

const $ = (s, el = document) => el.querySelector(s);
const esc = s => String(s ?? '').replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));

const ICON = {
  overview: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round"><rect x="3" y="3" width="7" height="9" rx="1"/><rect x="14" y="3" width="7" height="5" rx="1"/><rect x="14" y="12" width="7" height="9" rx="1"/><rect x="3" y="16" width="7" height="5" rx="1"/></svg>',
  live: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="3" y="3" width="7.5" height="7.5" rx="1.5"/><rect x="13.5" y="3" width="7.5" height="7.5" rx="1.5"/><rect x="3" y="13.5" width="7.5" height="7.5" rx="1.5"/><rect x="13.5" y="13.5" width="7.5" height="7.5" rx="1.5"/></svg>',
  devices: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round"><path d="M3 7h12v10H3z"/><path d="M15 10.5 21 7v10l-6-3.5"/></svg>',
  sites: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round"><path d="M12 21s-7-6.2-7-11.5a7 7 0 0 1 14 0C19 14.8 12 21 12 21z"/><circle cx="12" cy="9.5" r="2.5"/></svg>',
  users: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><circle cx="9" cy="8" r="3.5"/><path d="M2.5 20c.8-3.6 3.4-5.5 6.5-5.5s5.7 1.9 6.5 5.5"/><path d="M16 4.8a3.5 3.5 0 0 1 0 6.4M18.5 14.8c1.6.8 2.6 2.6 3 5.2"/></svg>',
  me: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="3.2"/><path d="M10.3 3h3.4l.5 2.6 1.9 1.1 2.5-.9 1.7 3-2 1.7v2.9l2 1.7-1.7 3-2.5-.9-1.9 1.1-.5 2.7h-3.4l-.5-2.7-1.9-1.1-2.5.9-1.7-3 2-1.7v-2.9l-2-1.7 1.7-3 2.5.9 1.9-1.1z"/></svg>',
  play: '<svg viewBox="0 0 24 24" fill="currentColor"><path d="M7 4.5v15l12.5-7.5z"/></svg>',
  pause: '<svg viewBox="0 0 24 24" fill="currentColor"><path d="M6.5 5h4v14h-4zM13.5 5h4v14h-4z"/></svg>',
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
  const want = (localStorage.giv_awake === '1' || document.body.classList.contains('wall')) && !document.hidden && /^#\/(live|view)/.test(location.hash || '#/live');
  try {
    if (want && !wake && navigator.wakeLock) { wake = await navigator.wakeLock.request('screen'); wake.onrelease = () => { wake = null; }; }
    else if (!want && wake) { await wake.release(); wake = null; }
  } catch { /* denied (battery saver, or not https) */ }
}
// On a phone or tablet, full screen is landscape: the browser turns the screen (Android), or CSS turns the
// page while the device is held upright (iPhone: no page full screen there, and rotation may be locked).
const isTouch = () => matchMedia('(pointer: coarse)').matches;
const isTurned = () => document.body.classList.contains('turned') && matchMedia('(orientation: portrait)').matches;
let autoWall = false;
function setWall(on) {
  const c = document.body.classList, touch = on && isTouch();
  autoWall = false;
  c.toggle('wall', on);
  c.toggle('wall-touch', touch);
  c.remove('turned');
  showBars();
  if (touch) {
    const handheld = Math.min(screen.width, screen.height) <= 1024; // an upright touch monitor on a wall is not turned
    const turn = () => { if (handheld && c.contains('wall-touch')) c.add('turned'); };
    if (document.fullscreenElement && screen.orientation && screen.orientation.lock) screen.orientation.lock('landscape').catch(turn);
    else turn();
  }
  syncWake();
}
function toggleWall() {
  const page = document.documentElement;
  if (document.fullscreenElement) document.exitFullscreen();
  else if (page.requestFullscreen) page.requestFullscreen().catch(() => {});
  else setWall(!document.body.classList.contains('wall'));
}
document.addEventListener('fullscreenchange', () => setWall(!!document.fullscreenElement));
// Turning a phone on its side while watching one camera hides the bars without pressing anything, like a video app.
function followPhone() {
  if (document.fullscreenElement) return;
  const o = screen.orientation; // not a media query: the on-screen keyboard makes an upright page "landscape" too
  const want = isTouch() && Math.min(screen.width, screen.height) < 500 && !!o && o.type.startsWith('landscape') && /^#\/view/.test(location.hash);
  if (want && !document.body.classList.contains('wall')) { setWall(true); autoWall = true; }
  else if (!want && autoWall) setWall(false);
}
if (screen.orientation && screen.orientation.addEventListener) screen.orientation.addEventListener('change', followPhone);
window.addEventListener('load', followPhone);

// Full screen works like a video player: the bars lie over the picture, go away after 3 seconds without
// movement, and come back when the mouse moves, a key is pressed or the screen is tapped.
let bareTimer, byTouch = false, mouseAt = '';
function showBars() {
  const c = document.body.classList;
  c.remove('bare');
  clearTimeout(bareTimer);
  if (!c.contains('wall')) return;
  bareTimer = setTimeout(() => {
    if (!byTouch && $('.single header:hover, .singlebar:hover, .livebar:hover')) showBars(); // the mouse rests on a button
    else c.add('bare');
  }, 3000);
}
document.addEventListener('pointermove', e => {
  const at = e.screenX + ',' + e.screenY;
  if (e.pointerType !== 'mouse' || at === mouseAt) return; // browsers also report a still mouse when the page changes under it
  mouseAt = at;
  byTouch = false;
  if (document.body.classList.contains('wall')) showBars();
}, { passive: true });
document.addEventListener('pointerdown', e => { byTouch = e.pointerType !== 'mouse'; }, { capture: true, passive: true });
document.addEventListener('keydown', () => { if (document.body.classList.contains('wall')) showBars(); }, true);
document.addEventListener('click', e => {
  const c = document.body.classList;
  if (!c.contains('wall') || isLocked()) return;
  if (!byTouch) return showBars();
  const picture = e.target.closest('.stage, .view') && !e.target.closest('.zone-edit, .livebar, .site-chips');
  // the pages where the bars hide; on others (playback) the first tap must already work
  const covered = /^#\/(live|view)/.test(location.hash || '#/live');
  if (picture && covered && c.contains('bare')) { e.preventDefault(); e.stopPropagation(); showBars(); } // this tap only brings the bars back
  else if (picture && e.target.closest('.stage')) { clearTimeout(bareTimer); c.add('bare'); }
  else showBars();
}, true);
document.addEventListener('visibilitychange', syncWake);
window.addEventListener('hashchange', () => {
  // other pages need the menu, and are read upright
  if (document.body.classList.contains('wall-touch') && !/^#\/(live|view)/.test(location.hash || '#/live')) {
    if (document.fullscreenElement) document.exitFullscreen(); else setWall(false);
  }
  followPhone();
  syncWake();
});
document.addEventListener('keydown', e => {
  if (!$('.single') || isLocked() || e.ctrlKey || e.metaKey || e.altKey || /^(INPUT|TEXTAREA|SELECT)$/.test(e.target.tagName)) return;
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
  // the key ran out while the page was open: swap the screens for the renewal form
  if (res.status === 402 && state.me && !/^\/s\/(?!local\/)/.test(path)) location.reload(); // another site's 402 is not ours
  if (!res.ok) throw new Error((data && data.error) || `เกิดข้อผิดพลาด (${res.status})`);
  return data;
}

// Base path for calls about the selected site's cameras (this server or a remote one).
const siteBase = (id = state.siteId) => `/s/${encodeURIComponent(id)}`;
const currentSite = () => state.sites.find(s => s.id === state.siteId);
// The provider's staff (admins at the central server) see a customer's site as status only; its own people sign in as viewers.
const statusOnlySite = () => state.siteId !== 'local' && state.me.role === 'admin';

function formData(form) {
  return Object.fromEntries(new FormData(form).entries());
}

function clearTimers() {
  timers.forEach(clearInterval);
  timers = [];
}

const dotClass = (v, problem) => (problem ? 'off' : v === true ? 'on' : v === false ? 'off' : '');
const dotText = (v, problem) => (problem && problem !== 'offline' ? 'มีปัญหา' : v === true ? 'ออนไลน์' : v === false ? 'ออฟไลน์' : 'ไม่ทราบสถานะ');
const statusDot = (v, problem) => `<span class="dot ${dotClass(v, problem)}" role="img" aria-label="${dotText(v, problem)}"></span>`;

function fmtTime(iso) {
  const d = new Date(iso);
  const year = d.getFullYear() === new Date().getFullYear() ? {} : { year: 'numeric' }; // recordings and logs outlive New Year
  return d.toLocaleString(i18n.locale, { day: 'numeric', month: 'short', ...year, hour: '2-digit', minute: '2-digit', second: '2-digit' });
}
// '2027-12-23' -> 23 ธ.ค. 2027
const fmtDate = ymd => new Date(`${ymd}T00:00:00`).toLocaleDateString(i18n.locale, { day: 'numeric', month: 'short', year: 'numeric' });
