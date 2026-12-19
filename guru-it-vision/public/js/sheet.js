'use strict';
/* ------------------------------------------------------------ sheet helper */
function openSheet(html) {
  closeSheet();
  const o = document.createElement('div');
  o.className = 'overlay';
  o.innerHTML = `<div class="sheet" role="dialog" aria-modal="true">${html}</div>`;
  o.addEventListener('click', e => { if (e.target === o) closeSheet(); });
  document.body.append(o);
  o.querySelector('[data-close]')?.addEventListener('click', closeSheet);
  return o.querySelector('.sheet');
}
function closeSheet() {
  document.querySelectorAll('.overlay').forEach(o => o.remove());
}
document.addEventListener('keydown', e => { if (e.key === 'Escape') closeSheet(); });

function sheetHeader(title) {
  return `<header><h2>${esc(title)}</h2><button type="button" class="icon-btn" data-close aria-label="ปิด">${ICON.close}</button></header>`;
}

function noteSetter(sheet) {
  const note = $('[data-note]', sheet);
  return (text, cls) => { note.textContent = text; note.className = 'note ' + (cls || ''); };
}
