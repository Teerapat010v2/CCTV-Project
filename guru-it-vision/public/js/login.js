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
  let appName = 'Guru IT Vision';
  try { appName = (await fetch('/api/public').then(r => r.json())).appName; } catch { /* offline */ }
  document.title = appName;
  $('#root').innerHTML = `
    <div class="login">
      <aside class="login-hero">
        <img src="/icon.svg" alt="">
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
