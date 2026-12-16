'use strict';
// AI helper process: runs the YOLOX model (COCO) through onnxruntime-node for the Go server.
//
// Usage:  node helper.js --model FILE --size 416|640 [--threads N] [--min-score S] [--ai-dir DIR]
//         (or env GIV_HELPER_MODEL / _SIZE / _THREADS / _MIN_SCORE / GIV_AI_DIR)
//
// Protocol (stdin/stdout, one request at a time):
//   stdout first line  {"type":"ready"}  or  {"type":"failed","error":"..."}  (then exit)
//   stdin  request     {"id":N,"len":BYTES}\n  followed by BYTES raw bytes: a SIZE x SIZE BGR frame,
//                      letterboxed top-left with grey 114
//   stdout answer      {"type":"result","id":N,"objects":[{label,score,box:[x1,y1,x2,y2]}],"error":"?"}
//   stdin closed       finish the running request, release the model, exit 0 (never killed mid-inference).
const path = require('node:path');

function arg(name, env, def) {
  const i = process.argv.indexOf('--' + name);
  if (i > 0 && i + 1 < process.argv.length) return process.argv[i + 1];
  return process.env[env] !== undefined && process.env[env] !== '' ? process.env[env] : def;
}

const AI_DIR = arg('ai-dir', 'GIV_AI_DIR', __dirname);
const MODEL = arg('model', 'GIV_HELPER_MODEL', '');
const SIZE = Number(arg('size', 'GIV_HELPER_SIZE', 416)) || 416;
const THREADS = Number(arg('threads', 'GIV_HELPER_THREADS', 2)) || 2;
const MIN_SCORE = Number(arg('min-score', 'GIV_HELPER_MIN_SCORE', 0.45)) || 0.45;

// COCO class index -> the labels we keep
const KEEP = {
  0: 'person', 1: 'bicycle', 2: 'car', 3: 'motorcycle', 5: 'bus', 7: 'truck',
  14: 'bird', 15: 'cat', 16: 'dog', 17: 'horse', 18: 'sheep', 19: 'cow', 20: 'elephant',
};

function iou(a, b) {
  const w = Math.max(0, Math.min(a[2], b[2]) - Math.max(a[0], b[0]));
  const h = Math.max(0, Math.min(a[3], b[3]) - Math.max(a[1], b[1]));
  const inter = w * h;
  return inter / ((a[2] - a[0]) * (a[3] - a[1]) + (b[2] - b[0]) * (b[3] - b[1]) - inter || 1);
}

// Output rows are [cx, cy, w, h, objectness, 80 class scores] per grid cell of strides 8/16/32.
function decode(data, minScore) {
  const found = [];
  let row = 0;
  for (const stride of [8, 16, 32]) {
    const n = SIZE / stride;
    for (let y = 0; y < n; y++) {
      for (let x = 0; x < n; x++, row++) {
        const o = row * 85;
        const obj = data[o + 4];
        if (obj < minScore) continue;
        let best = -1;
        let score = 0;
        for (let c = 0; c < 80; c++) {
          const s = data[o + 5 + c] * obj;
          if (s > score) { score = s; best = c; }
        }
        if (score < minScore || !(best in KEEP)) continue;
        const cx = (data[o] + x) * stride;
        const cy = (data[o + 1] + y) * stride;
        const w = Math.exp(data[o + 2]) * stride;
        const h = Math.exp(data[o + 3]) * stride;
        found.push({ label: KEEP[best], score, box: [cx - w / 2, cy - h / 2, cx + w / 2, cy + h / 2] });
      }
    }
  }
  found.sort((a, b) => b.score - a.score);
  const out = [];
  for (const d of found) if (!out.some(k => iou(k.box, d.box) > 0.5)) out.push(d);
  return out;
}

const send = obj => process.stdout.write(JSON.stringify(obj) + '\n');

(async () => {
  let ort;
  let session;
  try {
    if (!MODEL) throw new Error('no model given (--model)');
    ort = require(path.join(AI_DIR, 'node_modules', 'onnxruntime-node'));
    session = await ort.InferenceSession.create(MODEL, { intraOpNumThreads: THREADS, graphOptimizationLevel: 'all' });
  } catch (e) {
    send({ type: 'failed', error: e && e.message ? e.message : String(e) });
    // let stdout flush, then leave
    process.stdout.write('', () => process.exit(1));
    return;
  }
  send({ type: 'ready' });

  async function infer(id, frame) {
    try {
      const px = SIZE * SIZE;
      if (frame.length !== px * 3) throw new Error(`frame is ${frame.length} bytes, expected ${px * 3}`);
      const input = new Float32Array(px * 3);
      for (let i = 0; i < px; i++) {
        input[i] = frame[i * 3];
        input[px + i] = frame[i * 3 + 1];
        input[2 * px + i] = frame[i * 3 + 2];
      }
      const res = await session.run({ [session.inputNames[0]]: new ort.Tensor('float32', input, [1, 3, SIZE, SIZE]) });
      send({ type: 'result', id, objects: decode(res[session.outputNames[0]].data, MIN_SCORE) });
    } catch (e) {
      send({ type: 'result', id, objects: [], error: e && e.message ? e.message : String(e) });
    }
  }

  // ---- stdin framing: header line, then exactly len bytes. One request is processed at a time;
  // stdin is paused meanwhile (backpressure), so the Go side's pipe blocks instead of us buffering.
  let head = Buffer.alloc(0); // bytes before/while reading a header line
  let want = -1; // body length of the request being read, -1 = reading a header
  let id = 0;
  let body = []; // body chunks
  let have = 0;
  let busy = false;
  let ended = false;

  async function finish() {
    try { await session.release(); } catch { /* ignore */ }
    process.stdout.write('', () => process.exit(0));
  }

  async function pump() {
    if (busy) return;
    busy = true;
    try {
      for (;;) {
        if (want < 0) {
          const nl = head.indexOf(10);
          if (nl < 0) break;
          const line = head.subarray(0, nl).toString('utf8').trim();
          head = head.subarray(nl + 1);
          if (!line) continue;
          try {
            const h = JSON.parse(line);
            id = h.id;
            want = Number(h.len);
            if (!Number.isInteger(want) || want < 0 || want > 64 * 1024 * 1024) throw new Error('bad len');
          } catch (e) {
            send({ type: 'result', id: id || 0, objects: [], error: 'bad request header' });
            want = -1;
            continue;
          }
          body = [];
          have = 0;
        }
        // move bytes from head into the body
        if (head.length) {
          const take = Math.min(head.length, want - have);
          body.push(head.subarray(0, take));
          have += take;
          head = head.subarray(take);
        }
        if (have < want) break;
        const frame = Buffer.concat(body, have);
        want = -1;
        body = [];
        have = 0;
        await infer(id, frame);
      }
    } finally {
      busy = false;
    }
    if (ended) return finish();
    process.stdin.resume();
  }

  process.stdin.on('data', chunk => {
    head = head.length ? Buffer.concat([head, chunk]) : chunk;
    process.stdin.pause();
    pump();
  });
  process.stdin.on('end', () => {
    ended = true;
    if (!busy) finish();
  });
  process.stdin.on('error', () => { ended = true; if (!busy) finish(); });
  process.stdout.on('error', () => process.exit(0)); // the server is gone
})();
