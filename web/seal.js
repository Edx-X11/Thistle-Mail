/* Sealed messages: locked with a password you and the other person agree on some other way. (MIT)
   PBKDF2-HMAC-SHA256 (600,000 rounds) makes the key, AES-256-GCM locks the words and the files. The subject, and who
   wrote to whom, still travel in the open. */
'use strict';
const Seal = (() => {
  const sub = globalThis.crypto?.subtle, te = new TextEncoder(), rnd = n => crypto.getRandomValues(new Uint8Array(n)), KIND = 'thistle-sealed-mail', ROUNDS = 600000;
  const key = async (pw, salt, iterations) => sub.deriveKey({ name: 'PBKDF2', hash: 'SHA-256', salt, iterations }, await sub.importKey('raw', te.encode(pw.normalize('NFKC')), 'PBKDF2', false, ['deriveKey']), { name: 'AES-GCM', length: 256 }, false, ['encrypt', 'decrypt']);
  async function lock(pw, what) { const salt = rnd(16), iv = rnd(12), box = new Uint8Array(await sub.encrypt({ name: 'AES-GCM', iv, additionalData: te.encode(KIND) }, await key(pw, salt, ROUNDS), te.encode(JSON.stringify(what)))); return JSON.stringify({ kind: KIND, v: 1, rounds: ROUNDS, salt: b64(salt), iv: b64(iv), box: b64(box) }); }
  async function open(pw, file) {
    let j; try { j = JSON.parse(file); } catch {} if (j?.kind !== KIND || j.v !== 1 || !(j.rounds >= 100000 && j.rounds <= 5e6)) throw new Error("This sealed message is damaged, or a newer Thistle Mail made it.");
    let b; try { const iv = unb64(j.iv); b = await sub.decrypt({ name: 'AES-GCM', iv, additionalData: te.encode(KIND) }, await key(pw, unb64(j.salt), j.rounds), unb64(j.box)); } catch { throw new Error('That password is wrong.'); }
    const o = JSON.parse(new TextDecoder().decode(b)); return { text: String(o.text || ''), files: (Array.isArray(o.files) ? o.files : []).map(f => ({ name: String(f.name), type: String(f.type), data: String(f.data) })) };
  }
  return { lock, open, ready: !!sub, NAME: 'message.thistle', isSealed: p => /\.thistle$/i.test(p.name),
    COVER: 'This message is sealed. To read it, open it in Thistle Mail and type the password the sender gave you.\n\nhttps://github.com/Edx-X11/Thistle-Mail' };
})();
