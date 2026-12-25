'use strict';
/* ------------------------------------------------------------ AI detection events */
const OBJECTS = {
  person: 'คน', car: 'รถยนต์', motorcycle: 'มอเตอร์ไซค์', truck: 'รถกระบะ/บรรทุก', bus: 'รถบัส', bicycle: 'จักรยาน',
  dog: 'หมา', cat: 'แมว', bird: 'นก', cow: 'วัว', horse: 'ม้า', sheep: 'แกะ', elephant: 'ช้าง',
};
const INCIDENTS = { fire: 'ไฟไหม้', smoke: 'ควัน', crash: 'รถชน' };
const OBJECT_GROUPS = [
  ['', 'ทั้งหมด'], ['fire,smoke,crash', 'เหตุฉุกเฉิน'], ['person', 'คน'], ['car', 'รถยนต์'], ['motorcycle', 'มอเตอร์ไซค์'], ['truck', 'รถกระบะ/บรรทุก'],
  ['bus', 'รถบัส'], ['bicycle', 'จักรยาน'], ['dog,cat,bird,cow,horse,sheep,elephant', 'สัตว์'],
];
const ev = { date: localDate(new Date()), cam: '', labels: '' };

function eventsUrl(from, cam, labels) {
  return `${siteBase()}/api/events?from=${new Date(from).toISOString()}&to=${new Date(from + 86400000).toISOString()}` +
    (cam ? `&cam=${encodeURIComponent(cam)}` : '') + (labels ? `&labels=${labels}` : '');
}
const eventText = e => e.labels.map(l => `${OBJECTS[l] || INCIDENTS[l] || l}${e.counts && e.counts[l] > 1 ? ' ×' + e.counts[l] : ''}`).join(', ');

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
  const warn = !ai.installed ? 'ยังไม่ได้ติดตั้ง AI ที่จับคน รถ และสัตว์ — เปิดตัวติดตั้ง GuruView อีกครั้งแล้วเลือกติดตั้ง AI'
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
        <div class="name ${e.labels.some(l => INCIDENTS[l]) ? 'alarm' : ''}">${esc(eventText(e))}</div>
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
