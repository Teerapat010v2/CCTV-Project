'use strict';
/* ------------------------------------------------------------ me / settings */
// Settings is a short menu; each row opens one small page. [address, title, what it is for]
const ME_MENU = [
  ['เครื่องนี้', false, [
    ['me/display', 'ภาษาและการแสดงผล', 'ไทย / English, สว่าง / มืด'],
    ['me/lock', 'ล็อกหน้าจอ', 'ให้ดูภาพได้อย่างเดียว จนกว่าจะใส่รหัส'],
    ['me/password', 'เปลี่ยนรหัสผ่าน', 'รหัสผ่านที่ใช้เข้าโปรแกรมนี้'],
  ]],
  ['การใช้งาน', true, [
    ['users', 'ผู้ใช้', 'เพิ่มคน และเลือกว่าใครดูหรือตั้งค่าได้'],
    ['storage', 'ฮาร์ดดิสก์และการบันทึก', 'พื้นที่ที่เหลือ และเก็บภาพย้อนหลังกี่วัน'],
    ['me/notify', 'แจ้งเตือน', 'ส่งข้อความเข้า Telegram หรือ LINE เมื่อ AI พบสิ่งใหม่ หรือกล้องมีปัญหา'],
    ['me/incident', 'AI จับไฟไหม้และรถชน', 'เตือนเมื่อเห็นไฟ ควัน หรือรถชนในภาพ'],
    ['me/connect', 'เชื่อมต่อบริการ', 'ดูกล้องจากข้างนอกผ่านเซิร์ฟเวอร์กลาง'],
  ]],
  ['ระบบ', true, [
    ['me/update', 'อัปเดตซอฟต์แวร์', 'เวอร์ชันที่ใช้อยู่ และการอัปเดตอัตโนมัติ'],
    ['me/license', 'รหัสใช้งาน', 'ดูวันหมดอายุ และใส่รหัสใหม่'],
    ['audit', 'ประวัติการใช้งาน', 'ใครเข้าระบบ ดูกล้องไหน และแก้ไขอะไร'],
    ['sites', 'พื้นที่ของลูกค้า', 'สำหรับผู้ให้บริการที่ดูแลหลายเครื่อง'],
    ['me/system', 'ตั้งค่าขั้นสูง', 'ชื่อระบบ และที่อยู่เซิร์ฟเวอร์อัปเดต'],
  ]],
];

function renderMe(page = '') {
  const isAdmin = state.me.role === 'admin';
  const lic = state.me.license;
  const groups = ME_MENU.filter(([, admin]) => isAdmin || !admin).map(([title, , rows]) => [title, rows.filter(r => r[0] !== 'me/license' || lic)]);
  const row = groups.flatMap(g => g[1]).find(r => r[0] === 'me/' + page);
  if (row) return renderMePage(page, row[1]);
  setTitle('ตั้งค่า');
  const view = $('#view');
  view.innerHTML = `
    <div class="section">
      <div class="item" style="cursor:default">
        <span class="main"><div class="name">${esc(state.me.username)}</div><div class="meta">${isAdmin ? ROLE.admin : ROLE.viewer}</div></span>
        <button class="pill" data-logout>ออกจากระบบ</button>
      </div>
    </div>
    ${groups.map(([title, rows]) => `<div class="section"><h2>${title}</h2><div class="list joined">${rows.map(([to, name, hint]) =>
      `<a class="item" href="#/${to}"><span class="main"><div class="name">${name}</div><div class="meta">${hint}</div></span><span class="chev">${ICON.chev}</span></a>`).join('')}</div></div>`).join('')}
    <div class="section muted" style="text-align:center;font-size:13px">${esc(state.me.appName)} · v${esc(state.me.version)}</div>`;
  $('[data-logout]', view).onclick = async () => {
    await api('/api/logout', { method: 'POST' }).catch(() => {});
    state.me = null;
    location.hash = '';
    renderLogin();
  };
}

