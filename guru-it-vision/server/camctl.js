'use strict';
// Controls a camera over ONVIF so it can be set up from the web page instead of the camera's own
// site: stream settings (codec, resolution, fps, bitrate, I-frame interval), image settings
// (brightness, contrast, saturation, sharpness, day/night), clock, reboot and PTZ.
// ONVIF Media2 is used when the camera has it (the only way to see and set H.265), else Media1.
const { soap, tag, esc } = require('./deviceinfo');

const NS = {
  dev: 'http://www.onvif.org/ver10/device/wsdl',
  m1: 'http://www.onvif.org/ver10/media/wsdl',
  m2: 'http://www.onvif.org/ver20/media/wsdl',
  img: 'http://www.onvif.org/ver20/imaging/wsdl',
  ptz: 'http://www.onvif.org/ver20/ptz/wsdl',
  tt: 'http://www.onvif.org/ver10/schema',
};

class CamError extends Error {}

const faultText = b => tag(b, 'Text') || (String(b).match(/Subcode>\s*<[^>]*Value>([^<]+)/) || [])[1] || tag(b, 'Value');

// Calls one ONVIF operation; turns login and SOAP faults into readable errors.
async function rpc(d, where, inner, anon = false) {
  const r = await soap(where.host || d.host, where.port || 80, where.path, anon ? '' : d.user || '', anon ? '' : d.pass || '', inner);
  if (r.paused) {
    throw new CamError('หยุดลองล็อกอินกล้องนี้ชั่วคราว 5 นาที เพื่อไม่ให้กล้องล็อกบัญชี (กล้องปฏิเสธรหัสผ่านไปแล้ว) — เช็กรหัสผ่านที่ใส่ในระบบ ถ้ากล้องขึ้นว่าบัญชีถูกล็อก ให้รอ 3–5 นาที');
  }
  if (r.status === 401 || /NotAuthorized/i.test(r.body)) {
    throw new CamError('กล้องไม่ยอมรับชื่อผู้ใช้/รหัสผ่านทาง ONVIF — เช็กว่าเปิด ONVIF ในกล้อง และรหัสผ่านถูกต้อง');
  }
  if (r.status === 0) throw new CamError('ติดต่อกล้องไม่ได้');
  if (r.status !== 200 || /Fault>/i.test(r.body)) {
    throw new CamError(`กล้องปฏิเสธคำสั่ง: ${faultText(r.body) || 'HTTP ' + r.status}`);
  }
  return r.body;
}

const attr = (s, n) => (String(s).match(new RegExp(`\\b${n}="([^"]*)"`)) || [])[1];
// Elements named `name` (any namespace prefix): [{attrs, inner}].
const blocks = (xml, name) => [...String(xml).matchAll(new RegExp(`<(?:\\w+:)?${name}\\b([^>]*?)(?:/>|>([\\s\\S]*?)</(?:\\w+:)?${name}>)`, 'g'))]
  .map(m => ({ attrs: m[1] || '', inner: m[2] || '' }));
const num = (xml, name) => Number(tag(xml, name)) || 0;
const range = (xml, name) => { const b = blocks(xml, name)[0]; return b ? [num(b.inner, 'Min'), num(b.inner, 'Max')] : null; };
const normEnc = e => { const u = String(e).toUpperCase().replace('.', ''); return u === 'HEVC' ? 'H265' : u === 'MJPEG' ? 'JPEG' : u; };

// Which ONVIF services the camera offers, with their paths.
async function services(d) {
  const body = await rpc(d, { path: '/onvif/device_service' },
    `<GetServices xmlns="${NS.dev}"><IncludeCapability>false</IncludeCapability></GetServices>`, true);
  const out = {};
  for (const m of body.matchAll(/<(?:\w+:)?Namespace>([^<]+)<\/(?:\w+:)?Namespace>\s*<(?:\w+:)?XAddr>([^<]+)</g)) {
    try { const u = new URL(m[2]); out[m[1]] = { host: d.host, port: Number(u.port) || 80, path: u.pathname }; } catch { /* skip */ }
  }
  // shortcut: very old cameras list no services; guess the usual media path.
  if (!out[NS.m1] && !out[NS.m2]) out[NS.m1] = { host: d.host, port: 80, path: '/onvif/media_service' };
  return out;
}

