'use strict';
/* ------------------------------------------------------------ player (go2rtc web component) */
let playerReady = null;
function loadPlayer() {
  if (!playerReady) {
    playerReady = import('/go2rtc/video-stream.js')
      .then(() => customElements.whenDefined('video-stream'))
      .catch(e => { playerReady = null; throw e; });
  }
  return playerReady;
}

const PROBLEM_TEXT = {
  'bad-password': 'รหัสผ่านกล้องไม่ถูกต้อง',
  'not-found': 'ไม่พบช่องภาพ — เช็กยี่ห้อหรือจำนวนช่อง',
  offline: 'กล้องออฟไลน์ / เชื่อมต่อไม่ได้',
};
const NO_VIDEO_TEXT = 'ยังไม่มีภาพ — ถ้ากล้องตั้งเป็น H.265 ให้กด SD หรือตั้งกล้องเป็น H.264';

// Can this browser play H.265? (Safari and some Chrome/Edge builds can; most Windows browsers can't.)
const CAN_HEVC = (() => {
  const t = 'video/mp4; codecs="hvc1.1.6.L153.B0"';
  try {
    return !!((window.ManagedMediaSource && window.ManagedMediaSource.isTypeSupported(t)) ||
      (window.MediaSource && window.MediaSource.isTypeSupported(t)));
  } catch { return false; }
})();

// Picks the stream to play: an H.265 main stream falls back to the H.264 sub stream when needed.
function pickStream(cam, quality) {
  const codec = k => (k === 'main' ? cam.codecMain : cam.codecSub) || '';
  let q = quality;
  if (q === 'main' && codec('main') === 'H265' && !CAN_HEVC && codec('sub') && codec('sub') !== 'H265') q = 'sub';
  return { q, unplayable: codec(q) === 'H265' && !CAN_HEVC };
}
const HEVC_TEXT = 'กล้องส่งภาพแบบ H.265 ซึ่งเบราว์เซอร์นี้เล่นไม่ได้ — ตั้งกล้องเป็น H.264 หรือดูผ่าน Safari / iPhone';

function playIn(container, cam, quality) {
  const { q, unplayable } = pickStream(cam, quality);
  if (unplayable) {
    container.insertAdjacentHTML('beforeend', `<div class="tile-msg bad"><div>⚠ ${HEVC_TEXT}</div></div>`);
    return Promise.resolve();
  }
  return mountPlayer(container, `${cam.id}_${q}`);
}

function problemHtml(problem) {
  const fix = state.me && state.me.role === 'admin' && problem !== 'offline' ? '<br><small>แก้ไขได้ที่แท็บอุปกรณ์</small>' : '';
  return `<div class="tile-msg bad"><div>⚠ ${esc(PROBLEM_TEXT[problem] || problem)}${fix}</div></div>`;
}

// If no picture arrives within 12 s, say so instead of leaving a black box.
function watchVideo(container, el) {
  setTimeout(() => {
    if (!el.isConnected) return;
    const v = el.querySelector('video') || el.video;
    if (v && v.readyState >= 2) return;
    if (!container.querySelector('.tile-msg')) container.insertAdjacentHTML('beforeend', `<div class="tile-msg" data-novideo>${NO_VIDEO_TEXT}</div>`);
    if (v) v.addEventListener('playing', () => container.querySelector('[data-novideo]')?.remove(), { once: true });
  }, 12000);
}

function mountPlayer(container, streamName, siteId = state.siteId) {
  return loadPlayer().then(() => {
    const el = document.createElement('video-stream');
    el.mode = siteId === 'local' ? 'webrtc,mse,hls,mjpeg' : 'mse,hls,mjpeg'; // WebRTC media cannot cross the hub
    el.background = false;
    el.src = new URL(`${siteBase(siteId)}/api/ws?src=${encodeURIComponent(streamName)}`, location.href).toString();
    container.prepend(el);
    requestAnimationFrame(() => {
      if (el.video) { el.video.controls = false; el.video.muted = true; el.video.playsInline = true; }
    });
    watchVideo(container, el);
    return el;
  }).catch(() => {
    container.insertAdjacentHTML('afterbegin', '<div class="tile-msg">เชื่อมต่อระบบสตรีมไม่ได้</div>');
  });
}
