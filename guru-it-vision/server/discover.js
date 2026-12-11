'use strict';
// Find cameras/NVRs on the local network, three ways at once:
//   1. ONVIF WS-Discovery (most brands, when ONVIF is enabled)
//   2. Hikvision SADP (Hikvision/HiLook answer even with ONVIF off; also reports "not activated")
//   3. A quick TCP scan of the server's own subnet(s) for RTSP port 554 (any brand)
// Then a brand is guessed from what answered.
const dgram = require('node:dgram');
const net = require('node:net');
const os = require('node:os');
const crypto = require('node:crypto');
const http = require('node:http');

const MCAST = '239.255.255.250';

function uuid() {
  return crypto.randomUUID();
}

function tag(xml, name) {
  const m = xml.match(new RegExp(`<(?:\\w+:)?${name}[^>]*>([^<]*)</(?:\\w+:)?${name}>`, 'i'));
  return m ? m[1].trim() : '';
}

function lanAddresses() {
  const out = [];
  for (const list of Object.values(os.networkInterfaces())) {
    for (const a of list || []) if (a.family === 'IPv4' && !a.internal) out.push(a.address);
  }
  return out;
}

// Multicast leaves through one interface at a time, so send the probe out of each LAN interface.
function sendEachInterface(sock, msg, port) {
  const addrs = lanAddresses();
  if (!addrs.length) return sock.send(msg, port, MCAST, () => {});
  for (const a of addrs) {
    try {
      sock.setMulticastInterface(a);
      sock.send(msg, port, MCAST, () => {});
    } catch { /* interface may have gone away */ }
  }
}

// ---------------------------------------------------------------- ONVIF WS-Discovery
function onvifDiscovery(timeout = 2500) {
  return new Promise(resolve => {
    const found = new Map();
    let sock;
    try { sock = dgram.createSocket({ type: 'udp4', reuseAddr: true }); } catch { return resolve(found); }
    const msg = Buffer.from(
      '<?xml version="1.0" encoding="UTF-8"?>' +
      '<e:Envelope xmlns:e="http://www.w3.org/2003/05/soap-envelope" xmlns:w="http://schemas.xmlsoap.org/ws/2004/08/addressing" ' +
      'xmlns:d="http://schemas.xmlsoap.org/ws/2005/04/discovery" xmlns:dn="http://www.onvif.org/ver10/network/wsdl">' +
      `<e:Header><w:MessageID>uuid:${uuid()}</w:MessageID><w:To e:mustUnderstand="true">urn:schemas-xmlsoap-org:ws:2005:04:discovery</w:To>` +
      '<w:Action e:mustUnderstand="true">http://schemas.xmlsoap.org/ws/2005/04/discovery/Probe</w:Action></e:Header>' +
      '<e:Body><d:Probe><d:Types>dn:NetworkVideoTransmitter</d:Types></d:Probe></e:Body></e:Envelope>');
    sock.on('error', () => {});
    sock.on('message', (buf, rinfo) => {
      const xml = buf.toString('utf8');
      const scopes = tag(xml, 'Scopes').split(/\s+/).map(s => { try { return decodeURIComponent(s); } catch { return s; } });
      const scope = key => (scopes.find(s => s.includes(`/${key}/`)) || '').split(`/${key}/`)[1] || '';
      const xaddr = tag(xml, 'XAddrs').split(/\s+/).find(a => a.includes(rinfo.address)) || tag(xml, 'XAddrs').split(/\s+/)[0] || '';
      let onvifPort = 80;
      try { onvifPort = Number(new URL(xaddr).port) || 80; } catch { /* keep 80 */ }
      found.set(rinfo.address, { ip: rinfo.address, name: scope('name'), model: scope('hardware'), onvifPort });
    });
    sock.bind(0, () => {
      const probe = () => sendEachInterface(sock, msg, 3702);
      probe();
      setTimeout(probe, 400);
    });
    setTimeout(() => { try { sock.close(); } catch { /* closed */ } resolve(found); }, timeout);
  });
}

