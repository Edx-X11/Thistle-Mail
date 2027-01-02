/* Small helpers everything else uses: elements, the engine, notices and the window around the page. (MIT) */
'use strict';
const $ = id => document.getElementById(id);
/** Makes an element. Text always goes in as text, never as HTML. */
function h(tag, props = {}, ...kids) {
  const e = document.createElement(tag);
  for (const [k, v] of Object.entries(props || {})) { if (v == null || v === false) continue; if (k.startsWith('on')) e.addEventListener(k.slice(2), v); else if (k === 'class') e.className = v; else if (k === 'style') e.style.cssText = v; else if (k in e && typeof v !== 'string' && k !== 'list') e[k] = v; else e.setAttribute(k, v === true ? '' : v); }
  e.append(...kids.flat(9).filter(x => x != null && x !== false)); return e;
}
const PATHS = { back: 'M15 5l-7 7 7 7', reply: 'M10 7L4 12l6 5v-3c5 0 8 1 10 4-.5-6-4-8-10-8z', all: 'M13 7l-6 5 6 5v-3c4 0 6 1 7 4-.3-6-3-8-7-8zM8 7l-6 5 6 5', forward: 'M14 7l6 5-6 5v-3c-5 0-8 1-10 4 .5-6 4-8 10-8z', archive: 'M4 5h16v4H4zM6 9v10h12V9M10 13h4', trash: 'M5 7h14M10 4h4M7 7l1 13h8l1-13', star: 'M12 4l2.5 5.2 5.5.7-4 3.9 1 5.6-5-2.8-5 2.8 1-5.6-4-3.9 5.5-.7z', clip: 'M19 11l-7 7a4 4 0 0 1-6-6l8-8a3 3 0 0 1 4 4l-8 8a1 1 0 0 1-2-2l7-7', unread: 'M4 6h16v12H4zM4 7l8 6 8-6', junk: 'M12 4l9 16H3zM12 10v5M12 17.5v.1', close: 'M6 6l12 12M18 6L6 18' };
function icon(n) { const s = document.createElementNS('http://www.w3.org/2000/svg', 'svg'), p = document.createElementNS('http://www.w3.org/2000/svg', 'path'); s.setAttribute('viewBox', '0 0 24 24'); s.setAttribute('aria-hidden', 'true'); p.setAttribute('d', PATHS[n]); s.append(p); return s; }

/** Asks the engine on this device for something. */
async function api(name, body = {}, opt = {}) {
  let r; try { r = await fetch('/api/' + name, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body), ...opt }); } catch { throw new Error('Thistle Mail has stopped. Close it and open it again.'); }
  const j = await r.json().catch(() => null); if (!r.ok) throw new Error(j?.error || 'Something went wrong.'); return j;
}
const load = async (key, or) => (await api('load', { key })) ?? or, save = (key, value) => api('save', { key, value });
const fileUrl = (m, i, show) => '/api/file?' + new URLSearchParams({ account: m.account, folder: m.folder, uid: m.uid, i, ...(m.inside ? { inside: m.inside.join() } : {}), ...(show ? { show: 1 } : {}) });

function toast(text, action, ms = 5000) {
  let t; const done = new Promise(res => { const off = v => { clearTimeout(t); d.remove(); res(v); }, d = h('div', { class: 'toast' }, h('span', {}, text), action && h('button', { onclick: () => off(true) }, action)); $('toasts').append(d); while ($('toasts').children.length > 4) $('toasts').firstChild.remove(); t = setTimeout(() => off(false), ms); }); return done;
}
const oops = e => { toast(e.message || String(e), null, 8000); };
/** Runs something from a button: no double presses, and mistakes are said out loud. */
const busy = f => async function (ev) { const b = ev?.currentTarget; if (b?.disabled) return; if (b && 'disabled' in b) b.disabled = true; try { return await f.call(this, ev); } catch (e) { oops(e); } finally { if (b && 'disabled' in b) b.disabled = false; } };

/** A dialog that closes with Escape and cleans up after itself. */
function dialog(title, ...kids) { const d = h('dialog', { 'aria-label': title }, h('header', {}, h('h2', {}, title), h('button', { class: 'plain', 'aria-label': 'Close', onclick: () => d.close() }, icon('close'))), h('div', { class: 'sheet' }, kids)); d.addEventListener('close', () => d.remove()); document.body.append(d); d.showModal(); return d; }
function ask(title, text, yes, risk) { return new Promise(r => { let v = false; const d = dialog(title, h('p', {}, text), h('div', { class: 'acts' }, h('button', { class: risk ? 'risk' : 'main', onclick: () => { v = true; d.close(); } }, yes), h('button', { onclick: () => d.close() }, 'Cancel'))); d.addEventListener('close', () => r(v)); }); }

