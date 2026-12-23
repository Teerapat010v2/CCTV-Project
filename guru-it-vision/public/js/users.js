'use strict';
/* ------------------------------------------------------------ users (admin) */
const ROLE = { admin: 'ผู้ดูแลระบบ (ทุกพื้นที่)', viewer: 'ดูภาพอย่างเดียว' };

function siteNames(ids) {
  if (!ids || !ids.length) return 'ยังไม่ได้รับสิทธิ์พื้นที่ใด';
  if (ids.includes('*')) return 'ทุกพื้นที่';
  return ids.map(id => (state.sites.find(s => s.id === id) || {}).name || '?').join(', ');
}

async function renderUsers() {
  setTitle('ผู้ใช้');
  const view = $('#view');
  let list;
  try { [list] = await Promise.all([api('/api/users'), loadSites()]); } catch (e) { view.innerHTML = `<div class="empty-state">${esc(e.message)}</div>`; return; }
  view.innerHTML = `<div class="list" style="margin-top:8px">${list.map(u => `
      <button class="item" data-u="${esc(u.username)}">
        <span class="main"><div class="name">${esc(u.username)}${u.username === state.me.username ? ' <span class="tag">คุณ</span>' : ''}</div>
        <div class="meta">${u.role === 'admin' ? ROLE.admin : '<span>ดูภาพ</span>: ' + esc(siteNames(u.sites))}</div></span>
        <span class="chev">${ICON.chev}</span>
      </button>`).join('')}</div>
    <button class="fab" aria-label="เพิ่มผู้ใช้">${ICON.plus}</button>`;
  $('.fab', view).onclick = () => userForm(null);
  view.querySelectorAll('.item').forEach(b => b.onclick = () => userForm(list.find(u => u.username === b.dataset.u)));
}

function userForm(u) {
  const sites = (u && u.sites) || [];
  const all = sites.includes('*');
  const sheet = openSheet(`
    <form novalidate>
      ${sheetHeader(u ? u.username : 'เพิ่มผู้ใช้')}
      <div style="display:grid;gap:14px">
        ${u ? '' : '<label class="field"><span>ชื่อผู้ใช้</span><input class="input" name="username" autocapitalize="none" autocomplete="off" placeholder="a-z, 0-9"></label>'}
        <label class="field"><span>สิทธิ์</span><select class="input" name="role">
          ${Object.entries(ROLE).map(([k, v]) => `<option value="${k}" ${(u ? u.role : 'viewer') === k ? 'selected' : ''}>${v}</option>`).join('')}
        </select></label>
        <div class="field" data-sites><span>ดูภาพได้ที่พื้นที่</span>
          <label class="check"><input type="checkbox" value="*" ${all ? 'checked' : ''}> ทุกพื้นที่ (รวมพื้นที่ที่เพิ่มในอนาคต)</label>
          ${state.sites.map(s => `<label class="check"><input type="checkbox" value="${esc(s.id)}" ${all || sites.includes(s.id) ? 'checked' : ''}> ${esc(s.name)}</label>`).join('')}
        </div>
        <label class="field"><span>${u ? 'ตั้งรหัสผ่านใหม่ (เว้นว่าง = ไม่เปลี่ยน)' : 'รหัสผ่าน'}</span>
          <input class="input" name="password" type="password" autocomplete="new-password" placeholder="อย่างน้อย 8 ตัว"></label>
        <div class="note hidden" data-note></div>
      </div>
      <div class="actions">
        ${u && u.username !== state.me.username ? '<button type="button" class="btn danger left" data-del>ลบ</button>' : ''}
        <button type="submit" class="btn">บันทึก</button>
      </div>
    </form>`);
  const form = $('form', sheet);
  const showErr = m => noteSetter(sheet)(m, 'bad');
  const box = $('[data-sites]', sheet);
  const allBox = box.querySelector('input[value="*"]');
  const syncRole = () => box.classList.toggle('hidden', form.role.value === 'admin');
  const syncAll = () => box.querySelectorAll('input:not([value="*"])').forEach(i => { i.disabled = allBox.checked; if (allBox.checked) i.checked = true; });
  form.role.onchange = syncRole;
  allBox.onchange = syncAll;
  syncRole();
  syncAll();

  form.onsubmit = async e => {
    e.preventDefault();
    const v = formData(form);
    const picked = allBox.checked ? ['*'] : [...box.querySelectorAll('input:checked')].map(i => i.value);
    if (v.role === 'viewer' && !picked.length) return showErr('เลือกพื้นที่ที่ให้ดูได้อย่างน้อย 1 แห่ง');
    try {
      if (u) await api('/api/users/' + encodeURIComponent(u.username), { method: 'PUT', body: { role: v.role, sites: picked, password: v.password || undefined } });
      else await api('/api/users', { method: 'POST', body: { ...v, sites: picked } });
      closeSheet(); toast('บันทึกแล้ว'); renderUsers();
    } catch (err) { showErr(err.message); }
  };
  const del = $('[data-del]', sheet);
  if (del) del.onclick = async () => {
    if (!confirm(`ลบผู้ใช้ "${u.username}"?`)) return;
    try { await api('/api/users/' + encodeURIComponent(u.username), { method: 'DELETE' }); closeSheet(); toast('ลบแล้ว'); renderUsers(); }
    catch (err) { showErr(err.message); }
  };
}
