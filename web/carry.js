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
  /** Asks GitHub once a day unless that's switched off, fetches what's new, and says when it's ready. */
  const PAGE = 'https://github.com/Edx-X11/Thistle-Mail/releases/latest'; let loud = false, getting = false, said = '';
  async function updates(quiet) {
    loud = !quiet; let s; try { s = await api('update'); } catch (e) { if (!quiet) toast(e.message); return; }
    if (!s.new) { if (!quiet) toast('You have the newest version.'); return; } if (s.ready) { ready(s); return; }
    if (s.how === 'hand') { if (!quiet || said !== s.new) { said = s.new; if (await toast(`Thistle Mail ${s.new} is out. You have ${s.now}.`, 'See it', 15000)) App.outside(PAGE); } return; }
    if (getting || quiet && navigator.connection?.type === 'cellular') return; // not out of someone's data allowance
    getting = true; if (!quiet) toast(`Getting ${s.new}…`); await api('update-get', { text: s.new }).catch(e => { getting = false; if (!quiet) toast(e.message); });
  }
  async function got({ state, error }) { getting = false; await save('updates.wait', state.ready); if (error) { if (loud) toast(error); } else if (state.ready) ready(state); }
  async function ready(s) {
    const phone = s.how === 'android'; if (!await toast(`Thistle Mail ${s.new} is ready.${phone ? '' : ' It goes in when you close the app.'}`, phone ? 'Install' : 'Restart now', 15000)) return;
    if (phone) Shell.send('install'); else try { await api('restart'); document.body.replaceChildren(h('div', { class: 'none', style: 'padding-top:30vh' }, h('h2', {}, 'Updating…'), h('p', {}, 'Thistle Mail opens again in a moment.'))); } catch (e) { toast(e.message); }
  }
  async function daily() { if (!(App.settings.updates ?? true)) return; const last = await load('updates.last', 0), wait = await load('updates.wait', false); if (wait && !daily.ran || Math.abs(Date.now() - last) > 20 * 36e5) { await save('updates.last', Date.now()); await updates(true); } daily.ran = true; }
  async function start() {
    if (sessionStorage.getItem('setup')) { sessionStorage.removeItem('setup'); if ((await waiting()).length) Setup.add('Your setup is here. Sign in to your accounts to finish.'); else toast('Your setup is here.'); }
    const v = App.info.version, was = await load('version', ''); if (was !== v) { await save('version', v); await save('updates.wait', false); if (was && newer(v, was)) toast(`Updated to ${v}.`, "What's new", 12000).then(y => y && App.outside(`https://github.com/Edx-X11/Thistle-Mail/releases/tag/v${v}`)); }
    setTimeout(daily, 8000); setInterval(daily, 36e5);
  }
  return { out, back, waiting, updates, got, newer, start };
})();
globalThis.Carry = Carry;
