'use strict';
/* ------------------------------------------------------------ storage (admin) */
function fmtBytes(b) {
  if (!b) return '0 GB';
  const tb = b / 1024 ** 4;
  return tb >= 1 ? `${tb.toFixed(2)} TB` : `${(b / 1024 ** 3).toFixed(1)} GB`;
}
const REC_STATE = { recording: ['on', 'กำลังบันทึก'], starting: ['', 'กำลังเริ่ม'], waiting: ['', 'รอ'], error: ['off', 'มีปัญหา'], off: ['', 'ไม่ได้บันทึก'] };

async function renderStorage() {
  await loadSites().catch(() => {});
  setTitle('ฮาร์ดดิสก์และการบันทึก', '<a class="pill" href="#/me">กลับ</a>');
  const view = $('#view');
  let s;
  try { s = await api(`${siteBase()}/api/storage`); } catch (e) {
    view.innerHTML = `${sitePicker()}<div class="empty-state">${esc(e.message)}</div>`;
    bindSitePicker(view, renderStorage);
    return;
  }
  const used = s.total ? s.total - s.free : 0;
  const pct = s.total ? Math.round((used / s.total) * 100) : 0;
  // Daily usage from what has been recorded so far.
  const oldest = Math.min(...s.cameras.map(c => c.oldest || Infinity));
  const daysRecorded = Number.isFinite(oldest) ? Math.max(1 / 24, (Date.now() - oldest) / 86400000) : 0;
  const perDay = daysRecorded ? s.recordingBytes / daysRecorded : 0;
  const fitDays = perDay ? Math.floor((s.recordingBytes + s.free - Math.max(s.reserveGB * 1024 ** 3, s.total * 0.05)) / perDay) : 0;
  view.innerHTML = `
    ${sitePicker()}
    ${!s.disk.ok ? `<div class="note bad" style="margin-bottom:10px">⚠ ${esc(s.disk.reason)}</div>` : ''}
    ${!s.ffmpeg ? '<div class="note bad" style="margin-bottom:10px">⚠ ยังไม่ได้ติดตั้ง FFmpeg (ใช้บันทึกวิดีโอ) — รันบนเซิร์ฟเวอร์: sudo apt install ffmpeg</div>' : ''}
    <div class="card">
      <div class="info-head"><b>${ICON.disk} ฮาร์ดดิสก์บันทึก</b><span class="muted" style="font-size:13px">${esc(s.dir)}</span></div>
      <div class="meter"><div style="width:${pct}%"></div></div>
      <dl class="info-grid">
        <dt>ความจุ</dt><dd>${fmtBytes(s.total)}</dd>
        <dt>ใช้ไป</dt><dd>${fmtBytes(used)} (${pct}%) · วิดีโอ ${fmtBytes(s.recordingBytes)}</dd>
        <dt>ว่าง</dt><dd>${fmtBytes(s.free)}</dd>
        <dt>ใช้ต่อวัน (ประมาณ)</dt><dd>${perDay ? fmtBytes(perDay) + '/วัน' : 'รอข้อมูลการบันทึก'}</dd>
        <dt>พื้นที่พอเก็บได้</dt><dd>${fitDays ? `ประมาณ ${fitDays} วัน` + (fitDays < s.retentionDays ? ` ⚠ น้อยกว่าที่ตั้งไว้ (${s.retentionDays} วัน) ภาพเก่าจะถูกเขียนทับก่อนครบ` : '') : '-'}</dd>
      </dl>
    </div>
    <div class="section"><h2>การเก็บภาพ</h2>
      <form class="card" data-ret>
        <div class="row2">
          <label class="field"><span>เก็บย้อนหลัง (วัน)</span><input class="input" name="retentionDays" inputmode="numeric" value="${esc(s.retentionDays)}"></label>
          <label class="field"><span>เว้นพื้นที่ว่างอย่างน้อย (GB)</span><input class="input" name="reserveGB" inputmode="numeric" value="${esc(s.reserveGB)}"></label>
        </div>
        <div class="muted" style="font-size:13px">ภาพที่เก่ากว่าจำนวนวันจะถูกลบ และถ้าดิสก์ใกล้เต็ม ภาพเก่าที่สุดจะถูกเขียนทับก่อน (เหมือน NVR)</div>
        <div><button class="btn" type="submit">บันทึก</button></div>
      </form>
    </div>
    <div class="section"><h2>สถานะการบันทึกรายกล้อง</h2>
      <div class="list">${s.cameras.length ? s.cameras.map(c => {
        const [cls, label] = REC_STATE[c.state] || ['', c.state];
        return `<div class="item" style="cursor:default">
          <span class="dot ${cls}"></span>
          <span class="main"><div class="name">${esc(c.name)}</div>
            <div class="meta">${label}${c.oldest ? ` · มีภาพตั้งแต่ ${esc(fmtTime(new Date(c.oldest).toISOString()))}` : ''}${c.bytes ? ' · ' + fmtBytes(c.bytes) : ''}</div>
            ${c.error ? `<div class="meta bad-text">${esc(c.error)}</div>` : ''}</span>
          ${c.oldest ? `<a class="pill" href="#/playback/${encodeURIComponent(c.id)}">ดูย้อนหลัง</a>` : ''}
        </div>`;
      }).join('') : '<div class="card muted">ยังไม่มีกล้องที่ตั้งให้บันทึก</div>'}</div>
    </div>`;
  bindSitePicker(view, renderStorage);
  $('[data-ret]', view).onsubmit = async e => {
    e.preventDefault();
    const v = formData(e.target);
    try {
      await api(`${siteBase()}/api/storage`, { method: 'PUT', body: { retentionDays: Number(v.retentionDays), reserveGB: Number(v.reserveGB) } });
      toast('บันทึกแล้ว');
      renderStorage();
    } catch (err) { toast(err.message); }
  };
}