function renderMePage(page, title) {
  setTitle(title);
  const view = $('#view');
  const theme = localStorage.giv_theme || 'dark';
  const lic = state.me.license;
  const html = {
    display: () => `<h2>ภาษา</h2>
      <div class="seg">${[['th', 'ไทย'], ['en', 'English']].map(([k, v]) => `<button data-lang="${k}" class="${i18n.lang === k ? 'on' : ''}">${v}</button>`).join('')}</div>
      <h2 style="margin-top:28px">การแสดงผล</h2>
      <div class="seg">${[['auto', 'ตามเครื่อง'], ['light', 'สว่าง'], ['dark', 'มืด']].map(([k, v]) =>
        `<button data-theme="${k}" class="${theme === k ? 'on' : ''}">${v}</button>`).join('')}</div>`,
    lock: () => '<div class="card" data-lock></div>',
    password: () => `
      <form class="card" data-pw>
        <label class="field"><span>รหัสผ่านเดิม</span><input class="input" type="password" name="current" autocomplete="current-password"></label>
        <label class="field"><span>รหัสผ่านใหม่</span><input class="input" type="password" name="password" autocomplete="new-password" placeholder="อย่างน้อย 8 ตัว"></label>
        <div><button class="btn" type="submit">เปลี่ยนรหัสผ่าน</button></div>
      </form>`,
    notify: () => `
      <form class="card" data-notify>
        <div class="muted">เมื่อ AI พบสิ่งใหม่หรือกล้องมีปัญหา ระบบส่งข้อความไปที่ Telegram (พร้อมภาพ) หรือ LINE (ข้อความอย่างเดียว) ตั้งอย่างน้อยหนึ่งช่องทาง</div>
        <label class="field"><span>Telegram bot token</span><input class="input" name="telegramToken" type="password" autocomplete="off"></label>
        <label class="field"><span>Telegram chat ID</span><input class="input" name="telegramChat" inputmode="numeric"></label>
        <label class="field"><span>LINE channel access token</span><input class="input" name="lineToken" type="password" autocomplete="off"></label>
        <label class="field"><span>LINE user หรือ group ID</span><input class="input" name="lineTo"></label>
        <div class="field"><span>แจ้งเมื่อพบ</span><div class="checks">${Object.entries(OBJECTS).map(([k, v]) => `<label class="check"><input type="checkbox" data-label="${k}"><span>${v}</span></label>`).join('')}</div></div>
        <label class="field"><span>ช่วงห่างต่อกล้อง (วินาที)</span><input class="input" name="cooldown" inputmode="numeric"></label>
        <label class="check"><input type="checkbox" name="health"><span>แจ้งเมื่อกล้องหลุด ไม่ได้บันทึกภาพ หรือเครื่องนี้หยุดทำงาน</span></label>
        <div class="actions"><button class="btn" type="submit">บันทึก</button><button class="btn ghost" type="button" data-notify-test>ส่งข้อความทดสอบ</button></div>
        <div class="muted" data-notify-msg></div>
      </form>`,
    incident: () => '<div class="card" data-incident>กำลังตรวจสอบ…</div>',
    connect: () => '<div class="card" data-hub>กำลังตรวจสอบ…</div>',
    update: () => '<div class="card" data-update>กำลังตรวจสอบ…</div>',
    license: () => `<div class="item" style="cursor:default;margin-bottom:12px"><span class="main"><div class="name">${esc(lic.name)}</div>
        <div class="meta">${lic.expires ? `<span>ใช้ได้ถึงวันที่</span> ${esc(fmtDate(lic.expires))}` : 'ถาวร'}</div></span></div>
      ${licenseForm()}`,
    system: () => `
      <form class="card" data-settings>
        <label class="field"><span>ชื่อระบบ (แสดงบนหน้าเว็บและแอป)</span><input class="input" name="appName" value="${esc(state.me.appName)}" maxlength="40"></label>
        <label class="field"><span>ที่อยู่เซิร์ฟเวอร์อัปเดต</span><input class="input" name="updateUrl" value="${esc(state.me.updateUrl || '')}" placeholder="http://192.168.1.10:18080/updates" maxlength="200"></label>
        <div><button class="btn" type="submit">บันทึก</button></div>
        <div class="muted" data-health>ระบบสตรีม: กำลังตรวจสอบ…</div>
      </form>`,
  };
  view.innerHTML = `<div class="section">${html[page]()}</div>`;
  const bind = {
    display: () => {
      bindLang(view);
      view.querySelectorAll('[data-theme]').forEach(b => b.onclick = () => {
        localStorage.giv_theme = b.dataset.theme; applyTheme(); renderMe(page);
      });
    },
    lock: () => drawLockCard($('[data-lock]', view)),
    password: () => {
      $('[data-pw]', view).onsubmit = async e => {
        e.preventDefault();
        try { await api('/api/me/password', { method: 'POST', body: formData(e.target) }); e.target.reset(); toast('เปลี่ยนรหัสผ่านแล้ว'); }
        catch (err) { toast(err.message); }
      };
    },
    notify: () => drawNotify($('[data-notify]', view)),
    incident: () => drawIncident($('[data-incident]', view)),
    connect: () => drawHub($('[data-hub]', view)),
    update: () => drawUpdate($('[data-update]', view), null),
    license: () => bindLicenseForm(view),
    system: () => {
      const sf = $('[data-settings]', view);
      sf.onsubmit = async e => {
        e.preventDefault();
        try {
          const r = await api('/api/settings', { method: 'PUT', body: { appName: sf.appName.value, updateUrl: sf.updateUrl.value } });
          state.me.appName = r.appName; state.me.updateUrl = r.updateUrl; document.title = r.appName; toast('บันทึกแล้ว');
        } catch (err) { toast(err.message); }
      };
      api('/api/health').then(h => {
        const el = $('[data-health]', view);
        if (el) el.innerHTML = h.streamEngine
          ? '<span class="dot on"></span> ระบบสตรีมทำงานปกติ'
          : '<span class="dot off"></span> ระบบสตรีมไม่ตอบสนอง';
      }).catch(() => {});
    },
  };
  bind[page]();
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
      const camTxt = r.online ? `<span>กล้อง ${r.camerasOnline}/${r.cameras} ออนไลน์</span>` : (r.lastSeen ? `<span>เห็นล่าสุด</span> ${fmtTime(r.lastSeen)}` : '<span>ออฟไลน์</span>');
      const warn = r.online && (r.camerasOnline < r.cameras || (pct !== null && pct > 97));
      return `<button class="item" data-site="${esc(r.id)}">
        ${warn ? '<span class="dot warn" role="img" aria-label="ต้องดูแล"></span>' : statusDot(r.online, false)}
        <span class="main"><div class="name">${esc(r.name)}</div>
          <div class="meta">${camTxt}${pct !== null ? ` · <span>ดิสก์ใช้ ${pct}%</span> <span>(ว่าง ${gb(r.disk.free)} GB)</span>` : ''}${r.version ? ` · v${esc(r.version)}` : ''}${r.tunnel ? ' · <span>เชื่อมออนไลน์</span>' : ''}</div>
          ${r.camerasDown && r.camerasDown.length ? `<div class="meta" style="color:var(--bad)">ต้องตรวจ: ${esc(r.camerasDown.slice(0, 4).join(', '))}${r.camerasDown.length > 4 ? ` +${r.camerasDown.length - 4}` : ''}</div>` : ''}</span>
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
      <button class="pill" data-hub-off>ยกเลิกการเชื่อมต่อ</button></div>
      <label class="check" style="display:flex;gap:10px;align-items:flex-start;margin-top:14px"><input type="checkbox" data-hub-view ${st.view ? 'checked' : ''}>
        <span><b>ให้ผู้ใช้ของคุณดูภาพผ่านเซิร์ฟเวอร์กลางได้</b>
          <span class="muted" style="display:block;font-size:13px">เปิดแล้ว คนที่คุณให้สิทธิ์ลงชื่อเข้าใช้ที่เซิร์ฟเวอร์กลางจะดูภาพสดและย้อนหลังจากข้างนอกได้ ปิดไว้ผู้ให้บริการเห็นแค่สถานะว่ากล้องออนไลน์หรือไม่ ภาพผ่านเซิร์ฟเวอร์กลาง ผู้ให้บริการจึงเข้าถึงได้ในทางเทคนิค ควรเปิดเมื่อไว้ใจผู้ให้บริการ</span></span></label>`;
    const vb = $('[data-hub-view]', box);
    vb.onchange = async () => {
      try { await api('/api/connect/view', { method: 'PUT', body: { allow: vb.checked } }); toast(vb.checked ? 'เปิดให้ดูภาพผ่านเซิร์ฟเวอร์กลางแล้ว' : 'ปิดการดูภาพผ่านเซิร์ฟเวอร์กลางแล้ว'); }
      catch (err) { vb.checked = !vb.checked; toast(err.message); }
    };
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

/* ---- fire / smoke / crash watch (Settings) ---- */
async function drawIncident(box, st) {
  if (!box.isConnected) return;
  try { st = st || await api('/api/ai/incident'); } catch (err) { box.textContent = err.message; return; }
  const cant = !st.supported ? 'ใช้ได้เฉพาะ Windows 64 บิต' : !st.ffmpeg ? 'ยังไม่ได้ติดตั้ง FFmpeg' : '';
  const chosen = st.labels.length ? st.labels : Object.keys(INCIDENTS);
  box.innerHTML = `
    <div data-state></div>
    <div class="field"><span>เตือนเมื่อเห็น</span><div class="checks">${Object.entries(INCIDENTS).map(([k, v]) =>
      `<label class="check"><input type="checkbox" data-kind="${k}" ${chosen.includes(k) ? 'checked' : ''}><span>${v}</span></label>`).join('')}</div></div>
    ${st.installed ? '' : '<div class="muted">เปิดครั้งแรกจะดาวน์โหลดประมาณ 2 GB จาก GitHub และ Hugging Face และใช้แรมประมาณ 3 GB ขณะทำงาน</div>'}
    <div class="muted">ระบบบันทึกในหน้าเหตุการณ์ และส่งเข้า Telegram หรือ LINE ถ้าตั้งค่าไว้ใน “แจ้งเตือน”</div>
    <div class="note">AI พลาดได้ ใช้เป็นตัวช่วยเตือนเท่านั้น ห้ามใช้แทนเครื่องตรวจจับควันหรือระบบแจ้งเหตุเพลิงไหม้</div>
    <div class="actions">${st.on ? '<button class="btn" data-save>บันทึก</button><button class="btn ghost" data-off>ปิดการทำงาน</button>'
      : `<button class="btn" data-save ${cant ? 'disabled' : ''}>เปิดใช้</button>`}</div>`;
  const showState = s => {
    const [cls, text] = cant ? ['bad', cant] : {
      off: ['', 'ปิดอยู่'],
      downloading: ['', `กำลังดาวน์โหลด ${s.percent}%`],
      starting: ['', 'กำลังเปิด AI อาจใช้เวลาสักครู่'],
      running: ['ok', !s.cameras ? 'ทำงานอยู่ แต่ยังไม่มีกล้องที่เปิด AI' : !s.avgMs ? 'ทำงานอยู่' : `ทำงานอยู่ ใช้ประมาณ ${Math.max(1, Math.round(s.avgMs / 1000))} วินาทีต่อภาพ`],
      error: ['bad', s.error],
    }[s.state];
    $('[data-state]', box).innerHTML = `<div class="note ${cls}">${esc(text)}</div>`;
  };
  showState(st);
  const put = async (on, msg) => {
    const labels = [...box.querySelectorAll('[data-kind]:checked')].map(c => c.dataset.kind);
    if (on && !labels.length) { toast('เลือกเหตุที่ต้องการให้แจ้งอย่างน้อย 1 อย่าง'); return; }
    try { const r = await api('/api/ai/incident', { method: 'PUT', body: { on, labels: labels.length ? labels : chosen } }); toast(msg); drawIncident(box, r); }
    catch (err) { toast(err.message); }
  };
  $('[data-save]', box).onclick = () => put(true, st.on ? 'บันทึกแล้ว' : 'เปิดแล้ว');
  if (st.on) $('[data-off]', box).onclick = () => put(false, 'ปิดแล้ว');
  // only the state line is refreshed, so a choice being made is not lost
  clearInterval(drawIncident.timer);
  if (st.on) drawIncident.timer = setInterval(async () => {
    if (!box.isConnected) { clearInterval(drawIncident.timer); return; }
    try { showState(await api('/api/ai/incident')); } catch { /* try again next time */ }
  }, 3000);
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
    ${st.canApply ? `<label class="check" style="display:flex;gap:10px;align-items:center;margin-top:10px"><input type="checkbox" data-auto ${st.auto ? 'checked' : ''}><span>อัปเดตอัตโนมัติ (ตอนเปิดโปรแกรม และทุกคืนราวตี 3)</span></label>` : ''}
    ${st.state === 'available' && st.latest && st.latest.notes ? `<div class="muted" style="margin-top:8px;white-space:pre-wrap">${esc(st.latest.notes)}</div>` : ''}
    ${st.state === 'available' && !st.canApply ? '<div class="muted" style="margin-top:8px">เครื่องนี้ไม่ได้ติดตั้งด้วยตัวติดตั้ง จึงอัปเดตเองไม่ได้ — ติดตั้งเวอร์ชันใหม่ทับด้วยตัวติดตั้งแทน</div>' : ''}
    ${st.lastResult && !st.lastResult.ok && st.lastResult.from === st.current ? `<div style="margin-top:8px;color:var(--bad,#d13438)">${esc(st.lastResult.error)}</div>` : ''}
    ${st.checkedAt ? `<div class="muted" style="margin-top:6px;font-size:12px">ตรวจล่าสุด ${fmtTime(st.checkedAt)}</div>` : ''}`;
  $('[data-check]', box).onclick = async () => {
    box.querySelector('[data-check]').disabled = true;
    try { drawUpdate(box, await api('/api/update/check', { method: 'POST' })); } catch (err) { toast(err.message); }
  };
  const au = $('[data-auto]', box);
  if (au) au.onchange = async () => {
    try { await api('/api/settings', { method: 'PUT', body: { autoUpdate: au.checked } }); toast('บันทึกแล้ว'); } catch (err) { toast(err.message); au.checked = !au.checked; }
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

// Alert settings: the secrets are never sent back, so an empty token field keeps the saved one.
async function drawNotify(f) {
  const msg = f.querySelector('[data-notify-msg]');
  const fill = n => {
    f.telegramChat.value = n.telegramChat || ''; f.lineTo.value = n.lineTo || '';
    const on = String(n.labels || '').split(',').map(x => x.trim());
    f.querySelectorAll('[data-label]').forEach(c => { c.checked = on.includes(c.dataset.label); });
    f.cooldown.value = n.cooldown || '';
    f.health.checked = n.health !== false;
    f.telegramToken.value = f.lineToken.value = '';
    f.telegramToken.placeholder = n.hasTelegramToken ? 'ตั้งไว้แล้ว (เว้นว่างเพื่อใช้ค่าเดิม)' : '';
    f.lineToken.placeholder = n.hasLineToken ? 'ตั้งไว้แล้ว (เว้นว่างเพื่อใช้ค่าเดิม)' : '';
  };
  try { fill(await api('/api/notify')); } catch (err) { msg.textContent = err.message; }
  f.onsubmit = async e => {
    e.preventDefault();
    const labels = [...f.querySelectorAll('[data-label]:checked')].map(c => c.dataset.label).join(',');
    if (!labels) { toast('เลือกสิ่งที่ต้องการให้แจ้งอย่างน้อย 1 อย่าง'); return; } // the server reads "none" as the default
    try { fill(await api('/api/notify', { method: 'PUT', body: { ...formData(f), labels, health: f.health.checked } })); toast('บันทึกแล้ว'); }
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
