'use strict';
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
    <div class="section"><h2>ภาษา</h2>
      <div class="seg">${[['th', 'ไทย'], ['en', 'English']].map(([k, v]) => `<button data-lang="${k}" class="${i18n.lang === k ? 'on' : ''}">${v}</button>`).join('')}</div>
    </div>
    <div class="section"><h2>การแสดงผล</h2>
      <div class="seg">${[['auto', 'อัตโนมัติ'], ['light', 'กลางวัน'], ['dark', 'กลางคืน']].map(([k, v]) =>
        `<button data-theme="${k}" class="${theme === k ? 'on' : ''}">${v}</button>`).join('')}</div>
    </div>
    <div class="section"><h2>ล็อกหน้าจอ (เครื่องนี้)</h2><div class="card" data-lock></div></div>
    ${isAdmin ? `<div class="section"><h2>ความปลอดภัย</h2>
      <div class="list"><a class="item" href="#/storage" style="color:inherit;text-decoration:none">
        <span class="main"><div class="name">ฮาร์ดดิสก์และการบันทึก</div><div class="meta">ความจุ, เก็บได้กี่วัน, สถานะการบันทึกของแต่ละกล้อง</div></span>
        <span class="chev">${ICON.chev}</span></a>
      <a class="item" href="#/audit" style="color:inherit;text-decoration:none">
        <span class="main"><div class="name">ประวัติการใช้งาน</div><div class="meta">ใครเข้าระบบ ดูกล้องไหน ดูย้อนหลัง/ดาวน์โหลดอะไร และแก้ไขอะไร เมื่อไหร่</div></span>
        <span class="chev">${ICON.chev}</span></a></div></div>` : ''}
    ${isAdmin && state.me.license ? `<div class="section"><h2>รหัสใช้งาน</h2>
      <div class="item" style="cursor:default"><span class="main"><div class="name">${esc(state.me.license.name)}</div>
        <div class="meta">${state.me.license.expires ? `<span>ใช้ได้ถึงวันที่</span> ${esc(state.me.license.expires)}` : 'ถาวร'}</div></span></div>
      ${licenseForm()}</div>` : ''}
    <div class="section"><h2>เปลี่ยนรหัสผ่าน</h2>
      <form class="card" data-pw>
        <label class="field"><span>รหัสผ่านเดิม</span><input class="input" type="password" name="current" autocomplete="current-password"></label>
        <label class="field"><span>รหัสผ่านใหม่</span><input class="input" type="password" name="password" autocomplete="new-password" placeholder="อย่างน้อย 8 ตัว"></label>
        <div><button class="btn" type="submit">เปลี่ยนรหัสผ่าน</button></div>
      </form>
    </div>
    ${isAdmin ? `
    <div class="section"><h2>ระบบ</h2>
      <form class="card" data-settings>
        <label class="field"><span>ชื่อระบบ (แสดงบนหน้าเว็บและแอป)</span><input class="input" name="appName" value="${esc(state.me.appName)}" maxlength="40"></label>
        <label class="field"><span>ที่อยู่เซิร์ฟเวอร์อัปเดต</span><input class="input" name="updateUrl" value="${esc(state.me.updateUrl || '')}" placeholder="http://192.168.1.10:18080/updates" maxlength="200"></label>
        <div><button class="btn" type="submit">บันทึก</button></div>
        <div class="muted" data-health>ระบบสตรีม: กำลังตรวจสอบ…</div>
      </form>
    </div>
    <div class="section"><h2>แจ้งเตือนเหตุการณ์ AI</h2>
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
    <div class="section"><h2>เชื่อมต่อบริการ</h2><div class="card" data-hub>กำลังตรวจสอบ…</div></div>
    <div class="section"><h2>อัปเดตซอฟต์แวร์</h2><div class="card" data-update>กำลังตรวจสอบ…</div></div>` : ''}
    <div class="section muted" style="text-align:center;font-size:13px">${esc(state.me.appName)} · v${esc(state.me.version)}</div>`;

  bindLicenseForm(view);
  $('[data-logout]', view).onclick = async () => {
    await api('/api/logout', { method: 'POST' }).catch(() => {});
    state.me = null;
    location.hash = '';
    renderLogin();
  };
  bindLang(view);
  drawLockCard($('[data-lock]', view));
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
        ${statusDot(r.online && !warn, false)}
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
    ${st.checkedAt ? `<div class="muted" style="margin-top:6px;font-size:12px">ตรวจล่าสุด ${new Date(st.checkedAt).toLocaleString()}</div>` : ''}`;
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
