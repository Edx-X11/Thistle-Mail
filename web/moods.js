/* Puts a Thistle mood on the mail app: its colours, picture, weather, sound and greeting. (MIT) */
'use strict';
const Moods = (() => {
  let theme = null, home = null, fx = 0; const VARS = ['--bg', '--deep', '--panel', '--raised', '--line', '--fog', '--ink', '--bright', '--rose', '--fill', '--onfill', '--good', '--bad'], back = $('mood');
  /** t is the theme Thistle's engine made for a browser window; null is E_DX Rose. */
  async function dress(t) {
    theme = t; const s = document.documentElement.style; for (const v of [...VARS, '--strip']) s.removeProperty(v); App.theme();
    if (t) {
      const c = t.colors, m = MoodDraw.mix, page = c.ntp_background, ink = c.ntp_text, dark = Mood.contrast(page, '#ffffff') > Mood.contrast(page, '#000000'), side = c.frame, reach = (want, on, least) => { let x = want; for (let i = 0; i < 12 && Mood.contrast(x, on) < least; i++) x = m(x, dark ? '#ffffff' : '#000000', .15); return x; };
      const panel = m(page, c.tab_selected, .7), set = { bg: page, deep: side, panel, raised: m(panel, c.icons_attention, .16), line: m(page, c.icons_attention, .3), ink, bright: m(ink, dark ? '#ffffff' : '#000000', .4), fog: reach(m(ink, page, .4), page, 4.5), rose: reach(c.icons_attention, page, 4.5), fill: c.icons_attention, onfill: c.popup_highlight_text, good: dark ? '#8fd6a5' : '#2f6b45', bad: dark ? '#f0a359' : '#8a4b12' };
      for (const [k, v] of Object.entries(set)) s.setProperty('--' + k, v); document.documentElement.dataset.theme = dark ? 'rose' : 'dawn'; const strip = t.images?.additional_backgrounds?.[0]; if (strip) s.setProperty('--strip', `url("${strip}")`); App.tinted();
    }
    home = t ? await Mood.ops.home() : null; if (!t) home = await Mood.ops.home().catch(() => null); scene(); Places.dressChat();
  }
  function scene() {
    const c = back.querySelector('canvas'), i = back.querySelector('img'), p = home?.picture; cancelAnimationFrame(fx); back.hidden = !p && !home?.effect; document.body.classList.toggle('scenic', !!p); i.hidden = !p?.url; c.hidden = !p?.kind; if (p?.url) i.src = p.url;
    if (p?.kind) { c.width = Math.min(2200, innerWidth * Math.min(2, devicePixelRatio)); c.height = Math.round(c.width * innerHeight / innerWidth); MoodDraw.paint(c.getContext('2d'), c.width, c.height, p.kind, p); } back.style.setProperty('--dim', home?.dim || 0); const g = $('greeting'); if (g) g.textContent = home?.greeting || ''; weather();
  }
  /** Rain or snow, only behind the quiet part of the window, and never for people who asked for less movement. */
  function weather() {
    const c = back.querySelector('.fx'), e = home?.effect; c.hidden = !e; if (!e || matchMedia('(prefers-reduced-motion: reduce)').matches) { c.hidden = true; return; }
    const W = c.width = innerWidth, H = c.height = innerHeight, g = c.getContext('2d'), snow = e.kind === 'snow', n = Math.round((snow ? 160 : 260) * e.amount), drops = Array.from({ length: n }, () => ({ x: Math.random() * W, y: Math.random() * H, v: .5 + Math.random() })); let last = 0;
    const step = t => { fx = requestAnimationFrame(step); if (document.hidden || t - last < 32) return; const d = Math.min(3, (t - last) / 16); last = t; g.clearRect(0, 0, W, H); g.strokeStyle = g.fillStyle = 'rgb(225 235 255 / .5)'; g.beginPath(); for (const p of drops) { p.y += (snow ? 1.1 : 13) * p.v * d; p.x += (snow ? Math.sin((p.y + p.v * 90) / 40) * .6 : -1.6) * d; if (p.y > H) { p.y = -20; p.x = Math.random() * W; } if (snow) { g.moveTo(p.x, p.y); g.arc(p.x, p.y, 1 + p.v * 1.4, 0, 7); } else { g.moveTo(p.x, p.y); g.lineTo(p.x + 1.6, p.y - 13 * p.v); } } snow ? g.fill() : g.stroke(); }; fx = requestAnimationFrame(step);
  }
  let t; addEventListener('resize', () => { clearTimeout(t); t = setTimeout(scene, 200); });
  // sound may only start after a click or a key
  addEventListener('pointerdown', () => { if (MoodSound.state() === 'suspended') Mood.ops['mood-quiet']({ on: false, keep: true }).catch(() => {}); }, { once: true });
  return { dress, ask: m => { const f = Mood.ops[m.op]; return f ? f(m) : Promise.reject(new Error('Moods can\'t do that here.')); }, get on() { return !!theme; }, greeting: () => home?.greeting || '', go: () => globalThis.moodsReady?.(), move: () => moodWear(1),
    async use(name) { const l = await Mood.list(); let m = l.find(x => x.name.toLowerCase() === name.toLowerCase()); if (!m) { for (const n of (await Mood.ops.moods({})).starters) { const code = await (await fetch(`thistle/mood/starters/${n}.rbis`)).text(); if (new RegExp(`@name +${name.replace(/[^\p{L}\p{N} ]/gu, '')} *$`, 'mi').test(code)) { m = await Mood.ops['mood-save']({ code }); break; } } } if (!m) return false; if ((await Mood.ops.moods({})).current !== m.id) await Mood.ops['mood-use']({ id: m.id }); return true; } };
})();
globalThis.Moods = Moods; // for the Moods page, which is in a frame
