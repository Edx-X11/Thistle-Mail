/* Calendar invitations: reading them, answering them, and sending your own (iCalendar, RFC 5545 and 5546). (MIT) */
'use strict';
const Invite = (() => {
  const un = s => s.replace(/\\([nN,;\\])/g, (_, c) => /n/i.test(c) ? '\n' : c), esc = s => String(s || '').replace(/\\/g, '\\\\').replace(/\r?\n/g, '\\n').replace(/([,;])/g, '\\$1').replace(/[\x00-\x08\x0b-\x1f\x7f]/g, ''), quoted = s => `"${String(s || '').replace(/["\x00-\x1f\x7f]/g, '')}"`;
  const fold = l => { const e = new TextEncoder(); let out = '', n = 0; for (const c of l) { const b = e.encode(c).length; if (n + b > 74) { out += '\r\n '; n = 1; } out += c; n += b; } return out; };
  const pad = (n, w = 2) => String(n).padStart(w, '0'), stamp = d => d.toISOString().replace(/[-:]|\.\d+/g, '');

  /** The file as nested blocks of lines: { name, lines: [{ k, p, v, raw }], kids }. */
  function blocks(text) {
    const top = { name: '', lines: [], kids: [] }, stack = [top]; let n = 0;
    for (const raw of text.replace(/\r\n?/g, '\n').replace(/\n[ \t]/g, '').split('\n')) {
      if (++n > 20000) break; const m = /^([\w-]+)((?:;[\w-]+=(?:"[^"]*"|[^:;"]*)(?:,(?:"[^"]*"|[^:;",]*))*)*):(.*)$/s.exec(raw); if (!m) continue; const k = m[1].toUpperCase(), v = m[3];
      if (k === 'BEGIN') { if (stack.length > 8) continue; const b = { name: v.trim().toUpperCase(), lines: [], kids: [] }; stack.at(-1).kids.push(b); stack.push(b); } else if (k === 'END') { if (stack.length > 1) stack.pop(); }
      else { const p = {}; for (const x of m[2].matchAll(/;([\w-]+)=((?:"[^"]*"|[^:;"])*)/g)) p[x[1].toUpperCase()] = x[2].replace(/^"|"$/g, ''); stack.at(-1).lines.push({ k, p, v, raw }); }
    } return top;
  }

  // ---- times. A zone is a name the system knows, or rules that came with the invitation
  const offsetIn = (zone, t) => { const f = new Intl.DateTimeFormat('en-US', { timeZone: zone, hourCycle: 'h23', year: 'numeric', month: 'numeric', day: 'numeric', hour: 'numeric', minute: 'numeric', second: 'numeric' }), o = Object.fromEntries(f.formatToParts(new Date(t)).map(p => [p.type, +p.value])); return Date.UTC(o.year, o.month - 1, o.day, o.hour, o.minute, o.second) - Math.floor(t / 1000) * 1000; };
  const known = z => { for (const n of [z, z.split('/').slice(-2).join('/'), z.split('/').slice(-3).join('/')]) try { if (/\//.test(n) || /^(UTC|GMT)$/i.test(n)) { new Intl.DateTimeFormat('en', { timeZone: n }); return n; } } catch {} return ''; };
  const hhmm = s => { const m = /^([+-])(\d\d)(\d\d)/.exec(s || ''); return m ? (m[1] === '-' ? -1 : 1) * (m[2] * 60 + +m[3]) * 6e4 : 0; }, DAYS = ['SU', 'MO', 'TU', 'WE', 'TH', 'FR', 'SA'];
  /** The date of the second Sunday (2), or the last (-1), of a month. */
  const nthDay = (y, mo, nth, want) => { if (nth > 0) return 1 + (want - new Date(Date.UTC(y, mo, 1)).getUTCDay() + 7) % 7 + (nth - 1) * 7; const last = new Date(Date.UTC(y, mo + 1, 0)); return last.getUTCDate() - (last.getUTCDay() - want + 7) % 7 + (nth + 1) * 7; };
  function ruled(zone, wall) { // wall: the local time, as if it were UTC. The last change of clocks before it counts
    let best = null; for (const b of zone.kids) { const g = k => b.lines.find(l => l.k === k)?.v, from = clock(g('DTSTART')); if (from === null) continue; const r = Object.fromEntries((g('RRULE') || '').split(';').map(x => x.split('='))), to = hhmm(g('TZOFFSETTO')), y = new Date(wall).getUTCFullYear();
      const add = t => { if (t <= wall && t >= from && (!best || t > best.t)) best = { t, to }; }; add(from); if (r.FREQ === 'YEARLY') { const f = new Date(from), mo = r.BYMONTH ? r.BYMONTH - 1 : f.getUTCMonth(), d = /^(-?\d)?(SU|MO|TU|WE|TH|FR|SA)$/.exec(r.BYDAY || ''); for (const yy of [y - 1, y]) { const day = d ? nthDay(yy, mo, +(d[1] || 1), DAYS.indexOf(d[2])) : f.getUTCDate(); add(Date.UTC(yy, mo, day, f.getUTCHours(), f.getUTCMinutes())); } } }
    if (!best) { const b = zone.kids.find(k => k.name === 'STANDARD') || zone.kids[0]; return hhmm(b?.lines.find(l => l.k === 'TZOFFSETTO')?.v); } return best.to;
  }
  function clock(v) { const m = /^(\d{4})(\d\d)(\d\d)(?:T(\d\d)(\d\d)(\d\d)?)?/.exec(v || ''); return m ? Date.UTC(m[1], m[2] - 1, m[3], m[4] || 0, m[5] || 0, m[6] || 0) : null; }
  function time(l, zones) {
    if (!l) return null; const w = clock(l.v); if (w === null) return null; if (l.p.VALUE === 'DATE' || !/T/.test(l.v)) { const d = new Date(w); return { day: true, at: new Date(d.getUTCFullYear(), d.getUTCMonth(), d.getUTCDate()) }; }
    if (/Z$/.test(l.v)) return { at: new Date(w) }; const z = l.p.TZID; if (!z) { const d = new Date(w); return { at: new Date(d.getUTCFullYear(), d.getUTCMonth(), d.getUTCDate(), d.getUTCHours(), d.getUTCMinutes()), loose: true }; }
    const n = known(z); if (n) { let t = w - offsetIn(n, w); t = w - offsetIn(n, t); return { at: new Date(t), zone: n }; } if (zones[z]) return { at: new Date(w - ruled(zones[z], w)), zone: z }; const d = new Date(w); return { at: new Date(d.getUTCFullYear(), d.getUTCMonth(), d.getUTCDate(), d.getUTCHours(), d.getUTCMinutes()), loose: true, zone: z };
  }
  const span = v => { const m = /^\+?P(?:(\d+)W)?(?:(\d+)D)?(?:T(?:(\d+)H)?(?:(\d+)M)?(?:(\d+)S)?)?$/.exec(v || ''); return m ? ((+m[1] || 0) * 7 + (+m[2] || 0)) * 864e5 + ((+m[3] || 0) * 60 + (+m[4] || 0)) * 6e4 + (+m[5] || 0) * 1e3 : 0; };
  const person = l => l && { email: l.v.replace(/^mailto:/i, '').trim(), name: l.p.CN || '', says: (l.p.PARTSTAT || 'NEEDS-ACTION').toUpperCase(), raw: l.raw };

  function read(text) {
    const cal = blocks(text).kids.find(k => k.name === 'VCALENDAR'); if (!cal) return null; const evs = cal.kids.filter(k => k.name === 'VEVENT'), ev = evs[0]; if (!ev) return null; const zones = Object.fromEntries(cal.kids.filter(k => k.name === 'VTIMEZONE').map(z => [z.lines.find(l => l.k === 'TZID')?.v, z]));
    const l = k => ev.lines.find(x => x.k === k), t = k => un(l(k)?.v || '').trim(), start = time(l('DTSTART'), zones); if (!start) return null; let end = time(l('DTEND'), zones); if (!end && l('DURATION')) end = { ...start, at: new Date(+start.at + span(l('DURATION').v)) };
    return { method: (cal.lines.find(x => x.k === 'METHOD')?.v || '').trim().toUpperCase(), uid: l('UID')?.v || '', seq: +(l('SEQUENCE')?.v || 0) || 0, title: t('SUMMARY') || 'No title', where: t('LOCATION'), about: t('DESCRIPTION'), status: t('STATUS').toUpperCase(), start, end, rule: l('RRULE')?.v || '', host: person(l('ORGANIZER')), guests: ev.lines.filter(x => x.k === 'ATTENDEE').slice(0, 500).map(person), more: evs.length - 1, lines: ['UID', 'SEQUENCE', 'DTSTART', 'DTEND', 'DURATION', 'RECURRENCE-ID', 'SUMMARY', 'ORGANIZER'].map(k => l(k)?.raw).filter(Boolean), zones: cal.kids.filter(k => k.name === 'VTIMEZONE') };
  }

  const dayText = { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' }, clockText = { hour: '2-digit', minute: '2-digit' };
  function whenText(e) { const s = e.start.at, z = e.end?.at, d = x => x.toLocaleDateString([], dayText), c = x => x.toLocaleTimeString([], clockText); if (e.start.day) { const last = z ? new Date(+z - 432e5) : s; return last.toDateString() === s.toDateString() || last < s ? `${d(s)}, all day` : `${d(s)} to ${d(last)}`; } const loose = e.start.loose ? (e.start.zone ? ` (${e.start.zone} time)` : '') : ''; return (!z || +z === +s ? `${d(s)}, ${c(s)}` : z.toDateString() === s.toDateString() ? `${d(s)}, ${c(s)} to ${c(z)}` : `${d(s)}, ${c(s)} to ${d(z)}, ${c(z)}`) + loose; }
  function ruleText(r) { if (!r) return ''; const o = Object.fromEntries(r.split(';').map(x => x.split('='))), n = +o.INTERVAL || 1, unit = { DAILY: ['day', 'days'], WEEKLY: ['week', 'weeks'], MONTHLY: ['month', 'months'], YEARLY: ['year', 'years'] }[o.FREQ]; if (!unit) return 'Repeats'; const names = { MO: 'Monday', TU: 'Tuesday', WE: 'Wednesday', TH: 'Thursday', FR: 'Friday', SA: 'Saturday', SU: 'Sunday' }, days = o.FREQ === 'WEEKLY' && o.BYDAY ? ' on ' + o.BYDAY.split(',').map(d => names[d] || '').filter(Boolean).join(', ') : '', until = clock(o.UNTIL); return `Every ${n === 1 ? unit[0] : `${n} ${unit[1]}`}${days}${o.COUNT ? `, ${+o.COUNT} times` : until ? `, until ${new Date(until).toLocaleDateString([], { day: 'numeric', month: 'long', year: 'numeric' })}` : ''}`; }

  // ---- answering
  const SAYS = { ACCEPTED: ['Yes', 'accepted', 'Accepted'], TENTATIVE: ['Maybe', 'might come', 'Tentative'], DECLINED: ['No', 'declined', 'Declined'] }; let given = null;
  const zoneText = z => ['BEGIN:' + z.name, ...z.lines.map(l => l.raw), ...z.kids.flatMap(zoneText), 'END:' + z.name];
  const cal = (method, lines, zones = []) => ['BEGIN:VCALENDAR', 'PRODID:-//RBIndustries//Thistle Mail//EN', 'VERSION:2.0', 'METHOD:' + method, ...zones.flatMap(zoneText), 'BEGIN:VEVENT', ...lines, 'DTSTAMP:' + stamp(new Date()), 'END:VEVENT', 'END:VCALENDAR'].map(fold).join('\r\n') + '\r\n';
  async function answer(e, head, me, says, note) {
    const a = App.account(head.account), who = a.name || me.name || '', text = `${who || a.email} ${SAYS[says][1]}: ${e.title}\n${whenText(e)}${note ? '\n\n' + note : ''}`;
    await api('send', { outgoing: { account: head.account, at: new Date(Date.now() + 1500).toISOString(), draft: { to: [{ name: e.host.name, email: e.host.email }], subject: `${SAYS[says][2]}: ${e.title}`.replace(/[\r\n]+/g, ' '), text, calendar: cal('REPLY', [...e.lines, `ATTENDEE;PARTSTAT=${says}${who ? ';CN=' + quoted(who) : ''}:mailto:${me.email}`, ...(note ? ['COMMENT:' + esc(note)] : [])], e.zones), method: 'REPLY' } } });
    given[e.uid] = { says, seq: e.seq, at: Date.now() }; await save('invites', Object.fromEntries(Object.entries(given).sort(([, x], [, y]) => y.at - x.at).slice(0, 500)));
  }

  /** The card above a message, or null when there's nothing to show. */
  async function card(head, m) {
    const p = m.parts.find(p => p.type === 'text/calendar') || m.parts.find(p => /\.ics$/i.test(p.name)); if (!p || p.size > 2e6) return null; let e, text; try { text = await (await fetch(fileUrl(head, p.index))).text(); e = read(text); } catch { return null; } if (!e) return null; given ||= await load('invites', {});
    const own = new Set(App.accounts().map(a => a.email.toLowerCase())), acc = App.account(head.account)?.email || '', guest = e.guests.find(g => g.email.toLowerCase() === acc.toLowerCase()) || e.guests.find(g => own.has(g.email.toLowerCase())), me = guest || { email: acc, name: '' }, mine = e.host && own.has(e.host.email.toLowerCase()), past = +(e.end || e.start).at < Date.now() && !e.rule, off = e.method === 'CANCEL' || e.status === 'CANCELLED';
    const box = h('section', { class: 'invite', 'aria-label': 'Invitation' }), facts = (k, v) => v && [h('dt', {}, k), h('dd', {}, v)], going = e.guests.filter(g => g.says === 'ACCEPTED').length;
    const draw = () => {
      const was = given[e.uid]?.seq >= e.seq ? given[e.uid].says : '', reply = e.method === 'REPLY', g = e.guests[0]; box.replaceChildren(...[h('p', { class: 'kind' }, reply ? 'Answer to your invitation' : off ? 'This was called off' : e.method === 'REQUEST' ? 'Invitation' : 'Event'), h('h3', { class: off ? 'off' : '' }, e.title), reply && g && h('p', { class: 'said' }, h('b', {}, g.name || g.email), ` ${SAYS[g.says]?.[1] || 'answered'}.`), h('dl', {}, facts('When', whenText(e)), facts('Repeats', ruleText(e.rule)), facts('Where', /^https:\/\/\S+$/.test(e.where) ? h('a', { href: e.where, target: '_blank', rel: 'noopener noreferrer' }, e.where) : e.where.slice(0, 500)), !reply && facts('From', e.host && (e.host.name ? `${e.host.name} <${e.host.email}>` : e.host.email)), !reply && e.guests.length > 1 && facts('Asked', `${e.guests.length} people${going ? `, ${going} coming` : ''}`))].filter(Boolean));
      if (e.about && !m.text?.trim() && !m.html) box.append(h('p', { class: 'about' }, e.about.slice(0, 3000))); const ask = !reply && !off && e.method === 'REQUEST' && e.host && goodAddress(e.host.email) && !mine;
      if (ask && past) box.append(h('p', { class: 'dim' }, 'This is over.')); else if (ask) box.append(h('div', { class: 'acts' }, Object.entries(SAYS).map(([k, [t]]) => h('button', { class: was === k ? 'main' : '', 'aria-pressed': String(was === k), onclick: busy(async () => { await answer(e, head, me, k, note.value.trim()); toast(`${e.host.name || e.host.email} gets your answer.`); draw(); }) }, t))), h('details', {}, h('summary', {}, 'Add a note'), note), h('p', { class: 'dim' }, was ? `You said ${SAYS[was][0].toLowerCase()}. You can change it.` : `Your answer goes to ${e.host.email}.`));
      if (!reply && !off) box.append(h('div', { class: 'acts' }, h('a', { href: fileUrl(head, p.index), download: (e.title.replace(/[^\p{L}\p{N} _-]+/gu, '').trim().slice(0, 60) || 'event') + '.ics' }, 'Save for your calendar'), e.more > 0 && h('span', { class: 'dim' }, `The file has ${e.more} more.`)));
    }, note = h('input', { maxlength: 500, 'aria-label': 'Note', placeholder: 'I might be ten minutes late' }); draw(); return { box, part: p };
  }

  /** Your own, from the writing window. */
  function make(done, was) {
    const d0 = new Date(Date.now() + 864e5); d0.setMinutes(0, 0, 0); const local = d => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`, from = h('input', { type: 'datetime-local', placeholder: '2027-05-01T18:00', value: was?.from || local(d0) }), to = h('input', { type: 'datetime-local', placeholder: '2027-05-01T18:00', value: was?.to || local(new Date(+d0 + 36e5)) }), all = h('input', { type: 'checkbox', checked: !!was?.all }), where = h('input', { maxlength: 300, value: was?.where || '', autocomplete: 'off', placeholder: 'A place, or a link to a call' }), rep = h('select', {}, [['', 'Never'], ['DAILY', 'Every day'], ['WEEKLY', 'Every week'], ['MONTHLY', 'Every month'], ['YEARLY', 'Every year']].map(([v, t]) => h('option', { value: v }, t))), err = h('p', { class: 'err', role: 'alert' }); rep.value = was?.rep || '';
    let gap = new Date(to.value) - new Date(from.value); from.addEventListener('change', () => { const t = new Date(from.value); if (!isNaN(t)) to.value = local(new Date(+t + Math.max(0, gap))); }); to.addEventListener('change', () => { gap = new Date(to.value) - new Date(from.value); });
    const d = dialog('Ask people to something', h('p', {}, 'The subject is its name, and everyone you write to is asked. Their answers come back as mail.'), h('label', {}, 'Starts', from), h('label', {}, 'Ends', to), h('label', { class: 'tick' }, all, 'All day'), h('label', {}, 'Where', where), h('label', {}, 'Repeats', rep), err, h('div', { class: 'acts' }, h('button', { class: 'main', onclick: () => { const a = new Date(from.value), z = new Date(to.value); if (isNaN(a) || isNaN(z) || z < a) { err.textContent = 'It has to end after it starts.'; return; } done({ from: from.value, to: to.value, all: all.checked, where: where.value.trim(), rep: rep.value }); d.close(); } }, 'Add it'))); return d;
  }
  /** The calendar part of a message that asks people to something. */
  function request(x, draft, me) {
    const a = new Date(x.from), z = new Date(x.to), day = d => `${d.getFullYear()}${pad(d.getMonth() + 1)}${pad(d.getDate())}`, zone = x.rep ? Intl.DateTimeFormat().resolvedOptions().timeZone : '', wall = d => `${day(d)}T${pad(d.getHours())}${pad(d.getMinutes())}00`, next = new Date(z.getFullYear(), z.getMonth(), z.getDate() + 1);
    const t = x.all ? [`DTSTART;VALUE=DATE:${day(a)}`, `DTEND;VALUE=DATE:${day(next)}`] : zone && zone !== 'UTC' ? [`DTSTART;TZID=${zone}:${wall(a)}`, `DTEND;TZID=${zone}:${wall(z)}`] : [`DTSTART:${stamp(a)}`, `DTEND:${stamp(z)}`], host = `${me.name ? ';CN=' + quoted(me.name) : ''}:mailto:${me.email}`;
    return cal('REQUEST', [`UID:${crypto.randomUUID()}@thistle-mail`, 'SEQUENCE:0', ...t, `SUMMARY:${esc(draft.subject)}`, x.where && `LOCATION:${esc(x.where)}`, draft.text.trim() && `DESCRIPTION:${esc(draft.text.trim().slice(0, 4000))}`, x.rep && `RRULE:FREQ=${x.rep}`, 'STATUS:CONFIRMED', `ORGANIZER${host}`, `ATTENDEE;ROLE=CHAIR;PARTSTAT=ACCEPTED${host}`, ...[...draft.to, ...draft.cc].map(p => `ATTENDEE;ROLE=REQ-PARTICIPANT;PARTSTAT=NEEDS-ACTION;RSVP=TRUE${p.name ? ';CN=' + quoted(p.name) : ''}:mailto:${p.email}`)].filter(Boolean), !x.all && zone && zone !== 'UTC' ? [zoneFor(zone, a.getFullYear())] : []);
  }
  /** Other programs want the zone's rules in the file. This finds when the clocks change by asking the system. */
  function zoneFor(zone, y) {
    const off = m => { const s = m < 0 ? '-' : '+', a = Math.abs(m) / 6e4; return s + pad(Math.floor(a / 60)) + pad(a % 60); }, base = offsetIn(zone, Date.UTC(y, 0, 1)), kids = []; let was = base;
    for (let t = Date.UTC(y, 0, 1); t < Date.UTC(y + 1, 0, 1); t += 36e5) { const o = offsetIn(zone, t); if (o === was) continue; const w = new Date(t + was), n = Math.ceil(w.getUTCDate() / 7), last = w.getUTCDate() + 7 > new Date(Date.UTC(w.getUTCFullYear(), w.getUTCMonth() + 1, 0)).getUTCDate(); kids.push({ name: o > was ? 'DAYLIGHT' : 'STANDARD', kids: [], lines: [`DTSTART:1970${pad(w.getUTCMonth() + 1)}${pad(nthDay(1970, w.getUTCMonth(), last ? -1 : n, w.getUTCDay()))}T${pad(w.getUTCHours())}0000`, `RRULE:FREQ=YEARLY;BYMONTH=${w.getUTCMonth() + 1};BYDAY=${last ? -1 : n}${DAYS[w.getUTCDay()]}`, `TZOFFSETFROM:${off(was)}`, `TZOFFSETTO:${off(o)}`].map(raw => ({ raw })) }); was = o; }
    if (!kids.length) kids.push({ name: 'STANDARD', kids: [], lines: [`DTSTART:19700101T000000`, `TZOFFSETFROM:${off(base)}`, `TZOFFSETTO:${off(base)}`].map(raw => ({ raw })) }); return { name: 'VTIMEZONE', lines: [{ raw: 'TZID:' + zone }], kids };
  }
  const sum = x => { const e = { start: { at: new Date(x.from), day: x.all }, end: { at: x.all ? new Date(+new Date(x.to) + 864e5) : new Date(x.to) } }; return whenText(e) + (x.where ? `. ${x.where}` : ''); };
  return { read, card, make, request, whenText, ruleText, sum };
})();
globalThis.Invite = Invite;
