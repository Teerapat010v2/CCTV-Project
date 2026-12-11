'use strict';
// Diagnoses why a camera refuses ONVIF logins: tries each login method and prints what the camera
// answered. The password is typed here (hidden) and never printed or stored.
//   node tools/onvif-diag.js 192.168.78.51 admin
const readline = require('node:readline');
const { soap, tag } = require('../server/deviceinfo');

const [host, user = 'admin'] = process.argv.slice(2);
if (!host) { console.log('usage: node tools/onvif-diag.js <camera-ip> [username]'); process.exit(1); }

function askPassword() {
  if (process.env.GIV_DIAG_PASS) return Promise.resolve(process.env.GIV_DIAG_PASS);
  return new Promise(resolve => {
    const rl = readline.createInterface({ input: process.stdin, output: process.stdout, terminal: true });
    rl._writeToOutput = s => { if (s.includes('Password')) process.stdout.write(s); };
    rl.question('Password for ' + user + ': ', p => { rl.close(); process.stdout.write('\n'); resolve(p); });
  });
}

const sub = b => (String(b).match(/Subcode>\s*<[^>]*Value>([^<]+)/) || [])[1];
const short = r => `HTTP ${r.status}` + (r.status === 200 ? '' : ` — ${tag(r.body, 'Text') || sub(r.body) || tag(r.body, 'Value') || r.body.replace(/\s+/g, ' ').slice(0, 120) || '(empty answer)'}`);

const http = require('node:http');
const crypto = require('node:crypto');
const raw = (path, body, headers = {}) => new Promise(resolve => {
  const q = http.request({ host, port: 80, method: 'POST', path, timeout: 6000, headers: { 'content-type': 'application/soap+xml; charset=utf-8', 'content-length': Buffer.byteLength(body), ...headers } },
    res => { let b = ''; res.on('data', c => { b += c; }); res.on('end', () => resolve({ status: res.statusCode, body: b, headers: res.headers })); });
  q.on('error', e => resolve({ status: 0, body: String(e.message), headers: {} }));
  q.on('timeout', () => q.destroy());
  q.end(body);
});
const INNER = '<GetDeviceInformation xmlns="http://www.onvif.org/ver10/device/wsdl"/>';
const WSSE = 'http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-';

// Tries other ways of presenting the same login, to find the one this camera accepts.
async function variants(host, user, pass) {
  const t = await raw('/onvif/device_service', '<?xml version="1.0"?><s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><GetSystemDateAndTime xmlns="http://www.onvif.org/ver10/device/wsdl"/></s:Body></s:Envelope>');
  const grab = name => { const m = t.body.match(new RegExp('<(?:[\\w.-]+:)?' + name + '\\b[^>]*>([\\s\\S]*?)</(?:[\\w.-]+:)?' + name + '>')); return m ? m[1] : ''; };
  const n = (s, k) => Number((s.match(new RegExp('<(?:[\\w.-]+:)?' + k + '>(\\d+)<')) || [])[1]);
  const at = s => s && Date.UTC(n(s, 'Year'), n(s, 'Month') - 1, n(s, 'Day'), n(s, 'Hour'), n(s, 'Minute'), n(s, 'Second'));
  const camUtc = at(grab('UTCDateTime'));
  const camLocal = at(grab('LocalDateTime'));
  console.log('\nCamera clock (UTC):', camUtc ? new Date(camUtc).toISOString() : '(not readable)', ' timezone:', grab('TZ') || '-', ' dst:', grab('DaylightSavings') || '-');
  console.log('Other login formats tried on GetDeviceInformation:\n');
  const env = (header) => '<?xml version="1.0" encoding="UTF-8"?><s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope">' + header + '<s:Body>' + INNER + '</s:Body></s:Envelope>';
  const wsse = (type, created, withNonce = true) => {
    const nonce = crypto.randomBytes(16);
    const pw = type === 'digest' ? crypto.createHash('sha1').update(Buffer.concat([nonce, Buffer.from(created + pass)])).digest('base64') : pass;
    return '<s:Header><Security s:mustUnderstand="1" xmlns="' + WSSE + 'wssecurity-secext-1.0.xsd"><UsernameToken><Username>' + user + '</Username>' +
      '<Password Type="' + WSSE + 'username-token-profile-1.0#' + (type === 'digest' ? 'PasswordDigest' : 'PasswordText') + '">' + pw + '</Password>' +
      (withNonce ? '<Nonce EncodingType="' + WSSE + 'soap-message-security-1.0#Base64Binary">' + nonce.toString('base64') + '</Nonce>' : '') +
      (created ? '<Created xmlns="' + WSSE + 'wssecurity-utility-1.0.xsd">' + created + '</Created>' : '') + '</UsernameToken></Security></s:Header>';
  };
  const iso = ms => new Date(ms).toISOString();
  const skewed = camUtc ? iso(Date.now() + (camUtc - Date.now())) : iso(Date.now());
  const tries = [
    ['WS-Security digest, camera UTC clock   ', env(wsse('digest', skewed))],
    ['WS-Security digest, real current time  ', env(wsse('digest', iso(Date.now())))],
    ['WS-Security digest, camera LOCAL clock ', env(wsse('digest', camLocal ? iso(camLocal) : iso(Date.now())))],
    ['WS-Security digest, no milliseconds    ', env(wsse('digest', skewed.replace(/\.\d+Z$/, 'Z')))],
    ['WS-Security plain password, camera UTC ', env(wsse('text', skewed))],
    ['WS-Security plain password, no nonce   ', env(wsse('text', '', false))],
  ];
  for (const [label, body] of tries) console.log(label, '→', short(await raw('/onvif/device_service', body)));
  const basic = await raw('/onvif/device_service', env(''), { authorization: 'Basic ' + Buffer.from(user + ':' + pass).toString('base64') });
  console.log('HTTP Basic                              ', '→', short(basic));
  const ch = await raw('/onvif/device_service', env(''));
  console.log('HTTP Digest challenge                    →', ch.status, String(ch.headers['www-authenticate'] || '').slice(0, 100));
}

