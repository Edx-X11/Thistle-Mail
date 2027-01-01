/* Messages put aside until later. There's no server to hold them, so they stay in the inbox and are only out of sight here. (MIT) */
'use strict';
const Later = (() => {
  let items = [], timer; const k = m => `${m.account}\n${m.id || m.folder + '/' + m.uid}`, of = m => items.find(x => k(x.head) === k(m)), put = () => save('later', items.slice(-500));
  /** Out of sight for now? */
  const hidden = m => { const x = of(m); return !!x && !x.back; };
  /** When it came back, so it sorts as if it had just arrived. */
  const back = m => { const x = of(m); return x?.back ? x.until : 0; };
  const woken = account => items.filter(x => x.back && (!account || x.head.account === account)).map(x => x.head);
  async function drop(l) { const s = new Set(l.map(k)), n = items.length; items = items.filter(x => !s.has(k(x.head))); if (items.length !== n) await put(); }
  async function set(l, until) { await drop(l); for (const m of l) items.push({ head: structuredClone(m), until: +until }); await put(); check(); App.redraw(); }
  async function add(l, until) { await set(l, until); if (await toast(`Back ${whenFull(until)}.`, 'Undo')) { await drop(l); App.redraw(); } }
  async function check() { clearTimeout(timer); const now = Date.now(), due = items.filter(x => !x.back && x.until <= now); if (due.length) { for (const x of due) x.back = true; await put(); App.redraw(); if (document.visibilityState !== 'visible' || !document.hasFocus()) Shell.notify(App.settings.peek === false ? 'Thistle Mail' : nameOf(due[0].head.from), App.settings.peek === false ? 'Something you put aside is back.' : due.length > 1 ? `${due.length} messages you put aside are back.` : 'Back: ' + (words(due[0].head.subject) || 'No subject')); else toast(due.length > 1 ? `${due.length} messages you put aside are back.` : `Back: ${words(due[0].head.subject) || 'No subject'}`); } const next = Math.min(...items.filter(x => !x.back).map(x => x.until)); if (next < Infinity) timer = setTimeout(() => check().catch(() => {}), Math.min(6e5, Math.max(500, next - Date.now()))); }
  // ---- mail you sent and want an answer to: { id: in the outbox, account, msg, to, subject, sent, until, due }
  let hopes = [], hopeTimer; const putHopes = () => save('hopes', hopes.slice(-200));
  async function hope(o, until) { hopes.push({ ...o, until: +until }); await putHopes(); watch().catch(() => {}); }
  async function letGo(id) { const n = hopes.length; hopes = hopes.filter(x => x.id !== id); if (hopes.length !== n) { await putHopes(); App.redraw(); } }
  const answer = x => api('replied', { account: x.account, id: x.msg, folders: x.to.map(a => a.email), text: x.subject, what: new Date(x.sent).toISOString() }).then(r => r.reply);
  /** When the time is up it looks for an answer first, and only speaks when there's none. */
  let looking = null; const watch = () => looking ||= look().finally(() => { looking = null; }); // one look at a time, or it would say everything twice
  async function look() {
    clearTimeout(hopeTimer); for (const x of hopes.filter(x => !x.due && x.until <= Date.now())) {
      if (App.outbox.some(o => o.id === x.id)) { x.until = Date.now() + 36e5; continue; } // it hasn't gone yet itself
      let got; try { got = await answer(x); } catch { x.until = Date.now() + 9e5; continue; } // offline: look again in a while
      if (!hopes.includes(x)) continue; if (got) { hopes = hopes.filter(y => y !== x); continue; } x.due = true;
      const who = x.to.map(nameOf).join(', ') || 'Nobody', text = `No answer yet: ${x.subject || 'No subject'}`; if (document.visibilityState !== 'visible' || !document.hasFocus()) Shell.notify(App.settings.peek === false ? 'Thistle Mail' : who, App.settings.peek === false ? 'A message you sent has no answer yet.' : text); toast(text, 'Look', 12000).then(y => y && list());
    } await putHopes(); App.redraw(); const next = Math.min(...hopes.filter(x => !x.due).map(x => x.until)); if (next < Infinity) hopeTimer = setTimeout(() => watch().catch(() => {}), Math.min(6e5, Math.max(1000, next - Date.now())));
  }
  function hopeRow(x, d) {
    const say = h('small', {}, x.due ? h('span', { class: 'err' }, `No answer yet from ${x.to.map(nameOf).join(', ')}. Sent ${when(x.sent)}`) : `To ${x.to.map(nameOf).join(', ')}. Reminds you ${whenFull(x.until)}`), row = h('div', { class: 'item' }, h('div', {}, h('b', {}, x.subject || 'No subject'), say), h('button', { onclick: () => { d().close(); Compose.open({ account: x.account, to: spell(x.to) + ', ', subject: /^re:/i.test(x.subject) ? x.subject : 'Re: ' + x.subject, inReplyTo: x.msg, references: x.msg ? [x.msg] : [] }); } }, 'Write again'), h('button', { onclick: busy(async () => { await letGo(x.id); row.remove(); }) }, x.due ? 'Done' : 'Stop waiting'));
    answer(x).then(async m => { if (m && row.isConnected) { await letGo(x.id); say.textContent = `${nameOf(m.from)} answered ${whenFull(m.date)}.`; row.querySelectorAll('button').forEach(b => b.remove()); row.append(h('button', { onclick: () => { d().close(); App.go('mail'); App.open(m); } }, 'Open')); } }).catch(() => {}); return row;
  }
  function times() { const n = new Date(), at = (d, h) => { const t = new Date(n); t.setDate(t.getDate() + d); t.setHours(h, 0, 0, 0); return t; }, out = [['In an hour', new Date(+n + 36e5)]]; if (n.getHours() < 17) out.push(['This evening', at(0, 18)]); out.push(['Tomorrow morning', at(1, 8)]); const mon = (8 - n.getDay()) % 7 || 7; if (mon > 1) out.push(['Next Monday', at(mon, 8)]); out.push(['In a month', at(30, 8)]); return out; }
  function choose(l) { const own = h('input', { type: 'datetime-local', placeholder: '2027-05-01T18:00' }), go = async t => { d.close(); await add(l, t); }, d = dialog('Remind me later', h('p', { class: 'dim' }, 'It leaves the inbox here until then, and comes back at the top. On your other devices it stays where it is.'), h('div', { class: 'kinds' }, times().map(([t, w]) => h('button', { onclick: busy(() => go(w)) }, t, h('small', { style: 'display:block' }, whenFull(w))))), h('label', {}, 'Another time', own), h('div', { class: 'acts' }, h('button', { class: 'main', onclick: busy(async () => { const t = new Date(own.value); if (!(t > new Date())) { toast("Pick a time that's still to come."); return; } await go(t); }) }, 'Use this time'))); }
  function list() { const l = items.filter(x => !x.back).sort((a, b) => a.until - b.until), w = hopes.slice().sort((a, b) => !!b.due - !!a.due || a.until - b.until), d = dialog('Later', w.length > 0 && [h('h3', {}, 'Waiting for an answer'), w.map(x => hopeRow(x, () => d)), l.length > 0 && h('h3', {}, 'Put aside')], l.length ? l.map(x => h('div', { class: 'item' }, h('div', {}, h('b', {}, words(x.head.subject) || 'No subject'), h('small', {}, `${nameOf(x.head.from)}. Back ${whenFull(x.until)}`)), h('button', { onclick: () => { d.close(); App.go('mail'); App.open(x.head); } }, 'Open'), h('button', { onclick: busy(async () => { await drop([x.head]); d.close(); App.redraw(); }) }, 'Bring back'))) : !w.length && h('p', {}, 'Nothing is put aside.')); }
  addEventListener('focus', () => { check().catch(() => {}); watch().catch(() => {}); });
  return { waiting: () => items.map(x => x.head), hidden, back, woken, drop, set, add, choose, list, hope, letGo, get count() { return items.filter(x => !x.back).length + hopes.length; }, start: async () => { items = await load('later', []); hopes = await load('hopes', []); const ids = new Set(App.accounts().map(a => a.id)); items = items.filter(x => ids.has(x.head.account)); hopes = hopes.filter(x => ids.has(x.account)); await check(); watch().catch(() => {}); } };
})();
globalThis.Later = Later;
