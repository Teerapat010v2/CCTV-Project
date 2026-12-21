'use strict';
/* ------------------------------------------------------------ one customer site, seen from the central server */
// Which cameras are up. No video and no settings: the customer's server only answers status calls from the hub.
async function renderSiteStatus() {
  const site = currentSite();
  const siteId = state.siteId;
  setTitle(site ? site.name : 'พื้นที่', `<a class="pill" href="${state.me.role === 'admin' ? '#/overview' : '#/live'}">${ICON.prev} ทุกพื้นที่</a>`);
  const view = $('#view');
  view.innerHTML = '<div class="empty-state" data-site-status>กำลังโหลด…</div>';
  const isOff = c => c.online === false || c.problem === 'offline';
  const rank = c => (isOff(c) ? 1 : c.problem ? 0 : c.online === true ? 3 : 2); // a real problem first, then offline
  const stateText = c => (isOff(c) ? 'ออฟไลน์' : c.problem ? 'มีปัญหา: ' + (PROBLEM_TEXT[c.problem] || c.problem) : dotText(c.online));
  const draw = async () => {
    await loadSites().catch(() => {});
    const cur = currentSite();
    const down = !!cur && cur.online === false; // the last check said down: show that at once, the ask below may still prove it wrong
    if (down && view.querySelector('[data-site-status]')) view.innerHTML = '<div class="empty-state" data-site-status>ออฟไลน์ — ศูนย์กลางติดต่อเซิร์ฟเวอร์ของพื้นที่นี้ไม่ได้ จึงไม่ทราบสถานะกล้อง</div>';
    let cams;
    try { cams = await api(`${siteBase(siteId)}/api/cameras`); } catch (e) {
      if (!down && view.querySelector('[data-site-status]')) view.innerHTML = `<div class="empty-state" data-site-status>${esc(e.message)}</div>`;
      return;
    }
    if (!view.querySelector('[data-site-status]')) return; // the user moved to another page meanwhile
    const on = cams.filter(c => c.online === true).length;
    const bad = cams.filter(c => isOff(c) || c.problem).length;
    const rows = [...cams].sort((a, b) => rank(a) - rank(b) || String(a.name).localeCompare(String(b.name)));
    view.innerHTML = `<div data-site-status>
      <div class="section"><div class="muted"><span>กล้อง ${cams.length} ตัว · ออนไลน์ ${on}</span>${bad ? ` · <b style="color:var(--bad)">ต้องตรวจ ${bad}</b>` : ''}</div>
        <div class="muted">ดูได้เฉพาะสถานะ ไม่มีภาพจากกล้องและการตั้งค่าของลูกค้า</div></div>
      <div class="list">${rows.map(c => `<div class="item">${statusDot(c.online, c.problem)}
        <span class="main"><div class="name">${esc(c.name)}</div>
          <div class="meta">${esc(stateText(c))}</div></span></div>`).join('') || '<div class="empty-state">ยังไม่มีกล้องในพื้นที่นี้</div>'}</div></div>`;
  };
  await draw();
  timers.push(setInterval(draw, 30000));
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
    <div class="section"><h2>เซิร์ฟเวอร์นี้</h2>
      <div class="list">
        <button class="item" data-local>
          <span class="dot on"></span>
          <span class="main"><div class="name">${esc(state.me.siteName)}</div><div class="meta">กล้องที่ต่อกับเซิร์ฟเวอร์นี้โดยตรง</div></span>
          <span class="chev">${ICON.chev}</span>
        </button>
      </div>
    </div>
    ${codes.length ? `<div class="section"><h2>รหัสเชื่อมต่อที่ยังไม่ได้ใช้</h2><div class="list">${codes.map(c => `
      <div class="item" style="cursor:default"><span class="main"><div class="name" style="font-family:monospace;letter-spacing:1px">${esc(c.code)}</div>
        <div class="meta">${esc(c.name)} · หมดอายุ ${new Date(c.expires).toLocaleDateString(i18n.locale)}</div></span>
        <button class="pill" data-code-del="${esc(c.code)}">ลบ</button></div>`).join('')}</div></div>` : ''}
    <div class="section"><h2>พื้นที่ของลูกค้า</h2>
      ${remote.length ? `<div class="list">${remote.map(s => `
        <button class="item" data-id="${s.id}">
          ${statusDot(s.online)}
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
