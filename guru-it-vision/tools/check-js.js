#!/usr/bin/env node
'use strict';
// Checks the web app's script files:  node tools/check-js.js
//  1. every script in index.html exists, every file in public/js is listed, and the Go embed covers them;
//  2. each file compiles;
//  3. no two files declare the same top-level name (scripts share one global scope, so a clash would
//     silently replace or break the other feature);
//  4. the files load in the listed order without a ReferenceError (a top-level statement that needs a
//     name from a file listed later).
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const pub = path.join(__dirname, '..', 'public');
const problems = [];
const bad = m => problems.push(m);

const html = fs.readFileSync(path.join(pub, 'index.html'), 'utf8');
const listed = [...html.matchAll(/<script[^>]*\ssrc="\/([^"]+)"/g)].map(m => m[1]);
for (const f of listed) if (!fs.existsSync(path.join(pub, f))) bad(`index.html lists ${f}, which does not exist`);
const jsDir = path.join(pub, 'js');
for (const f of fs.existsSync(jsDir) ? fs.readdirSync(jsDir) : []) if (!listed.includes(`js/${f}`)) bad(`public/js/${f} is not listed in index.html`);
const embed = fs.readFileSync(path.join(pub, 'embed.go'), 'utf8');
if (listed.some(f => f.startsWith('js/')) && !/go:embed[^\n]*\sjs(\s|$)/.test(embed)) bad('public/embed.go does not embed the js folder');

const sources = Object.fromEntries(listed.map(f => [f, fs.existsSync(path.join(pub, f)) ? fs.readFileSync(path.join(pub, f), 'utf8') : '']));
const seen = {};
for (const [f, src] of Object.entries(sources)) {
  try { new vm.Script(src, { filename: f }); } catch (e) { bad(`${f} does not compile: ${e.message}`); }
  for (const m of src.matchAll(/^(?:async\s+)?function\s*\*?\s*(\w+)|^(?:const|let|var|class)\s+(\w+)/gm)) {
    const name = m[1] || m[2];
    if (seen[name] && seen[name] !== f) bad(`"${name}" is declared in both ${seen[name]} and ${f}`);
    seen[name] = f;
  }
}

if (!problems.length) { // load them in order inside a sandbox with just enough browser to start
  const el = () => new Proxy(function () {}, { get: (_, k) => (k === Symbol.toPrimitive ? () => '' : k === 'style' || k === 'dataset' || k === 'classList' ? el() : el()), apply: () => el(), set: () => true });
  const store = { giv_lang: 'en' };
  const sandbox = {
    console, setTimeout: () => 0, clearTimeout() {}, setInterval: () => 0, clearInterval() {}, requestAnimationFrame: () => 0,
    localStorage: store, sessionStorage: {}, navigator: { language: 'en', userAgent: 'check', mediaDevices: {}, maxTouchPoints: 0 },
    location: { hash: '', pathname: '/', origin: 'http://x', protocol: 'http:', host: 'x', search: '' }, history: {},
    document: { readyState: 'loading', documentElement: el(), body: el(), head: el(), addEventListener() {}, querySelector: () => null, querySelectorAll: () => [], createElement: el, getElementById: () => null, fullscreenElement: null },
    fetch: () => Promise.reject(new Error('offline check')), matchMedia: () => ({ matches: false, addEventListener() {} }),
    addEventListener() {}, removeEventListener() {}, MediaSource: undefined, URL, Blob, AbortController, EventSource: function () {}, WebSocket: function () {},
    customElements: { get: () => null, define() {} }, screen: {}, innerWidth: 1200, innerHeight: 800,
  };
  sandbox.window = sandbox;
  vm.createContext(sandbox);
  for (const f of listed) {
    try { vm.runInContext(sources[f], sandbox, { filename: f }); } catch (e) { bad(`${f} failed while loading: ${e.message}`); break; }
  }
}
console.log(problems.length ? problems.join('\n') : `${listed.length} scripts: files, names and load order are fine`);
process.exit(problems.length ? 1 : 0);
