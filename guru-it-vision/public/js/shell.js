'use strict';
/* ------------------------------------------------------------ shell + router */
function tabs() {
  const t = [{ id: 'live', icon: ICON.live, label: 'ดูสด' }, { id: 'playback', icon: ICON.playback, label: 'ย้อนหลัง' }, { id: 'events', icon: ICON.events, label: 'เหตุการณ์' }];
  if (state.me.role === 'admin') {
    if (state.sites.length > 1) t.push({ id: 'overview', icon: ICON.overview, label: 'ภาพรวม' }); // only useful with several servers
    t.push({ id: 'devices', icon: ICON.devices, label: 'กล้อง' });
  }
  t.push({ id: 'me', icon: ICON.me, label: 'ตั้งค่า' });
  return t;
}

// Which menu button a page belongs to; pages without a button of their own are opened from Settings.
function tabOf(page) {
  if (page === 'view') return 'live';
  if (state.me.role === 'admin' && ['audit', 'storage', 'users', 'sites'].includes(page)) return 'me';
  return tabs().some(t => t.id === page) ? page : 'live';
}
function drawNav() {
  const nav = $('.nav');
  if (!nav) return;
  const tab = tabOf((location.hash || '#/live').split('/')[1] || 'live');
  nav.innerHTML = tabs().map(t => `<a href="#/${t.id}" data-tab="${t.id}" title="${t.label}" aria-label="${t.label}" ${t.id === tab ? 'class="on" aria-current="page"' : ''}>${t.icon}<span>${t.label}</span></a>`).join('');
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
      <a class="skip-link" href="#view">ข้ามไปเนื้อหา</a>
      <header class="appbar">
        <button class="icon-btn menu-btn" data-act="pane" aria-label="เมนูพื้นที่และกล้อง">${ICON.menu}</button>
        <img class="logo" src="/icon.png" alt="">
        <span class="brand">${esc(state.me.appName)}</span>
        <div class="spacer"></div>
        <button class="icon-btn lock-btn" data-act="lock" title="ล็อกหน้าจอ" aria-label="ล็อกหน้าจอ">${ICON.lock}<span class="lock-text">ปลดล็อก</span></button>
        <button class="icon-btn" data-act="theme" title="โหมดสี: ${THEME_NAME[theme]} (กดเพื่อเปลี่ยน)" aria-label="เปลี่ยนโหมดสี">${ICON.theme}</button>
        <a class="userchip" href="#/me" title="บัญชีของฉัน"><span class="avatar">${esc((state.me.username || '?').slice(0, 1).toUpperCase())}</span><span class="uname">${esc(state.me.username)}</span></a>
      </header>
      <nav class="nav" aria-label="เมนูหลัก"></nav>
      <aside class="pane" id="pane" aria-label="พื้นที่และกล้อง">
        <div class="pane-head"><b>พื้นที่และกล้อง</b></div>
        <div class="pane-search"><input class="input" id="tree-q" type="search" placeholder="ค้นหากล้อง…" autocomplete="off"></div>
        <div class="tree" id="tree"></div>
      </aside>
      <section class="main">
        ${licenseWarning()}
        <div class="cmdbar"><button type="button" class="icon-btn" id="nav-back" title="กลับ" aria-label="กลับ">${ICON.back}</button><h1 id="title"></h1><div id="top-actions"></div></div>
        <main class="view" id="view" tabindex="-1"></main>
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
  $('.skip-link').onclick = e => { e.preventDefault(); $('#view').focus(); };
  $('#pane').addEventListener('click', e => { if (e.target.closest('a')) closePane(); });
  $('[data-act="theme"]').onclick = e => {
    const next = THEME_NEXT[localStorage.giv_theme || 'dark'];
    localStorage.giv_theme = next; applyTheme();
    e.currentTarget.title = `โหมดสี: ${THEME_NAME[next]} (กดเพื่อเปลี่ยน)`;
    toast(`โหมดสี: ${THEME_NAME[next]}`);
  };
  $('#nav-back').onclick = goBack;
  $('#tree-q').oninput = drawTree;
  $('[data-act="lock"]').onclick = () => (isLocked() ? unlockSheet() : lockNow());
  syncLock();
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
      ${statusDot(c.online, c.problem)}<span class="n">${esc(c.name)}</span></a>`;
  const body = zones.map(z => `<button type="button" class="tree-zone" data-fold="z:${esc(z)}" aria-expanded="${!fold['z:' + z]}"><span class="caret">${fold['z:' + z] ? ICON.chev : ICON.down}</span>${esc(z)}</button>${fold['z:' + z] ? '' : cams.filter(c => (c.site || 'ทั่วไป') === z).map(camHtml).join('')}`).join('')
    || `<div class="tree-empty">${q ? 'ไม่พบกล้องที่ค้นหา' : 'ยังไม่มีกล้องในพื้นที่นี้'}</div>`;
  const sites = state.sites.length ? state.sites : [{ id: state.siteId, name: 'พื้นที่นี้', online: true }];
  box.innerHTML = sites.map(s => {
    const here = s.id === state.siteId;
    return `<a class="tree-site ${here ? 'on' : ''}" href="#/live/${encodeURIComponent(s.id)}" title="${esc(s.name)}">
        <span class="caret" ${here ? `data-fold="s:${esc(s.id)}"` : ''}>${here && !fold['s:' + s.id] ? ICON.down : ICON.chev}</span>${ICON.sites}<span class="n">${esc(s.name)}</span>${statusDot(s.online)}</a>${here && !fold['s:' + s.id] ? `<div class="tree-kids">${body}</div>` : ''}`;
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
  document.title = (text ? i18n.tr(text) + ' · ' : '') + (state.me ? state.me.appName : 'GuruView');
  $('#top-actions').innerHTML = actions;
}

/* Back goes to the page opened before this one, and never leaves the app: each history entry carries its
   place in this app, so the first one (opened from a link or the desktop icon) goes to the live view. */
let navPos = 0;
function stampHistory() {
  if (!(history.state && history.state.giv)) history.replaceState({ giv: navPos + 1 }, '');
  navPos = history.state.giv;
}
function goBack() {
  if (navPos > 1) history.back();
  else location.hash = '#/live';
}

function route() {
  stampHistory();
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
  if (isLocked() && page !== 'live' && page !== 'view') { history.replaceState(history.state, '', '#/live'); return routeInner(); } // screen lock: view only
  const tab = tabOf(page);
  drawNav();
  $('#nav-back').classList.toggle('hidden', tab === 'live' && (page === 'view' || !arg || state.sites.length < 2)); // the live view is home; one camera has its own button
  $('#view').innerHTML = '';
  // the provider's staff see a customer's site as status only (the hub refuses them video, recordings and settings)
  if (statusOnlySite() && (page === 'view' || tab === 'playback' || tab === 'events' || tab === 'devices')) return renderSiteStatus();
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
  if (page === 'sites' && state.me.role === 'admin') return renderSites();
  if (page === 'users' && state.me.role === 'admin') return renderUsers();
  if (tab === 'playback') return renderPlayback(arg ? decodeURIComponent(arg) : '');
  if (tab === 'events') return renderEvents();
  if (tab === 'overview') return renderOverview();
  if (tab === 'devices') return renderDevices();
  if (tab === 'me') return renderMe(page === 'me' ? arg : '');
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
  const before = state.sites.length;
  state.sites = await api('/api/sites');
  if ((before > 1) !== (state.sites.length > 1)) drawNav(); // the first customer site adds the overview button
  if (!state.sites.some(s => s.id === state.siteId)) state.siteId = state.sites[0] ? state.sites[0].id : 'local';
}

let bootTimer = 0;
async function boot() {
  try {
    state.me = await api('/api/me');
  } catch {
    return;
  }
  if (state.me.license && state.me.license.expired) return renderExpired();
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
      ${statusDot(s.online)}${esc(s.name)}</button>`).join('')}</div>`;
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
