/* Adding and changing accounts. (MIT) */
'use strict';
const Setup = (() => {
  const link = (href, t) => h('a', { href, target: '_blank', rel: 'noopener noreferrer' }, t);
  function add(why) {
    const phone = ['android', 'ios'].includes(App.info.platform), d = dialog('Add an account'), s = d.querySelector('.sheet');
    const mail = h('input', { type: 'email', autocomplete: 'email', placeholder: 'you@example.com', required: true }), err = h('p', { class: 'err', role: 'alert' });
    const kinds = h('div', { class: 'kinds' }), seek = h('input', { type: 'search', autocomplete: 'off', placeholder: 'Name or ending, like posteo or wp.pl', oninput: () => list() }), list = () => { const q = seek.value.trim().toLowerCase().replace(/^.*@/, ''); kinds.replaceChildren(...App.providers.filter(p => q ? p.name.toLowerCase().includes(q) || p.domains?.some(x => x.startsWith(q)) || p.id === 'other' : p.top).map(p => h('button', { onclick: () => choose(p, mail.value.trim(), true) }, p.name))); }; list();
    s.append(...[why && h('p', {}, why), h('form', { class: 'sheet', style: 'padding:0', onsubmit: async e => { e.preventDefault(); err.textContent = ''; b.disabled = true; try { const r = await api('find', { email: mail.value }); choose(r.provider, mail.value.trim(), r.sure); } catch (x) { err.textContent = x.message; } b.disabled = false; } }, h('label', {}, 'Your email address', mail), err), h('p', { class: 'dim' }, 'Or pick a provider:'), kinds, h('label', {}, `Find another (${App.providers.length - 1} services)`, seek)].filter(Boolean));
    const b = h('button', { class: 'main' }, 'Next'); s.querySelector('form').append(h('div', { class: 'acts' }, b));
    const choose = (p, email, sure) => { d.close(); d.remove(); p.sign === 'web' || p.desk && phone ? web(p) : form(p, email, sure); };
  }
  /** Providers no other app can read: a shortcut to their own site. */
  function web(p) {
    const d = dialog(p.name, h('p', {}, p.help), h('div', { class: 'acts' }, h('button', { class: 'main', onclick: busy(async () => { const a = await api('add', { new: { sign: 'web', provider: p.id, name: p.name, email: '', web: p.web } }); await App.added(a); d.close(); toast(`${p.name} is in your list. It opens on its own site.`); }) }, 'Add a shortcut'), h('button', { onclick: () => { d.close(); add(); } }, 'Back')));
  }
  function servers(p, a) {
    const one = (label, k, v) => { const host = h('input', { value: v?.host || '', autocapitalize: 'off', spellcheck: 'false', 'aria-label': label + ' server' }), port = h('input', { value: v?.port || '', inputmode: 'numeric', 'aria-label': label + ' port' }), sec = h('select', { 'aria-label': label + ' security' }, h('option', { value: 'tls' }, 'TLS'), h('option', { value: 'starttls' }, 'STARTTLS')); sec.value = v?.security || 'tls'; return { get: () => ({ host: host.value.trim(), port: +port.value, security: sec.value, ...(v?.pin && v.host === host.value.trim() ? { pin: v.pin } : {}) }), row: h('div', { class: 'field' }, label + ' mail', h('div', { class: 'pair' }, host, port, sec)) }; };
    const i = one('Incoming', 'imap', a?.imap || p.imap), o = one('Outgoing', 'smtp', a?.smtp || p.smtp); return { imap: i.get, smtp: o.get, rows: [i.row, o.row] };
  }
  const who = { google: 'Google', yahoo: 'Yahoo' }, help = 'https://github.com/Edx-X11/Thistle-Mail/wiki/Signing-In';
  /** mode is 'password' or 'browser'. Left out, it's the way this account signs in, or the easiest way this build has. */
  function form(p, email = '', sure = true, a = null, mode = '') {
    // An iPhone puts the app to sleep while Safari is open, so the way back would be shut
    const own = App.info.signIn?.[p.browser], can = p.browser && App.info.platform !== 'ios' && (own || p.browser === 'google'), br = can && (mode ? mode === 'browser' : a ? a.sign === p.browser : own) ? p.browser : '';
    const ms = p.sign === 'microsoft' && (!a || a.sign === 'microsoft'), name = h('input', { autocomplete: 'name', value: a?.name || '' }), mail = h('input', { type: 'email', autocomplete: 'email', value: a?.email || email, required: true, readOnly: !!a }), user = h('input', { value: a?.user || '', autocapitalize: 'off', spellcheck: 'false', placeholder: 'Usually your address' }), pass = h('input', { type: 'password', autocomplete: 'off' }), err = h('p', { class: 'err', role: 'alert' }), sv = servers(p, a), client = h('input', { autocapitalize: 'off', spellcheck: 'false', autocomplete: 'off' }), secret = h('input', { autocapitalize: 'off', spellcheck: 'false', autocomplete: 'off' }), go = h('button', { class: 'main' }, br ? `Sign in with ${who[br]}` : ms ? 'Sign in with Microsoft' : a ? 'Sign in again' : 'Add account');
    const what = () => ({ id: a?.id || '', provider: p.id, name: name.value.trim(), email: mail.value.trim(), user: user.value.trim(), pass: pass.value, sign: p.sign, imap: sv.imap(), smtp: sv.smtp(), files: !!p.files, signature: a?.signature || '', color: a?.color || '' });
    const done = async x => { await App.added(x); d.close(); toast(a ? 'Signed in again.' : `${x.email} is ready.`); };
    const d = dialog(a ? `Sign in to ${a.email}` : p.name, br ? h('p', {}, `${who[br]}'s own page opens in your browser. Say yes there and come back. Thistle Mail never sees your password.`) : h('p', {}, p.help, ' ', p.link && link(p.link, ms ? 'Open that setting' : p.sign === 'app' ? 'Make an app password' : 'Make one')), !sure && h('p', { class: 'err' }, "These servers are a guess. Check them against your provider's help pages before you sign in."), h('form', { class: 'sheet', style: 'padding:0', onsubmit: async e => { e.preventDefault(); err.textContent = ''; go.disabled = true; const t = go.textContent; go.textContent = 'Signing in…'; try { if (br) await browser(br, what(), client.value.trim(), secret.value.trim(), done); else if (ms) await microsoft(what(), client.value.trim(), done); else await done(await api('add', { new: what() })); } catch (x) { err.textContent = x.message; } go.disabled = false; go.textContent = t; } },
      h('label', {}, 'Your name', name, h('small', {}, 'People see this when you write to them.')), h('label', {}, 'Email address', mail), !ms && !br && h('label', {}, p.sign === 'app' ? 'App password' : 'Password', pass, h('small', {}, `It's kept on this device, encrypted, and only sent to ${p.id === 'other' ? 'your mail servers' : p.name}.`)),
      br && !own && a?.sign !== br && [h('label', {}, `${who[br]} client ID`, client, h('small', {}, "This build doesn't have its own yet. ", link(help, 'How to make one, free'))), h('label', {}, 'Client secret', secret)],
      ms && !App.info.signIn?.microsoft && h('label', {}, 'Microsoft client ID', client, h('small', {}, "This build doesn't have its own yet. ", link('https://github.com/Edx-X11/Thistle-Mail/wiki/Signing-In', 'How to make one, free'))),
      h('details', { open: !sure || p.id === 'other' && !p.imap }, h('summary', {}, 'Servers'), h('div', { class: 'sheet', style: 'padding:10px 0 0' }, sv.rows, h('label', {}, 'User name', user))), err, h('div', { class: 'acts' }, go, can && h('button', { type: 'button', onclick: () => { d.close(); form(p, mail.value.trim(), sure, a, br ? 'password' : 'browser'); } }, br ? 'Use an app password' : `Sign in with ${who[p.browser]}`), h('button', { type: 'button', onclick: () => { d.close(); if (!a) add(); } }, a ? 'Cancel' : 'Back'))));
  }
  async function browser(kind, a, client, secret, done) {
    const s = await api('browser', { account: a.id, what: kind, client, secret, email: a.email }), name = who[kind]; let open = true;
    await new Promise((ok, no) => {
      const code = s.type && h('input', { autocapitalize: 'off', spellcheck: 'false', autocomplete: 'off' });
      const d = dialog(`Sign in with ${name}`, h('p', {}, s.type ? `Say yes on ${name}'s page, then type the code it shows you.` : `Say yes on ${name}'s page, then come back here.`), h('div', { class: 'acts' }, h('a', { class: 'main', href: s.page, target: '_blank', rel: 'noopener noreferrer' }, `Open ${name}'s page`)), s.type ? h('form', { class: 'sheet', style: 'padding:0', onsubmit: e => { e.preventDefault(); look(); } }, h('label', {}, 'Code', code), h('div', { class: 'acts' }, h('button', {}, 'Go on'))) : h('p', { role: 'status' }, 'Waiting for you to finish there…'));
      d.addEventListener('close', () => { if (open) { open = false; ok(); } });
      const look = async () => { if (!open) return; try { const r = await api('browser-finish', { id: s.id, code: code ? code.value.trim() : '', new: a }); if (r.account) { open = false; d.close(); await done(r.account); return ok(); } if (!s.type) setTimeout(look, s.every * 1000); } catch (e) { open = false; d.close(); no(e); } }; if (!s.type) setTimeout(look, s.every * 1000);
    });
  }
  async function microsoft(a, client, done) {
    const s = await api('microsoft', { client }); let open = true;
    await new Promise((ok, no) => {
      const say = h('p', { role: 'status' }, 'Waiting for you to finish there…'), d = dialog('Sign in with Microsoft', h('p', {}, 'Type this code on Microsoft\'s page:'), h('p', { class: 'bigcode' }, s.code), h('div', { class: 'acts' }, h('a', { href: s.page, target: '_blank', rel: 'noopener noreferrer' }, 'Open Microsoft\'s page'), h('button', { onclick: async () => { try { await navigator.clipboard.writeText(s.code); toast('Copied.'); } catch { toast("Couldn't copy it."); } } }, 'Copy code')), say); d.addEventListener('close', () => { if (open) { open = false; ok(); } });
      const look = async () => { if (!open) return; try { const r = await api('microsoft-finish', { id: s.id, new: a }); if (r.account) { open = false; d.close(); await done(r.account); return ok(); } setTimeout(look, s.every * 1000); } catch (e) { open = false; d.close(); no(e); } }; setTimeout(look, s.every * 1000);
    });
  }
  function change(a) {
    if (a.sign === 'web') { remove(a); return; } const p = App.providers.find(p => p.id === a.provider) || App.providers.at(-1), name = h('input', { value: a.name }), sig = h('textarea', { rows: 4 }), color = h('input', { type: 'color', value: a.color || App.color(a) }); sig.value = a.signature || '';
    const d = dialog(a.email, h('label', {}, 'Your name', name), h('label', {}, 'Signature', sig), h('label', { class: 'tick' }, color, 'Colour in the list'), h('div', { class: 'acts' }, h('button', { class: 'main', onclick: busy(async () => { await api('edit', { account: a.id, name: name.value.trim(), signature: sig.value, color: color.value }); await App.reload(); d.close(); }) }, 'Save'), h('button', { onclick: () => { d.close(); form(p, a.email, true, a); } }, 'Sign in again'), h('button', { class: 'risk', onclick: () => { d.close(); remove(a); } }, 'Remove account')));
  }
  async function remove(a) { if (!await ask(`Remove ${a.email || a.name}?`, a.sign === 'web' ? 'This takes away the shortcut.' : 'This forgets the password and the mail saved here. Everything stays with your provider.', 'Remove', true)) return; try { await api('remove', { account: a.id }); await App.reload(); } catch (e) { oops(e); } }
  return { add, change, again: a => form(App.providers.find(p => p.id === a.provider) || App.providers.at(-1), a.email, true, a) };
})();
