/* Moods: a look, picture and sound for each workspace, written in RBIScript. The script says what it wants and this
   does it; it never sees a page, a tab or a file. (MIT) */
'use strict';
const Mood = (() => {
  const L = browser.storage.local, get = async (k, d) => (await L.get({ [k]: d }))[k], R = RBIS, { Table, fail, arg, sArg, str } = R;
  const has = !!(browser.theme && browser.theme.update && browser.windows), STUFF = ['wood', 'leather', 'metal'], NAMES = ['bar', 'tab', 'text', 'accent', 'field', 'page'];
  const word = v => str(v && v.name && typeof v !== 'string' ? v.name : v), hex = (v, k) => { const s = str(v).trim(), m = /^#([0-9a-f]{3})$/i.exec(s), x = m ? '#' + [...m[1]].map(c => c + c).join('') : s; if (!/^#[0-9a-f]{6}$/i.test(x)) throw fail('ValueError', `"${s}" isn't a colour for ${k}.`, 'Write it like "#e7a3ad".'); return x.toLowerCase(); };
  const lum = h => { const [r, g, b] = MoodDraw.rgb(h).map(v => (v /= 255) <= .03928 ? v / 12.92 : ((v + .055) / 1.055) ** 2.4); return .2126 * r + .7152 * g + .0722 * b; }, contrast = (a, b) => { const x = lum(a), y = lum(b); return (Math.max(x, y) + .05) / (Math.min(x, y) + .05); };
  const readable = (want, on) => contrast(want, on) >= 4.5 ? want : lum(on) > .18 ? '#160c12' : '#fff4f6';
  const list = async () => get('moods', []), starters = ['rainy-tower', 'harbour', 'glen', 'neon', 'study'];
  const named = async kind => (await get('mood.' + kind, [])).map(x => ({ id: x.id, name: x.name }));

  // ---- running one
  const sky = new Map();
  async function weather(place) {
    const k = place.toLowerCase(), old = sky.get(k); if (old && Date.now() - old.at < 900e3) return old.v; const j = async u => { const r = await fetch(u, { credentials: 'omit', referrerPolicy: 'no-referrer' }); if (!r.ok) throw 0; return r.json(); };
    const g = (await j('https://geocoding-api.open-meteo.com/v1/search?' + new URLSearchParams({ name: place, count: '1' }))).results; if (!g) return null;
    const c = (await j('https://api.open-meteo.com/v1/forecast?' + new URLSearchParams({ latitude: g[0].latitude, longitude: g[0].longitude, current: 'temperature_2m,weather_code,wind_speed_10m,is_day' }))).current, n = c.weather_code;
    const v = { temp: c.temperature_2m, wind: c.wind_speed_10m, day: c.is_day === 1, sky: n < 2 ? 'clear' : n < 4 ? 'cloud' : n < 50 ? 'fog' : n >= 95 ? 'storm' : (n >= 71 && n < 78) || n === 85 || n === 86 ? 'snow' : 'rain' }; sky.set(k, { at: Date.now(), v }); return v;
  }
  /** Runs a mood and gives back what it asked for, or its first error. */
  async function run(code) {
    const out = { colors: {}, picture: null, bar: null, sound: null, effect: null, greeting: '', dim: 0, shortcuts: true, printed: [] }, pics = await named('pics'), sounds = await named('sounds'); let bad = null;
    const I = new R.Interp({ print: t => { if (out.printed.length < 50) out.printed.push(String(t).slice(0, 500)); }, error: e => { bad ||= e; } }), live = f => { const g = () => f(); g.live = true; return g; }, now = new Date(), unit = (a, i, d) => { const v = a.pos[i] ?? null; if (v === null) return d; const n = Number(v); if (!(n >= 0 && n <= 1)) throw fail('ValueError', 'That goes from 0 to 1.'); return n; };
    I.addModule('mood', {
      hour: live(() => BigInt(now.getHours())), minute: live(() => BigInt(now.getMinutes())), month: live(() => BigInt(now.getMonth() + 1)), weekday: live(() => now.toLocaleDateString('en-GB', { weekday: 'long' }).toLowerCase()), night: live(() => now.getHours() < 6 || now.getHours() >= 20),
      colors: a => { const t = a.pos[0] instanceof Table ? a.pos[0].map : a.named; for (const [k, v] of t) { if (!NAMES.includes(str(k))) throw fail('ValueError', `There's no colour called "${str(k)}".`, 'Use ' + NAMES.join(', ') + '.'); out.colors[str(k)] = hex(v, str(k)); } return null; },
      picture: a => {
        const n = word(arg(a, 0)), at = a.named.get('on'), o = {}; for (const [k, v] of a.named) if (['sky', 'low', 'land', 'light'].includes(k)) o[k] = hex(v, k); else if (k === 'seed') o.seed = Number(v); else if (k !== 'on') throw fail('ValueError', `mood.picture doesn't take ${k}.`);
        const own = pics.find(p => p.name.toLowerCase() === n.toLowerCase()); if (!own && !MoodDraw.KINDS.includes(n)) throw fail('ValueError', `There's no picture called "${n}".`, `Add one under Pictures, or use ${MoodDraw.KINDS.map(k => ':' + k).join(', ')}.`);
        out[at && word(at) === 'bar' ? 'bar' : 'picture'] = own ? { id: own.id } : { kind: n, ...o }; return null; },
      sound: a => { const n = word(arg(a, 0)), volume = unit(a, 1, .3), own = sounds.find(s => s.name.toLowerCase() === n.toLowerCase()); if (!own && !MoodSound.KINDS.includes(n)) throw fail('ValueError', `There's no sound called "${n}".`, `Add one under Sounds, or use ${MoodSound.KINDS.map(k => ':' + k).join(', ')}.`); out.sound = { ...(own ? { id: own.id } : { kind: n }), volume }; return null; },
      effect: a => { const n = word(arg(a, 0)); if (!['rain', 'snow', 'none'].includes(n)) throw fail('ValueError', 'Effects are :rain, :snow and :none.'); out.effect = n === 'none' ? null : { kind: n, amount: unit(a, 1, .5) }; return null; },
      greeting: a => { out.greeting = sArg(a, 0).slice(0, 80); return null; }, dim: a => { out.dim = Math.min(.8, unit(a, 0, .3)); return null; }, shortcuts: a => { out.shortcuts = R.truthy(arg(a, 0)); return null; },
      weather: function* (a) { let w; try { w = yield weather(sArg(a, 0)); } catch { return null; } return w && Table.of(w); }, }, true);
    const t = setTimeout(() => { bad ||= { message: 'This mood took too long, so it was stopped.' }; I.stop(); }, 15000);
    try { await I.run(code); } catch (e) { bad ||= I.wrap(e); } clearTimeout(t); I.stop();
    return { ...out, error: bad ? (bad.line ? `Line ${bad.line}: ` : '') + bad.message + (bad.hint ? ' ' + bad.hint : '') : '' };
  }

  // ---- wearing one
  function theme(m) {
    const c = m.colors; if (!Object.keys(c).length && !m.bar) return null; const bar = c.bar || '#160c12', tab = c.tab || MoodDraw.mix(bar, lum(bar) > .18 ? '#000000' : '#ffffff', .1), text = readable(c.text || '#f1dfe3', bar), on = readable(c.text || text, tab), accent = c.accent || text, field = c.field || MoodDraw.mix(bar, lum(bar) > .18 ? '#ffffff' : '#000000', .35), ft = readable(c.text || text, field);
    return { colors: { frame: bar, frame_inactive: bar, tab_background_text: text, tab_selected: tab, tab_text: on, tab_line: accent, tab_loading: accent, toolbar: m.barImage ? bar + (STUFF.includes(m.bar && m.bar.kind) ? '30' : 'cc') : tab, toolbar_text: on, bookmark_text: on, icons: on, icons_attention: accent, toolbar_field: field, toolbar_field_text: ft, toolbar_field_border: MoodDraw.mix(field, accent, .35), toolbar_field_focus: field, toolbar_field_text_focus: ft, toolbar_field_border_focus: accent, toolbar_field_highlight: accent, toolbar_field_highlight_text: readable(bar, accent), popup: tab, popup_text: on, popup_border: MoodDraw.mix(tab, accent, .35), popup_highlight: accent, popup_highlight_text: readable(bar, accent), sidebar: bar, sidebar_text: text, sidebar_border: MoodDraw.mix(bar, accent, .3), sidebar_highlight: accent, sidebar_highlight_text: readable(bar, accent), ntp_background: c.page || bar, ntp_text: readable(c.text || text, c.page || bar), button_background_hover: MoodDraw.mix(tab, accent, .25), button_background_active: MoodDraw.mix(tab, accent, .4) },
      ...(m.barImage ? { images: { additional_backgrounds: [m.barImage] } } : {}), properties: { color_scheme: lum(tab) > .18 ? 'light' : 'dark', content_color_scheme: 'auto', ...(m.barImage ? { additional_backgrounds_alignment: ['right top'], additional_backgrounds_tiling: ['no-repeat'] } : {}) } };
  }
  const file = async (kind, id) => get(`mood.${kind}.${id}`, null), image = async (p, w, h, type) => !p ? null : p.id ? file('pic', p.id) : MoodDraw.url(p.kind, p, w, h, type);
  /** Themes only take PNG and JPEG, and the toolbar is a thin strip: a band from the middle of a photo is plenty. It
      fades into the bar's colour, because with tabs down the side the band ends beside them. */
  async function plain(u, col) { if (!u) return u; const i = new Image(); i.src = u; await i.decode(); const c = document.createElement('canvas'), w = Math.min(2560, i.width), k = w / i.width; c.width = w; const h = c.height = Math.round(Math.min(320, i.height * k)), g = c.getContext('2d'); g.drawImage(i, 0, (h - i.height * k) / 2, w, i.height * k); const f = g.createLinearGradient(0, h * .45, 0, h); f.addColorStop(0, col + '00'); f.addColorStop(1, col); g.fillStyle = f; g.fillRect(0, 0, w, h); return c.toDataURL('image/jpeg', .86); }
  const wearing = new Map(); let front = null;
  const spaceNow = async w => (browser.sessions && browser.sessions.getWindowValue && await browser.sessions.getWindowValue(w, 'space')) || 'main';
  /** Puts the workspace's mood on a window. */
  async function wear(w, again) {
    if (!has) return; const map = await get('mood.spaces', {}), id = map[await spaceNow(w)], m = id && (await list()).find(x => x.id === id), key = m ? m.id + m.saved : ''; let on = wearing.get(w);
    if (!on || on.key !== key || again) {
      const r = m ? await run(m.code) : null; if (r && r.error) r.colors = r.colors || {}; if (r && r.bar) r.barImage = await (STUFF.includes(r.bar.kind) ? image({ ...r.bar, fine: true }, 2560, 1700, 'image/jpeg') : plain(await image(r.bar, 2200, 260), r.colors.bar || '#160c12')).catch(() => null); on = { key, id: m ? m.id : '', name: m ? m.name : '', r }; wearing.set(w, on);
      const t = r && theme(r); try { if (t) await browser.theme.update(w, t); else await browser.theme.reset(w); } catch (e) { console.error('Thistle mood:', e); }
    }
    if (w === front) await lead(on);
  }
  /** Sound and new tabs follow the window in front. */
  async function lead(on) {
    const r = on && on.r, s = r && r.sound; if (!s || await get('mood.quiet', false)) MoodSound.play(null); else if (s.id) { const url = await file('sound', s.id); MoodSound.play(url ? { url, volume: s.volume } : null); } else MoodSound.play(s);
    if (browser.thistleHome) await browser.thistleHome.use(!!(r && (r.picture || r.effect || r.greeting)));
  }
  async function all(again) { for (const w of await browser.windows.getAll({ windowTypes: ['normal'] })) await wear(w.id, again); }
  if (has) {
    const focus = async id => { if (id === browser.windows.WINDOW_ID_NONE) return; const w = await browser.windows.get(id).catch(() => null); if (!w || w.type !== 'normal') return; front = id; await wear(id); };
    browser.windows.onFocusChanged.addListener(focus); browser.windows.onCreated.addListener(w => { if (w.type === 'normal') wear(w.id); }); browser.windows.onRemoved.addListener(async id => { wearing.delete(id); if (!(await browser.windows.getAll({ windowTypes: ['normal'] })).length) MoodSound.play(null); });
    browser.windows.getLastFocused({ windowTypes: ['normal'] }).then(w => { front = w.id; return all(); }).catch(() => {});
    if (browser.alarms) { browser.alarms.create('mood', { periodInMinutes: 15 }); browser.alarms.onAlarm.addListener(a => { if (a.name === 'mood') all(true); }); } // moods can change with the hour or the weather
  }
  globalThis.moodWear = w => wear(w);
  const NAME = /^\s*\/\/\s*@name\s+(.+)$/m;
  async function save(m) {
    const l = await list(), old = l.find(x => x.id === m.id), code = String(m.code).slice(0, 100000), r = await run(code), s = { id: old ? old.id : crypto.randomUUID(), name: ((NAME.exec(code) || [])[1] || 'My mood').trim().slice(0, 40), code, error: r.error, saved: Date.now() };
    await L.set({ moods: old ? l.map(x => x.id === s.id ? s : x) : [...l, s].slice(0, 100) }); if (has) await all(); return { ...s, printed: r.printed };
  }
  async function put(kind, name, data) { const l = await get(`mood.${kind}s`, []), id = crypto.randomUUID(); name = String(name).replace(/\.[a-z0-9]+$/i, '').trim().slice(0, 40) || kind; let n = name, i = 2; while (l.some(x => x.name.toLowerCase() === n.toLowerCase())) n = `${name} ${i++}`; await L.set({ [`mood.${kind}s`]: [...l, { id, name: n }], [`mood.${kind}.${id}`]: data }); return n; }

  return { run, wear, theme, contrast, list, ops: {
    moods: async m => { const w = has ? (m.window || front) : null, map = await get('mood.spaces', {}), sp = w ? await spaceNow(w) : 'main'; return { on: has, moods: await list(), current: map[sp] || '', space: ((await get('desk.spaces', [])).find(s => s.id === sp) || { name: 'Home' }).name, pics: await named('pics'), sounds: await named('sounds'), quiet: await get('mood.quiet', false), starters }; },
    'mood-save': save, 'mood-try': m => run(m.code),
    'mood-delete': async m => { const map = await get('mood.spaces', {}); for (const k in map) if (map[k] === m.id) delete map[k]; await L.set({ moods: (await list()).filter(x => x.id !== m.id), 'mood.spaces': map }); if (has) await all(); },
    'mood-use': async m => { const map = await get('mood.spaces', {}), s = await spaceNow(front); if (m.id) map[s] = m.id; else delete map[s]; await L.set({ 'mood.spaces': map }); await all(); const on = wearing.get(front); return on && on.r ? on.r.error : ''; },
    'mood-quiet': async m => { await L.set({ 'mood.quiet': !!m.on }); await lead(wearing.get(front)); },
    'mood-add': m => put(m.kind === 'sound' ? 'sound' : 'pic', m.name, m.data), 'mood-file': m => file(m.kind === 'sound' ? 'sound' : 'pic', m.id),
    'mood-remove': async m => { const k = m.kind === 'sound' ? 'sound' : 'pic'; await L.set({ [`mood.${k}s`]: (await get(`mood.${k}s`, [])).filter(x => x.id !== m.id) }); await L.remove(`mood.${k}.${m.id}`); if (has) await all(true); },
    // a new tab shows the mood of the workspace it lives in, which isn't always the one in front
    home: async (_, from) => { const t = from && from.tab, w = has && t ? t.windowId : front, sp = has && t && browser.sessions && await browser.sessions.getTabValue(t.id, 'space').catch(() => '') || await spaceNow(w); let on = wearing.get(w);
      if (has) { const id = (await get('mood.spaces', {}))[sp], m = id && (await list()).find(x => x.id === id); if (!m) return null; if (!on || on.key !== m.id + m.saved) on = { name: m.name, r: await run(m.code) }; }
      const r = on && on.r; return r ? { name: on.name, picture: r.picture && r.picture.id ? { url: await file('pic', r.picture.id) } : r.picture, colors: r.colors, effect: r.effect, greeting: r.greeting, dim: r.dim, shortcuts: r.shortcuts } : null; },
    'mood-state': async () => ({ sound: MoodSound.playing(), audio: MoodSound.state(), wearing: (wearing.get(front) || {}).name || '' }),
  } };
})();
