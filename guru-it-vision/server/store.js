'use strict';
// Tiny JSON-file store. Data lives in GIV_DATA_DIR (default ../data) with 0600 files.
const fs = require('node:fs');
const path = require('node:path');
const crypto = require('node:crypto');

const DATA_DIR = process.env.GIV_DATA_DIR || path.join(__dirname, '..', 'data');
const DEFAULT_SETTINGS = {
  appName: process.env.GIV_APP_NAME || 'Guru IT Vision',
  siteName: 'เซิร์ฟเวอร์นี้', // name of this server's own cameras in the site list
  retentionDays: 30, // recordings older than this are deleted
  reserveGB: 10, // keep at least this much (or 5 %) free on the recording disk
  hub: null, // { url, name }: the central server this server dials out to
  updateUrl: '', // where this install looks for new versions, e.g. http://central-server:18080/updates
};

const cache = {};
const seen = {}; // name -> { mtime, checked }: lets us notice edits made by another process (cli.js)

function mtimeOf(name) {
  try { return fs.statSync(filePath(name)).mtimeMs; } catch { return 0; }
}

function filePath(name) {
  return path.join(DATA_DIR, name);
}

function load(name, def) {
  const s = seen[name];
  if (s && Date.now() - s.checked > 1000) { // look at the file at most once a second
    s.checked = Date.now();
    const m = mtimeOf(name);
    if (m !== s.mtime) delete cache[name];
  }
  if (!(name in cache)) {
    try {
      cache[name] = JSON.parse(fs.readFileSync(filePath(name), 'utf8'));
    } catch (e) {
      if (e.code !== 'ENOENT') throw e;
      cache[name] = def;
    }
    seen[name] = { mtime: mtimeOf(name), checked: Date.now() };
  }
  return cache[name];
}

function save(name) {
  fs.mkdirSync(DATA_DIR, { recursive: true, mode: 0o700 });
  const f = filePath(name);
  const tmp = f + '.tmp';
  fs.writeFileSync(tmp, JSON.stringify(cache[name], null, 2) + '\n', { mode: 0o600 });
  fs.renameSync(tmp, f);
  seen[name] = { mtime: mtimeOf(name), checked: Date.now() };
}

const users = () => load('users.json', []);
const devices = () => load('devices.json', []);
const settings = () => ({ ...DEFAULT_SETTINGS, ...load('settings.json', {}) });

function findUser(username) {
  return users().find(u => u.username === username) || null;
}

function setUsers(list) { cache['users.json'] = list; save('users.json'); }
function setDevices(list) { cache['devices.json'] = list; save('devices.json'); }
function setSettings(patch) {
  cache['settings.json'] = { ...load('settings.json', {}), ...patch };
  save('settings.json');
}

// Remote sites (other Guru IT Vision servers) this server can show, when used as the central hub.
const sites = () => load('sites.json', []);
function setSites(list) { cache['sites.json'] = list; save('sites.json'); }
// One-time codes a customer enters on their server to join this hub.
const pairs = () => load('pairing.json', []);
function setPairs(list) { cache['pairing.json'] = list; save('pairing.json'); }

// Token a central hub uses to call this server's API. null until generated.
function hubToken() {
  try {
    return fs.readFileSync(filePath('hub-token'), 'utf8').trim() || null;
  } catch (e) {
    if (e.code !== 'ENOENT') throw e;
    return null;
  }
}
function newHubToken() {
  fs.mkdirSync(DATA_DIR, { recursive: true, mode: 0o700 });
  const t = 'giv_' + crypto.randomBytes(24).toString('base64url');
  fs.writeFileSync(filePath('hub-token'), t + '\n', { mode: 0o600 });
  return t;
}

let secretKey = null;
function secret() {
  if (secretKey) return secretKey;
  const f = filePath('secret.key');
  try {
    secretKey = fs.readFileSync(f, 'utf8').trim();
  } catch (e) {
    if (e.code !== 'ENOENT') throw e;
    fs.mkdirSync(DATA_DIR, { recursive: true, mode: 0o700 });
    secretKey = crypto.randomBytes(32).toString('hex');
    fs.writeFileSync(f, secretKey + '\n', { mode: 0o600 });
  }
  return secretKey;
}

module.exports = {
  DATA_DIR, users, devices, settings, sites, findUser,
  setUsers, setDevices, setSettings, setSites, pairs, setPairs, secret, hubToken, newHubToken,
};
