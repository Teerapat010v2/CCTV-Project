'use strict';
// Checks an RTSP URL really works: connects, sends DESCRIBE, answers the camera's Digest/Basic
// login challenge, and reports whether the username/password and stream path are right.
const net = require('node:net');
const tls = require('node:tls');
const crypto = require('node:crypto');

const md5 = s => crypto.createHash('md5').update(s).digest('hex');

function parseChallenges(headers) {
  const out = [];
  for (const [k, v] of headers) {
    if (k !== 'www-authenticate') continue;
    const scheme = v.split(/\s+/)[0].toLowerCase();
    const params = {};
    for (const m of v.matchAll(/(\w+)=(?:"([^"]*)"|([^,\s]*))/g)) params[m[1].toLowerCase()] = m[2] ?? m[3];
    out.push({ scheme, params });
  }
  return out;
}

function authHeader(ch, method, uri, user, pass) {
  if (ch.scheme === 'basic') return 'Basic ' + Buffer.from(`${user}:${pass}`).toString('base64');
  const { realm = '', nonce = '', qop, opaque, algorithm } = ch.params;
  const ha1 = md5(`${user}:${realm}:${pass}`);
  const ha2 = md5(`${method}:${uri}`);
  let h = `Digest username="${user}", realm="${realm}", nonce="${nonce}", uri="${uri}"`;
  if (qop && /auth/.test(qop)) {
    const nc = '00000001';
    const cnonce = crypto.randomBytes(8).toString('hex');
    h += `, response="${md5(`${ha1}:${nonce}:${nc}:${cnonce}:auth:${ha2}`)}", qop=auth, nc=${nc}, cnonce="${cnonce}"`;
  } else {
    h += `, response="${md5(`${ha1}:${nonce}:${ha2}`)}"`;
  }
  if (opaque) h += `, opaque="${opaque}"`;
  if (algorithm) h += `, algorithm=${algorithm}`;
  return h;
}

// Reads RTSP responses (status line + headers + optional body) off one socket.
function responseReader(sock) {
  let buf = Buffer.alloc(0);
  let waiting = null;
  const tryParse = () => {
    if (!waiting) return;
    const end = buf.indexOf('\r\n\r\n');
    if (end < 0) return;
    const head = buf.subarray(0, end).toString('latin1').split('\r\n');
    const headers = head.slice(1).map(l => { const i = l.indexOf(':'); return [l.slice(0, i).trim().toLowerCase(), l.slice(i + 1).trim()]; });
    const len = Number((headers.find(h => h[0] === 'content-length') || [])[1]) || 0;
    if (buf.length < end + 4 + len) return;
    const body = buf.subarray(end + 4, end + 4 + len).toString('latin1');
    buf = buf.subarray(end + 4 + len);
    const status = Number((head[0].match(/^RTSP\/\d\.\d\s+(\d{3})/) || [])[1]) || 0;
    const w = waiting;
    waiting = null;
    w.resolve({ status, headers, body });
  };
  sock.on('data', d => { buf = Buffer.concat([buf, d]); tryParse(); });
  return () => new Promise((resolve, reject) => { waiting = { resolve, reject }; tryParse(); });
}

/**
 * @returns {Promise<{result: 'ok'|'bad-password'|'not-found'|'unreachable'|'error', status?: number}>}
 */
function check(rtspUrl, timeout = 6000) {
  let u;
  try { u = new URL(rtspUrl); } catch { return Promise.resolve({ result: 'error' }); }
  if (!/^rtsps?:$/.test(u.protocol)) return Promise.resolve({ result: 'error' });
  const secure = u.protocol === 'rtsps:';
  let user, pass;
  try { user = decodeURIComponent(u.username); pass = decodeURIComponent(u.password); } catch { return Promise.resolve({ result: 'error' }); }
  const port = Number(u.port) || (secure ? 322 : 554);
  u.username = '';
  u.password = '';
  const uri = u.toString();

  return new Promise(resolve => {
    let done = false;
    const sock = secure
      ? tls.connect({ host: u.hostname, port, rejectUnauthorized: false })
      : net.connect({ host: u.hostname, port });
    let answered = false; // sent a login after the camera's 401
    const finish = r => { if (!done) { done = true; sock.destroy(); resolve(r); } };
    // Some cameras (UNV) stay silent or hang up on a wrong password instead of sending a second 401.
    const silent = r => finish(answered ? { result: 'bad-password' } : r);
    const timer = setTimeout(() => silent({ result: 'unreachable' }), timeout);
    sock.on('error', () => silent({ result: 'unreachable' }));
    sock.on('close', () => silent({ result: 'error' }));
    const next = responseReader(sock);
    const describe = (cseq, auth) => sock.write(
      `DESCRIBE ${uri} RTSP/1.0\r\nCSeq: ${cseq}\r\nAccept: application/sdp\r\nUser-Agent: GuruITVision\r\n` +
      (auth ? `Authorization: ${auth}\r\n` : '') + '\r\n');
    sock.once(secure ? 'secureConnect' : 'connect', async () => {
      try {
        describe(1);
        let r = await next();
        if (r.status === 401) {
          const chs = parseChallenges(r.headers);
          const ch = chs.find(c => c.scheme === 'digest') || chs.find(c => c.scheme === 'basic');
          if (!ch) return finish({ result: 'error', status: 401 });
          answered = true;
          describe(2, authHeader(ch, 'DESCRIBE', uri, user, pass));
          r = await next();
        }
        clearTimeout(timer);
        if (r.status === 200) return finish({ result: 'ok', status: 200, codec: videoCodec(r.body) });
        if (r.status === 401 || r.status === 403) return finish({ result: 'bad-password', status: r.status });
        if (r.status === 404) return finish({ result: 'not-found', status: 404 });
        return finish({ result: 'error', status: r.status });
      } catch {
        finish({ result: 'error' });
      }
    });
  });
}

// Video codec named in the SDP of a DESCRIBE answer: 'H264', 'H265', 'MJPEG' or ''.
function videoCodec(sdp) {
  const video = String(sdp || '').split(/\r?\nm=/).find(s => /^(m=)?video/i.test(s)) || '';
  const m = video.match(/a=rtpmap:\d+\s+([A-Za-z0-9.-]+)\//);
  if (m) {
    const c = m[1].toUpperCase();
    if (c === 'HEVC') return 'H265';
    if (c === 'JPEG') return 'MJPEG';
    return c;
  }
  return /video\s+\d+\s+RTP\/AVP\s+26\b/i.test(video) ? 'MJPEG' : '';
}

// Known stream paths of many brands, tried in order when the selected brand's path is not found.
const KNOWN_PATHS = [
  { label: 'Hikvision / HiLook', main: '/Streaming/Channels/101', sub: '/Streaming/Channels/102' },
  { label: 'Hikvision รุ่นเก่า / EZVIZ', main: '/h264/ch1/main/av_stream', sub: '/h264/ch1/sub/av_stream' },
  { label: 'EZVIZ', main: '/H.264', sub: '/H.264' },
  { label: 'Dahua / Imou / Amcrest', main: '/cam/realmonitor?channel=1&subtype=0', sub: '/cam/realmonitor?channel=1&subtype=1' },
  { label: 'Uniview', main: '/unicast/c1/s0/live', sub: '/unicast/c1/s1/live' },
  { label: 'Uniview (เฟิร์มแวร์เก่า)', main: '/media/video1', sub: '/media/video2' },
  { label: 'Reolink', main: '/h264Preview_01_main', sub: '/h264Preview_01_sub' },
  { label: 'Reolink (ใหม่)', main: '/Preview_01_main', sub: '/Preview_01_sub' },
  { label: 'TP-Link VIGI / Tapo', main: '/stream1', sub: '/stream2' },
  { label: 'Axis', main: '/axis-media/media.amp', sub: '/axis-media/media.amp?resolution=640x360' },
  { label: 'Foscam', main: '/videoMain', sub: '/videoSub' },
  { label: 'ทั่วไป (XMeye / Jovision)', main: '/11', sub: '/12' },
  { label: 'ทั่วไป', main: '/live/ch00_0', sub: '/live/ch00_1' },
  { label: 'ทั่วไป', main: '/live/main', sub: '/live/sub' },
  { label: 'ทั่วไป', main: '/ch0_0.h264', sub: '/ch0_1.h264' },
  { label: 'ทั่วไป', main: '/live', sub: '/live' },
  { label: 'ทั่วไป', main: '/', sub: '/' },
];

/**
 * Finds a working stream path on a camera. Stops at the first wrong-password answer so the
 * camera is not hammered with failed logins (a wrong path after a good login is harmless).
 * @param base e.g. "rtsp://user:pass@192.168.1.10:554"
 * @param preferMain path to try first (the chosen brand's), optional
 */
async function detect(base, preferMain, preferSub) {
  const list = [...KNOWN_PATHS];
  if (preferMain) list.unshift({ label: '', main: preferMain, sub: preferSub || preferMain });
  const tried = new Set();
  for (const p of list) {
    if (tried.has(p.main)) continue;
    tried.add(p.main);
    const r = await check(base + p.main);
    if (r.result === 'bad-password' || r.result === 'unreachable') return { result: r.result };
    if (r.result !== 'ok') continue;
    let sub = { result: 'ok', codec: r.codec };
    if (p.sub !== p.main) sub = await check(base + p.sub);
    return {
      result: 'ok', label: p.label,
      pathMain: p.main, pathSub: sub.result === 'ok' ? p.sub : p.main,
      codecMain: r.codec || '', codecSub: (sub.result === 'ok' ? sub.codec : r.codec) || '',
    };
  }
  return { result: 'not-found' };
}

module.exports = { check, detect, parseChallenges, authHeader };
