'use strict';
// Password hashing (scrypt) and signed, stateless session cookies.
const crypto = require('node:crypto');
const store = require('./store');

const COOKIE = 'giv_session';
const TTL_MS = 7 * 24 * 3600 * 1000;
const USERNAME_RE = /^[a-z0-9._-]{3,32}$/;
const MIN_PASSWORD = 8;

function scrypt(pw, salt) {
  return new Promise((resolve, reject) =>
    crypto.scrypt(pw, salt, 64, { N: 16384, r: 8, p: 1 }, (e, k) => (e ? reject(e) : resolve(k))));
}

async function hashPassword(pw) {
  const salt = crypto.randomBytes(16);
  const key = await scrypt(pw, salt);
  return `scrypt$${salt.toString('base64')}$${key.toString('base64')}`;
}

const DUMMY_HASH = 'scrypt$AAAAAAAAAAAAAAAAAAAAAA==$' + Buffer.alloc(64).toString('base64');

async function verifyPassword(pw, stored) {
  const [alg, s, h] = String(stored || DUMMY_HASH).split('$');
  if (alg !== 'scrypt' || !s || !h) return false;
  const key = await scrypt(String(pw), Buffer.from(s, 'base64'));
  const expected = Buffer.from(h, 'base64');
  return expected.length === key.length && crypto.timingSafeEqual(expected, key) && !!stored;
}

function sign(data) {
  return crypto.createHmac('sha256', store.secret()).update(data).digest('base64url');
}

function makeToken(user) {
  const payload = Buffer.from(JSON.stringify({ u: user.username, v: user.ver || 0, e: Date.now() + TTL_MS })).toString('base64url');
  return payload + '.' + sign(payload);
}

function readToken(token) {
  if (!token) return null;
  const [payload, sig] = token.split('.');
  if (!payload || !sig) return null;
  const expected = sign(payload);
  const a = Buffer.from(sig), b = Buffer.from(expected); // compare bytes: a multi-byte cookie must not make timingSafeEqual throw
  if (a.length !== b.length || !crypto.timingSafeEqual(a, b)) return null;
  let d;
  try { d = JSON.parse(Buffer.from(payload, 'base64url').toString('utf8')); } catch { return null; }
  if (!d || typeof d.e !== 'number' || d.e < Date.now()) return null;
  const user = store.findUser(d.u);
  if (!user || (user.ver || 0) !== d.v) return null; // password changed or user removed
  return user;
}

function parseCookies(header) {
  const out = {};
  for (const part of String(header || '').split(';')) {
    const i = part.indexOf('=');
    if (i <= 0) continue;
    try { out[part.slice(0, i).trim()] = decodeURIComponent(part.slice(i + 1).trim()); } catch { /* ignore */ }
  }
  return out;
}

function userFromRequest(req) {
  return readToken(parseCookies(req.headers.cookie)[COOKIE]);
}

function sessionCookie(user, secure) {
  return `${COOKIE}=${makeToken(user)}; Path=/; HttpOnly; SameSite=Strict; Max-Age=${TTL_MS / 1000}${secure ? '; Secure' : ''}`;
}

function clearCookie() {
  return `${COOKIE}=; Path=/; HttpOnly; SameSite=Strict; Max-Age=0`;
}

// Simple per-IP lockout: 5 failed logins -> 5 minute wait.
const fails = new Map();
function isLocked(ip) {
  const f = fails.get(ip);
  return !!(f && f.until > Date.now());
}
function recordFail(ip) {
  const f = fails.get(ip) || { n: 0, until: 0 };
  f.n += 1;
  if (f.n >= 5) { f.until = Date.now() + 5 * 60 * 1000; f.n = 0; }
  fails.set(ip, f);
}
function clearFails(ip) { fails.delete(ip); }

function badInput(msg) {
  const e = new Error(msg);
  e.status = 400;
  return e;
}
function validateUsername(name) {
  const n = String(name || '').trim().toLowerCase();
  if (!USERNAME_RE.test(n)) throw badInput('ชื่อผู้ใช้ต้องเป็น a-z, 0-9, . _ - ยาว 3–32 ตัว');
  return n;
}
function validatePassword(pw) {
  const p = String(pw || '');
  if (p.length < MIN_PASSWORD) throw badInput(`รหัสผ่านต้องยาวอย่างน้อย ${MIN_PASSWORD} ตัว`);
  if (p.length > 200) throw badInput('รหัสผ่านยาวเกินไป');
  return p;
}

module.exports = {
  hashPassword, verifyPassword, userFromRequest, sessionCookie, clearCookie,
  isLocked, recordFail, clearFails, validateUsername, validatePassword,
};
