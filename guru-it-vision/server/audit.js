'use strict';
// Append-only audit log (JSON lines): who logged in, who watched which camera, who changed what.
// Rotates at ~5 MB, keeping one previous file (audit.log.1).
const fs = require('node:fs');
const path = require('node:path');
const store = require('./store');

const FILE = path.join(store.DATA_DIR, 'audit.log');
const MAX_BYTES = 5 * 1024 * 1024;

function log(event) {
  const line = JSON.stringify({ t: new Date().toISOString(), ...event }) + '\n';
  try {
    fs.mkdirSync(store.DATA_DIR, { recursive: true, mode: 0o700 });
    try {
      if (fs.statSync(FILE).size > MAX_BYTES) fs.renameSync(FILE, FILE + '.1');
    } catch { /* no file yet */ }
    fs.appendFileSync(FILE, line, { mode: 0o600 });
  } catch (e) {
    console.error('[audit] write failed:', e.message);
  }
}

// Newest first.
function tail(limit = 300) {
  const read = f => { try { return fs.readFileSync(f, 'utf8').split('\n').filter(Boolean); } catch { return []; } };
  let lines = read(FILE);
  if (lines.length < limit) lines = read(FILE + '.1').concat(lines);
  return lines.slice(-limit).reverse().map(l => { try { return JSON.parse(l); } catch { return null; } }).filter(Boolean);
}

module.exports = { log, tail };