(async () => {
  const pass = await askPassword();
  const ns = { dev: 'http://www.onvif.org/ver10/device/wsdl', m1: 'http://www.onvif.org/ver10/media/wsdl', m2: 'http://www.onvif.org/ver20/media/wsdl', img: 'http://www.onvif.org/ver20/imaging/wsdl' };
  const tests = [
    ['device_service  GetDeviceInformation', '/onvif/device_service', `<GetDeviceInformation xmlns="${ns.dev}"/>`],
    ['device_service  GetUsers            ', '/onvif/device_service', `<GetUsers xmlns="${ns.dev}"/>`],
    ['device_service  GetNetworkInterfaces', '/onvif/device_service', `<GetNetworkInterfaces xmlns="${ns.dev}"/>`],
    ['media (v1)      GetProfiles         ', '/onvif/media', `<GetProfiles xmlns="${ns.m1}"/>`],
    ['media (v1)      GetVideoSources     ', '/onvif/media', `<GetVideoSources xmlns="${ns.m1}"/>`],
    ['media2          GetVideoEncoderConf ', '/onvif/media2', `<GetVideoEncoderConfigurations xmlns="${ns.m2}"/>`],
    ['media2          GetVideoSourceConf  ', '/onvif/media2', `<GetVideoSourceConfigurations xmlns="${ns.m2}"/>`],
    ['imaging         GetImagingSettings  ', '/onvif/imaging', null],
  ];
  console.log(`\nCamera ${host}, user "${user}". Each line is what the camera answered (200 = login accepted):\n`);
  let token = '';
  for (const [label, path, inner] of tests) {
    let body = inner;
    if (!body) {
      if (!token) { console.log(label, '→ skipped (no video source token)'); continue; }
      body = `<GetImagingSettings xmlns="${ns.img}"><VideoSourceToken>${token}</VideoSourceToken></GetImagingSettings>`;
    }
    const r = await soap(host, 80, path, user, pass, body);
    console.log(label, '→', short(r));
    if (/VideoSources/.test(label) && r.status === 200) token = (r.body.match(/VideoSources[^>]*token="([^"]+)"/) || [])[1] || '';
  }
  await variants(host, user, pass);
  console.log('\nIf every line is HTTP 400 "Sender not Authorized": in the camera web page open Setup → Network → Integration (ONVIF),');
  console.log('make sure ONVIF is enabled, and create/use an ONVIF user there (some UNV firmware keeps ONVIF users separate).');
})();