/** The window or phone app around the page, when there is one. */
const Shell = {
  send(op, data = {}) { const m = { op, ...data }; try { if (globalThis.ThistleShell?.post) { ThistleShell.post(JSON.stringify(m)); return true; } if (globalThis.webkit?.messageHandlers?.shell) { webkit.messageHandlers.shell.postMessage(m); return true; } if (globalThis.chrome?.webview) { chrome.webview.postMessage(m); return true; } } catch {} return false; },
  notify(title, text) { if (this.send('notify', { title, text })) return; if (globalThis.Notification?.permission === 'granted') { const n = new Notification(title, { body: text, icon: 'icon.svg' }); n.onclick = () => { window.focus(); n.close(); }; } },
};

const when = d => { const t = new Date(d), n = new Date(); if (isNaN(t) || t.getFullYear() < 1980) return ''; if (t.toDateString() === n.toDateString()) return t.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }); if (n - t < 6 * 864e5 && t < n) return t.toLocaleDateString([], { weekday: 'short' }); return t.toLocaleDateString([], t.getFullYear() === n.getFullYear() ? { day: 'numeric', month: 'short' } : { day: 'numeric', month: 'short', year: 'numeric' }); };
const whenFull = d => { const t = new Date(d); return isNaN(t) || t.getFullYear() < 1980 ? '' : t.toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' }); };
const bytes = n => n < 1000 ? n + ' B' : n < 1e6 ? Math.round(n / 1e3) + ' kB' : (n / 1e6).toFixed(1) + ' MB';
const nameOf = a => a ? words(a.name) || a.email || 'Someone' : 'Someone';
const b64 = u => { let s = ''; for (let i = 0; i < u.length; i += 32768) s += String.fromCharCode(...u.subarray(i, i + 32768)); return btoa(s); };
const unb64 = s => Uint8Array.from(atob(s), c => c.charCodeAt(0));
const SETS = { eucgb2312_cn: 'gbk', big5_tw: 'big5', cp932: 'shift_jis', ms_kanji: 'shift_jis', cp936: 'gbk', 'euc-cn': 'gbk', cp949: 'euc-kr', cp950: 'big5', 'euc_jp': 'euc-jp' };
const decode = (set, b) => { set = SETS[String(set).toLowerCase()] || set;
  if (/^iso-2022-jp/i.test(set)) { let o = '', k = 0; for (const c of b) o += String.fromCharCode(c); b = new Uint8Array(o.length); o = o.replace(/\x1b\([BJ](?=\x1b[$(])/g, ''); for (; k < o.length; k++) b[k] = o.charCodeAt(k); b = b.slice(0, k); } // a switch to English and straight back would show up as a stray sign
  try { return new TextDecoder(set).decode(b); } catch { try { return new TextDecoder('utf-8', { fatal: true }).decode(b); } catch { return new TextDecoder('windows-1252').decode(b); } }
};
/** Header words in the rarer character sets, which the engine leaves for us. */
const words = s => { // neighbours of one kind are joined before decoding: some programs cut a letter in half between them
  const W = /=\?([^?\s*]+)[^?\s]*\?([bq])\?([^?]*)\?=(\s+(?==\?))?/gi; let out = '', at = 0, set = '', raw = [], orig = ''; s = String(s || '');
  const flush = () => { if (!set) return; try { const b = new Uint8Array(raw.reduce((n, x) => n + x.length, 0)); let i = 0; for (const x of raw) { b.set(x, i); i += x.length; } out += decode(set, b); } catch { out += orig; } set = orig = ''; raw = []; };
  for (const m of s.matchAll(W)) { if (m.index > at) { flush(); out += s.slice(at, m.index); } const c = m[1].toLowerCase(); if (c !== set) { flush(); set = c; } orig += m[0]; at = m.index + m[0].length; try { raw.push(/b/i.test(m[2]) ? unb64(m[3]) : Uint8Array.from(m[3].replace(/_/g, ' ').replace(/=([\da-f]{2})/gi, (_, x) => String.fromCharCode(parseInt(x, 16))), c => c.charCodeAt(0))); } catch { const t = orig; set = ''; raw = []; orig = ''; out += t; } }
  flush(); return out + s.slice(at);
};

/** "Morag <m@x.scot>, dad@x.scot" into names and addresses. */
function people(s) { const out = []; for (const p of s.match(/(?:"[^"]*"|[^,;"])+/g) || []) { const t = p.trim(); if (!t) continue; const m = /^(.*?)<([^<>]*)>$/.exec(t); out.push(m ? { name: m[1].trim().replace(/^"|"$/g, ''), email: m[2].trim() } : { name: '', email: t }); } return out; }
const spell = as => (as || []).map(a => a.name ? `${/[,;"<>]/.test(a.name) ? JSON.stringify(a.name.replace(/"/g, '')) : a.name} <${a.email}>` : a.email).join(', ');
const goodAddress = e => /^[^\s@<>,;"]+@[^\s@<>,;"]+\.[^\s@<>,;".]+$/.test(e);
