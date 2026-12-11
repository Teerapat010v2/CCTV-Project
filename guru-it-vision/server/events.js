'use strict';
// Detection events: one JSON line per event in data/events/<camera>/<YYYYMMDD>.jsonl (UTC day),
// with a small snapshot next to it (<time>.jpg). Old days are removed with the retention setting.
const fs = require('node:fs');
const path = require('node:path');
const store = require('./store');

const DIR = path.join(store.DATA_DIR, 'events');
const CAM_RE = /^cam_[a-f0-9]{8}_\d{1,2}$/;
const THUMB_RE = /^\d{13}\.jpg$/;

const dayKey = ms => new Date(ms).toISOString().slice(0, 10).replace(/-/g, '');
const camDir = cam => path.join(DIR, cam);

function add(cam, event) {
  fs.mkdirSync(camDir(cam), { recursive: true, mode: 0o700 });
  fs.appendFileSync(path.join(camDir(cam), dayKey(event.t) + '.jsonl'), JSON.stringify(event) + '\n', { mode: 0o600 });
}

function thumbPath(cam, name) {
  if (!CAM_RE.test(cam) || !THUMB_RE.test(name)) return null;
  return path.join(camDir(cam), name);
}

// Events of the given cameras in [from, to), newest first.
function search(cams, from, to, labels, limit = 500) {
  const out = [];
  const days = new Set();
  for (let t = from; t < to + 86400000; t += 86400000) days.add(dayKey(Math.min(t, to)));
  for (const cam of cams) {
    if (!CAM_RE.test(cam)) continue;
    for (const day of days) {
      let text;
      try { text = fs.readFileSync(path.join(camDir(cam), day + '.jsonl'), 'utf8'); } catch { continue; }
      for (const line of text.split('\n')) {
        if (!line) continue;
        let e;
        try { e = JSON.parse(line); } catch { continue; }
        if (e.t < from || e.t >= to) continue;
        if (labels.length && !e.labels.some(l => labels.includes(l))) continue;
        out.push({ ...e, cam });
      }
    }
  }
  return out.sort((a, b) => b.t - a.t).slice(0, limit);
}

function cleanup(retentionDays, maxThumbsPerCam = 5000) {
  const cutoff = Date.now() - retentionDays * 86400000;
  const cutoffDay = dayKey(cutoff);
  let cams = [];
  try { cams = fs.readdirSync(DIR).filter(n => CAM_RE.test(n)); } catch { return; }
  for (const cam of cams) {
    let names = [];
    try { names = fs.readdirSync(camDir(cam)).sort(); } catch { continue; }
    const thumbs = names.filter(n => THUMB_RE.test(n));
    const tooMany = new Set(thumbs.slice(0, Math.max(0, thumbs.length - maxThumbsPerCam)));
    for (const n of names) {
      const old = THUMB_RE.test(n) ? Number(n.slice(0, 13)) < cutoff || tooMany.has(n) : n.endsWith('.jsonl') && n.slice(0, 8) < cutoffDay;
      if (old) { try { fs.unlinkSync(path.join(camDir(cam), n)); } catch { /* ignore */ } }
    }
  }
}

module.exports = { add, search, cleanup, thumbPath, camDir, CAM_RE };
