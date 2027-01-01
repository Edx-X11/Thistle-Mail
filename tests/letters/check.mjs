// What the app makes of the messages that make.py wrote, against what was put in. Python's own reader settles what a fold means.
import fs from 'fs'; import vm from 'vm';
const dir = process.argv[2], t = JSON.parse(fs.readFileSync(dir + '/truth.json')), g = fs.readFileSync(0, 'utf8').trim().split('\n').map(l => JSON.parse(l)), sq = s => (s || '').replace(/\s+/g, ' ').trim(), bad = {}, add = (k, x) => (bad[k] ||= []).push(x);
const src = fs.readFileSync(new URL('../../web/base.js', import.meta.url), 'utf8'), end = src.indexOf('\n};', src.indexOf('const words = ')) + 3, c = vm.createContext({ TextDecoder, Uint8Array, atob }); vm.runInContext(src.slice(src.indexOf('const unb64 = '), end) + '\nthis.words = words; this.decode = decode', c);
t.forEach((w, i) => {
  const { m, data } = g[i], s = sq(c.words(m.subject)), n = sq(c.words(m.from[0]?.name)), x = m.rawText ? c.decode(m.rawText.charset, c.unb64?.(m.rawText.data) ?? Uint8Array.from(atob(m.rawText.data), c => c.charCodeAt(0))) : m.text;
  if (s !== w.subject && s !== w.psub) add('subject, ' + w.hc, [i, s, w.psub]); if (n !== w.name && n !== w.pname && n !== w.pname?.replace(/ \(x\)$/, '')) add('name, ' + w.hc, [i, n, w.pname]); if (m.from.length !== 1 || m.from[0].email !== `a${i}@example.com`) add('address', [i, m.from]);
  if (sq(x) !== sq(w.text)) add(`text, ${w.cs} ${w.how}`, [i, sq(x).slice(0, 120), sq(w.text).slice(0, 120)]); if (!w.fname) { if (m.parts.length) add('a file from nowhere', [i, m.parts]); return; }
  if (m.parts.length !== 1) return add('files', [i, m.parts.length]); if (sq(m.parts[0].name) !== sq(w.fname) && !(w.plain && m.parts[0].name === w.fname.replace('%20', ' '))) add('file name', [i, m.parts[0].name, w.fname]); if ((data || '') !== w.data) add('file', [i, (data || '').length, w.data.length]);
});
for (const k in bad) console.log(`FAIL ${k}: ${bad[k].length}, such as ${JSON.stringify(bad[k][0]).slice(0, 400)}`); console.log(Object.keys(bad).length ? 'Not good.' : `ok   ${t.length} messages in ${new Set(t.map(w => w.cs)).size} character sets`); process.exit(Object.keys(bad).length ? 1 : 0);
