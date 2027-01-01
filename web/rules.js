/* Rules for people who don't want to write code: pick what to look for and what to do, and it's written as RBIScript. Blocked senders are here too. (MIT) */
'use strict';
const Rules = (() => {
  const lit = s => '"' + String(s).replace(/[\\"{}]/g, c => '\\' + c).replace(/\s+/g, ' ') + '"', low = s => String(s).trim().toLowerCase();
  // what to look for: what people read, whether it takes words, and the code for it
  const WHEN = {
    from: ['It\'s from', 'name or address', v => `(m.from.contains(${lit(v)}) or m.name.lower().contains(${lit(v)}))`],
    to: ['It was sent to', 'address', v => `m.to.join(" ").contains(${lit(v)})`],
    subject: ['The subject has', 'words', v => `m.subject.lower().contains(${lit(v)})`],
    text: ['The message has', 'words', v => `m.text().lower().contains(${lit(v)})`],
    notfrom: ['It isn\'t from', 'name or address', v => `!(m.from.contains(${lit(v)}) or m.name.lower().contains(${lit(v)}))`],
    notsubject: ['The subject doesn\'t have', 'words', v => `!m.subject.lower().contains(${lit(v)})`],
    attached: ['It has a file', '', () => 'm.attached'], newsletter: ['It\'s a newsletter or mailing list', '', () => 'm.newsletter'], stranger: ['I\'ve never written with them', '', () => '!m.known'],
  };
  const GO = { '': 'Leave it where it is', move: 'Move it to a folder', archive: 'Archive it', junk: 'Move it to Junk', trash: 'Move it to the bin' };
  const good = r => r.when.length > 0 && r.when.every(c => WHEN[c.k] && (!WHEN[c.k][1] || low(c.v))) && (r.read || r.star || r.tell || r.go) && (r.go !== 'move' || r.to.trim());
  /** The same rule in words, for the list. */
  const say = r => `When ${r.when.map(c => WHEN[c.k][0].replace(/^(It|The)/, s => s.toLowerCase()).replace(/^I've/, 'I\'ve') + (WHEN[c.k][1] ? ` "${c.v}"` : '')).join(r.any ? ', or ' : ', and ')}: ${[r.star && 'star it', r.read && 'mark it read', r.tell && 'tell me', r.go && (r.go === 'move' ? `move it to ${r.to}` : GO[r.go].toLowerCase())].filter(Boolean).join(', ')}.`;
  function code(r) {
    const does = [r.star && 'm.star()', r.read && 'm.read()', r.tell && 'm.notify()', r.go && (r.go === 'move' ? `m.move(${lit(r.to.trim())})` : `m.${r.go}()`)].filter(Boolean);
    return `// @name         ${r.name.replace(/\s+/g, ' ')}\n// @description  ${say(r).replace(/\s+/g, ' ')}\n\nmail.on(:new) { |m|\n    if ${r.when.map(c => WHEN[c.k][2](low(c.v))).join(r.any ? ' or ' : ' and ')} {\n${does.map(d => '        ' + d).join('\n')}\n    }\n}\n`;
  }

  /** s is a script that came from here, or nothing for a new one. seed fills in the first lines. */
  function edit(s, done = () => {}, seed = {}) {
    const r = structuredClone(s?.rule) || { name: '', any: false, when: [{ k: 'from', v: '' }], go: '', to: '', read: false, star: false, tell: false, ...seed };
    const name = h('input', { maxlength: 80, autocomplete: 'off', placeholder: 'My rule' }), lines = h('div', { class: 'list' }), err = h('p', { class: 'err', role: 'alert' }), look = h('pre', { class: 'log' }); name.value = r.name;
    const any = h('select', { 'aria-label': 'How many have to be true', onchange: () => { r.any = any.value === 'any'; show(); } }, h('option', { value: 'all' }, 'all of these are true'), h('option', { value: 'any' }, 'any of these is true')); any.value = r.any ? 'any' : 'all';
    const names = [...new Set(App.accounts().flatMap(a => App.foldersOf(a.id)).filter(f => f.open && !f.role).map(f => f.title))], to = h('input', { list: 'rule-folders', 'aria-label': 'Folder', placeholder: 'Folder', autocomplete: 'off', maxlength: 100, oninput: () => { r.to = to.value; show(); } }); to.value = r.to;
    const go = h('select', { 'aria-label': 'Where it goes', onchange: () => { r.go = go.value; to.hidden = r.go !== 'move'; if (r.go === 'move') to.focus(); show(); } }, Object.entries(GO).map(([v, t]) => h('option', { value: v }, t))); go.value = r.go; to.hidden = r.go !== 'move';
    const tick = (k, t) => h('label', { class: 'tick' }, h('input', { type: 'checkbox', checked: r[k], onchange: e => { r[k] = e.target.checked; show(); } }), t), now = h('input', { type: 'checkbox' });
    const show = () => { look.textContent = good(r) ? code({ ...r, name: name.value.trim() || 'My rule' }) : 'Fill in the rule to see it as a script.'; };
    const draw = () => { lines.replaceChildren(...r.when.map((c, i) => { const v = h('input', { 'aria-label': 'What to look for', placeholder: WHEN[c.k][1], autocomplete: 'off', autocapitalize: 'off', maxlength: 200, oninput: () => { c.v = v.value; show(); } }); v.value = c.v || ''; v.hidden = !WHEN[c.k][1]; const k = h('select', { 'aria-label': 'Part of the message', onchange: () => { c.k = k.value; draw(); } }, Object.entries(WHEN).map(([x, [t]]) => h('option', { value: x }, t))); k.value = c.k; return h('div', { class: 'cond' }, k, v, r.when.length > 1 && h('button', { type: 'button', class: 'plain', 'aria-label': 'Take this line off', onclick: () => { r.when.splice(i, 1); draw(); } }, icon('close'))); })); show(); };
    name.addEventListener('input', show); draw();
    const keep = async () => {
      if (!good(r)) { err.textContent = r.when.some(c => WHEN[c.k][1] && !low(c.v)) ? 'Say what to look for on every line.' : r.go === 'move' && !r.to.trim() ? 'Say which folder.' : 'Pick something to do.'; return null; }
      r.name = name.value.trim() || say(r).slice(0, 60); const x = s || { id: Math.random().toString(36).slice(2, 10), on: true }; x.rule = r; x.code = code(r); if (!Scripts.all.includes(x)) Scripts.all.push(x); await Scripts.keep(); Scripts.logs.delete(x.id); await Scripts.restart(x); return x;
    };
    const d = dialog(s ? 'Change this rule' : 'New rule', h('label', {}, 'Name', name), h('div', { class: 'field' }, h('div', { class: 'whenall' }, h('b', {}, 'When'), any), lines, h('div', {}, h('button', { type: 'button', onclick: () => { if (r.when.length < 10) { r.when.push({ k: 'subject', v: '' }); draw(); lines.lastChild.querySelector('input').focus(); } } }, 'Add a line'))), h('div', { class: 'field' }, h('b', {}, 'Then'), go, to, h('datalist', { id: 'rule-folders' }, names.map(n => h('option', { value: n }))), tick('star', 'Star it'), tick('read', 'Mark it read'), tick('tell', 'Tell me about it')), h('label', { class: 'tick' }, now, 'Use it on what\'s in the inbox now, too'),
      h('details', {}, h('summary', {}, 'See it as a script'), look, s && h('button', { type: 'button', onclick: busy(async () => { const x = await keep(); if (!x) return; if (!await ask('Make it a script?', 'You can then change the code as you like, but not with this form any more.', 'Make it a script')) return; delete x.rule; await Scripts.keep(); d.close(); done(); }) }, 'Turn it into a script of my own')), err,
      h('div', { class: 'acts' }, h('button', { class: 'main', onclick: busy(async () => { const x = await keep(); if (!x) return; d.close(); done(); let n = 0; if (now.checked) { const l = App.inbox(); await Scripts.runOn(x, l); n = l.length; } toast(now.checked ? `Saved, and tried on ${n} ${n === 1 ? 'message' : 'messages'}.` : x.on ? 'Saved. It works on new mail from now on.' : 'Saved, but it\'s switched off.'); }) }, 'Save'), s && h('button', { class: 'risk', onclick: busy(async () => { if (!await ask('Remove this rule?', 'Mail it has moved stays where it is.', 'Remove', true)) return; Scripts.end(s.id); Scripts.all = Scripts.all.filter(x => x !== s); await Scripts.keep(); d.close(); done(); }) }, 'Remove')));
    if (!s) (lines.querySelector('input:not([hidden])') || name).focus();
  }

  // ---- blocked senders: whole addresses, or @domain for everyone there
  const list = () => App.settings.blocked || [];
  const blocked = e => { const x = low(e || ''), l = list(); return !!x && (l.includes(x) || l.some(b => b[0] === '@' && (x.endsWith(b) || x.endsWith('.' + b.slice(1))))); };
  const put = async l => { App.settings.blocked = l; await save('settings', App.settings); };
  const SHARED = /^(gmail|googlemail|outlook|hotmail|live|msn|icloud|me|mac|yahoo|ymail|aol|gmx|web|proton|protonmail|pm|tuta|tutanota|zoho|mail|fastmail|posteo|mailbox|hey|t-online|freenet|orange|free|laposte|libero|seznam|qq|163|126|naver|yandex|hushmail|btinternet|sky|virginmedia|comcast|verizon|att)\.[a-z.]+$/;
  function block(from, done = () => {}) {
    const e = low(from.email), dom = e.split('@')[1] || ''; if (!goodAddress(e)) { toast('This message doesn\'t say who it\'s from.'); return; } if (App.own().has(e)) { toast('That\'s one of your own addresses.'); return; }
    const all = h('input', { type: 'checkbox' }), d = dialog(`Block ${nameOf(from)}?`, h('p', {}, `New mail from ${e} goes straight to Junk, and you aren't told about it. They don't find out.`), !SHARED.test(dom) && h('label', { class: 'tick' }, all, `Everyone else at ${dom}, too`), h('p', { class: 'dim' }, 'It works while Thistle Mail is open. Mail that comes while it\'s closed is moved when you next open it.'), h('div', { class: 'acts' }, h('button', { class: 'risk', onclick: busy(async () => { const x = all.checked ? '@' + dom : e; await put([...new Set([...list().filter(b => !all.checked || !b.endsWith('@' + dom)), x])]); d.close(); const l = App.inbox().filter(m => blocked(m.from.email)); await App.act(l, 'junk'); done(); if (await toast(`Blocked ${all.checked ? 'everyone at ' + dom : e}.`, 'Undo', 8000)) { await put(list().filter(b => b !== x)); toast('Not blocked any more. Mail that was moved is in Junk.'); } }) }, 'Block'), h('button', { onclick: () => d.close() }, 'Cancel')));
  }
  function manage(done) { const d = dialog('Blocked senders', list().length ? list().slice().sort().map(b => h('div', { class: 'item' }, h('div', {}, h('b', {}, b[0] === '@' ? `Everyone at ${b.slice(1)}` : b)), h('button', { onclick: busy(async () => { await put(list().filter(x => x !== b)); d.close(); done(); if (list().length) manage(done); }) }, 'Unblock'))) : h('p', {}, 'Nobody is blocked.')); }

  return { edit, say, code, good, block, blocked, manage, get blocks() { return list(); } };
})();
globalThis.Rules = Rules;