// ---------------------------------------------------------------- video streams
async function readStreams(d, sv) {
  const v2 = !!sv[NS.m2];
  const body = await rpc(d, v2 ? sv[NS.m2] : sv[NS.m1], `<GetVideoEncoderConfigurations xmlns="${v2 ? NS.m2 : NS.m1}"/>`);
  return blocks(body, 'Configurations').map(({ attrs, inner }) => ({
    token: attr(attrs, 'token'),
    name: tag(inner, 'Name'),
    useCount: num(inner, 'UseCount') || 1,
    encoding: normEnc(tag(inner, 'Encoding')),
    width: num(inner, 'Width'), height: num(inner, 'Height'),
    fps: num(inner, 'FrameRateLimit'), bitrate: num(inner, 'BitrateLimit'),
    gop: v2 ? Number(attr(attrs, 'GovLength')) || 0 : num(inner, 'GovLength'),
    profile: v2 ? attr(attrs, 'Profile') || '' : tag(inner, 'H264Profile'),
    quality: tag(inner, 'Quality'),
  })).filter(s => s.token);
}

// What the camera allows for one stream: [{encoding, resolutions, fps:[min,max], bitrate, gop}].
async function streamOptions(d, sv, token) {
  const v2 = !!sv[NS.m2];
  const body = await rpc(d, v2 ? sv[NS.m2] : sv[NS.m1],
    `<GetVideoEncoderConfigurationOptions xmlns="${v2 ? NS.m2 : NS.m1}"><ConfigurationToken>${esc(token)}</ConfigurationToken></GetVideoEncoderConfigurationOptions>`);
  const resolutions = x => blocks(x, 'ResolutionsAvailable').map(b => [num(b.inner, 'Width'), num(b.inner, 'Height')]);
  if (v2) {
    return blocks(body, 'Options').map(({ attrs, inner }) => {
      const fps = (attr(attrs, 'FrameRatesSupported') || '').split(/\s+/).map(Number).filter(Boolean);
      const gop = (attr(attrs, 'GovLengthRange') || '').split(/\s+/).map(Number).filter(Boolean);
      return {
        encoding: normEnc(attr(attrs, 'Encoding') || ''), resolutions: resolutions(inner),
        fps: fps.length ? [Math.min(...fps), Math.max(...fps)] : null,
        bitrate: range(inner, 'BitrateRange'), gop: gop.length ? [gop[0], gop[gop.length - 1]] : null,
      };
    });
  }
  const h = blocks(body, 'H264')[0];
  return h ? [{ encoding: 'H264', resolutions: resolutions(h.inner), fps: range(h.inner, 'FrameRateRange'), bitrate: null, gop: range(h.inner, 'GovLengthRange') }] : [];
}

const MULTICAST = '<tt:Multicast><tt:Address><tt:Type>IPv4</tt:Type><tt:IPv4Address>0.0.0.0</tt:IPv4Address></tt:Address>' +
  '<tt:Port>0</tt:Port><tt:TTL>1</tt:TTL><tt:AutoStart>false</tt:AutoStart></tt:Multicast>';

