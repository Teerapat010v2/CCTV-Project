'use strict';
/* ------------------------------------------------------------ sheet helper */
let sheetOpener = null; // what had the focus before the dialog opened
let sheetsUnder = []; // dialogs that opened the current one, for its back button
function openSheet(html) {
  const under = document.querySelector('.overlay');
  if (under) { sheetsUnder.push(under); under.remove(); }
  else sheetOpener = document.activeElement;
  const o = document.createElement('div');
  o.className = 'overlay';
  o.innerHTML = `<div class="sheet" role="dialog" aria-modal="true" tabindex="-1">${html}</div>`;
  o.addEventListener('click', e => { if (e.target === o) closeSheet(); });
  document.body.append(o);
  o.querySelector('[data-close]')?.addEventListener('click', closeSheet);
  const sheet = o.querySelector('.sheet');
  if (sheetsUnder.length) {
    sheet.querySelector('header')?.insertAdjacentHTML('afterbegin', `<button type="button" class="icon-btn" data-sheet-back title="กลับ" aria-label="กลับ">${ICON.back}</button>`);
    sheet.querySelector('[data-sheet-back]')?.addEventListener('click', backSheet);
  }
  const title = sheet.querySelector('h2');
  if (title) { title.id = 'sheet-title'; sheet.setAttribute('aria-labelledby', 'sheet-title'); }
  sheet.focus({ preventScroll: true }); // the dialog itself, so a phone keyboard does not pop up; Tab reaches the first field
  return sheet;
}
function backSheet() {
  document.querySelector('.overlay')?.remove();
  const o = sheetsUnder.pop();
  if (!o) return;
  document.body.append(o);
  const sheet = o.querySelector('.sheet');
  sheet.dispatchEvent(new Event('sheet-back'));
  sheet.focus({ preventScroll: true });
}
function closeSheet() {
  sheetsUnder = [];
  const was = document.querySelector('.overlay');
  document.querySelectorAll('.overlay').forEach(o => o.remove());
  if (was && sheetOpener && sheetOpener.isConnected) sheetOpener.focus({ preventScroll: true });
  sheetOpener = null;
}
// Tab and Shift+Tab wrap inside an open dialog
function trapTab(e) {
  const sheet = document.querySelector('.overlay .sheet');
  if (!sheet) return;
  const items = [...sheet.querySelectorAll('a[href], button:not([disabled]), input:not([disabled]):not([type="hidden"]), select:not([disabled]), textarea:not([disabled])')].filter(x => x.offsetParent !== null);
  if (!items.length) { e.preventDefault(); sheet.focus(); return; }
  const first = items[0], last = items[items.length - 1], at = document.activeElement;
  if (e.shiftKey && (at === first || at === sheet)) { e.preventDefault(); last.focus(); }
  else if (!e.shiftKey && at === last) { e.preventDefault(); first.focus(); }
}
document.addEventListener('keydown', e => {
  if (e.key === 'Escape') closeSheet();
  else if (e.key === 'Tab') trapTab(e);
});

function sheetHeader(title) {
  return `<header><h2>${esc(title)}</h2><button type="button" class="icon-btn" data-close aria-label="ปิด">${ICON.close}</button></header>`;
}

function noteSetter(sheet) {
  const note = $('[data-note]', sheet);
  return (text, cls) => { note.textContent = text; note.className = 'note ' + (cls || ''); };
}
