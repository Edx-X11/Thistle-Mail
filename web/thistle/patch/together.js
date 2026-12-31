/* Watch together: one person's video leads and everyone who joins follows it in a tab of their own. Nothing is streamed
   between people, only the address and the time. (MIT) */
'use strict';
globalThis.Together = (() => {
  const can = typeof browser !== 'undefined' && !!(browser.tabs && browser.tabs.executeScript && browser.sidebarAction), on = new Map(); // room -> {host, tab, info, from, nick, heard}
  const good = m => { try { const u = new URL(m.url); return /^https?:$/.test(u.protocol) && !u.username && Number.isFinite(m.t) && m.t >= 0 && m.rate >= .25 && m.rate <= 4; } catch { return false; } };
  let changed = () => {};
  const inject = async (tab, mode) => { await browser.tabs.executeScript(tab, { file: '/patch/watch.js' }); return browser.tabs.sendMessage(tab, { op: 'watch-mode', mode }); };
  if (can) {
    browser.runtime.onMessage.addListener((m, s) => { if (m.op !== 'watch-tab' || !s.tab) return; for (const [r, w] of on) if (w.tab === s.tab.id) { if (m.stuck !== undefined) { w.stuck = m.stuck; changed(r); } else if (w.host && good(m)) { const same = w.info && w.info.url === m.url; w.info = { url: m.url, title: String(m.title || ''), t: Math.round(m.t * 10) / 10, playing: !!m.playing, rate: m.rate }; r.room.say('watch', JSON.stringify(w.info)); if (!same) changed(r); } } });
    browser.tabs.onUpdated.addListener((id, c) => { if (c.status === 'complete') for (const w of on.values()) if (w.tab === id) inject(id, w.host ? 'host' : 'guest').then(() => { if (!w.host && w.info) push(w); }).catch(() => {}); });
    browser.tabs.onRemoved.addListener(id => { for (const [r, w] of on) if (w.tab === id) { if (w.host) stop(r); else { w.tab = null; changed(r); } } });
  }
  const push = w => { if (w.tab && w.info) browser.tabs.sendMessage(w.tab, { op: 'watch-set', t: w.info.t, playing: w.info.playing, rate: w.info.rate }).catch(() => {}); };
  /** Leads with the video in the tab next to the chat. Gives back what went wrong, or ''. */
  async function lead(r) {
    if (!can) return 'Watching together needs Thistle on a computer.'; const w = on.get(r); if (w && !w.host) return `${w.nick} is already playing something here.`;
    const [t] = await browser.tabs.query({ active: true, currentWindow: true }); if (!t || !/^https?:/.test(t.url || '')) return 'Open the page with the video first, then try again.'; if (t.incognito) return "That's a private window, so its address won't be shared.";
    on.set(r, { host: true, tab: t.id, info: null }); let found = false; try { found = await inject(t.id, 'host'); } catch {} if (!found) { on.delete(r); return "There's no video on that page that Thistle can follow."; } changed(r); return '';
  }
  function stop(r) { const w = on.get(r); if (!w) return; on.delete(r); if (w.host) r.room.say('watch', '{}'); if (w.tab) browser.tabs.sendMessage(w.tab, { op: 'watch-mode', mode: null }).catch(() => {}); changed(r); }
  async function join(r) { const w = on.get(r); if (!w || w.host || !w.info) return; const t = await browser.tabs.create({ url: w.info.url }); w.tab = t.id; w.site = new URL(w.info.url).origin; changed(r); }
  /** Something the host's browser said. */
  function hear(r, d) {
    let m; try { m = JSON.parse(d.text); } catch { return; } const w = on.get(r); if (w && w.host) return; if (w && w.from !== d.from && Date.now() - w.heard < 30000) return; // the first host keeps the room
    if (!m.url) { if (w && w.from === d.from) stop(r); return; } if (!good(m)) return; const moved = !w || !w.info || w.info.url !== m.url, n = w && w.from === d.from ? w : { host: false, tab: null, from: d.from };
    n.info = { url: m.url, title: Patch.cleanText(m.title).slice(0, 120), t: m.t, playing: !!m.playing, rate: m.rate }; n.nick = d.nick; n.heard = Date.now(); on.set(r, n); if (n.tab && moved) { if (new URL(m.url).origin === n.site) browser.tabs.update(n.tab, { url: m.url }).catch(() => {}); else n.tab = null; /* another site: ask again */ } push(n); if (moved) changed(r);
  }
  setInterval(() => { for (const [r, w] of on) if (!w.host && Date.now() - w.heard > 30000) stop(r); }, 5000);
  return { can, lead, stop, join, hear, get: r => on.get(r), onchange: f => { changed = f; } };
})();