// Changes some of encoding / width / height / fps / bitrate / gop of one stream, keeping the rest.
async function setStream(d, sv, token, ch) {
  const cur = (await readStreams(d, sv)).find(s => s.token === token);
  if (!cur) throw new CamError('ไม่พบสตรีมนี้ในกล้อง');
  const s = { ...cur };
  for (const k of ['encoding', 'width', 'height', 'fps', 'bitrate', 'gop']) {
    if (ch[k] == null || ch[k] === '') continue;
    s[k] = k === 'encoding' ? normEnc(ch[k]) : Math.round(Number(ch[k]));
    if (k !== 'encoding' && !(s[k] > 0)) throw new CamError(`ค่า ${k} ไม่ถูกต้อง`);
  }
  if (!['H264', 'H265', 'JPEG'].includes(s.encoding)) throw new CamError('รูปแบบภาพไม่รองรับ');
  const name = `<tt:Name>${esc(cur.name || token)}</tt:Name><tt:UseCount>${cur.useCount}</tt:UseCount><tt:Encoding>${s.encoding}</tt:Encoding>` +
    `<tt:Resolution><tt:Width>${s.width}</tt:Width><tt:Height>${s.height}</tt:Height></tt:Resolution>`;
  if (sv[NS.m2]) {
    const profile = s.encoding === cur.encoding && cur.profile ? cur.profile : 'Main';
    await rpc(d, sv[NS.m2], `<SetVideoEncoderConfiguration xmlns="${NS.m2}" xmlns:tt="${NS.tt}">` +
      `<Configuration token="${esc(token)}" GovLength="${s.gop || 50}" Profile="${esc(profile)}">${name}` +
      `<tt:RateControl ConstantBitRate="false"><tt:FrameRateLimit>${s.fps}</tt:FrameRateLimit><tt:BitrateLimit>${s.bitrate}</tt:BitrateLimit></tt:RateControl>` +
      `${MULTICAST}<tt:Quality>${cur.quality || 5}</tt:Quality></Configuration></SetVideoEncoderConfiguration>`);
    return;
  }
  if (s.encoding === 'H265') throw new CamError('กล้องรุ่นนี้ตั้งเป็น H.265 ผ่าน ONVIF ไม่ได้');
  await rpc(d, sv[NS.m1], `<SetVideoEncoderConfiguration xmlns="${NS.m1}" xmlns:tt="${NS.tt}"><Configuration token="${esc(token)}">${name}` +
    `<tt:Quality>${cur.quality || 5}</tt:Quality><tt:RateControl><tt:FrameRateLimit>${s.fps}</tt:FrameRateLimit><tt:EncodingInterval>1</tt:EncodingInterval>` +
    `<tt:BitrateLimit>${s.bitrate}</tt:BitrateLimit></tt:RateControl>` +
    (s.encoding === 'H264' ? `<tt:H264><tt:GovLength>${s.gop || 50}</tt:GovLength><tt:H264Profile>${esc(cur.profile || 'Main')}</tt:H264Profile></tt:H264>` : '') +
    `${MULTICAST}<tt:SessionTimeout>PT60S</tt:SessionTimeout></Configuration><ForcePersistence>true</ForcePersistence></SetVideoEncoderConfiguration>`);
}

// Browsers cannot play H.265: switch every stream that uses it to H.264.
async function setH264(d, sv) {
  const streams = await readStreams(d, sv);
  let changed = 0;
  for (const s of streams) if (s.encoding === 'H265') { await setStream(d, sv, s.token, { encoding: 'H264' }); changed++; }
  return { changed, already: streams.length - changed };
}

// ---------------------------------------------------------------- image settings
const IMG_KEYS = ['Brightness', 'ColorSaturation', 'Contrast', 'Sharpness'];

async function sourceToken(d, sv) {
  if (sv[NS.m1]) {
    const b = await rpc(d, sv[NS.m1], `<GetVideoSources xmlns="${NS.m1}"/>`).catch(() => '');
    const t = blocks(b, 'VideoSources')[0];
    if (t && attr(t.attrs, 'token')) return attr(t.attrs, 'token');
  }
  if (sv[NS.m2]) {
    const t = tag(await rpc(d, sv[NS.m2], `<GetVideoSourceConfigurations xmlns="${NS.m2}"/>`), 'SourceToken');
    if (t) return t;
  }
  throw new CamError('ไม่พบแหล่งภาพของกล้อง');
}