// ---------------------------------------------------------------- Hikvision SADP
function sadpDiscovery(timeout = 2500) {
  return new Promise(resolve => {
    const found = new Map();
    let sock;
    try { sock = dgram.createSocket({ type: 'udp4', reuseAddr: true }); } catch { return resolve(found); }
    const msg = Buffer.from(`<?xml version="1.0" encoding="utf-8"?><Probe><Uuid>${uuid().toUpperCase()}</Uuid><Types>inquiry</Types></Probe>`);
    sock.on('error', () => {});
    sock.on('message', buf => {
      const xml = buf.toString('utf8');
      if (!/<ProbeMatch/i.test(xml)) return;
      const ip = tag(xml, 'IPv4Address');
      if (!net.isIPv4(ip)) return;
      found.set(ip, {
        ip,
        model: tag(xml, 'DeviceDescription') || tag(xml, 'DeviceType'),
        httpPort: Number(tag(xml, 'HttpPort')) || 80,
        activated: !/false/i.test(tag(xml, 'Activated') || 'true'),
        channels: Number(tag(xml, 'DigitalChannelNum')) || Number(tag(xml, 'AnalogChannelNum')) || 0,
        serial: tag(xml, 'DeviceSN'),
        mac: tag(xml, 'MAC'),
        firmware: tag(xml, 'SoftwareVersion'),
      });
    });
    // SADP answers go to the multicast group on port 37020, so we must listen there.
    sock.bind(37020, () => {
      for (const ifc of lanAddresses()) {
        try { sock.addMembership(MCAST, ifc); } catch { /* best effort */ }
      }
      const probe = () => sendEachInterface(sock, msg, 37020);
      probe();
      setTimeout(probe, 400);
    });
    setTimeout(() => { try { sock.close(); } catch { /* closed */ } resolve(found); }, timeout);
  });
}

// ---------------------------------------------------------------- Dahua DHIP (UDP 37810)
// Dahua/Imou/Amcrest cameras answer this even when their IP is on another subnet
// (e.g. the factory default 192.168.1.108).
const DH_MCAST = '239.255.255.251';
function dhipDiscovery(timeout = 2500) {
  return new Promise(resolve => {
    const found = new Map();
    let sock;
    try { sock = dgram.createSocket({ type: 'udp4', reuseAddr: true }); } catch { return resolve(found); }
    const body = Buffer.from(JSON.stringify({ method: 'DHDiscover.search', params: { mac: '', uni: 1 } }));
    const head = Buffer.alloc(32);
    head.writeUInt32LE(0x20, 0);
    head.write('DHIP', 4, 'latin1');
    head.writeUInt32LE(0, 8); // session
    head.writeUInt32LE(2, 12); // request id
    head.writeUInt32LE(body.length, 16);
    head.writeUInt32LE(body.length, 24);
    const msg = Buffer.concat([head, body]);
    sock.on('error', () => {});
    sock.on('message', buf => {
      const i = buf.indexOf('{');
      if (i < 0) return;
      let j;
      try { j = JSON.parse(buf.subarray(i).toString('utf8').replace(/\0+$/, '')); } catch { return; }
      const info = j && j.params && j.params.deviceInfo;
      if (!info) return;
      const ip = info.IPv4Address && info.IPv4Address.IPAddress;
      if (!net.isIPv4(ip || '')) return;
      found.set(ip, {
        ip,
        model: info.DeviceType || '',
        serial: info.SerialNo || '',
        mac: info.Mac || '',
        firmware: info.Version || '',
        vendor: info.Vendor || '',
        mask: (info.IPv4Address && info.IPv4Address.SubnetMask) || '',
        gateway: (info.IPv4Address && info.IPv4Address.DefaultGateway) || '',
      });
    });
    sock.bind(37810, () => {
      for (const ifc of lanAddresses()) {
        try { sock.addMembership(DH_MCAST, ifc); } catch { /* best effort */ }
      }
      try { sock.setBroadcast(true); } catch { /* ignore */ }
      const probe = () => {
        for (const a of lanAddresses().length ? lanAddresses() : [null]) {
          try { if (a) sock.setMulticastInterface(a); sock.send(msg, 37810, DH_MCAST, () => {}); } catch { /* ignore */ }
        }
        try { sock.send(msg, 37810, '255.255.255.255', () => {}); } catch { /* ignore */ }
      };
      probe();
      setTimeout(probe, 400);
    });
    setTimeout(() => { try { sock.close(); } catch { /* closed */ } resolve(found); }, timeout);
  });
}

