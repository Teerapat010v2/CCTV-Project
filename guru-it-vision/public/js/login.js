'use strict';
/* ------------------------------------------------------------ login */
/* language: Thai / English (see i18n.js) */
function langLinks() {
  return ['th', 'en'].map(l => `<button type="button" class="link-btn ${i18n.lang === l ? 'on' : ''}" data-lang="${l}">${l === 'th' ? 'ไทย' : 'English'}</button>`).join(' · ');
}
function bindLang(root) {
  root.querySelectorAll('[data-lang]').forEach(b => b.onclick = () => { if (b.dataset.lang !== i18n.lang) i18n.set(b.dataset.lang); });
}

async function renderLogin() {
  clearTimers();
  if (document.body.classList.contains('wall') && !document.fullscreenElement) setWall(false); // signed out while watching sideways
  let appName = 'GuruView';
  try { appName = (await fetch('/api/public').then(r => r.json())).appName; } catch { /* offline */ }
  document.title = appName;
  $('#root').innerHTML = `
    <div class="login">
      <aside class="login-hero">
        <img src="/icon.png" alt="">
        <h1>${esc(appName)}</h1>
        <p>ดูกล้องวงจรปิดทุกยี่ห้อจากที่เดียว ทั้งในเครือข่ายภายในและออนไลน์</p>
        <ul><li>ดูสด ย้อนหลัง และบันทึกอัตโนมัติ</li><li>AI ตรวจจับคน รถ สัตว์</li><li>หลายพื้นที่ หลายเซิร์ฟเวอร์ กำหนดสิทธิ์ได้</li></ul>
      </aside>
      <form autocomplete="on">
        <div class="brand"><h2>เข้าสู่ระบบ</h2><div class="muted">ใช้บัญชีที่ผู้ดูแลระบบสร้างให้</div></div>
        <label class="field"><span>ชื่อผู้ใช้</span>
          <input class="input" name="username" autocomplete="username" autocapitalize="none" required></label>
        <label class="field"><span>รหัสผ่าน</span>
          <input class="input" name="password" type="password" autocomplete="current-password" required></label>
        <div class="err" role="alert"></div>
        <button class="btn" type="submit">เข้าสู่ระบบ</button>
        <div class="lang-switch">${langLinks()}</div>
      </form>
    </div>`;
  const form = $('.login form');
  bindLang(form);
  form.username.focus();
  form.onsubmit = async e => {
    e.preventDefault();
    const btn = form.querySelector('button');
    btn.disabled = true;
    $('.err', form).textContent = '';
    try {
      await api('/api/login', { method: 'POST', body: formData(form) });
      await boot();
    } catch (err) {
      $('.err', form).textContent = err.message;
      btn.disabled = false;
    }
  };
}

/* ------------------------------------------------------------ install key */
function licenseWarning() {
  const l = state.me.license;
  if (!l || !l.expires || l.daysLeft > 15) return '';
  return `<a class="lic-warn" href="#/me/license"><span>รหัสใช้งานใกล้หมดอายุ ใช้ได้ถึงวันที่</span> <b>${esc(fmtDate(l.expires))}</b></a>`;
}

function licenseForm() {
  return `<form class="card" data-license>
      <label class="field"><span>รหัสใช้งานใหม่ (วางทั้งหมด)</span><input class="input" name="key" autocomplete="off" required></label>
      <div><button class="btn" type="submit">ใช้รหัสนี้</button></div>
    </form>`;
}

function bindLicenseForm(root) {
  const form = $('[data-license]', root);
  if (!form) return;
  form.onsubmit = async e => {
    e.preventDefault();
    try {
      await api('/api/license', { method: 'PUT', body: { key: form.key.value } });
      location.reload();
    } catch (err) { toast(err.message); }
  };
}

function renderExpired() {
  clearTimers();
  document.body.innerHTML = `<div class="lic-lock"><h1>รหัสใช้งานหมดอายุ</h1>
    <p>การบันทึกภาพยังทำงานต่อ ใส่รหัสใหม่เพื่อกลับมาดูภาพ</p>
    ${state.me.role === 'admin' ? licenseForm() : '<p>ติดต่อผู้ดูแลระบบเพื่อต่ออายุ</p>'}
    <button class="pill" data-out>ออกจากระบบ</button></div><div id="toast" role="status" aria-live="polite"></div>`;
  bindLicenseForm(document.body);
  $('[data-out]').onclick = async () => { await api('/api/logout', { method: 'POST' }).catch(() => {}); location.reload(); };
}
