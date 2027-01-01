/* RBIScript in Thistle Mail: rules for new mail, commands of your own, checks before sending, and moods. (MIT)
   The language is Thistle's own copy of RBIScript. A script reaches only what's listed here. It can't send mail, delete
   anything for good, open files or use the network. */
'use strict';
const Scripts = (() => {
  const R = globalThis.RBIS, { Host, Table, Nat, fail, type, arg, sArg, fnA, str, bare, toJson, fromJson, toList } = R;
  let all = [], running = [], commands = [], logs = new Map(), told = new Set(), redraw = () => {};
  const START = ['newsletters', 'forgot-the-file', 'people-first', 'receipts', 'quick-replies', 'doorkeeper', 'mood-of-the-day'];
  const about = code => { const m = { name: '', description: '' }; for (const l of code.split('\n')) { if (!l.trim()) continue; const c = /^\s*\/\/\s*(?:@(\w+)\s+(.*))?/.exec(l); if (!c) break; if (c[1] in m) m[c[1]] = c[2].trim().slice(0, 160); } return m; };
  const log = (s, text, bad) => { const l = logs.get(s.id) || []; l.push({ text: String(text).slice(0, 2000), bad }); if (l.length > 100) l.shift(); logs.set(s.id, l); redraw(s.id); if (bad && !told.has(s.id) && App.view !== 'scripts') { told.add(s.id); toast(`The script ${about(s.code).name || 'Untitled'} had a problem.`, 'Look').then(y => y && App.go('scripts')); } };
  const evName = a => { const v = arg(a, 0); return typeof v === 'string' ? v : str(v?.name ?? v); };
  const big = n => BigInt(Math.round(n || 0));

  const ms = q => { for (const u of ['s', 'seconds']) try { return q.to(u).v * 1000; } catch {} return NaN; };
  // One message, as a script sees it
  const act = name => async m => { await App.act([m.h], name); return null; };
  const MAIL = { name: 'Mail', show: m => `<Mail ${JSON.stringify(m.h.subject)} from ${m.h.from.email}>`,
    props: bare({ from: m => m.h.from.email.toLowerCase(), name: m => nameOf(m.h.from), to: m => (m.h.to || []).map(a => a.email.toLowerCase()), subject: m => words(m.h.subject), preview: m => m.h.preview || '', list: m => m.h.list || null, newsletter: m => !!(m.h.list || m.h.unsubscribe), known: m => Compose.knows(m.h.from.email, m.h), groups: m => Contacts.groupsOf(m.h.from.email), size: m => big(m.h.size), attached: m => !!m.h.attached, unread: m => !m.h.seen, starred: m => !!m.h.starred, folder: m => App.title(m.h), account: m => App.account(m.h.account)?.email || '', hour: m => big(new Date(m.h.date).getHours()), age: m => new R.Qty(Math.max(0, Math.floor((Date.now() - new Date(m.h.date)) / 864e5)), 'days', true) }),
    methods: bare({ read: act('read'), mark_read: act('read'), mark_unread: act('unread'), star: act('star'), unstar: act('unstar'), archive: act('archive'), trash: act('trash'), junk: act('junk'),
      move: async (m, a) => { await App.act([m.h], 'move', sArg(a, 0)); return null; }, text: async m => Clean.plain(await App.message(m.h)), open: m => { App.open(m.h); return null; },
      later: async (m, a) => { const q = arg(a, 0), at = q instanceof R.Qty ? Date.now() + ms(q) : NaN; if (!(at > Date.now())) throw fail('ValueError', 'm.later wants a length of time.', 'Such as m.later(3.days) or m.later(2.hr).'); if (m.h.folder === 'INBOX') await Later.set([m.h], at); return null; }, remember: async m => { await Contacts.keep(m.h.from); return null; },
      reply: async (m, a) => { Compose.reply(m.h, await App.message(m.h), false, a.pos.length ? sArg(a, 0) : ''); return null; }, notify: (m, a) => { Shell.notify(nameOf(m.h.from), a.pos.length ? sArg(a, 0) : words(m.h.subject)); return null; } }) };
  // A message about to be sent
  const DRAFT = { name: 'Draft', props: bare({ to: d => d.to.map(a => a.email.toLowerCase()), subject: d => d.subject, text: d => d.text, files: d => d.files.map(f => f.name), reply: d => !!d.inReplyTo }),
    set: bare({ subject: (d, v) => { d.subject = str(v); d.changed = true; } }), methods: bare({ stop: (d, a) => { d.stop.push(a.pos.length ? sArg(a, 0).slice(0, 300) : 'A script stopped this.'); return null; } }) };

  function host(I, s) {
    const on = {}; I.on = on; const live = f => { const g = () => f(); g.live = true; return g; };
    I.addModule('mail', {
      on: a => { const k = evName(a); if (!['new', 'open', 'send'].includes(k)) throw fail('ValueError', `mail.on knows :new, :open and :send, not :${k}.`); (on[k] ||= []).push(fnA(a, 1)); return null; },
      command: a => { const name = sArg(a, 0).slice(0, 60), key = a.named.get('key'); commands.push({ s, I, name, key: key == null ? '' : str(key).toLowerCase().replace(/\s/g, ''), f: fnA(a, 1) }); return null; },
      write: a => { const t = a.named.get('to'), g = k => a.named.get(k) == null ? '' : str(a.named.get(k)); Compose.open({ to: t == null ? '' : typeof t === 'string' ? t : toList(t).map(str).join(', '), subject: g('subject'), text: g('text') }); return null; },
      toast: a => { toast(sArg(a, 0).slice(0, 300)); return null; }, notify: a => { Shell.notify(sArg(a, 0).slice(0, 100), a.pos.length > 1 ? sArg(a, 1).slice(0, 300) : ''); return null; },
      shown: live(() => App.shown().map(h => new Host(MAIL, { h }))), unread: live(() => big(App.unread())) }, true);
    // moods themselves are written on the Moods page; a mail script can put one on
    I.addModule('mood', { use: async a => { const n = sArg(a, 0); if (!await Moods.use(n)) throw fail('ValueError', `There's no mood called "${n}".`, 'Make it on the Moods page first.'); return null; }, hour: live(() => big(new Date().getHours())), night: live(() => new Date().getHours() < 6 || new Date().getHours() >= 20) }, true);
    I.addModule('store', { get: async a => { const r = (await load('script.' + s.id, {}))[sArg(a, 0)]; return r == null ? a.pos[1] ?? null : fromJson(r); }, set: async a => { const v = toJson(arg(a, 1)); if (v.length > 1e5) throw fail('StateError', 'One saved value can be up to 100 kB.'); const o = await load('script.' + s.id, {}); o[sArg(a, 0)] = v; await save('script.' + s.id, o); return a.pos[1]; } }, true);
  }
  async function begin(s) {
    const I = new R.Interp({ print: t => log(s, t.replace(/\n$/, '')), error: e => log(s, `${e.kind}: ${e.message}${e.line ? ` (line ${e.line})` : ''}${e.hint ? '\n' + e.hint : ''}`, true) });
    host(I, s); running.push({ s, I }); try { await I.run(s.code); } catch (e) { I.report(e); }
  }
  function end(id) { for (const r of running.filter(r => r.s.id === id)) r.I.stop(); running = running.filter(r => r.s.id !== id); commands = commands.filter(c => c.s.id !== id); }
  async function restart(s) { end(s.id); if (s.on) await begin(s); }
  async function start() { all = await load('scripts', []); for (const s of all) if (s.on) await begin(s); }
  const keep = () => save('scripts', all);

  /** Hands an event to every script that asked for it, one after another, and waits for them. */
  async function fire(kind, make) { for (const { I, s } of running.slice()) for (const f of I.on?.[kind] || []) { let t; try { await Promise.race([I.fire(f, make()), new Promise((_, no) => { t = setTimeout(() => no(new Error('It took more than 30 seconds, so Thistle Mail went on without it.')), 30000); })]); } catch (e) { log(s, e.message, true); } clearTimeout(t); } }
  const has = kind => running.some(r => r.I.on?.[kind]?.length);
  const onNew = async heads => { if (has('new')) for (const h of heads) await fire('new', () => new Host(MAIL, { h })); };
  /** One script alone, on mail that's here already. */
  const runOn = async (s, heads) => { const r = running.find(r => r.s.id === s.id); for (const h of heads) for (const f of r?.I.on?.new || []) await r.I.fire(f, new Host(MAIL, { h })); };
  const onOpen = h => fire('open', () => new Host(MAIL, { h }));
  /** Gives back the reasons not to send, if any. */
  async function onSend(d) { d.stop = []; await fire('send', () => new Host(DRAFT, d)); return d.stop; }
  const runCommand = (c, h) => c.I.fire(c.f, h ? new Host(MAIL, { h }) : null);
  function key(e) { for (const c of commands) { if (!c.key) continue; const want = c.key.split('+'), k = want.pop(); if (e.key.toLowerCase() === k && ['ctrl', 'shift', 'alt', 'meta'].every(m => e[m + 'Key'] === want.includes(m))) { e.preventDefault(); runCommand(c, App.current()); return true; } } return false; }

  return { start, restart, end, keep, about, onNew, runOn, onOpen, onSend, has, key, runCommand, START, get all() { return all; }, set all(v) { all = v; }, get commands() { return commands; }, logs, watch: f => { redraw = f; }, check: code => { try { R.parse(code); return null; } catch (e) { return e; } } };
})();
