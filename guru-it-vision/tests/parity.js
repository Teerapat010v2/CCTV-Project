#!/usr/bin/env node
'use strict';
// Black-box API checks. Run the SAME file against the Node server and the Go server and diff the output:
//   node tests/parity.js http://127.0.0.1:18099 admin 'Admin-pass-1'  > node.txt
//   node tests/parity.js http://127.0.0.1:18098 admin 'Admin-pass-1'  > go.txt ;  diff node.txt go.txt
// Each line is "<name> <status> <stable shape of the body>". Values that differ per run (times, ids, tokens) are masked.
const [base, adminUser, adminPass] = process.argv.slice(2);
const http = require('node:http');
const net = require('node:net');
const u = new URL(base);

function req(method, path, { body, cookie, headers = {}, raw } = {}) {
  return new Promise((resolve, reject) => {
    const data = raw !== undefined ? raw : body !== undefined ? JSON.stringify(body) : undefined;
    const h = { ...headers };
    if (data !== undefined && !h['content-type']) h['content-type'] = 'application/json';
    if (cookie) h.cookie = cookie;
    const r = http.request({ host: u.hostname, port: u.port, method, path, headers: h }, res => {
      const chunks = [];
      res.on('data', c => chunks.push(c));
      res.on('end', () => resolve({ status: res.statusCode, headers: res.headers, text: Buffer.concat(chunks).toString('utf8') }));
    });
    r.on('error', e => resolve({ status: 0, headers: {}, text: '', error: e.code || e.message })); // a dropped connection is a result, not a crash
    r.setTimeout(20000, () => r.destroy(new Error('timeout')));
    if (data !== undefined) r.write(data);
    r.end();
  });
}

// body -> shape: objects keep keys (values masked unless short stable scalars), arrays show length + first item shape
function shape(v, depth = 0) {
  if (v === null) return 'null';
  if (Array.isArray(v)) return `[${v.length}${v.length && depth < 3 ? ':' + shape(v[0], depth + 1) : ''}]`;
  if (typeof v === 'object') return '{' + Object.keys(v).sort().map(k => `${k}=${depth < 3 ? shape(v[k], depth + 1) : '…'}`).join(',') + '}';
  if (typeof v === 'string') return v.length <= 60 && !/^giv_|^[A-Za-z0-9_-]{20,}$/.test(v) && !/\d{4}-\d\d-\d\dT/.test(v) ? JSON.stringify(v) : 'str';
  if (typeof v === 'number') return 'num';
  return String(v);
}
const out = [];
const rec = (name, r, extra = '') => {
  let s;
  if (r.error) s = 'connection-error';
  else try { s = shape(JSON.parse(r.text)); } catch { s = r.text.length ? `text(${r.headers['content-type'] || ''})` : 'empty'; }
  out.push(`${name} ${r.status} ${s}${extra ? ' ' + extra : ''}`);
};
const cookieOf = r => ((r.headers['set-cookie'] || [])[0] || '').split(';')[0];