async function readImage(d, sv) {
  const where = sv[NS.img];
  if (!where) return null;
  const tok = esc(await sourceToken(d, sv));
  const [cur, opt] = await Promise.all([
    rpc(d, where, `<GetImagingSettings xmlns="${NS.img}"><VideoSourceToken>${tok}</VideoSourceToken></GetImagingSettings>`),
    rpc(d, where, `<GetOptions xmlns="${NS.img}"><VideoSourceToken>${tok}</VideoSourceToken></GetOptions>`).catch(() => ''),
  ]);
  const out = { values: {}, ranges: {}, irCut: tag(cur, 'IrCutFilter'), irCutModes: [...opt.matchAll(/<(?:\w+:)?IrCutFilterModes>([^<]+)</g)].map(m => m[1]) };
  for (const k of IMG_KEYS) {
    if (tag(cur, k) !== '') out.values[k] = Number(tag(cur, k));
    const r = range(opt, k);
    if (r) out.ranges[k] = r;
  }
  return out;
}

async function setImage(d, sv, ch) {
  const where = sv[NS.img];
  if (!where) throw new CamError('กล้องไม่มีบริการปรับภาพผ่าน ONVIF');
  const tok = esc(await sourceToken(d, sv));
  // elements must follow the schema order
  const parts = ['Brightness', 'ColorSaturation', 'Contrast', 'IrCutFilter', 'Sharpness']
    .filter(k => ch[k] != null && ch[k] !== '')
    .map(k => {
      const v = k === 'IrCutFilter' ? String(ch[k]) : Number(ch[k]);
      if (k === 'IrCutFilter' ? !/^(ON|OFF|AUTO)$/.test(v) : !Number.isFinite(v)) throw new CamError(`ค่า ${k} ไม่ถูกต้อง`);
      return `<tt:${k}>${v}</tt:${k}>`;
    });
  if (!parts.length) return;
  await rpc(d, where, `<SetImagingSettings xmlns="${NS.img}" xmlns:tt="${NS.tt}"><VideoSourceToken>${tok}</VideoSourceToken>` +
    `<ImagingSettings>${parts.join('')}</ImagingSettings><ForcePersistence>true</ForcePersistence></SetImagingSettings>`);
}

// ---------------------------------------------------------------- clock, reboot, PTZ
async function readTime(d) {
  const b = await rpc(d, { path: '/onvif/device_service' }, `<GetSystemDateAndTime xmlns="${NS.dev}"/>`, true);
  const u = blocks(b, 'UTCDateTime')[0];
  if (!u) return null;
  const t = Date.UTC(num(u.inner, 'Year'), num(u.inner, 'Month') - 1, num(u.inner, 'Day'), num(u.inner, 'Hour'), num(u.inner, 'Minute'), num(u.inner, 'Second'));
  return { cameraUtc: new Date(t).toISOString(), driftSec: Math.round((t - Date.now()) / 1000) };
}

function setTime(d) {
  const n = new Date();
  const p = (k, v) => `<tt:${k}>${v}</tt:${k}>`;
  return rpc(d, { path: '/onvif/device_service' }, `<SetSystemDateAndTime xmlns="${NS.dev}" xmlns:tt="${NS.tt}"><DateTimeType>Manual</DateTimeType>` +
    '<DaylightSavings>false</DaylightSavings><TimeZone><tt:TZ>ICT-7</tt:TZ></TimeZone><UTCDateTime>' +
    `<tt:Time>${p('Hour', n.getUTCHours())}${p('Minute', n.getUTCMinutes())}${p('Second', n.getUTCSeconds())}</tt:Time>` +
    `<tt:Date>${p('Year', n.getUTCFullYear())}${p('Month', n.getUTCMonth() + 1)}${p('Day', n.getUTCDate())}</tt:Date></UTCDateTime></SetSystemDateAndTime>`);
}

const reboot = d => rpc(d, { path: '/onvif/device_service' }, `<SystemReboot xmlns="${NS.dev}"/>`);

const PTZ_DIR = { left: [-0.5, 0, 0], right: [0.5, 0, 0], up: [0, 0.5, 0], down: [0, -0.5, 0], in: [0, 0, 0.5], out: [0, 0, -0.5] };

