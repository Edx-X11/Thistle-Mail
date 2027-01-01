/* What can be done with a whole folder: read, empty, rename, remove, and mail in and out as a file. (MIT) */
'use strict';
const Folders = (() => {
  let say = null; const some = (n, one = 'message') => `${n.toLocaleString()} ${n === 1 ? one : one + 's'}`;
  function menu(box, name, role, done) {
    if (!box.account) { const l = App.accounts().filter(a => a.sign !== 'web'); if (l.length) { const d = dialog('All inboxes', h('div', { class: 'list' }, h('button', { onclick: busy(async () => { let n = 0; for (const a of l) n += (await api('read-all', { account: a.id, folder: 'INBOX' })).n; d.close(); done(); toast(`Marked ${some(n)} as read.`); }) }, 'Mark everything as read')), h('p', { class: 'dim' }, 'Pick one account for the rest.')); } return; }
    const q = { account: box.account, folder: box.folder }, plain = !role && box.folder !== 'INBOX', d = dialog(name, h('div', { class: 'list' },
      h('button', { onclick: busy(async () => { const { n } = await api('read-all', q); d.close(); done(); toast(`Marked ${some(n)} as read.`); }) }, 'Mark everything as read'),
      h('a', { href: '/api/export?' + new URLSearchParams({ ...q, name: `${App.account(box.account).email} ${name}`.replace(/[^\p{L}\p{N}@. _-]/gu, '-') }), download: '', onclick: () => { d.close(); toast('Saving. A big folder takes a while.'); } }, 'Save all of it as a file', h('small', {}, 'An .mbox file, which nearly every mail program can read')),
      h('button', { onclick: () => { d.close(); bring(q, name, done); } }, 'Bring in mail from a file', h('small', {}, 'From an .mbox or .eml file, such as one from Google Takeout or Thunderbird')),
      !['trash', 'junk', 'sent', 'drafts'].includes(role) && h('button', { onclick: () => { d.close(); Tidy.open(box, name, role, done).catch(oops); } }, 'Clear out by sender', h('small', {}, 'See who fills it, and archive, delete or unsubscribe in one go')),
      (role === 'trash' || role === 'junk') && h('button', { class: 'risk', onclick: busy(async () => { if (!await ask(`Empty ${name}?`, 'Everything in it is deleted for good, here and with your provider.', 'Empty it', true)) return; const { n } = await api('empty', q); d.close(); done(); toast(`Deleted ${some(n)}.`); }) }, 'Empty it'),
      plain && h('button', { onclick: () => { d.close(); rename(q, name); } }, 'Rename'),
      plain && h('button', { class: 'risk', onclick: busy(async () => { if (!await ask(`Remove ${name}?`, 'The folder goes. Its messages move to the bin.', 'Remove', true)) return; const { n } = await api('remove-folder', q); d.close(); App.openBox(box.account, 'INBOX'); toast(n ? `Removed. ${some(n)} moved to the bin.` : 'Removed.'); }) }, 'Remove this folder')));
  }
  function rename(q, name) { const n = h('input', { value: name, maxlength: 100, autocomplete: 'off' }), d = dialog('Rename', h('label', {}, 'New name', n), h('div', { class: 'acts' }, h('button', { class: 'main', onclick: busy(async () => { const { to } = await api('rename', { ...q, name: n.value }); d.close(); await App.getFolders(q.account); App.openBox(q.account, to); }) }, 'Rename'))); n.select(); }
  async function bring(q, name, done) {
    const f = await Places.pickFile('.mbox,.eml,.mbx,application/mbox,message/rfc822'); if (!f) return; const p = h('p', { role: 'status' }, 'Reading the file…'), stop = new AbortController(), d = dialog(`Into ${name}`, h('p', {}, `${f.name}, ${bytes(f.size)}`), p, h('p', { class: 'dim' }, 'Keep Thistle Mail open. If it stops halfway, bring the same file in again: what\'s there already is left out.'), h('div', { class: 'acts' }, h('button', { onclick: () => d.close() }, 'Stop'))); d.addEventListener('close', () => stop.abort());
    const count = b => [`${some(b.added)} added`, b.here && `${b.here.toLocaleString()} there already`, b.refused && `${b.refused.toLocaleString()} couldn't be used`].filter(Boolean).join(', '); say = b => { p.textContent = count(b) + ' so far…'; };
    let b; try { const r = await fetch('/api/import?' + new URLSearchParams(q), { method: 'POST', headers: { 'X-Thistle': '1', 'Content-Type': 'application/octet-stream' }, body: f, signal: stop.signal }); b = await r.json(); if (!r.ok) throw new Error(b.done?.added ? `${b.error} ${count(b.done)}.` : b.error); toast(count(b) + '.', null, 9000); } catch (e) { if (e.name !== 'AbortError') oops(e); } say = null; d.close(); done();
  }
  return { menu, progress: b => say?.(b) };
})();
globalThis.Folders = Folders;
