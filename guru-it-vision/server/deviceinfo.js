'use strict';
// Reads a camera's identity (manufacturer, model, serial, firmware, MAC) and stream settings.
// Called only after an RTSP login with the same username/password has succeeded, so it does not
// add failed-login attempts. Tries, in order: Hikvision ISAPI, Dahua CGI, ONVIF.
const http = require('node:http');
const crypto = require('node:crypto');
const { parseChallenges, authHeader } = require('./rtsp');

function request(host, port, method, path, user, pass, body, headers = {}) {
  const once = auth => new Promise(resolve => {
    const req = http.request({
      host, port, method, path, timeout: 5000,
      headers: { ...headers, ...(auth ? { authorization: auth } : {}), ...(body ? { 'content-length': Buffer.byteLength(body) } : {}) },
    }, res => {
      const chunks = [];
      let size = 0;
      res.on('data', c => { size += c.length; if (size < 512 * 1024) chunks.push(c); });
      // 'close' also covers a body that stalls until the timeout destroys the request
      const done = () => resolve({ status: res.statusCode, headers: res.headers, body: Buffer.concat(chunks).toString('utf8') });
      res.on('end', done);
      res.on('close', done);
      res.on('error', done);
    });
    req.on('timeout', () => req.destroy());
    req.on('error', () => resolve({ status: 0, headers: {}, body: '' }));
    if (body) req.write(body);
    req.end();
  });
  return once(null).then(r => {
    if (r.status !== 401 || !user) return r;
    const raw = [].concat(r.headers['www-authenticate'] || []).map(v => ['www-authenticate', v]);
    const chs = parseChallenges(raw);
    const ch = chs.find(c => c.scheme === 'digest') || chs.find(c => c.scheme === 'basic');
    if (!ch) return r;
    return once(authHeader(ch, method, path, user, pass));
  });
}

const tag = (xml, name) => {
  const m = String(xml).match(new RegExp(`<(?:[\\w.-]+:)?${name}[^>]*>([^<]*)</(?:[\\w.-]+:)?${name}>`, 'i'));
  return m ? m[1].trim() : '';
};
const clean = o => Object.fromEntries(Object.entries(o).filter(([, v]) => v !== '' && v != null && v !== 0));

// ---------------------------------------------------------------- Hikvision / HiLook / EZVIZ (ISAPI)
async function hikStream(host, port, user, pass, ch) {
  const r = await request(host, port, 'GET', `/ISAPI/Streaming/channels/${ch}`, user, pass);
  if (r.status !== 200) return null;
  const w = Number(tag(r.body, 'videoResolutionWidth'));
  const h = Number(tag(r.body, 'videoResolutionHeight'));
  const fps = Number(tag(r.body, 'maxFrameRate')) / 100 || 0;
  const kbps = Number(tag(r.body, 'vbrUpperCap')) || Number(tag(r.body, 'constantBitRate')) || 0;
  return clean({
    resolution: w && h ? `${w}×${h}` : '',
    fps: fps ? Math.round(fps * 10) / 10 : 0,
    codec: tag(r.body, 'videoCodecType').replace('H.', 'H'),
    bitrateKbps: kbps,
    bitrateMode: tag(r.body, 'videoQualityControlType'),
    gop: Number(tag(r.body, 'GovLength')) || 0, // frames between key frames: live view waits up to this long
  });
}

async function hikvision(host, port, user, pass) {
  const r = await request(host, port, 'GET', '/ISAPI/System/deviceInfo', user, pass);
  if (r.status === 401) return { authFailed: true };
  if (r.status !== 200 || !/<DeviceInfo/i.test(r.body)) return null;
  const [main, sub] = await Promise.all([hikStream(host, port, user, pass, 101), hikStream(host, port, user, pass, 102)]);
  return clean({
    source: 'Hikvision ISAPI',
    manufacturer: tag(r.body, 'manufacturer') || 'Hikvision',
    model: tag(r.body, 'model'),
    serial: tag(r.body, 'serialNumber'),
    firmware: [tag(r.body, 'firmwareVersion'), tag(r.body, 'firmwareReleasedDate')].filter(Boolean).join(' '),
    mac: tag(r.body, 'macAddress'),
    deviceName: tag(r.body, 'deviceName'),
    deviceType: tag(r.body, 'deviceType'),
    hardware: tag(r.body, 'hardwareVersion'),
    main, sub,
  });
}

