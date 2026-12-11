'use strict';
// Brand presets: how to build the RTSP (or ONVIF) source URL for each camera/NVR brand.
// Add a brand here and it appears in the "add device" form automatically.
const crypto = require('node:crypto');

const enc = encodeURIComponent;
const pad2 = n => String(n).padStart(2, '0');

function cred(d) {
  return d.user ? `${enc(d.user)}:${enc(d.pass || '')}@` : '';
}
function base(d, scheme = 'rtsp') {
  return `${scheme}://${cred(d)}${d.host}:${d.port}`;
}

const BRANDS = {
  auto: {
    label: 'ตรวจหาอัตโนมัติ (ทุกยี่ห้อ)',
    port: 554, multi: false, auto: true,
    main: d => `${base(d)}${d.pathMain || '/'}`,
    sub: d => `${base(d)}${d.pathSub || d.pathMain || '/'}`,
  },
  hikvision: {
    label: 'Hikvision / HiLook / HIKMICRO',
    port: 554, multi: true,
    main: (d, c) => `${base(d)}/Streaming/Channels/${c}01`,
    sub: (d, c) => `${base(d)}/Streaming/Channels/${c}02`,
  },
  dahua: {
    label: 'Dahua / Imou / Amcrest / Lorex',
    port: 554, multi: true,
    main: (d, c) => `${base(d)}/cam/realmonitor?channel=${c}&subtype=0`,
    sub: (d, c) => `${base(d)}/cam/realmonitor?channel=${c}&subtype=1`,
  },
  uniview: {
    label: 'Uniview (UNV)',
    port: 554, multi: true,
    main: (d, c) => `${base(d)}/unicast/c${c}/s0/live`,
    sub: (d, c) => `${base(d)}/unicast/c${c}/s1/live`,
  },
  reolink: {
    label: 'Reolink',
    port: 554, multi: true,
    main: (d, c) => `${base(d)}/h264Preview_${pad2(c)}_main`,
    sub: (d, c) => `${base(d)}/h264Preview_${pad2(c)}_sub`,
  },
  tplink: {
    label: 'TP-Link VIGI / Tapo',
    port: 554, multi: false,
    main: d => `${base(d)}/stream1`,
    sub: d => `${base(d)}/stream2`,
  },
  axis: {
    label: 'Axis',
    port: 554, multi: false,
    main: d => `${base(d)}/axis-media/media.amp`,
    sub: d => `${base(d)}/axis-media/media.amp?resolution=640x360`,
  },
  onvif: {
    label: 'ONVIF (ยี่ห้ออื่นที่รองรับ ONVIF)',
    port: 80, multi: false, portLabel: 'พอร์ต ONVIF / HTTP',
    main: d => base(d, 'onvif'),
    sub: d => base(d, 'onvif'),
  },
  custom: {
    label: 'กำหนด URL เอง (RTSP)',
    custom: true, multi: false,
    main: d => fill(d.urlMain, d),
    sub: d => fill(d.urlSub || d.urlMain, d),
  },
};

function fill(template, d) {
  return String(template)
    .replaceAll('{user}', enc(d.user || ''))
    .replaceAll('{pass}', enc(d.pass || ''));
}

function list() {
  return Object.entries(BRANDS).map(([id, b]) => ({
    id, label: b.label, port: b.port || null, multi: !!b.multi, custom: !!b.custom, auto: !!b.auto, portLabel: b.portLabel || 'พอร์ต RTSP',
  }));
}

// RTSP base ("rtsp://user:pass@host:port") and the brand's own channel-1 paths, for path detection.
function rtspParts(d) {
  const b = BRANDS[d.brand];
  if (!b || b.custom || d.brand === 'onvif') return null;
  const root = base(d);
  const strip = u => (u.startsWith(root) ? u.slice(root.length) : '');
  return { base: root, main: b.auto ? '' : strip(b.main(d, 1)), sub: b.auto ? '' : strip(b.sub(d, 1)) };
}

function channelCount(d) {
  const b = BRANDS[d.brand];
  return b && b.multi ? Math.max(1, d.channels | 0) : 1;
}

function url(d, channel, kind) {
  const b = BRANDS[d.brand];
  if (!b) throw new Error('unknown brand ' + d.brand);
  return (kind === 'sub' ? b.sub : b.main)(d, channel);
}

// Viewing streams never open the camera's speaker channel; only the talk stream does.
function viewSource(src) {
  return /^rtsps?:/i.test(src) && !src.includes('#') ? src + '#backchannel=0' : src;
}

