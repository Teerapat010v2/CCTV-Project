'use strict';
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
