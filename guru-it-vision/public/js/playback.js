'use strict';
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
      <div class="pb-day"><button class="icon-btn" data-day="-1" aria-label="วันก่อน">${ICON.prev}</button>
      <input class="input pb-date" type="date" data-date value="${pb.date}" max="${localDate(new Date())}">
      <button class="icon-btn" data-day="1" aria-label="วันถัดไป">${ICON.chev}</button></div>
    </div>
    <div class="pb-stage">
      <video playsinline muted data-video></video>
      <div class="pb-clock hidden" data-clock></div>
      <div class="tile-msg hidden" data-msg></div>
    </div>
    <div class="pb-controls">
      <button class="pill" data-act="back30">−30 วิ</button>
      <button class="pill on" data-act="play" title="เล่น" aria-label="เล่น">${ICON.play}</button>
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
  const playBtn = (icon, label) => {
    const b = $('[data-act="play"]', view);
    if (b) { b.innerHTML = icon; b.title = label; b.setAttribute('aria-label', label); }
  };
  video.addEventListener('play', () => playBtn(ICON.pause, 'หยุดชั่วคราว'));
  video.addEventListener('pause', () => playBtn(ICON.play, 'เล่น'));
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
  const mins = Math.max(1, Math.round(total / 60000));
  $('[data-summary]').textContent = pb.segs.length
    ? `มีภาพบันทึก ${mins >= 60 ? Math.floor(mins / 60) + ' ชม. ' : ''}${mins % 60} นาที — กดบนแถบเวลาเพื่อเลือกช่วงที่ต้องการดู`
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
  if (!pb.cur) { head.classList.add('hidden'); if (clock) clock.classList.add('hidden'); return; }
  const ms = currentMs();
  head.classList.remove('hidden');
  head.style.left = `${Math.min(100, Math.max(0, (ms - dayStart()) / 864000))}%`;
  if (clock) clock.classList.remove('hidden');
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
