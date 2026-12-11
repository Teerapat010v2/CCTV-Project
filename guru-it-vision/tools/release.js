#!/usr/bin/env node
'use strict';
// Build a signed update package.   node tools/release.js ["release notes"]
// Output: dist/release/guru-it-vision-<version>.tar.gz + latest.json  (upload both to the update server,
// e.g. the central server's data/releases/ folder). The package is signed with an Ed25519 key kept in
// release-keys/ (never shipped); installs only accept packages signed by the matching public key.
const fs = require('node:fs');
const path = require('node:path');
const crypto = require('node:crypto');
const { execFileSync } = require('node:child_process');

const root = path.join(__dirname, '..');
const keyDir = path.join(root, 'release-keys');
const privPath = path.join(keyDir, 'update-private.pem');
const pubPath = path.join(root, 'update-public.pem');
const pkg = JSON.parse(fs.readFileSync(path.join(root, 'package.json'), 'utf8'));

if (!fs.existsSync(privPath)) {
  fs.mkdirSync(keyDir, { recursive: true });
  const { privateKey, publicKey } = crypto.generateKeyPairSync('ed25519');
  fs.writeFileSync(privPath, privateKey.export({ type: 'pkcs8', format: 'pem' }), { mode: 0o600 });
  fs.writeFileSync(pubPath, publicKey.export({ type: 'spki', format: 'pem' }));
  console.log('สร้างกุญแจเซ็นอัปเดตใหม่: เก็บ release-keys/ ไว้ให้ปลอดภัย (ห้ามหาย ห้ามแจก) แล้วติดตั้งเครื่องลูกข่ายใหม่หนึ่งครั้งเพื่อรับกุญแจสาธารณะ');
}

const out = path.join(root, 'dist', 'release');
fs.mkdirSync(out, { recursive: true });
const file = `guru-it-vision-${pkg.version}.tar.gz`;
const target = path.join(out, file);
fs.rmSync(target, { force: true });
// server/, public/, package.json only: data, models and the update key never travel in a package
// relative paths + cwd: GNU tar reads "C:" in an absolute path as a remote host name
execFileSync('tar', ['-czf', path.join('dist', 'release', file), 'server', 'public', 'package.json'], { cwd: root, stdio: 'inherit' });

const bytes = fs.readFileSync(target);
const sig = crypto.sign(null, bytes, crypto.createPrivateKey(fs.readFileSync(privPath))).toString('base64');
const manifest = {
  version: pkg.version,
  file,
  sha256: crypto.createHash('sha256').update(bytes).digest('hex'),
  size: bytes.length,
  signature: sig,
  notes: process.argv[2] || '',
  date: new Date().toISOString(),
};
fs.writeFileSync(path.join(out, 'latest.json'), JSON.stringify(manifest, null, 2) + '\n');
console.log(`สร้างแพ็กเกจ ${file} (${(bytes.length / 1048576).toFixed(1)} MB) แล้ว -> ${out}`);
console.log('อัปโหลดทั้ง 2 ไฟล์ (latest.json และ .tar.gz) ไปที่เซิร์ฟเวอร์อัปเดต: data/releases/');