(async () => {
  // ---- public / static
  rec('public', await req('GET', '/api/public'));
  const idx = await req('GET', '/');
  rec('index', idx, `ctype=${idx.headers['content-type']} csp=${!!idx.headers['content-security-policy']} xcto=${idx.headers['x-content-type-options']} xfo=${idx.headers['x-frame-options']}`);
  for (const p of ['/app.js', '/js/core.js', '/js/live.js', '/app.css', '/i18n.js', '/icon.png', '/index.html']) { const r = await req('GET', p); out.push(`static ${p} ${r.status} ${r.headers['content-type']} ${r.headers['cache-control']}`); }
  rec('manifest', await req('GET', '/manifest.webmanifest'));
  rec('static-404', await req('GET', '/nope.txt'));
  rec('static-traversal', await req('GET', '/..%2f..%2fpackage.json'));
  rec('static-badpct', await req('GET', '/%zz'));
  rec('static-post', await req('POST', '/app.js'));
  rec('ca-crt', await req('GET', '/ca.crt'));
  rec('updates-404', await req('GET', '/updates/nothing.json'));

  // ---- auth
  rec('me-anon', await req('GET', '/api/me'));
  rec('cameras-anon', await req('GET', '/api/cameras'));
  rec('login-empty', await req('POST', '/api/login', { body: {} }));
  rec('login-badjson', await req('POST', '/api/login', { raw: '{nope' }));
  rec('login-wrong', await req('POST', '/api/login', { body: { username: adminUser, password: 'wrong-password' } }));
  rec('login-nouser', await req('POST', '/api/login', { body: { username: 'nobody-here', password: 'whatever12' } }));
  const li = await req('POST', '/api/login', { body: { username: adminUser, password: adminPass } });
  rec('login-ok', li, `cookie=${/^giv_session=[^;]+$/.test(cookieOf(li))} flags=${(li.headers['set-cookie'] || [''])[0].replace(/giv_session=[^;]+/, 'X').replace(/Max-Age=\d+/, 'Max-Age=N')}`);
  const ck = cookieOf(li);
  rec('login-foreign-origin', await req('POST', '/api/login', { body: { username: adminUser, password: adminPass }, headers: { origin: 'http://evil.example' } }));
  rec('me', await req('GET', '/api/me', { cookie: ck }));
  rec('cookie-garbage', await req('GET', '/api/me', { cookie: 'giv_session=x.' + '%C3%A9'.repeat(43) }));
  rec('cookie-forged', await req('GET', '/api/me', { cookie: 'giv_session=eyJ1IjoiYWRtaW4ifQ.AAAA' }));
  rec('bearer-wrong', await req('GET', '/api/cameras', { headers: { authorization: 'Bearer giv_wrongwrongwrongwrongwrong' } }));
  rec('logout', await req('POST', '/api/logout'), `clear=${/Max-Age=0/.test((await req('POST', '/api/logout')).headers['set-cookie'] || '')}`);

  // ---- read-only admin endpoints
  for (const p of ['/api/sites', '/api/brands', '/api/devices', '/api/cameras', '/api/health', '/api/storage', '/api/ai', '/api/events?from=2024-01-01T00:00:00Z&to=2024-01-02T00:00:00Z',
    '/api/recordings?cam=cam_aaaaaaaa_1&from=2024-01-01T00:00:00Z&to=2024-01-02T00:00:00Z', '/api/pair-codes', '/api/connect', '/api/overview', '/api/update', '/api/hub-token', '/api/sites/admin', '/api/users', '/api/audit?limit=5', '/api/detect/zone?cam=x']) {
    rec('GET ' + p.split('?')[0] + (p.includes('?') ? '?' : ''), await req('GET', p, { cookie: ck }));
  }
  rec('events-badrange', await req('GET', '/api/events?from=x&to=y', { cookie: ck }));
  rec('recordings-badcam', await req('GET', '/api/recordings?cam=../../etc&from=2024-01-01T00:00:00Z&to=2024-01-02T00:00:00Z', { cookie: ck }));
  rec('recordings-file-bad', await req('GET', '/api/recordings/file?cam=cam_aaaaaaaa_1&name=../x.mp4', { cookie: ck }));
  rec('export-nothing', await req('GET', '/api/recordings/export?cam=cam_aaaaaaaa_1&from=2024-01-01T00:00:00Z&to=2024-01-01T00:10:00Z', { cookie: ck }));
  rec('thumb-bad', await req('GET', '/api/events/thumb?cam=x&name=y', { cookie: ck }));
  rec('stream-unknown', await req('GET', '/api/stream.m3u8?src=nothing', { cookie: ck }));
  rec('unknown-api', await req('GET', '/api/nothing-here', { cookie: ck }));
  rec('site-unknown', await req('GET', '/s/abcd1234/api/cameras', { cookie: ck }));
  rec('site-local-cameras', await req('GET', '/s/local/api/cameras', { cookie: ck }));
  rec('site-local-forbidden-path', await req('GET', '/s/local/api/users', { cookie: ck }));

  // ---- settings
  rec('settings-empty-name', await req('PUT', '/api/settings', { cookie: ck, body: { appName: '  ' } }));
  rec('settings-bad-url', await req('PUT', '/api/settings', { cookie: ck, body: { updateUrl: 'ftp://x' } }));
  rec('settings-ok', await req('PUT', '/api/settings', { cookie: ck, body: { siteName: 'Parity Site' } }));
  rec('settings-foreign-origin', await req('PUT', '/api/settings', { cookie: ck, body: { siteName: 'x' }, headers: { origin: 'http://evil.example' } }));
  rec('storage-bad', await req('PUT', '/api/storage', { cookie: ck, body: { retentionDays: 0, reserveGB: 5 } }));
  rec('storage-ok', await req('PUT', '/api/storage', { cookie: ck, body: { retentionDays: 14, reserveGB: 5 } }));
  rec('storage-after', await req('GET', '/api/storage', { cookie: ck }));
  rec('ai-bad-profile', await req('PUT', '/api/ai', { cookie: ck, body: { profile: 'nonsense' } }));
  rec('zone-bad', await req('PUT', '/api/detect/zone', { cookie: ck, body: { cam: 'cam_aaaaaaaa_1', zone: [[0, 0]] } }));

  // ---- users + roles
  rec('user-badname', await req('POST', '/api/users', { cookie: ck, body: { username: 'A', password: 'longenough1' } }));
  rec('user-shortpw', await req('POST', '/api/users', { cookie: ck, body: { username: 'viewer1', password: 'short' } }));
  rec('user-add', await req('POST', '/api/users', { cookie: ck, body: { username: 'viewer1', password: 'viewer-pass-1', role: 'viewer', sites: ['local', 'zzz'] } }));
  rec('user-dup', await req('POST', '/api/users', { cookie: ck, body: { username: 'viewer1', password: 'viewer-pass-1' } }));
  rec('user-list', await req('GET', '/api/users', { cookie: ck }));
  const vl = await req('POST', '/api/login', { body: { username: 'viewer1', password: 'viewer-pass-1' } });
  rec('viewer-login', vl);
  const vk = cookieOf(vl);
  rec('viewer-me', await req('GET', '/api/me', { cookie: vk }));
  rec('viewer-sites', await req('GET', '/api/sites', { cookie: vk }));
  rec('viewer-cameras', await req('GET', '/api/cameras', { cookie: vk }));
  for (const [m, p] of [['GET', '/api/users'], ['GET', '/api/devices'], ['GET', '/api/storage'], ['GET', '/api/audit'], ['GET', '/api/brands'], ['POST', '/api/devices/discover'], ['GET', '/api/hub-token'], ['PUT', '/api/settings'], ['GET', '/api/update'], ['GET', '/api/overview'], ['GET', '/api/ai']]) {
    rec(`viewer ${m} ${p}`, await req(m, p, { cookie: vk, body: m === 'GET' ? undefined : {} }));
  }
  rec('viewer-pw-wrong-current', await req('POST', '/api/me/password', { cookie: vk, body: { current: 'nope', password: 'another-pass-1' } }));
  const pw = await req('POST', '/api/me/password', { cookie: vk, body: { current: 'viewer-pass-1', password: 'another-pass-1' } });
  rec('viewer-pw-change', pw, `newcookie=${/giv_session=/.test(pw.headers['set-cookie'] || '')}`);
  rec('viewer-old-session', await req('GET', '/api/me', { cookie: vk }));
  rec('user-edit', await req('PUT', '/api/users/viewer1', { cookie: ck, body: { role: 'viewer', sites: [] } }));
  rec('user-self-delete', await req('DELETE', `/api/users/${adminUser}`, { cookie: ck }));
  rec('user-delete', await req('DELETE', '/api/users/viewer1', { cookie: ck }));
  rec('user-delete-missing', await req('DELETE', '/api/users/viewer1', { cookie: ck }));

  // ---- pairing / hub
  const pc = await req('POST', '/api/pair-codes', { cookie: ck, body: { name: 'Customer A' } });
  rec('pair-code-create', pc, `code=${/^[A-Z2-9]{4}-[A-Z2-9]{4}$/.test(JSON.parse(pc.text).code || '')}`);
  rec('pair-code-noname', await req('POST', '/api/pair-codes', { cookie: ck, body: {} }));
  rec('pair-bad', await req('POST', '/api/pair', { body: { code: 'AAAA-BBBB', token: 'giv_' + 'x'.repeat(30) } }));
  rec('pair-codes-list', await req('GET', '/api/pair-codes', { cookie: ck }));
  rec('hub-token-new-shape', await req('POST', '/api/hub-token', { cookie: ck }));
  const tok = JSON.parse((await req('GET', '/api/hub-token', { cookie: ck })).text).token;
  rec('hub-bearer-cameras', await req('GET', '/api/cameras', { headers: { authorization: 'Bearer ' + tok } }));
  rec('hub-bearer-me', await req('GET', '/api/me', { headers: { authorization: 'Bearer ' + tok } }));
  rec('hub-bearer-users', await req('GET', '/api/users', { headers: { authorization: 'Bearer ' + tok } }));
  rec('hub-bearer-devices', await req('GET', '/api/devices', { headers: { authorization: 'Bearer ' + tok } }));
  rec('site-add-bad-url', await req('POST', '/api/sites', { cookie: ck, body: { name: 'R', url: 'nope', token: 'giv_' + 'x'.repeat(30) } }));
  rec('site-add-bad-token', await req('POST', '/api/sites', { cookie: ck, body: { name: 'R', url: 'http://127.0.0.1:9', token: 'bad' } }));
  const sa = await req('POST', '/api/sites', { cookie: ck, body: { name: 'Remote R', url: 'http://127.0.0.1:9', token: 'giv_' + 'x'.repeat(30) } });
  rec('site-add', sa);
  const sid = (JSON.parse(sa.text) || {}).id;
  rec('site-test-down', await req('POST', '/api/sites/test', { cookie: ck, body: { name: 'R', url: 'http://127.0.0.1:9', token: 'giv_' + 'x'.repeat(30) } }));
  rec('site-proxy-down', await req('GET', `/s/${sid}/api/cameras`, { cookie: ck }));
  rec('site-delete', await req('DELETE', `/api/sites/${sid}`, { cookie: ck }));
  rec('connect-bad', await req('POST', '/api/connect', { cookie: ck, body: { hub: 'nope', code: 'x' } }));

  // ---- devices validation (no camera needed)
  rec('device-empty', await req('POST', '/api/devices', { cookie: ck, body: {} }));
  rec('device-unreachable', await req('POST', '/api/devices', { cookie: ck, body: { name: 'cam', brand: 'hikvision', host: '127.0.0.1', port: 9, user: 'admin', pass: 'x' } }));
  rec('device-test-unreachable', await req('POST', '/api/devices/test', { cookie: ck, body: { name: 'cam', brand: 'hikvision', host: '127.0.0.1', port: 9, user: 'admin', pass: 'x' } }));
  rec('device-missing', await req('PUT', '/api/devices/aaaaaaaa', { cookie: ck, body: { name: 'x' } }));
  rec('device-info-missing', await req('POST', '/api/devices/aaaaaaaa/info', { cookie: ck }));
  rec('device-camera-missing', await req('GET', '/api/devices/aaaaaaaa/camera', { cookie: ck }));
  rec('activate-badip', await req('POST', '/api/devices/activate', { cookie: ck, body: { ip: '8.8.8.8', password: 'Abcdef12' } }));
  rec('setip-badmac', await req('POST', '/api/devices/set-ip', { cookie: ck, body: { mac: 'zz', ip: '1.1.1.1', password: 'x' } }));
  rec('method-not-allowed', await req('DELETE', '/api/storage', { cookie: ck }));
  rec('big-body', await req('POST', '/api/users', { cookie: ck, raw: JSON.stringify({ username: 'x'.repeat(70000) }) }));

  // ---- websocket upgrade gate (no cookie / bad origin / bad src)
  const ws = (path, headers = {}) => new Promise(resolve => {
    const s = net.connect(Number(u.port), u.hostname, () => {
      const h = Object.entries({ Host: `${u.hostname}:${u.port}`, Upgrade: 'websocket', Connection: 'Upgrade', 'Sec-WebSocket-Key': 'dGhlIHNhbXBsZSBub25jZQ==', 'Sec-WebSocket-Version': '13', ...headers }).map(([k, v]) => `${k}: ${v}`).join('\r\n');
      s.write(`GET ${path} HTTP/1.1\r\n${h}\r\n\r\n`);
    });
    let got = '';
    s.on('data', d => { got += d; if (got.includes('\r\n')) s.destroy(); });
    s.on('close', () => resolve(got.split('\r\n')[0] || 'closed'));
    s.on('error', () => resolve('error'));
    setTimeout(() => { s.destroy(); }, 4000);
  });
  out.push('ws-anon ' + await ws('/api/ws?src=cam_aaaaaaaa_1_sub'));
  out.push('ws-garbage-cookie ' + await ws('/api/ws?src=x', { Cookie: 'giv_session=x.' + '%C3%A9'.repeat(43) }));
  out.push('ws-foreign-origin ' + await ws('/api/ws?src=x', { Cookie: ck, Origin: 'http://evil.example' }));
  out.push('ws-unknown-stream ' + await ws('/api/ws?src=cam_aaaaaaaa_1_sub', { Cookie: ck }));
  out.push('ws-bad-path ' + await ws('/api/nothing', { Cookie: ck }));
  out.push('ws-tunnel-noauth ' + await ws('/api/tunnel'));

  // ---- audit trail recorded the above
  const au = JSON.parse((await req('GET', '/api/audit?limit=1000', { cookie: ck })).text);
  out.push('audit-types ' + [...new Set(au.map(e => e.type))].sort().join(','));

  // ---- lockout: LAST, it locks this client for 5 minutes. 12 parallel wrong logins -> only 5 may be tried.
  const burst = await Promise.all(Array.from({ length: 12 }, () => req('POST', '/api/login', { body: { username: adminUser, password: 'bad-bad-bad' } })));
  const codes = burst.map(r => r.status).sort().join(',');
  out.push('lockout-burst ' + codes);
  rec('login-while-locked', await req('POST', '/api/login', { body: { username: adminUser, password: adminPass } }));

  console.log(out.join('\n'));
})().catch(e => { console.error('PARITY RUN FAILED:', e); process.exit(1); });