// Change a Dahua camera's IP over the same UDP protocol ConfigTool uses. It works while the camera is on
// another subnet. The camera's reply is unreliable, so success is checked by finding the camera again
// at its new address. Several payload layouts exist across firmware generations, so each is tried in turn.
function dhipPacket(obj, id) {
  const body = Buffer.from(JSON.stringify(obj));
  const head = Buffer.alloc(32);
  head.writeUInt32LE(0x20, 0);
  head.write('DHIP', 4, 'latin1');
  head.writeUInt32LE(id, 12);
  head.writeUInt32LE(body.length, 16);
  head.writeUInt32LE(body.length, 24);
  return Buffer.concat([head, body]);
}
async function dhipSetIp({ mac, ip, mask, gateway, user, password }) {
  const net4 = { IPAddress: ip, SubnetMask: mask, DefaultGateway: gateway, DhcpEnable: false };
  const base = { mac, uni: 1, userName: user, password };
  const variants = [
    { ...base, Network: net4 },
    { ...base, Network: { eth0: net4 } },
    { ...base, Network: { ...net4, DnsServers: [gateway] } },
  ];
  const sock = dgram.createSocket({ type: 'udp4', reuseAddr: true });
  sock.on('error', () => {});
  await new Promise(r => sock.bind(37810, r));
  try { sock.setBroadcast(true); } catch { /* ignore */ }
  try {
    for (const [n, params] of variants.entries()) {
      const msg = dhipPacket({ method: 'DHDiscover.setConfig', params }, 10 + n);
      for (const a of lanAddresses().length ? lanAddresses() : [null]) {
        try { if (a) sock.setMulticastInterface(a); sock.send(msg, 37810, DH_MCAST, () => {}); } catch { /* ignore */ }
      }
      try { sock.send(msg, 37810, '255.255.255.255', () => {}); } catch { /* ignore */ }
      await new Promise(r => setTimeout(r, 2500));
      const seen = await dhipDiscovery(2500);
      if ((seen.get(ip) || {}).mac && seen.get(ip).mac.toLowerCase() === mac.toLowerCase()) return true;
    }
  } finally { try { sock.close(); } catch { /* closed */ } }
  return false;
}

// Dahua web interface fingerprint: the login challenge names the serial ("Login to 4K0123..."), and the
// server banner is "DVRDVS-Webs" / "Webs". Finds Dahua/Imou/Amcrest/Lorex even with RTSP and DHIP blocked.
function dahuaHttp(ip, port = 80, timeout = 1500) {
  return new Promise(resolve => {
    const done = v => { clearTimeout(timer); rq.destroy(); resolve(v); };
    const rq = http.get({ host: ip, port, path: '/cgi-bin/magicBox.cgi?action=getSystemInfo', timeout, agent: false }, res => {
      const auth = String(res.headers['www-authenticate'] || '');
      const server = String(res.headers.server || '');
      res.resume();
      const m = auth.match(/realm="Login to ([^"]*)"/i);
      done(m || /DVRDVS-Webs|Dahua/i.test(server) || (/Webs/.test(server) && /digest/i.test(auth)) ? { serial: m ? m[1] : '' } : null);
    });
    const timer = setTimeout(() => done(null), timeout + 500);
    rq.on('timeout', () => done(null));
    rq.on('error', () => done(null));
  });
}

