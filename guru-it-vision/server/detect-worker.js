'use strict';
// Runs the YOLOX model (trained on the public COCO dataset) in its own thread, so inference never
// blocks the web server. Input: SIZE x SIZE BGR frame (416 or 640 by model), letterboxed top-left with grey (114).
const path = require('node:path');
const { parentPort, workerData } = require('node:worker_threads');

const SIZE = workerData.size || 416;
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

(async () => {
  let ort;
  let session;
  try {
    ort = require(path.join(workerData.aiDir, 'node_modules', 'onnxruntime-node'));
    session = await ort.InferenceSession.create(workerData.model, { intraOpNumThreads: workerData.threads, graphOptimizationLevel: 'all' });
  } catch (e) {
    parentPort.postMessage({ type: 'failed', error: e.message });
    return;
  }
  parentPort.postMessage({ type: 'ready' });
  // Jobs run one after another. A "stop" waits for the running job and then releases the model:
  // killing the thread in the middle of an inference crashes the native ONNX Runtime.
  let inflight = Promise.resolve();
  parentPort.on('message', msg => {
    if (msg.type === 'stop') {
      inflight = inflight.then(async () => { try { await session.release(); } catch { /* ignore */ } process.exit(0); });
      return;
    }
    inflight = inflight.then(() => infer(msg));
  });
  async function infer({ id, frame }) {
    try {
      const px = SIZE * SIZE;
      const input = new Float32Array(px * 3);
      for (let i = 0; i < px; i++) {
        input[i] = frame[i * 3];
        input[px + i] = frame[i * 3 + 1];
        input[2 * px + i] = frame[i * 3 + 2];
      }
      const res = await session.run({ [session.inputNames[0]]: new ort.Tensor('float32', input, [1, 3, SIZE, SIZE]) });
      parentPort.postMessage({ type: 'result', id, objects: decode(res[session.outputNames[0]].data, workerData.minScore) });
    } catch (e) {
      parentPort.postMessage({ type: 'result', id, objects: [], error: e.message });
    }
  }
})();