// ---------------------------------------------------------------- Dahua / Imou / Amcrest (CGI)
const kv = body => Object.fromEntries(String(body).split(/\r?\n/).map(l => l.split('=')).filter(p => p.length >= 2).map(([k, ...v]) => [k.trim(), v.join('=').trim()]));

async function dahua(host, port, user, pass) {
  const sys = await request(host, port, 'GET', '/cgi-bin/magicBox.cgi?action=getSystemInfo', user, pass);
  if (sys.status === 401) return { authFailed: true };
  if (sys.status !== 200 || !/serialNumber|deviceType/i.test(sys.body)) return null;
  const [sw, vendor, name] = await Promise.all([
    request(host, port, 'GET', '/cgi-bin/magicBox.cgi?action=getSoftwareVersion', user, pass),
    request(host, port, 'GET', '/cgi-bin/magicBox.cgi?action=getVendor', user, pass),
    request(host, port, 'GET', '/cgi-bin/magicBox.cgi?action=getMachineName', user, pass),
  ]);
  const s = kv(sys.body);
  return clean({
    source: 'Dahua CGI',
    manufacturer: kv(vendor.body).vendor || 'Dahua',
    model: s.deviceType,
    serial: s.serialNumber,
    firmware: kv(sw.body).version,
    deviceName: kv(name.body).name,
    hardware: s.hardwareVersion,
  });
}

