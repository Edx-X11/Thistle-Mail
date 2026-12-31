/* Patch accounts: a name, a password and an authenticator code (TOTP, RFC 6238: Google Authenticator, Microsoft
   Authenticator, Aegis...). (MIT)
   There is no server, so an account is a signing key kept on this device, encrypted with the password. The code is
   checked here too: it stops someone at your keyboard who knows the password, but not someone who copies the files
   and rewrites the program. The backup file carries the account to another device. */
(function (root) {
'use strict';
const sub = crypto.subtle, te = new TextEncoder(), rnd = n => crypto.getRandomValues(new Uint8Array(n));
const b64 = b => btoa(String.fromCharCode(...new Uint8Array(b))), unb64 = s => Uint8Array.from(atob(s), c => c.charCodeAt(0));
const A32 = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567', ROUNDS = 600000, ALG = { name: 'ECDSA', namedCurve: 'P-256' };
const b32 = b => { let o = '', v = 0, n = 0; for (const x of b) { v = (v << 8) | x; n += 8; while (n >= 5) { o += A32[(v >>> (n - 5)) & 31]; n -= 5; } v &= 31; } return n ? o + A32[(v << (5 - n)) & 31] : o; };
const unb32 = s => { const o = []; let v = 0, n = 0; for (const c of s.toUpperCase().replace(/[^A-Z2-7]/g, '')) { v = (v << 5) | A32.indexOf(c); n += 5; if (n >= 8) { o.push((v >>> (n - 8)) & 255); n -= 8; } v &= 255; } return new Uint8Array(o); };
async function totp(secret, step) {
  const k = await sub.importKey('raw', unb32(secret), { name: 'HMAC', hash: 'SHA-1' }, false, ['sign']), m = new DataView(new ArrayBuffer(8)); m.setUint32(0, Math.floor(step / 2 ** 32)); m.setUint32(4, step >>> 0);
  const h = new Uint8Array(await sub.sign('HMAC', k, m.buffer)), o = h[19] & 15; return String((((h[o] & 127) << 24) | (h[o + 1] << 16) | (h[o + 2] << 8) | h[o + 3]) % 1e6).padStart(6, '0');
}
const now = () => Math.floor(Date.now() / 30000);
/** The time step a code belongs to (one either side is allowed for slow clocks), or null. */
async function check(secret, code, last = 0) { code = String(code).replace(/\s/g, ''); for (const d of [0, -1, 1]) { const t = now() + d; if (t > last && await totp(secret, t) === code) return t; } return null; }
const keyOf = async (pw, salt, rounds) => sub.deriveKey({ name: 'PBKDF2', hash: 'SHA-256', salt, iterations: rounds }, await sub.importKey('raw', te.encode(pw.normalize('NFKC')), 'PBKDF2', false, ['deriveKey']), { name: 'AES-GCM', length: 256 }, false, ['encrypt', 'decrypt']);
async function seal(pw, data, name) { const salt = rnd(16), iv = rnd(12); return { v: 1, app: 'thistle-patch', name, rounds: ROUNDS, salt: b64(salt), iv: b64(iv), box: b64(await sub.encrypt({ name: 'AES-GCM', iv, additionalData: te.encode(name) }, await keyOf(pw, salt, ROUNDS), te.encode(JSON.stringify(data)))) }; }
async function unseal(pw, a) { if (!(a.rounds >= 100000 && a.rounds <= 5e6)) throw new Error('This backup file is damaged.'); try { const iv = unb64(a.iv); return JSON.parse(new TextDecoder().decode(await sub.decrypt({ name: 'AES-GCM', iv, additionalData: te.encode(a.name) }, await keyOf(pw, unb64(a.salt), a.rounds), unb64(a.box)))); } catch { throw new Error('That password is wrong.'); } }

const Account = {
  totp, check, b32,
  strong: pw => pw.length >= 10 ? null : 'Use at least 10 characters. A few random words work well.',
  /** Step one: a new key and authenticator secret, saved only once finish() has seen a working code. */
  async begin(name, pw) {
    const e = Account.strong(pw); if (e) throw new Error(e);
    const k = await sub.generateKey(ALG, true, ['sign', 'verify']), secret = b32(rnd(20)), codes = Array.from({ length: 6 }, () => b32(rnd(5)).toLowerCase().replace(/(.{4})/, '$1-'));
    return { name, pw, secret, codes, uri: `otpauth://totp/${encodeURIComponent('Thistle Patch:' + name)}?secret=${secret}&issuer=${encodeURIComponent('Thistle Patch')}&algorithm=SHA1&digits=6&period=30`, priv: await sub.exportKey('jwk', k.privateKey), pub: b64(await sub.exportKey('raw', k.publicKey)) };
  },
  async finish(d, code, store) { const t = await check(d.secret, code); if (t === null) throw new Error("That code doesn't match. Check that your phone's clock is right, then try the next one."); await store.set('patch.account', await seal(d.pw, { priv: d.priv, pub: d.pub, secret: d.secret, codes: d.codes }, d.name)); await store.set('patch.lock', { last: t, fails: 0, until: 0 }); return Account.identity(d.name, d); },
  async open(pw, code, store) {
    const a = await store.get('patch.account'), l = await store.get('patch.lock') || { last: 0, fails: 0, until: 0 }; if (Date.now() < l.until) throw new Error(`Too many tries. Wait ${Math.ceil((l.until - Date.now()) / 1000)} seconds.`);
    const miss = async m => { l.fails++; if (l.fails >= 5) l.until = Date.now() + Math.min(3600e3, 30e3 * 2 ** (l.fails - 5)); await store.set('patch.lock', l); throw new Error(m); };
    let d; try { d = await unseal(pw, a); } catch (e) { return miss(e.message); }
    const c = String(code).trim().toLowerCase(), t = await check(d.secret, c, l.last);
    if (t !== null) l.last = t; else if (d.codes.includes(c)) { d.codes = d.codes.filter(x => x !== c); await store.set('patch.account', await seal(pw, d, a.name)); } else return miss("That code isn't right, or it was used already.");
    l.fails = 0; l.until = 0; await store.set('patch.lock', l); return Account.identity(a.name, d);
  },
  async identity(name, d) { const me = new root.Patch.Identity(); me.key = await sub.importKey('jwk', d.priv, ALG, false, ['sign']); me.pub = d.pub.replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, ''); me.id = await root.Patch.Identity.idOf(me.pub); me.nick = name; me.account = true; return me; },
  valid: a => a && a.app === 'thistle-patch' && a.v === 1 && ['name', 'salt', 'iv', 'box'].every(k => typeof a[k] === 'string') && a.name.length <= 20 && a.box.length < 20000,
};
root.Account = Account;
})(globalThis);
