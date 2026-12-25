'use strict';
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
        <div class="site-card-top">${ICON.sites}${statusDot(s.online)}</div>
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
  if (statusOnlySite()) return renderSiteStatus();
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
      <button class="icon-btn wall-only" data-act="lockwall" title="ล็อกหน้าจอ" aria-label="ล็อกหน้าจอ">${ICON.lock}</button>
      <button class="icon-btn" data-act="wall" title="เต็มจอ" aria-label="เต็มจอ">${ICON.full}</button>
    </div>`;

  const grid = $('.grid', view);
  // locked: the cameras on screen share the whole monitor, without empty boxes
  const cols = Math.ceil(Math.sqrt(visible.length || 1));
  grid.style.setProperty('--cols', cols);
  grid.dataset.n = visible.length;
  grid.style.setProperty('--rows', Math.ceil(visible.length / cols) || 1);
  for (const cam of visible) {
    const t = document.createElement('div');
    t.className = 'tile';
    t.dataset.id = cam.id;
    t.innerHTML = `<div class="tile-label">${statusDot(cam.online, cam.problem)}${esc(cam.name)}</div><span class="tile-badge">${pickStream(cam, state.quality).q === 'main' ? 'HD' : 'SD'}</span>`;
    t.onclick = () => { if (!isLocked()) location.hash = '#/view/' + encodeURIComponent(cam.id); };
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
  $('[data-act="lockwall"]', view).onclick = lockNow;
  $('[data-act="wall"]', view).onclick = toggleWall;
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
      if (dot) { dot.className = 'dot ' + dotClass(c.online, c.problem); dot.setAttribute('aria-label', dotText(c.online, c.problem)); }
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
    history.replaceState(history.state, '', '#/view/' + encodeURIComponent(n.id));
    openSingle(n.id);
  };
  const draw = () => {
    layer.innerHTML = `
      <div class="single">
        <header>
          <button class="icon-btn" data-act="back" aria-label="กลับ">${ICON.back}</button>
          ${statusDot(cam.online, cam.problem)}
          <h2>${esc(cam.name)}</h2>
          ${cams.length > 1 ? `<button class="icon-btn" data-act="prevcam" title="กล้องก่อนหน้า (←)" aria-label="กล้องก่อนหน้า">${ICON.prev}</button>
          <button class="icon-btn" data-act="nextcam" title="กล้องถัดไป (→)" aria-label="กล้องถัดไป">${ICON.chev}</button>` : ''}
          <button class="icon-btn" data-act="lockview" title="ล็อกหน้าจอ" aria-label="ล็อกหน้าจอ">${ICON.lock}</button>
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
          ${state.me.role === 'admin' && state.siteId === 'local' ? recButton(cam) : ''}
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
    const rec = $('[data-rec]', layer);
    if (rec) rec.onclick = async () => {
      if (await toggleRecord(cam, state.cameras)) { rec.classList.toggle('on', cam.record); rec.setAttribute('aria-pressed', cam.record); }
    };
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
        else { ptr.set(e.pointerId, e); if (zs.z > 1) {
          const dx = e.clientX - p.clientX, dy = e.clientY - p.clientY;
          if (isTurned()) setZ(zs.z, zs.x + dy, zs.y - dx); else setZ(zs.z, zs.x + dx, zs.y + dy);
        } }
      });
      for (const ev of ['pointerup', 'pointercancel', 'pointerleave']) stage.addEventListener(ev, e => ptr.delete(e.pointerId));
    }
    $('[data-act="lockview"]', layer).onclick = lockNow;
    $('[data-act="back"]', layer).onclick = goBack;
    $('[data-act="full"]', layer).onclick = toggleWall; // whole page, so the app chrome hides (body.wall)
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
    const r = rect(); // offsetX/Y stay right when the page is turned (js/core.js setWall)
    const x = (e.offsetX - r.x0) / r.vw, y = (e.offsetY - r.y0) / r.vh;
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