// go2rtc source(s) used to speak through a 2-way camera.
function talkSources(d, channel) {
  const main = url(d, channel, 'main');
  // Hikvision takes sound through its web API (ISAPI), next to the normal video stream.
  if (main.includes('/Streaming/Channels/') && channelCount(d) === 1 && d.host) {
    return [viewSource(url(d, channel, 'sub')), `isapi://${cred(d)}${d.host}:80/`];
  }
  // Dahua wants its ONVIF form of the address for 2-way sound.
  if (main.includes('/cam/realmonitor')) return [main + '&unicast=true&proto=Onvif'];
  return [main]; // ONVIF Profile T cameras
}

// host/port used for the reachability (online) check
function target(d) {
  if (!BRANDS[d.brand]?.custom) return { host: d.host, port: d.port };
  try {
    const u = new URL(String(d.urlMain).replace('{user}', 'u').replace('{pass}', 'p'));
    const def = { 'rtsp:': 554, 'rtsps:': 322, 'http:': 80, 'https:': 443 }[u.protocol] || 554;
    return { host: u.hostname, port: Number(u.port) || def };
  } catch {
    return null;
  }
}

// ---- validation of user input -----------------------------------------
const HOST_RE = /^(?=.{1,253}$)[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?$/;
const URL_RE = /^(rtsp|rtsps|http|https|onvif):\/\/[^\s"'<>\\]+$/i;

function text(v, max) {
  return String(v ?? '').replace(/[\u0000-\u001f]/g, '').trim().slice(0, max);
}
function bad(msg) {
  const e = new Error(msg);
  e.status = 400;
  throw e;
}

function normalize(input, prev) {
  const brand = String(input.brand || '');
  const b = BRANDS[brand];
  if (!b) bad('กรุณาเลือกยี่ห้อ');
  const name = text(input.name, 60);
  if (!name) bad('กรุณาใส่ชื่ออุปกรณ์');

  const d = {
    id: prev?.id || crypto.randomBytes(4).toString('hex'),
    name,
    site: text(input.site, 60) || 'ทั่วไป',
    brand,
    enabled: input.enabled !== false,
    record: input.record !== false,
    detect: input.detect !== false,
    recordQuality: input.recordQuality === 'sub' ? 'sub' : 'main',
    user: text(input.user, 64),
    pass: input.pass === undefined || input.pass === '' ? (prev?.pass || '') : String(input.pass).slice(0, 128),
  };

  if (b.custom) {
    const main = text(input.urlMain, 500);
    const sub = text(input.urlSub, 500);
    if (!URL_RE.test(main)) bad('URL หลักต้องขึ้นต้นด้วย rtsp:// (หรือ rtsps://, http://, onvif://)');
    if (sub && !URL_RE.test(sub)) bad('URL ย่อยไม่ถูกต้อง');
    d.urlMain = main;
    d.urlSub = sub;
    d.channels = 1;
  } else {
    const host = text(input.host, 253);
    if (!HOST_RE.test(host)) bad('IP หรือชื่อโฮสต์ไม่ถูกต้อง');
    const port = Number(input.port || b.port);
    if (!Number.isInteger(port) || port < 1 || port > 65535) bad('พอร์ตต้องเป็นตัวเลข 1–65535');
    const ch = Number(input.channels || 1);
    if (b.multi && (!Number.isInteger(ch) || ch < 1 || ch > 64)) bad('จำนวนช่องต้องเป็น 1–64');
    d.host = host;
    d.port = port;
    d.channels = b.multi ? ch : 1;
    if (b.auto) {
      const pm = text(input.pathMain, 200);
      const ps = text(input.pathSub, 200);
      const ok = p => !p || PATH_RE.test(p);
      if (!ok(pm) || !ok(ps)) bad('รูปแบบ path ของสตรีมไม่ถูกต้อง');
      // Keep the path found earlier when the form doesn't send one (and host/port didn't change).
      const same = prev && prev.brand === 'auto' && prev.host === host && prev.port === port;
      d.pathMain = pm || (same ? prev.pathMain || '' : '');
      d.pathSub = ps || (same ? prev.pathSub || '' : '');
    }
  }
  return d;
}

const PATH_RE = /^\/[^\s"'<>\\]{0,199}$/;

module.exports = { viewSource, talkSources, list, channelCount, url, target, normalize, rtspParts };
