/* Lets Thistle's mood engine run here unchanged. It asks a browser for storage, windows and a theme; this answers for
   the mail app. Each account is a "workspace", so each can have its own mood. (MIT) */
'use strict';
globalThis.browser = (() => {
  const none = { addListener() {} }, win = { id: 1, type: 'normal' }, mem = new Map();
  const read = async k => { if (!mem.has(k)) mem.set(k, api('load', { key: 'moods/' + k })); return mem.get(k); };
  return {
    storage: { local: {
      async get(q) { const o = {}; for (const [k, d] of Object.entries(typeof q === 'string' ? { [q]: undefined } : q)) o[k] = k === 'desk.spaces' ? [{ id: 'main', name: 'All inboxes' }, ...App.accounts().map(a => ({ id: a.id, name: a.email || a.name }))] : await read(k) ?? d; return structuredClone(o); },
      async set(o) { for (const [k, v] of Object.entries(o)) { mem.set(k, Promise.resolve(structuredClone(v))); await api('save', { key: 'moods/' + k, value: v }); } }, async remove(k) { mem.set(k, Promise.resolve(null)); await api('save', { key: 'moods/' + k, value: null }); } } },
    windows: { WINDOW_ID_NONE: -1, onFocusChanged: none, onCreated: none, onRemoved: none, getAll: async () => [win], get: async () => win, getLastFocused: () => new Promise(r => { globalThis.moodsReady = () => r(win); }) },
    sessions: { getWindowValue: async () => App.here() || 'main' },
    theme: { update: async (_, t) => Moods.dress(t), reset: async () => Moods.dress(null) },
    alarms: { create: () => {}, onAlarm: { addListener: f => setInterval(() => f({ name: 'mood' }), 900e3) } },
  };
})();