async function ptz(d, sv, dir) {
  const where = sv[NS.ptz];
  if (!where) throw new CamError('กล้องรุ่นนี้ไม่มี PTZ (หมุน/ซูม)');
  const media = sv[NS.m1] || sv[NS.m2];
  const body = await rpc(d, media, `<GetProfiles xmlns="${sv[NS.m1] ? NS.m1 : NS.m2}"/>`);
  const token = attr((blocks(body, 'Profiles')[0] || {}).attrs, 'token');
  if (!token) throw new CamError('ไม่พบโปรไฟล์ของกล้อง');
  if (dir === 'stop') return rpc(d, where, `<Stop xmlns="${NS.ptz}"><ProfileToken>${esc(token)}</ProfileToken><PanTilt>true</PanTilt><Zoom>true</Zoom></Stop>`);
  const v = PTZ_DIR[dir];
  if (!v) throw new CamError('คำสั่ง PTZ ไม่ถูกต้อง');
  return rpc(d, where, `<ContinuousMove xmlns="${NS.ptz}" xmlns:tt="${NS.tt}"><ProfileToken>${esc(token)}</ProfileToken>` +
    `<Velocity><tt:PanTilt x="${v[0]}" y="${v[1]}"/><tt:Zoom x="${v[2]}"/></Velocity></ContinuousMove>`);
}

// ---------------------------------------------------------------- network address and password
const devSvc = sv => sv[NS.dev] || { path: '/onvif/device_service' };
const ipOk = s => /^(\d{1,3})(\.\d{1,3}){3}$/.test(s) && s.split('.').every(n => Number(n) <= 255);

async function readNetwork(d, sv) {
  const b = await rpc(d, devSvc(sv), `<GetNetworkInterfaces xmlns="${NS.dev}"/>`);
  const ifc = blocks(b, 'NetworkInterfaces')[0];
  if (!ifc || !attr(ifc.attrs, 'token')) return null;
  const v4 = (blocks(ifc.inner, 'IPv4')[0] || {}).inner || '';
  const manual = (blocks(v4, 'Manual')[0] || {}).inner || '';
  const dhcpAddr = (blocks(v4, 'FromDHCP')[0] || {}).inner || '';
  const gw = await rpc(d, devSvc(sv), `<GetNetworkDefaultGateway xmlns="${NS.dev}"/>`).catch(() => '');
  return {
    token: attr(ifc.attrs, 'token'), dhcp: /<(?:\w+:)?DHCP>\s*true/i.test(v4),
    ip: tag(manual, 'Address') || tag(dhcpAddr, 'Address'), prefix: num(manual, 'PrefixLength') || num(dhcpAddr, 'PrefixLength') || 24,
    gateway: tag(gw, 'IPv4Address'),
  };
}

// Gives the camera a fixed IP. The camera usually drops the connection while it switches, so a lost
// answer after the command counts as done; the caller then checks the new address.
async function setNetwork(d, sv, c) {
  const ip = String(c.ip || '').trim();
  const gateway = String(c.gateway || '').trim();
  const prefix = Math.round(Number(c.prefix));
  if (!ipOk(ip) || !ipOk(gateway)) throw new CamError('IP หรือ Gateway ไม่ถูกต้อง');
  if (!(prefix >= 8 && prefix <= 30)) throw new CamError('ขนาดวง (prefix) ไม่ถูกต้อง');
  const cur = await readNetwork(d, sv);
  if (!cur) throw new CamError('อ่านการตั้งค่าเครือข่ายของกล้องไม่ได้');
  await rpc(d, devSvc(sv), `<SetNetworkDefaultGateway xmlns="${NS.dev}"><IPv4Address>${gateway}</IPv4Address></SetNetworkDefaultGateway>`);
  try {
    const r = await rpc(d, devSvc(sv), `<SetNetworkInterfaces xmlns="${NS.dev}" xmlns:tt="${NS.tt}"><InterfaceToken>${esc(cur.token)}</InterfaceToken>` +
      `<NetworkInterface><tt:Enabled>true</tt:Enabled><tt:IPv4><tt:Enabled>true</tt:Enabled><tt:Manual><tt:Address>${ip}</tt:Address>` +
      `<tt:PrefixLength>${prefix}</tt:PrefixLength></tt:Manual><tt:DHCP>false</tt:DHCP></tt:IPv4></NetworkInterface></SetNetworkInterfaces>`);
    if (/<(?:\w+:)?RebootNeeded>\s*true/i.test(r)) await reboot(d).catch(() => {});
  } catch (e) {
    if (!/ติดต่อกล้องไม่ได้/.test(e.message)) throw e;
  }
}

