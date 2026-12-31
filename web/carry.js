/* Taking your setup to another device in one locked file, and looking for a newer version. (MIT) */
'use strict';
const Carry = (() => {
  const KEYS = ['settings', 'contacts', 'groups', 'texts', 'feeds', 'scripts', 'moods/moods', 'moods/mood.spaces', 'moods/mood.quiet'];
  function out() {
    const p = h('input', { type: 'text', autocomplete: 'off', spellcheck: 'false' }), e = h('p', { class: 'err', role: 'alert' }), d = dialog('Take your setup with you', h('p', {}, 'One file with your settings, contacts, feeds, scripts, moods and the list of your accounts. It\'s locked with a password.'), h('p', {}, 'The passwords of your accounts, and pictures and sounds of your own, stay here, so you sign in again on the other device. Mail comes from your providers.'), h('label', {}, 'Password for the file', p, h('small', {}, 'At least 10 characters. A few random words work well.')), e, h('div', { class: 'acts' }, h('button', { class: 'main', onclick: busy(async () => {
      if (p.value.length < 10) { e.textContent = 'Use at least 10 characters.'; return; } const kept = {}; for (const k of [...KEYS, ...Scripts.all.map(s => 'script.' + s.id)]) { const v = await load(k, null); if (v != null) kept[k] = v; }
      const accounts = App.accounts().map(({ id, provider, name, email, user, sign, imap, smtp, signature, color, files, web, others }) => ({ id, provider, name, email, user, sign, imap, smtp, signature, color, files, web, others })); Places.give('thistle-mail-setup.thistle', await Seal.lock(p.value, { text: JSON.stringify({ setup: 1, kept, accounts }), files: [] }), 'application/octet-stream'); d.close(); toast('Saved. Open it on the other device under Settings.');
    }) }, 'Save the file'))); p.focus();
  }
  async function back() {
    const f = await Places.pickFile('.thistle'); if (!f) return; if (f.size > 3e7) throw new Error('That file is too big to be a setup.'); const t = await f.text(), p = h('input', { type: 'password', autocomplete: 'off' }), e = h('p', { class: 'err', role: 'alert' });
    const d = dialog('Bring in your setup', h('p', {}, 'Settings, contacts, feeds, scripts and moods here are replaced by the ones in the file. Accounts you have here stay.'), h('label', {}, 'Password for the file', p), e, h('div', { class: 'acts' }, h('button', { class: 'main', onclick: busy(async () => {
      let o; try { o = JSON.parse((await Seal.open(p.value, t)).text); } catch (x) { e.textContent = x instanceof SyntaxError ? "That's a sealed message, not a setup." : x.message; return; } if (o?.setup !== 1 || typeof o.kept !== 'object') { e.textContent = "That's not a setup this version can read."; return; }
      const here = App.accounts(), same = {}, wait = []; for (const a of Array.isArray(o.accounts) ? o.accounts.slice(0, 100) : []) { const x = here.find(y => a.sign === 'web' ? y.provider === a.provider : y.email && y.email.toLowerCase() === String(a.email).toLowerCase()); if (x) same[a.id] = x.id; else if (a.sign === 'web') { try { await api('add', { new: { ...a, id: '' } }); } catch {} } else wait.push(a); }
      for (const [k, v] of Object.entries(o.kept)) if (KEYS.includes(k) || /^script\.[\w-]{1,40}$/.test(k)) await save(k, k === 'moods/mood.spaces' && v && typeof v === 'object' ? Object.fromEntries(Object.entries(v).map(([a, m]) => [same[a] || a, m])) : v); await save('waiting', wait); d.close(); sessionStorage.setItem('setup', '1'); location.reload();
    }) }, 'Bring it in'))); p.focus();
  }
  /** Accounts from the other device that still need their password. */
  async function waiting() { const l = await load('waiting', []), have = new Set(App.accounts().map(a => (a.email || '').toLowerCase())); return l.filter(a => !have.has(String(a.email).toLowerCase())); }

  const newer = (a, b) => { const x = a.replace(/^v/, '').split('.').map(Number), y = b.replace(/^v|-.*$/g, '').split('.').map(Number); for (let i = 0; i < 3; i++) if ((x[i] || 0) !== (y[i] || 0)) return (x[i] || 0) > (y[i] || 0); return false; };
  /** Asks GitHub. Only when you press the button, or once a week if you ticked that. */
  async function updates(quiet) {
    let r; try { const x = await api('fetch', { url: 'https://api.github.com/repos/Edx-X11/Thistle-Mail/releases/latest' }); r = JSON.parse(new TextDecoder().decode(unb64(x.body))); } catch { if (!quiet) toast("GitHub couldn't say. Try again later."); return; }
    if (!/^v?\d+\.\d+\.\d+$/.test(r?.tag_name || '')) { if (!quiet) toast("GitHub couldn't say. Try again later."); return; } if (newer(r.tag_name, App.info.version)) { if (await toast(`Thistle Mail ${r.tag_name.replace(/^v/, '')} is out. You have ${App.info.version}.`, 'See it', 15000)) App.outside('https://github.com/Edx-X11/Thistle-Mail/releases/latest'); } else if (!quiet) toast('You have the newest version.');
  }
  async function start() { if (sessionStorage.getItem('setup')) { sessionStorage.removeItem('setup'); if ((await waiting()).length) Setup.add('Your setup is here. Sign in to your accounts to finish.'); else toast('Your setup is here.'); } if (App.settings.updates) { const last = await load('updates.last', 0); if (Date.now() - last > 6048e5) { await save('updates.last', Date.now()); updates(true); } } }
  return { out, back, waiting, updates, newer, start };
})();
globalThis.Carry = Carry;