// ---------------------------------------------------------------- ONVIF (most other brands)
const esc = s => String(s).replace(/[<>&'"]/g, c => `&#${c.charCodeAt(0)};`);

// SOAP envelope with a WS-Security digest login, as ONVIF cameras expect. `skewMs` is how far the
// camera's clock is from ours: the login only counts when its timestamp matches the camera's clock.
function envelope(user, pass, inner, skewMs = 0) {
  let header = '';
  if (user) {
    const nonce = crypto.randomBytes(16);
    const created = new Date(Date.now() + skewMs).toISOString();
    const digest = crypto.createHash('sha1').update(Buffer.concat([nonce, Buffer.from(created + pass)])).digest('base64');
    header = '<s:Header><Security s:mustUnderstand="1" xmlns="http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-wssecurity-secext-1.0.xsd">' +
      `<UsernameToken><Username>${esc(user)}</Username>` +
      `<Password Type="http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-username-token-profile-1.0#PasswordDigest">${digest}</Password>` +
      `<Nonce EncodingType="http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-soap-message-security-1.0#Base64Binary">${nonce.toString('base64')}</Nonce>` +
      `<Created xmlns="http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-wssecurity-utility-1.0.xsd">${created}</Created>` +
      '</UsernameToken></Security></s:Header>';
  }
  return `<?xml version="1.0" encoding="UTF-8"?><s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope">${header}<s:Body>${inner}</s:Body></s:Envelope>`;
}
const SOAP_HEADERS = { 'content-type': 'application/soap+xml; charset=utf-8' };

// Camera clock minus ours in ms, read without logging in (the time call is public). Cached 10 min.
const skews = new Map();
async function clockSkew(host, port) {
  const hit = skews.get(host);
  if (hit && Date.now() - hit.at < 600000) return hit.ms;
  let ms = 0;
  const r = await request(host, port, 'POST', '/onvif/device_service', null, null,
    envelope('', '', '<GetSystemDateAndTime xmlns="http://www.onvif.org/ver10/device/wsdl"/>'), SOAP_HEADERS);
  const u = r.body.match(/<(?:\w+:)?UTCDateTime\b[^>]*>([\s\S]*?)<\/(?:\w+:)?UTCDateTime>/);
  if (u) {
    const n = k => Number(tag(u[1], k));
    const t = Date.UTC(n('Year'), n('Month') - 1, n('Day'), n('Hour'), n('Minute'), n('Second'));
    if (t) ms = t - Date.now();
  }
  skews.set(host, { ms, at: Date.now() });
  return ms;
}

// After a camera refuses a login, stop trying that login for a while: cameras lock the account after
// a few wrong attempts (UNV: 3 minutes, longer each time), and one wrong password can cost several.
const refused = new Map();
const PAUSE_MS = 5 * 60 * 1000;

async function soap(host, port, path, user, pass, inner) {
  const key = `${host}|${user}|${pass}`;
  if (user && Date.now() - (refused.get(key) || 0) < PAUSE_MS) {
    return { status: 401, headers: {}, body: 'NotAuthorized', paused: true };
  }
  const skew = user ? await clockSkew(host, port) : 0;
  let r = await request(host, port, 'POST', path, user, pass, envelope(user, pass, inner, skew), SOAP_HEADERS);
  // Some cameras (UNV) refuse the WS-Security login but accept HTTP Digest: try that before giving up.
  if (user && (r.status === 400 || r.status === 401) && /NotAuthorized/i.test(r.body)) {
    const dg = await request(host, port, 'POST', path, user, pass, envelope('', '', inner), SOAP_HEADERS);
    if (dg.status === 200) return dg;
    refused.set(key, Date.now());
  }
  return r;
}

async function onvif(host, port, user, pass) {
  const r = await soap(host, port, '/onvif/device_service', user, pass, '<GetDeviceInformation xmlns="http://www.onvif.org/ver10/device/wsdl"/>');
  if (r.status !== 200 || !/GetDeviceInformationResponse/i.test(r.body)) return null;
  return clean({
    source: 'ONVIF',
    manufacturer: tag(r.body, 'Manufacturer'),
    model: tag(r.body, 'Model'),
    serial: tag(r.body, 'SerialNumber'),
    firmware: tag(r.body, 'FirmwareVersion'),
    hardware: tag(r.body, 'HardwareId'),
  });
}

/**
 * @param d device ({ host, user, pass, brand }) ; httpPort defaults to 80
 * @returns info object (may be {} when nothing answered)
 */
async function read(d, { httpPort = 80, onvifPort = 80, hint = '' } = {}) {
  const user = d.user || '';
  const pass = d.pass || '';
  const host = d.host;
  if (!host) return {};
  const dahuaFirst = d.brand === 'dahua' || /dahua|imou|amcrest/i.test(hint);
  const order = dahuaFirst ? [dahua, hikvision] : [hikvision, dahua];
  for (const fn of order) {
    const r = await fn(host, httpPort, user, pass).catch(() => null);
    if (r && r.authFailed) return {}; // web password differs from RTSP: stop, don't risk a lockout
    if (r) return { ...r, fetchedAt: new Date().toISOString() };
  }
  const o = await onvif(host, onvifPort, user, pass).catch(() => null);
  return o ? { ...o, fetchedAt: new Date().toISOString() } : {};
}

/**
 * Sets the first password of a factory-fresh Hikvision/HiLook camera (it has none until "activated").
 * Works only when the server can reach the camera's IP.
 * @returns {'ok'|'already'|'unreachable'|'refused'}
 */
async function activateHikvision(host, password, port = 80) {
  const st = await request(host, port, 'GET', '/SDK/activateStatus', null, null);
  if (st.status === 0) return 'unreachable';
  if (/<Activated>\s*true/i.test(st.body)) return 'already';
  const body = '<?xml version="1.0" encoding="UTF-8"?><ActivateInfo version="2.0" xmlns="http://www.isapi.org/ver20/XMLSchema">' +
    `<password>${esc(password)}</password></ActivateInfo>`;
  for (const path of ['/ISAPI/System/activate', '/SDK/activate']) {
    const r = await request(host, port, 'PUT', path, null, null, body, { 'content-type': 'application/xml' });
    if (r.status === 200 && !/<statusCode>(?!1<)/i.test(r.body)) return 'ok';
  }
  return 'refused';
}

module.exports = { read, soap, tag, esc, activateHikvision };