// Changes the password of the login this server uses (`d.user`).
async function setPassword(d, sv, pw) {
  if (!/^(?=.*[A-Za-z])(?=.*\d)[\x21-\x7e]{8,16}$/.test(pw)) throw new CamError('รหัสผ่านต้องยาว 8–16 ตัว มีตัวอักษรและตัวเลข (ห้ามเว้นวรรค)');
  const users = await rpc(d, devSvc(sv), `<GetUsers xmlns="${NS.dev}"/>`).catch(() => '');
  const me = blocks(users, 'User').find(u => tag(u.inner, 'Username') === d.user);
  const level = (me && tag(me.inner, 'UserLevel')) || 'Administrator';
  await rpc(d, devSvc(sv), `<SetUser xmlns="${NS.dev}" xmlns:tt="${NS.tt}"><User><tt:Username>${esc(d.user)}</tt:Username>` +
    `<tt:Password>${esc(pw)}</tt:Password><tt:UserLevel>${esc(level)}</tt:UserLevel></User></SetUser>`);
}

// A camera with no users yet may accept its first admin over ONVIF without a login (most brands
// refuse; they need their own activation tool). Returns true when it accepted.
async function createFirstUser(host, password) {
  try {
    await rpc({ host, user: '', pass: '' }, { path: '/onvif/device_service' },
      `<CreateUsers xmlns="${NS.dev}" xmlns:tt="${NS.tt}"><User><tt:Username>admin</tt:Username><tt:Password>${esc(password)}</tt:Password><tt:UserLevel>Administrator</tt:UserLevel></User></CreateUsers>`);
    return true;
  } catch { return false; }
}

// ---------------------------------------------------------------- entry points
/** Everything the settings page shows. A part the camera lacks or refuses comes back as `null` plus an error text. */
async function getAll(d) {
  const sv = await services(d);
  const wrap = async fn => { try { return [await fn(), '']; } catch (e) { return [null, e.message]; } };
  // One login first: if the camera refuses it, stop here instead of sending a burst of wrong logins.
  const [streams, streamsError] = await wrap(async () => {
    const list = await readStreams(d, sv);
    await Promise.all(list.map(async s => { s.options = await streamOptions(d, sv, s.token).catch(() => []); }));
    return list;
  });
  const time = (await wrap(() => readTime(d)))[0];
  if (streamsError && /ล็อกอิน|รหัสผ่าน/.test(streamsError)) return { streams: [], streamsError, image: null, imageError: '', time, network: null, ptz: false, media2: !!sv[NS.m2] };
  const [[image, imageError], [network]] = await Promise.all([wrap(() => readImage(d, sv)), wrap(() => readNetwork(d, sv))]);
  return { streams: streams || [], streamsError, image, imageError, time, network, ptz: !!sv[NS.ptz], media2: !!sv[NS.m2] };
}

/** @param act one of stream | image | time | reboot | ptz | h264 | network | password */
async function act(d, act, b = {}) {
  const sv = await services(d);
  switch (act) {
    case 'stream': return setStream(d, sv, String(b.token || ''), b);
    case 'h264': return setH264(d, sv);
    case 'image': return setImage(d, sv, b);
    case 'time': return setTime(d);
    case 'reboot': return reboot(d);
    case 'ptz': return ptz(d, sv, String(b.dir || ''));
    case 'network': return setNetwork(d, sv, b);
    case 'password': return setPassword(d, sv, String(b.password || ''));
    default: throw new CamError('คำสั่งไม่ถูกต้อง');
  }
}

module.exports = { getAll, act, createFirstUser, CamError };
