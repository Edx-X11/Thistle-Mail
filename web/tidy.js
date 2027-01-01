/* Clearing out a folder by who sent it all. (MIT) */
'use strict';
const Tidy = (() => {
  const some = n => `${n.toLocaleString()} ${n === 1 ? 'message' : 'messages'}`;
  const SORT = { count: ['Most messages', (a, b) => b.count - a.count], size: ['Most space', (a, b) => b.size - a.size], unread: ['Most unread', (a, b) => b.unread - a.unread], old: ['Quiet for longest', (a, b) => new Date(a.last) - new Date(b.last)] };
  async function open(box, name, role, done) {
    const q = { account: box.account, folder: box.folder }, body = h('div', {}, h('p', { class: 'dim', role: 'status' }, 'Counting. A big folder takes a moment.')), d = dialog(`Who fills ${name}`, body); d.classList.add('wide'); let touched = false; d.addEventListener('close', () => { if (touched) done(); });
    let r; try { r = await api('senders', q); } catch (e) { d.close(); throw e; } let l = r.senders, sort = 'count', word = '', most = 60;
    const gone = s => { touched = true; if (s.kept) { s.count = s.kept; s.uids = []; } else l = l.filter(x => x !== s); draw(); };
    const clear = (s, what) => busy(async () => {
      if (!await ask(what === 'delete' ? `Delete ${some(s.uids.length)}?` : `Archive ${some(s.uids.length)}?`, `Everything from ${s.name ? words(s.name) + ', ' : ''}${s.email} in ${name}${s.kept ? ', except the starred ones' : ''}. ${what === 'delete' ? 'It goes to the bin.' : 'It moves to Archive.'}`, what === 'delete' ? 'Delete' : 'Archive', what === 'delete')) return;
      const n = s.uids.length; await (what === 'delete' ? api('delete', { ...q, uids: s.uids }) : api('move', { ...q, uids: s.uids, role: 'archive' })); gone(s); toast(what === 'delete' ? `Moved ${some(n)} to the bin.` : `Archived ${some(n)}.`);
    });
    const leave = s => busy(async e => { const x = { ...q, uid: s.leave, from: { name: s.name, email: s.email } }; if (await App.leaveList(x, await App.message(x))) e?.currentTarget?.remove(); });
    const rows = h('div'), draw = () => {
      const t = word.toLowerCase(), all = l.filter(s => !t || s.email.includes(t) || words(s.name).toLowerCase().includes(t)).sort(SORT[sort][1]);
      rows.replaceChildren(...all.slice(0, most).map(s => h('div', { class: 'item sender' }, h('div', {}, h('b', {}, words(s.name) || s.email), h('small', {}, [s.name && s.email, `${some(s.count)}, ${bytes(s.size)}`, s.unread > 0 && `${s.unread.toLocaleString()} unread`, `last ${when(s.last)}`, s.kept > 0 && `${s.kept} starred`].filter(Boolean).join(' · '))),
        h('button', { onclick: busy(async () => { d.close(); await App.openBox(box.account, box.folder); App.find(`from:${s.email}`); }) }, 'See them'), s.leave > 0 && h('button', { onclick: leave(s) }, 'Unsubscribe'), s.uids.length > 0 && role !== 'archive' && role !== 'all' && h('button', { onclick: clear(s, 'archive') }, 'Archive all'), s.uids.length > 0 && h('button', { class: 'risk', onclick: clear(s, 'delete') }, 'Delete all'), !App.own().has(s.email) && !Rules.blocked(s.email) && h('button', { onclick: () => Rules.block({ name: s.name, email: s.email }, () => { touched = true; draw(); }) }, 'Block'))),
        ...(all.length > most ? [h('button', { class: 'more', onclick: () => { most += 200; draw(); } }, `Show more of ${all.length.toLocaleString()}`)] : all.length ? [] : [h('p', { class: 'dim', style: 'padding:18px 0' }, t ? 'Nobody by that name.' : 'Nothing here.')]));
    };
    const by = h('select', { 'aria-label': 'Order', onchange: () => { sort = by.value; draw(); } }, Object.entries(SORT).map(([k, [t]]) => h('option', { value: k }, t))), seek = h('input', { type: 'search', placeholder: 'Find a sender', 'aria-label': 'Find a sender', oninput: () => { word = seek.value.trim(); draw(); } });
    body.replaceChildren(h('p', { class: 'dim' }, `${some(l.reduce((n, s) => n + s.count, 0))} from ${l.length.toLocaleString()} ${l.length === 1 ? 'sender' : 'senders'}. Starred messages always stay.${r.more ? ' These are the newest 10,000. Clear some and look again for older ones.' : ''}`), h('div', { class: 'sorting' }, seek, by), rows); draw();
  }
  return { open };
})();
globalThis.Tidy = Tidy;