// ---------------------------------------------------------------- TCP scan
function tcpOpen(host, port, timeout = 700) {
  return new Promise(resolve => {
    const s = net.connect({ host, port });
    const done = ok => { s.destroy(); resolve(ok); };
    s.setTimeout(timeout, () => done(false));
    s.once('connect', () => done(true));
    s.once('error', () => done(false));
  });
}

async function pool(items, size, fn) {
  const out = [];
  let i = 0;
  await Promise.all(Array.from({ length: Math.min(size, items.length) }, async () => {
    while (i < items.length) {
      const idx = i++;
      out[idx] = await fn(items[idx]);
    }
  }));
  return out;
}

const ipToInt = ip => ip.split('.').reduce((a, b) => (a << 8) + Number(b), 0) >>> 0;
const intToIp = n => [n >>> 24, (n >>> 16) & 255, (n >>> 8) & 255, n & 255].join('.');
const isPrivate = ip => /^(10\.|192\.168\.|172\.(1[6-9]|2\d|3[01])\.)/.test(ip);

// Hosts of a CIDR range; only private ranges between /22 and /30 are allowed (at most 1022 hosts).
function hostsOf(cidr) {
  const m = String(cidr).trim().match(/^(\d{1,3}(?:\.\d{1,3}){3})\/(\d{1,2})$/);
  if (!m || !net.isIPv4(m[1]) || !isPrivate(m[1])) return null;
  const bits = Number(m[2]);
  if (bits < 22 || bits > 30) return null;
  const mask = bits === 0 ? 0 : (~0 << (32 - bits)) >>> 0;
  const base = (ipToInt(m[1]) & mask) >>> 0;
  const size = 2 ** (32 - bits);
  const out = [];
  for (let n = 1; n < size - 1; n++) out.push(intToIp(base + n));
  return out;
}

// The server's own subnets (each narrowed to at most a /24 around the server's address).
function localRanges() {
  const out = [];
  for (const list of Object.values(os.networkInterfaces())) {
    for (const a of list || []) {
      if (a.family !== 'IPv4' || a.internal || !isPrivate(a.address)) continue;
      const bits = Math.max(24, Number((a.cidr || '').split('/')[1]) || 24);
      const mask = (~0 << (32 - bits)) >>> 0;
      out.push({ cidr: `${intToIp((ipToInt(a.address) & mask) >>> 0)}/${bits}`, self: a.address });
    }
  }
  return out;
}

// ---------------------------------------------------------------- brand guess
const BRAND_WORDS = [
  ['hikvision', /hikvision|hik|hilook|hikmicro|^ds-|^ipc-/i],
  ['dahua', /dahua|imou|amcrest|lorex|^dh-|^ipc-hfw|^ipc-hdw/i],
  ['uniview', /uniview|unv|^ipc\d/i],
  ['reolink', /reolink|^rlc-|^rln/i],
  ['tplink', /tp-?link|vigi|tapo/i],
  ['axis', /axis/i],
];

function guessBrand(d) {
  if (d.sadp) return 'hikvision';
  if (d.dhip || d.dahuaWeb) return 'dahua';
  const text = `${d.name || ''} ${d.model || ''}`;
  for (const [brand, re] of BRAND_WORDS) if (re.test(text)) return brand;
  if (d.ports[8000]) return 'hikvision';
  if (d.ports[37777]) return 'dahua';
  if (d.ports[9000]) return 'reolink';
  if (d.onvif) return 'onvif';
  return '';
}

const NVR_RE = /nvr|dvr|xvr|^ds-7|^ds-8|^ds-9|^ids-7|^nvr/i;

