'use strict';
/* ------------------------------------------------------------ audit (admin) */
const AUDIT_LABEL = {
  'login': 'เข้าสู่ระบบ', 'login-failed': 'เข้าสู่ระบบไม่สำเร็จ', 'view': 'ดูกล้อง', 'talk': 'พูดผ่านกล้อง',
  'device-add': 'เพิ่มอุปกรณ์', 'device-edit': 'แก้ไขอุปกรณ์', 'device-delete': 'ลบอุปกรณ์',
  'site-add': 'เพิ่มพื้นที่', 'site-edit': 'แก้ไขพื้นที่', 'site-delete': 'ลบพื้นที่',
  'user-add': 'เพิ่มผู้ใช้', 'user-edit': 'แก้ไขผู้ใช้', 'user-delete': 'ลบผู้ใช้',
  'password-change': 'เปลี่ยนรหัสผ่าน', 'settings': 'แก้ไขการตั้งค่า', 'hub-token-new': 'สร้างกุญแจเชื่อมต่อใหม่',
  'cam-down': 'กล้องมีปัญหา', 'rec-down': 'ไม่ได้บันทึกภาพ', 'site-down': 'พื้นที่ออฟไลน์', 'back': 'กลับมาใช้งานได้', 'gap': 'เครื่องหยุดทำงาน',
  'remote-admin': 'จัดการอุปกรณ์ในพื้นที่อื่น', 'playback': 'ดูย้อนหลัง', 'export': 'ดาวน์โหลดคลิป',
};

async function renderAudit() {
  setTitle('ประวัติการใช้งาน');
  const view = $('#view');
  let rows;
  try { rows = await api('/api/audit?limit=500'); } catch (e) { view.innerHTML = `<div class="empty-state">${esc(e.message)}</div>`; return; }
  if (!rows.length) { view.innerHTML = '<div class="empty-state">ยังไม่มีประวัติ</div>'; return; }
  view.innerHTML = `<div class="list" style="margin-top:8px">${rows.map(r => {
    const what = r.camera || r.device || r.target || r.action || (r.type === 'view' ? r.stream : '') || '';
    const where = r.siteName ? ` · ${r.siteName}` : '';
    return `<div class="item" style="cursor:default">
      <span class="dot ${/failed$|down$|^gap$/.test(r.type) ? 'off' : r.type === 'view' ? '' : 'on'}"></span>
      <span class="main">
        <div class="name">${esc(r.user || '-')} · ${esc(AUDIT_LABEL[r.type] || r.type)}${what ? ' · ' + esc(what) : ''}</div>
        <div class="meta">${esc(fmtTime(r.t))}${esc(where)}${r.ip ? ' · ' + esc(r.ip) : ''}</div>
      </span></div>`;
  }).join('')}</div>`;
}
