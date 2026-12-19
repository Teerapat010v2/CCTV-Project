#!/usr/bin/env node
'use strict';
// Lists Thai texts in the web app that have no English translation yet.   node tools/check-i18n.js
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const root = path.join(__dirname, '..');
const sandbox = { window: {}, localStorage: { giv_lang: 'en' }, navigator: { language: 'en' }, document: { readyState: 'loading', documentElement: {}, addEventListener() {} }, location: {}, console };
vm.runInNewContext(fs.readFileSync(path.join(root, 'public', 'i18n.js'), 'utf8'), sandbox);
const { tr } = sandbox.window.i18n;
const THAI = /[\u0E00-\u0E7F]/;
const webFiles = ['public/app.js', ...fs.readdirSync(path.join(root, 'public', 'js')).sort().map(f => 'public/js/' + f)];
const files = [...webFiles, 'server/app.js', 'server/auth.js', 'server/brands.js', 'server/rtsp.js', 'server/recorder.js', 'server/discover.js', 'server/detect.js', 'server/updater.js'];
let missing = 0;
for (const f of files) {
  for (const line of fs.readFileSync(path.join(root, f), 'utf8').split('\n')) {
    if (/^\s*\/\//.test(line)) continue;
    for (let p of line.split(/\$\{|\}|[`'"<>]/)) {
      p = p.trim();
      if (p && THAI.test(p) && THAI.test(tr(p))) { missing++; console.log(`${f}: ${p}`); }
    }
  }
}
console.log(missing ? `${missing} piece(s) untranslated` : 'all texts translated');
