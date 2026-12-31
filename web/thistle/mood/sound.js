/* Background sounds made on the spot from noise, plus the person's own files, on a loop. (MIT) */
globalThis.MoodSound = (() => {
  'use strict';
  let ctx = null, now = null; const KINDS = ['rain', 'wind', 'sea', 'fire', 'hum'];
  function noise(brown) { const n = ctx.sampleRate * 6, b = ctx.createBuffer(1, n, ctx.sampleRate), d = b.getChannelData(0); let l = 0; for (let i = 0; i < n; i++) { const w = Math.random() * 2 - 1; d[i] = brown ? (l = (l + .02 * w) / 1.02) * 3.5 : w; } const f = ctx.sampleRate / 4; for (let i = 0; i < f; i++) d[i] = d[i] * (i / f) + d[n - f + i] * (1 - i / f); const s = ctx.createBufferSource(); s.buffer = b; s.loop = true; s.loopEnd = 6 - .25; return s; }
  const filter = (type, f, q = .7) => { const x = ctx.createBiquadFilter(); x.type = type; x.frequency.value = f; x.Q.value = q; return x; }, gain = v => { const g = ctx.createGain(); g.gain.value = v; return g; };
  const sway = (param, rate, depth) => { const o = ctx.createOscillator(), g = gain(depth); o.frequency.value = rate; o.connect(g).connect(param); o.start(); return o; };
  function build(kind, out) {
    const on = [], src = (brown, ...chain) => { const s = noise(brown); chain.reduce((a, b) => a.connect(b), s).connect(out); s.start(); on.push(s); return chain; };
    if (kind === 'rain') { src(false, filter('highpass', 900), filter('lowpass', 7000), gain(.16)); src(true, filter('lowpass', 420), gain(.35)); }
    if (kind === 'wind') { const [f, g] = src(true, filter('bandpass', 380, .9), gain(.9)); on.push(sway(f.frequency, .07, 190), sway(g.gain, .11, .45)); }
    if (kind === 'sea') { const [, g] = src(true, filter('lowpass', 900), gain(.55)); on.push(sway(g.gain, .09, .42)); const [, h] = src(false, filter('highpass', 1800), gain(.03)); on.push(sway(h.gain, .09, .025)); }
    if (kind === 'fire') { src(true, filter('lowpass', 260), gain(.6)); const t = setInterval(() => { if (Math.random() < .55) { const s = noise(false), g = gain(0), at = ctx.currentTime; s.connect(filter('bandpass', 900 + Math.random() * 2600, 2)).connect(g).connect(out); g.gain.setValueAtTime(.12 + Math.random() * .3, at); g.gain.exponentialRampToValueAtTime(.001, at + .05 + Math.random() * .06); s.start(at, Math.random() * 4); s.stop(at + .14); } }, 110); on.push({ stop: () => clearInterval(t) }); }
    if (kind === 'hum') { src(true, filter('lowpass', 170), gain(.8)); for (const [f, v] of [[55, .05], [110.4, .02]]) { const o = ctx.createOscillator(); o.frequency.value = f; o.connect(gain(v)).connect(out); o.start(); on.push(o); } }
    return on;
  }
  /** what: null, or {kind} or {url}, with volume from 0 to 1. The same sound again just changes volume. */
  function play(what) {
    const key = what && (what.kind || what.url); if (now && now.key === key) { now.g.gain.setTargetAtTime(what.volume, ctx.currentTime, .3); return; }
    if (now) { const old = now; now = null; old.g.gain.setTargetAtTime(0, ctx.currentTime, .25); setTimeout(() => { for (const s of old.on) try { s.stop(); } catch {} if (old.audio) { old.audio.pause(); old.audio.src = ''; } old.g.disconnect(); if (!now && ctx) ctx.suspend(); }, 1200); }
    if (!what) return; ctx ||= new AudioContext(); ctx.resume(); const g = gain(0); g.connect(ctx.destination); g.gain.setTargetAtTime(what.volume, ctx.currentTime, .5); now = { key, g, on: [] };
    if (what.kind) now.on = build(what.kind, g); else { const a = new Audio(what.url); a.loop = true; ctx.createMediaElementSource(a).connect(g); a.play().catch(() => {}); now.audio = a; }
  }
  return { KINDS, play, playing: () => now ? now.key : null, state: () => ctx ? ctx.state : 'none' };
})();