async function discover({ cidr } = {}) {
  let ranges = localRanges();
  if (cidr) {
    if (!hostsOf(cidr)) {
      const e = new Error('ช่วง IP ไม่ถูกต้อง ใช้รูปแบบเช่น 192.168.1.0/24 (เฉพาะ IP ภายใน /22 – /30)');
      e.status = 400;
      throw e;
    }
    ranges = [{ cidr, self: null }];
  }
  const selfIps = new Set(localRanges().map(r => r.self));
  const targets = [...new Set(ranges.flatMap(r => hostsOf(r.cidr) || []))].filter(ip => !selfIps.has(ip));

  const [onvif, sadp, dhip, rtspHits] = await Promise.all([
    onvifDiscovery(),
    sadpDiscovery(),
    dhipDiscovery(),
    pool(targets, 96, async ip => {
      const [rtsp, dh, web] = await Promise.all([tcpOpen(ip, 554), tcpOpen(ip, 37777), tcpOpen(ip, 80)]);
      const dahua = dh ? { serial: '' } : (web ? await dahuaHttp(ip) : null);
      return rtsp || dahua ? { ip, rtsp, dahua } : null;
    }),
  ]);

  const devices = new Map();
  const get = ip => {
    if (!devices.has(ip)) devices.set(ip, { ip, ports: {} });
    return devices.get(ip);
  };
  for (const h of rtspHits.filter(Boolean)) {
    const d = get(h.ip);
    if (h.rtsp) d.ports[554] = true;
    if (h.dahua) Object.assign(d, { dahuaWeb: true, serial: d.serial || h.dahua.serial });
  }
  for (const [ip, o] of onvif) Object.assign(get(ip), { onvif: true, onvifPort: o.onvifPort, name: o.name, model: o.model || get(ip).model });
  for (const [ip, s] of sadp) {
    Object.assign(get(ip), {
      sadp: true, model: s.model || get(ip).model, activated: s.activated, channels: s.channels,
      serial: s.serial, mac: s.mac, firmware: s.firmware,
    });
  }
  for (const [ip, h] of dhip) {
    const d = get(ip);
    Object.assign(d, {
      dhip: true, model: h.model || d.model, serial: h.serial || d.serial, mac: h.mac || d.mac,
      firmware: h.firmware || d.firmware, vendor: h.vendor,
    });
  }

  // Cameras that answered a broadcast from another subnet (e.g. a factory-default IP) can't be
  // reached until their IP is changed; mark them instead of probing.
  const ownRanges = localRanges().map(r => r.cidr);
  const inLocal = ip => ownRanges.some(c => (hostsOf(c) || []).includes(ip));
  for (const d of devices.values()) d.otherSubnet = !cidr && !inLocal(d.ip);

  // A few extra ports help guess the brand (only for hosts that answered).
  await pool([...devices.values()].filter(d => !d.otherSubnet), 32, async d => {
    const [p80, p8000, p37777, p9000] = await Promise.all([80, 8000, 37777, 9000].map(p => tcpOpen(d.ip, p)));
    if (d.ports[554] === undefined) d.ports[554] = await tcpOpen(d.ip, 554);
    Object.assign(d.ports, { 80: p80, 8000: p8000, 37777: p37777, 9000: p9000 });
  });

  return [...devices.values()]
    .map(d => ({
      ip: d.ip,
      brand: guessBrand(d),
      model: d.model || '',
      name: d.name || '',
      nvr: NVR_RE.test(d.model || ''),
      channels: d.channels || 0,
      serial: d.serial || '',
      mac: d.mac || '',
      firmware: d.firmware || '',
      activated: d.activated !== false,
      rtsp: !!d.ports[554],
      onvif: !!d.onvif,
      onvifPort: d.onvifPort || 80,
      otherSubnet: !!d.otherSubnet,
      factoryIp: d.ip === '192.168.1.108' || d.ip === '192.168.1.64' || d.ip === '192.0.0.64',
      via: [d.sadp && 'SADP', (d.dhip || d.dahuaWeb) && 'Dahua', d.onvif && 'ONVIF', d.ports[554] && 'RTSP'].filter(Boolean),
    }))
    .sort((a, b) => ipToInt(a.ip) - ipToInt(b.ip));
}

module.exports = { discover, localRanges, dahuaHttp, dhipSetIp, hostsOf };
