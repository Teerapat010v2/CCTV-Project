'use strict';
// ---- camera details (model, serial, firmware, stream settings)
function fmtBitrate(kbps) {
  if (!kbps) return '';
  return kbps >= 1000 ? `${(kbps / 1000).toFixed(1)} Mbps` : `${kbps} kbps`;
}
// "1920×1080" is sold as a 2-megapixel camera ("2 ล้าน")
function megapixels(s) {
  const [w, h] = String((s && s.resolution) || '').split('×').map(Number);
  const mp = (w * h) / 1e6;
  return mp ? `${mp < 1 ? mp.toFixed(1) : Math.round(mp)} ล้านพิกเซล` : '';
}
function streamText(s = {}, codec = '') {
  const gop = s.gop ? `I-Frame ทุก ${s.gop} เฟรม` : '';
  return [s.resolution, s.fps && `${s.fps} fps`, (s.codec || codec).replace(/^H26/, 'H.26'), fmtBitrate(s.bitrateKbps), s.bitrateMode, gop].filter(Boolean).join(' · ');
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
  const model = [i.manufacturer, i.model].filter(Boolean).join(' ');
  const main = [['รุ่น', model], ['ความละเอียดกล้อง', megapixels(i.main)], ['IP', d.host || '']].filter(r => r[1]);
  const rows = [
    ['ซีเรียล (S/N)', i.serial], ['เฟิร์มแวร์', i.firmware],
    ['MAC', i.mac], ['ชื่อในตัวกล้อง', i.channelName || i.deviceName], ['ประเภท', i.deviceType], ['ฮาร์ดแวร์', i.hardware],
    ['ภาพหลัก (HD)', streamText(i.main, i.codecMain)], ['ภาพย่อย (SD)', streamText(i.sub, i.codecSub)],
    ['พื้นที่บันทึกโดยประมาณ', perDay],
    ['⚠ ความเร็วเปิดภาพ', gopTip(i)],
    ['พอร์ต', d.host ? String(d.port || '') : ''], ['รูปแบบสตรีม', d.pathMain || ''],
  ].filter(r => r[1]);
  const grid = list => (list.length ? `<dl class="info-grid">${list.map(([k, v]) => `<dt>${k}</dt><dd>${esc(v)}</dd>`).join('')}</dl>` : '');
  const when = i.fetchedAt ? `อ่านจากกล้องเมื่อ ${fmtTime(i.fetchedAt)}${i.source ? ' ผ่าน ' + i.source : ''}` : 'ยังไม่มีข้อมูลจากกล้อง';
  return `
    <div class="info-head"><b>ข้อมูลกล้อง</b><span>${[i.codecMain, i.codecSub, i.main && i.main.codec, i.sub && i.sub.codec].includes('H265') ? '<button type="button" class="pill" data-set-h264>ตั้งกล้องเป็น H.264</button> ' : ''}<button type="button" class="pill" data-cam-settings>ตั้งค่ากล้อง</button></span></div>
    ${grid(main)}
    <details class="more"><summary>รายละเอียดทั้งหมด</summary>${grid(rows)}
    <div class="meta muted" style="font-size:12px">${esc(when)}${i.fetchedAt && !i.model ? ' — กล้องรุ่นนี้ไม่เปิดเผยรุ่น/ซีเรียลผ่านเครือข่าย' : ''}</div>
    <button type="button" class="pill" data-refresh-info>อ่านจากกล้องอีกครั้ง</button></details>`;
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
    let done = false;
    try { await post(body); done = true; toast(ok); if (reload) await load(); } catch (e) { toast(e.message); }
    btn.disabled = false;
    return done;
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
      run(e.target, { action: 'network', ip: v.ip, gateway: v.gateway, prefix: v.prefix }, 'เปลี่ยน IP แล้ว', true).then(done => { if (done) dev.host = v.ip; e.target.textContent = orig; });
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
      ${sheetHeader((dev ? 'แก้ไขกล้อง' : 'เพิ่มกล้อง') + where)}
      <div style="display:grid;gap:14px">
        ${dev ? `<div class="card info-card" data-info>${infoBlock(dev)}</div>` : ''}
        <label class="field"><span>ชื่อ</span><input class="input" name="name" value="${esc(d.name)}" placeholder="เว้นว่าง = ใช้ชื่อในกล้อง"></label>
        <label class="field"><span>โซน / จุดติดตั้ง</span><input class="input" name="site" value="${esc(d.site)}" list="zones" placeholder="เช่น ถนนหน้าเทศบาล">
          <datalist id="zones">${zones.map(s => `<option value="${esc(s)}">`).join('')}</datalist></label>
        <label class="field" data-show="host"><span>IP ของกล้อง</span><input class="input" name="host" value="${esc(d.host)}" placeholder="192.168.1.64" inputmode="url" autocapitalize="none"></label>
        <div class="row2">
          <label class="field"><span>ชื่อผู้ใช้กล้อง</span><input class="input" name="user" value="${esc(d.user)}" autocomplete="off" autocapitalize="none"></label>
          <label class="field"><span>รหัสผ่านกล้อง</span><input class="input" name="pass" type="password" autocomplete="new-password" value="${esc(!dev && d.pass || '')}" placeholder="${dev && dev.hasPassword ? 'เว้นว่าง = ใช้รหัสเดิม' : ''}"></label>
        </div>
        <label class="check"><input type="checkbox" name="record" ${d.record !== false ? 'checked' : ''}> บันทึกวิดีโอ 24 ชม.</label>
        <label class="check"><input type="checkbox" name="detect" ${d.detect !== false ? 'checked' : ''}> ตรวจจับคน / รถ / สัตว์ (AI)</label>
        <details class="more" data-more ${d.brand === 'custom' || d.channels > 1 ? 'open' : ''}><summary>ตั้งค่าเพิ่มเติม (ยี่ห้อ, พอร์ต, NVR)</summary>
        <div style="display:grid;gap:14px">
        <label class="field"><span>ยี่ห้อ</span><select class="input" name="brand">
          ${brands.map(b => `<option value="${b.id}" ${b.id === d.brand ? 'selected' : ''}>${esc(b.label)}</option>`).join('')}
        </select></label>
        <label class="field" data-show="host"><span data-port-label>พอร์ต RTSP</span><input class="input" name="port" value="${esc(d.port)}" inputmode="numeric"></label>
        <label class="field" data-show="multi"><span>จำนวนช่อง</span><input class="input" name="channels" value="${esc(d.channels || 1)}" inputmode="numeric">
          <small>กล้องตัวเดียว = 1 · เครื่องบันทึก NVR/DVR = จำนวนช่องที่ใช้</small></label>
        <label class="field" data-show="custom"><span>URL ภาพหลัก</span><input class="input" name="urlMain" value="${esc(d.urlMain)}" placeholder="rtsp://{user}:{pass}@192.168.1.10:554/stream1" autocapitalize="none">
          <small>ใช้ {user} และ {pass} แทนชื่อผู้ใช้และรหัสผ่านด้านบน</small></label>
        <label class="field" data-show="custom"><span>URL ภาพย่อย (ไม่บังคับ)</span><input class="input" name="urlSub" value="${esc(d.urlSub)}" autocapitalize="none"></label>
          <label class="field"><span>คุณภาพที่บันทึก</span><select class="input" name="recordQuality">
            <option value="main" ${d.recordQuality !== 'sub' ? 'selected' : ''}>HD (ภาพหลัก)</option>
            <option value="sub" ${d.recordQuality === 'sub' ? 'selected' : ''}>SD (ประหยัดพื้นที่)</option>
          </select></label>
        <label class="check"><input type="checkbox" name="enabled" ${d.enabled !== false ? 'checked' : ''}> เปิดใช้งาน</label>
        </div></details>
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
    if (prefill && v.name === prefill.name) v.autoName = true; // not renamed by hand: prefer the name set in the camera
    if (!dev && !v.name.trim()) { v.name = v.host; v.autoName = true; } // the IP stands in when the camera has no name either
    if (detected && v.brand === 'auto') { v.pathMain = detected.pathMain; v.pathSub = detected.pathSub; }
    return v;
  };

  const runTest = async () => {
    detected = null;
    const r = await api(`${base}/api/devices/test`, { method: 'POST', body: payload() });
    if (r.login === 'not-found') $('[data-more]', sheet).open = true; // the answer is in there: brand or channel count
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
  if (dev) {
    bindInfoBlock(sheet, dev, base);
    let host = dev.host;
    sheet.addEventListener('sheet-back', () => { // back from the camera settings, which can move the camera to a new IP
      if (dev.host !== host) form.host.value = host = dev.host;
    });
  }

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
