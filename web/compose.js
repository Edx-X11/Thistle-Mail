/* Writing: the compose window, sending with a moment to change your mind, drafts and sealed messages. (MIT) */
'use strict';
const Compose = (() => {
  let d, S, el = {}, dirty = false;
  /** Someone you've written to, or had mail from before this message. */
  const knows = (e, h) => Contacts.has(e) || App.inbox().some(x => x.uid !== h?.uid && x.from.email.toLowerCase() === e.toLowerCase());

  /** An address line that suggests people you've written with. */
  function line(label, id, value) {
    let at = -1, found = []; const input = h('input', { id: 'c-' + id, value: '', autocomplete: 'off', autocapitalize: 'off', spellcheck: 'false', inputmode: 'email', role: 'combobox', 'aria-expanded': 'false', 'aria-controls': 'l-' + id }), ul = h('ul', { id: 'l-' + id, role: 'listbox', hidden: true }); input.value = value;
    const last = () => /[^,;]*$/.exec(input.value)[0].trim(), shut = () => { ul.hidden = true; at = -1; input.setAttribute('aria-expanded', 'false'); };
    const pick = c => { input.value = input.value.slice(0, input.value.length - /[^,;]*$/.exec(input.value)[0].length) + (/[,;]\s*[^,;]*$/.test(input.value) ? ' ' : '') + spell(c.group || [c]) + ', '; shut(); input.focus(); dirty = true; };
    const draw = () => { ul.replaceChildren(...found.map((c, i) => h('li', { role: 'option', 'aria-selected': String(i === at), onpointerdown: e => { e.preventDefault(); pick(c); } }, c.name ? [c.name, ' ', h('small', {}, c.email)] : c.email))); ul.hidden = !found.length; input.setAttribute('aria-expanded', String(!!found.length)); };
    input.addEventListener('input', () => { dirty = true; const t = last().toLowerCase(); found = t.length < 1 ? [] : Contacts.suggest(t); at = found.length ? 0 : -1; draw(); });
    input.addEventListener('keydown', e => { if (ul.hidden) return; if (e.key === 'ArrowDown' || e.key === 'ArrowUp') { e.preventDefault(); at = (at + (e.key === 'ArrowDown' ? 1 : -1) + found.length) % found.length; draw(); } else if ((e.key === 'Enter' || e.key === 'Tab') && at >= 0) { e.preventDefault(); pick(found[at]); } else if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); shut(); } });
    input.addEventListener('blur', shut); el[id] = input; return h('div', { class: 'to' }, h('label', { for: 'c-' + id }, label), h('div', { class: 'drop' }, input, ul), id === 'to' ? h('button', { class: 'plain', onclick: e => { el.ccRow.hidden = el.bccRow.hidden = false; e.currentTarget.remove(); el.cc.focus(); } }, 'Cc') : h('span'));
  }
  const paragraphs = t => t.split('\n').map(l => h('div', {}, l || h('br')));

  function open(o = {}) {
    const mine = App.accounts().filter(a => a.sign !== 'web'); if (!mine.length) { Setup.add(); return; }
    if (d?.open) { if (dirty && !o.force) { toast('Finish or close the message you have open first.'); return; } d.close(); }
    S = { files: [], inReplyTo: '', references: [], reply: null, old: null, patch: '', seal: null, meet: null, at: null, ...o }; dirty = false;
    el = {}; const from = h('select', { id: 'c-from', 'aria-label': 'From' }, mine.map(a => h('option', { value: a.id }, a.name ? `${a.name} <${a.email}>` : a.email))); from.value = o.account && mine.some(a => a.id === o.account) ? o.account : App.here() || mine[0].id; if (!from.value) from.value = mine[0].id; el.from = from;
    const editor = h('div', { id: 'editor', contenteditable: 'true', role: 'textbox', 'aria-multiline': 'true', 'aria-label': 'Message' }); el.editor = editor;
    const sign = () => App.account(from.value)?.signature || '', put = () => { if (o.text) editor.append(...paragraphs(o.text)); if (!o.asis) { const s = sign(); if (s || o.quote) editor.append(h('div', {}, h('br'))); if (s) editor.append(h('div', { class: 'sig' }, h('div', {}, '-- '), paragraphs(s))); if (o.quote) { editor.append(h('div', {}, h('br')), h('div', {}, o.quoteHead), h('blockquote', {}, paragraphs(o.quote.trimEnd()))); } } }; put();
    from.addEventListener('change', () => { const s = editor.querySelector('.sig'), t = sign(); if (s) { if (t) s.replaceChildren(h('div', {}, '-- '), ...paragraphs(t)); else s.remove(); } else if (t) editor.append(h('div', { class: 'sig' }, h('div', {}, '-- '), paragraphs(t))); });
    editor.addEventListener('input', () => { dirty = true; }); editor.addEventListener('paste', e => { const fs = [...e.clipboardData.files]; if (fs.length) { e.preventDefault(); attach(fs); return; } e.preventDefault(); document.execCommand('insertText', false, e.clipboardData.getData('text/plain')); });
    const pick = h('input', { type: 'file', multiple: true, hidden: true, onchange: e => { attach([...e.target.files]); e.target.value = ''; } }), subject = h('input', { id: 'c-subject', autocomplete: 'off' }); subject.value = o.subject || ''; subject.addEventListener('input', () => { dirty = true; }); el.subject = subject;
    const to = line('To', 'to', o.to || ''), cc = line('Cc', 'cc', o.cc || ''), bcc = line('Bcc', 'bcc', o.bcc || ''); el.ccRow = cc; el.bccRow = bcc; cc.hidden = !o.cc; bcc.hidden = !o.bcc;
    const style = (n, label, k) => h('button', { title: n, 'aria-label': n, class: 'plain', onpointerdown: e => e.preventDefault(), onclick: () => { editor.focus(); document.execCommand(k); dirty = true; } }, label);
    el.files = h('div', { class: 'files' }); el.notes = h('div');
    d = h('dialog', { id: 'compose', 'aria-label': 'Write a message' }, h('header', {}, h('h2', {}, o.title || 'New message'), h('button', { class: 'plain', 'aria-label': 'Close', onclick: () => leave() }, icon('close'))),
      mine.length > 1 && h('div', { class: 'to' }, h('label', { for: 'c-from' }, 'From'), from), to, cc, bcc, h('div', { class: 'to' }, h('label', { for: 'c-subject' }, 'Subject'), subject), editor, el.files, el.notes, pick,
      h('footer', {}, h('button', { class: 'main', id: 'send', onclick: busy(send) }, 'Send'), h('button', { onclick: () => pick.click() }, 'Attach'), style('Bold', h('b', {}, 'B'), 'bold'), style('Italic', h('i', {}, 'I'), 'italic'), style('List', '•', 'insertUnorderedList'), h('span', { class: 'gap' }), h('button', { onclick: more }, 'More')));
    d.addEventListener('cancel', e => { e.preventDefault(); leave(); }); d.addEventListener('keydown', e => { if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) { e.preventDefault(); $('send').click(); } e.stopPropagation(); }); d.addEventListener('close', () => { d.remove(); forgetKept(); });
    d.addEventListener('dragover', e => e.preventDefault()); d.addEventListener('drop', e => { if (e.dataTransfer.files.length) { e.preventDefault(); attach([...e.dataTransfer.files]); } });
    document.body.append(d); d.showModal(); draw(); keepSafe(); if (o.to) { editor.focus(); const r = document.createRange(); r.setStart(editor, 0); getSelection().removeAllRanges(); getSelection().addRange(r); } else el.to.focus();
  }
  // ---- what you're writing is kept on this device every few seconds, in case the app or the computer stops
  let keeping = 0, keptAs = ''; const forgetKept = () => { keptAs = ''; clearInterval(keeping); keeping = 0; save('unsent', null).catch(() => {}); };
  function keepSafe() { clearInterval(keeping); keptAs = ''; keeping = setInterval(() => { if (!d?.open || !dirty) return; const b = read(), small = S.files.reduce((n, f) => n + f.size, 0) < 8e6, x = { account: el.from.value, to: el.to.value, cc: el.cc.value, bcc: el.bcc.value, subject: el.subject.value, text: b.text, files: small ? S.files : [], lost: small ? 0 : S.files.length, inReplyTo: S.inReplyTo, references: S.references, reply: S.reply, old: S.old, patch: S.patch, meet: S.meet, at: S.at && +S.at }, j = JSON.stringify([x.to, x.cc, x.bcc, x.subject, x.text, S.files.length, x.meet, x.at]); if (j === keptAs) return; keptAs = j; save('unsent', S.seal ? { sealed: true } : x).catch(() => {}); }, 3000); }
  async function rescue() { const x = await load('unsent', null); if (!x || d?.open) return; if (x.sealed) return save('unsent', null); const b = await toast(`The message you were writing${x.subject ? `, "${x.subject.slice(0, 60)}",` : ''} is still here.`, 'Go on with it', 60000); if (d?.open) return; if (!b) { // not wanted now, so it goes where drafts go
      if (!App.account(x.account)) return; await api('draft', { account: x.account, old: x.old, draft: { to: people(x.to), cc: people(x.cc), bcc: people(x.bcc), subject: x.subject, text: x.text, html: '', files: (x.files || []).map(({ name, type, data }) => ({ name, type, data })), inReplyTo: x.inReplyTo, references: x.references, patch: x.patch } }); await save('unsent', null); toast('The message you were writing is in Drafts.'); return; }
    open({ ...x, title: 'Draft', asis: true, at: x.at ? new Date(x.at) : null }); dirty = true; if (x.lost) toast(`Add the ${x.lost === 1 ? 'file' : x.lost + ' files'} again.`); }
  function draw() {
    el.files.replaceChildren(...S.files.map(f => h('div', { class: 'f' }, h('span', {}, f.name), h('small', {}, bytes(f.size)), h('button', { class: 'plain', 'aria-label': 'Remove ' + f.name, onclick: () => { S.files = S.files.filter(x => x !== f); draw(); } }, icon('close'))))); el.files.hidden = !S.files.length;
    const note = (t, off) => h('div', { class: 'note' }, h('span', {}, t), h('button', { onclick: () => { off(); draw(); } }, 'Undo'));
    el.notes.replaceChildren(...[S.seal && note('Sealed with a password. The subject still travels in the open.', () => { S.seal = null; }), S.patch && note(`Invites them to ${S.patch} in Patch chat.`, () => { S.patch = ''; }), S.meet && note(`Asks them to come: ${Invite.sum(S.meet)}`, () => { S.meet = null; }), S.at && note(`Goes at ${whenFull(S.at)}, if Thistle Mail is open then.`, () => { S.at = null; })].filter(Boolean));
  }
  async function attach(fs) { for (const f of fs) { if (f.size + S.files.reduce((n, x) => n + x.size, 0) > 25 * 1024 * 1024) { toast(`${f.name} is too big: attachments can come to 25 MB in all.`); continue; } S.files.push({ name: f.name, type: f.type || 'application/octet-stream', size: f.size, data: b64(new Uint8Array(await f.arrayBuffer())) }); dirty = true; } draw(); }

  /** What's in the editor, as text and as plain HTML with nothing but the basics in it. */
  function read() {
    const esc = s => s.replace(/[&<>]/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;' })[c]), OK = { B: 'b', STRONG: 'b', I: 'i', EM: 'i', UL: 'ul', OL: 'ol', LI: 'li', BLOCKQUOTE: 'blockquote' }; let rich = false;
    const html = n => { if (n.nodeType === 3) return esc(n.data).replace(/ {2}/g, ' &nbsp;'); if (n.nodeType !== 1) return ''; if (n.tagName === 'BR') return '<br>'; const x = [...n.childNodes].map(html).join(''), t = OK[n.tagName]; if (t && t !== 'blockquote') rich = true; return t ? `<${t}>${x}</${t}>` : /^(DIV|P)$/.test(n.tagName) ? `<div>${x || '<br>'}</div>` : x; };
    const text = (n, q) => { let o = ''; const nl = () => { if (o && !o.endsWith('\n')) o += '\n'; }; for (const c of n.childNodes) { if (c.nodeType === 3) o += c.data.replace(/\u00a0/g, ' '); else if (c.nodeType !== 1) continue; else if (c.tagName === 'BR') { if (c !== n.lastChild || c === n.firstChild) o += '\n'; } else if (c.tagName === 'BLOCKQUOTE') { nl(); o += text(c).replace(/\n$/, '').split('\n').map(l => l[0] === '>' ? '>' + l : '> ' + l).join('\n') + '\n'; } else if (/^(DIV|P|LI|UL|OL)$/.test(c.tagName)) { nl(); const t = text(c); o += (c.tagName === 'LI' ? '- ' : '') + t; if (!t.endsWith('\n')) o += '\n'; } else o += text(c); } return o; };
    const H = [...el.editor.childNodes].map(html).join(''); return { text: text(el.editor).replace(/\n$/, ''), html: rich ? H : '' };
  }
  const draft = () => { const b = read(); return { to: people(el.to.value), cc: people(el.cc.value), bcc: people(el.bcc.value), subject: el.subject.value.trim(), text: b.text, html: b.html, files: S.files.map(({ name, type, data }) => ({ name, type, data })), inReplyTo: S.inReplyTo, references: S.references, patch: S.patch }; };

  async function send() {
    const m = draft(), wrong = [...m.to, ...m.cc, ...m.bcc].find(a => !goodAddress(a.email)); if (!m.to.length && !m.cc.length && !m.bcc.length) { toast('Say who it\'s for first.'); el.to.focus(); return; } if (wrong) { toast(`"${wrong.email || wrong.name}" isn't an email address.`); return; }
    const stops = await Scripts.onSend(m); if (stops.length && !await ask('Send it anyway?', stops.join('\n'), 'Send anyway')) return;
    if (!m.subject && !await ask('No subject', 'This message has no subject.', 'Send anyway')) return;
    if (S.seal) { const box = await Seal.lock(S.seal, { text: m.text, files: m.files }); m.text = Seal.COVER; m.html = ''; m.files = [{ name: Seal.NAME, type: 'application/octet-stream', data: b64(new TextEncoder().encode(box)) }]; }
    if (S.meet) { const a = App.account(el.from.value); m.calendar = Invite.request(S.meet, m, a); m.method = 'REQUEST'; m.text = `${m.subject}\n${Invite.sum(S.meet)}\n\n${m.text}`; if (m.html) m.html = `<p><b>${Clean.esc(m.subject)}</b><br>${Clean.esc(Invite.sum(S.meet))}</p>` + m.html; }
    delete m.stop; delete m.changed; const wait = App.settings.undo ?? 8, at = S.at || new Date(Date.now() + wait * 1000), id = (await api('send', { outgoing: { account: el.from.value, draft: m, at: new Date(at).toISOString(), reply: S.reply, old: S.old } })).id;
    Contacts.meet([...m.to, ...m.cc], 5); const again = { ...S, to: el.to.value, cc: el.cc.value, bcc: el.bcc.value, subject: el.subject.value, account: el.from.value, saved: [...el.editor.childNodes], force: true, asis: true }; dirty = false; d.close();
    if (S.at) { toast(`It goes at ${whenFull(S.at)}. Until then it's in the Outbox.`); return; }
    if (wait && await toast('Sending…', 'Undo', wait * 1000 - 300)) { try { await api('cancel', { id }); } catch (e) { return oops(e); } open(again); el.editor.replaceChildren(...again.saved); dirty = true; }
  }
  async function keepDraft() { const p = await api('draft', { account: el.from.value, draft: draft(), old: S.old }); S.old = p; dirty = false; return p; }
  async function leave() {
    if (!dirty) { d.close(); return; } const q = dialog('Keep this draft?', h('p', {}, S.seal ? 'Drafts are saved with your provider without the seal.' : 'It goes in your Drafts folder.'), h('div', { class: 'acts' }, h('button', { class: 'main', onclick: busy(async () => { await keepDraft(); q.close(); d.close(); toast('Saved in Drafts.'); }) }, 'Keep draft'), h('button', { class: 'risk', onclick: () => { q.close(); dirty = false; d.close(); } }, 'Throw away'), h('button', { onclick: () => q.close() }, 'Go on writing')));
  }
  function more() {
    const q = dialog('More', h('div', { class: 'acts' }, h('button', { onclick: () => { q.close(); seal(); } }, 'Seal with a password'), h('button', { onclick: () => { q.close(); invite(); } }, 'Invite to a Patch room'), h('button', { onclick: () => { q.close(); if (S.seal) return toast('A sealed message can\'t carry an invitation: the date would travel in the open.'); Invite.make(x => { S.meet = x; dirty = true; draw(); }, S.meet); } }, 'Ask people to something'), h('button', { onclick: () => { q.close(); later(); } }, 'Send later'), h('button', { onclick: busy(async () => { await keepDraft(); q.close(); toast('Saved in Drafts.'); }) }, 'Save draft')));
  }
  function seal() {
    if (S.meet) { toast('An invitation can\'t be sealed: the date would travel in the open.'); return; }
    if (!Seal.ready) { toast("This window can't seal messages."); return; } const p = h('input', { type: 'text', autocomplete: 'off', spellcheck: 'false', id: 'sealpw' }), e = h('p', { class: 'err', role: 'alert' }), q = dialog('Seal with a password', h('p', {}, 'The words and files are locked before they leave this device. The other person opens them in Thistle Mail with the same password.'), h('label', {}, 'Password', p, h('small', {}, "Tell them another way, like a call or Patch chat. Without it nobody can open the message, you included.")), e, h('div', { class: 'acts' }, h('button', { class: 'main', onclick: () => { if (p.value.length < 10) { e.textContent = 'Use at least 10 characters. A few random words work well.'; return; } S.seal = p.value; dirty = true; q.close(); draw(); } }, 'Seal it')));
  }
  function invite() {
    const r = h('input', { value: '#thistle', maxlength: 33, autocomplete: 'off' }), pw = h('input', { autocomplete: 'off' }), e = h('p', { class: 'err', role: 'alert' }), q = dialog('Invite to a Patch room', h('p', {}, 'Patch is the chat in Thistle and Thistle Mail. It runs between the people in the room.'), h('label', {}, 'Room', r), h('label', {}, 'Room password', pw, h('small', {}, 'Leave empty for an open room.')), e, h('div', { class: 'acts' }, h('button', { class: 'main', onclick: () => {
      const n = r.value.trim().toLowerCase().replace(/^#*/, '#'); if (!/^#[\p{L}\p{N}_-]{1,32}$/u.test(n)) { e.textContent = 'Room names use letters, numbers, - and _.'; return; } S.patch = n; dirty = true; q.close(); el.editor.append(h('div', {}, h('br')), ...paragraphs(`Come and chat: ${n} in the Patch${pw.value ? `, password ${pw.value}` : ''}.\nIt's in the Thistle browser and in Thistle Mail: https://edx-x11.github.io/Thistle/`)); draw(); } }, 'Add invitation')));
  }
  function later() {
    const at = n => { const t = new Date(); if (n === 1) t.setHours(t.getHours() + 1); else { t.setDate(t.getDate() + 1); t.setHours(n === 2 ? 8 : 13, 0, 0, 0); } return t; }, own = h('input', { type: 'datetime-local', placeholder: '2027-05-01T18:00' }), set = t => { S.at = t; q.close(); draw(); }, q = dialog('Send later', h('p', { class: 'dim' }, 'There\'s no server to do it for you, so Thistle Mail has to be open then. If it isn\'t, the message goes when you next open it.'), h('div', { class: 'acts' }, h('button', { onclick: () => set(at(1)) }, 'In an hour'), h('button', { onclick: () => set(at(2)) }, 'Tomorrow at 8'), h('button', { onclick: () => set(at(3)) }, 'Tomorrow at 1')), h('label', {}, 'Another time', own), h('div', { class: 'acts' }, h('button', { class: 'main', onclick: () => { const t = new Date(own.value); if (!(t > new Date())) { toast('Pick a time that\'s still to come.'); return; } set(t); } }, 'Use this time')));
  }

  const re = (p, s) => new RegExp(`^\\s*(${p})\\s*:`, 'i').test(s) ? s : p.split('|')[0] + ': ' + s;
  function reply(head, m, everyone, text = '') {
    const own = new Set(App.accounts().map(a => a.email.toLowerCase())), mine = own.has(m.from[0]?.email.toLowerCase()), back = mine ? m.to : m.replyTo.length ? m.replyTo : m.from, others = everyone ? [...(mine ? [] : m.to), ...m.cc].filter(a => !own.has(a.email.toLowerCase()) && !back.some(b => b.email.toLowerCase() === a.email.toLowerCase())) : [], fix = l => l.map(a => ({ ...a, name: words(a.name) }));
    open({ title: 'Reply', account: head.account, to: spell(fix(back)) + ', ', cc: spell(fix(others)), subject: re('Re|Aw|Antw', words(m.subject)), text, quoteHead: `${nameOf(m.from[0])} wrote on ${whenFull(m.date)}:`, quote: Clean.plain(m) || ' ', inReplyTo: m.id, references: [...m.references, m.id], reply: { folder: head.folder, uid: head.uid } });
  }
  async function forward(head, m) {
    const files = []; for (const p of m.parts) if (!p.inline) { const r = await fetch(fileUrl(head, p.index)); if (!r.ok) throw new Error(`${p.name} couldn't be fetched, so nothing was forwarded.`); files.push({ name: p.name, type: p.type, size: p.size, data: b64(new Uint8Array(await r.arrayBuffer())) }); }
    open({ title: 'Forward', account: head.account, subject: re('Fwd|Fw|Wg', words(m.subject)), files, quoteHead: `Forwarded from ${nameOf(m.from[0])} <${m.from[0]?.email || ''}>, ${whenFull(m.date)}:`, quote: Clean.plain(m) || ' ' });
  }
  async function edit(head, m) { const files = []; for (const p of m.parts) { const r = await fetch(fileUrl(head, p.index)); if (r.ok) files.push({ name: p.name, type: p.type, size: p.size, data: b64(new Uint8Array(await r.arrayBuffer())) }); } open({ title: 'Draft', account: head.account, to: spell(m.to), cc: spell(m.cc), bcc: spell(m.bcc), subject: words(m.subject), text: m.text || Clean.plain(m), asis: true, files, patch: m.patch || '', inReplyTo: m.inReplyTo[0] || '', references: m.references, old: { folder: head.folder, uid: head.uid } }); }
  /** mailto:someone@x.scot?subject=... Only the fields a link has any business filling in. */
  function mailto(u) { let x; try { x = new URL(u.replace(/\+/g, '%2B')); } catch { return; } const g = k => [...x.searchParams].filter(([n]) => n.toLowerCase() === k).map(p => p[1]).join(', '); let to = x.pathname; try { to = decodeURIComponent(to); } catch {} open({ to: [to, g('to')].filter(Boolean).join(', '), cc: g('cc'), subject: g('subject').replace(/[\r\n]+/g, ' '), text: g('body') }); }

  return { knows, open, reply, forward, edit, mailto, rescue, get dirty() { return !!d?.open && dirty; } };
})();
