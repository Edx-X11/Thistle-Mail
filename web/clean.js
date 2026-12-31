/* Makes a message safe to look at. (MIT)
   Three walls, each enough by itself for most things: what isn't on the lists below is taken out; the rest is shown in
   a frame that can't run scripts; and that frame's own rules stop it loading anything you haven't allowed. */
'use strict';
const Clean = (() => {
  const TAGS = new Set('a abbr address article aside b bdi bdo big blockquote body br caption center cite code col colgroup dd del details dfn div dl dt em figcaption figure font footer h1 h2 h3 h4 h5 h6 header hr i img ins kbd li main mark nav ol p pre q s samp section small span strike strong style sub summary sup table tbody td tfoot th thead time tr tt u ul var wbr'.split(' '));
  const GONE = new Set('script noscript iframe frame frameset object embed applet link meta base svg math audio video source track canvas template portal dialog input textarea select option button title head'.split(' '));
  const ATTRS = new Set('align alt bgcolor border cellpadding cellspacing class color cols colspan dir face height hspace id lang nowrap rowspan size span start style title type valign vspace width'.split(' '));
  const JUNK = /^(utm_\w+|fbclid|gclid|dclid|msclkid|mc_eid|mc_cid|igshid|_hsenc|_hsmi|vero_id|mkt_tok|yclid)$/i;
  const site = h => h.toLowerCase().replace(/^www\./, '');
  const kin = (a, b) => a === b || a.endsWith('.' + b) || b.endsWith('.' + a);
  /** The address inside words that look like one, such as "www.bank.com/login". */
  const claimed = t => /^\s*(?:https?:\/\/)?((?:[a-z0-9-]+\.)+[a-z]{2,})(?:[/:?#]\S*)?\s*$/i.exec(t)?.[1];

  /** opt.images: load pictures from the web. opt.tidy: take tracking codes off links. inline(cid) gives a data: address. */
  function html(src, opt = {}) {
    const d = new DOMParser().parseFromString(src, 'text/html'), out = { images: 0, trackers: 0, liars: [], html: '' };
    const styles = [...d.querySelectorAll('style')].map(s => s.textContent).join('\n').replace(/<\/?style/gi, '').slice(0, 400000);
    const local = u => /^(localhost|127\.|10\.|192\.168\.|169\.254\.|172\.(1[6-9]|2\d|3[01])\.|\[|0\.)|\.local$|^[^.]+$/i.test(u.hostname);
    for (const e of [...d.body.querySelectorAll('*')]) {
      if (!e.isConnected) continue; const t = e.localName;
      if (GONE.has(t) || t === 'style') { e.remove(); continue; }
      if (!TAGS.has(t)) { e.replaceWith(...e.childNodes); continue; }
      const href = e.getAttribute('href'), from = e.getAttribute('src'), back = e.getAttribute('background'), W = e.getAttribute('width'), H = e.getAttribute('height'), css = e.getAttribute('style') || '';
      for (const a of [...e.attributes]) if (!ATTRS.has(a.name)) e.removeAttribute(a.name);
      if (/position\s*:\s*(fixed|sticky)|expression\s*\(|-moz-binding|behavior\s*:/i.test(css)) e.setAttribute('style', css.replace(/position\s*:\s*(fixed|sticky)|expression\s*\(|-moz-binding|behavior\s*:/gi, 'x:'));
      if (t === 'img') {
        const pic = (from || '').trim(), cid = /^cid:(.+)/i.exec(pic)?.[1]; e.setAttribute('referrerpolicy', 'no-referrer');
        if (cid) { let id = cid; try { id = decodeURIComponent(cid); } catch {} const x = opt.inline?.(id); if (x) e.setAttribute('src', x); else e.setAttribute('alt', e.getAttribute('alt') || 'Picture'); }
        else if (/^data:image\/(png|jpe?g|gif|webp);/i.test(pic)) e.setAttribute('src', pic);
        else if (/^(https?:)?\/\//i.test(pic)) {
          let u; try { u = new URL(pic.startsWith('//') ? 'https:' + pic : pic); } catch { continue; } if (local(u)) { e.remove(); continue; }
          const spy = (+W <= 3 && W !== null) || (+H <= 3 && H !== null) || /(?:^|;)\s*(?:width|height)\s*:\s*[0-3](?:px)?\s*(?:;|!|$)|display\s*:\s*none|visibility\s*:\s*hidden|opacity\s*:\s*0\s*(?:;|$)/i.test(css);
          if (spy) { out.trackers++; e.remove(); continue; } out.images++; if (opt.images) e.setAttribute('src', u.href); }
      } else if (back && /^https?:/i.test(back)) { out.images++; if (opt.images) e.style.backgroundImage = `url("${encodeURI(decodeURI2(back)).replace(/["\\]/g, '')}")`; }
      if (t === 'a' && href) {
        let u; try { u = new URL(href.trim()); } catch { continue; } if (!['http:', 'https:', 'mailto:', 'tel:'].includes(u.protocol)) continue;
        if (opt.tidy && /^http/.test(u.protocol)) for (const k of [...u.searchParams.keys()]) if (JUNK.test(k)) u.searchParams.delete(k);
        e.setAttribute('href', u.href); e.setAttribute('target', '_blank'); e.setAttribute('rel', 'noopener noreferrer'); e.setAttribute('title', u.protocol === 'mailto:' ? u.pathname : u.href);
        const says = claimed(e.textContent); if (says && /^http/.test(u.protocol) && !kin(site(says), site(u.hostname))) out.liars.push([says.slice(0, 80), u.hostname]);
      }
    }
    // CSS can spell "url" and "import" in roundabout ways, so say it plainly first, then take out whatever points at the web
    const say = css => css.replace(/\\([0-9a-f]{1,6})[ \t\r\n\f]?/gi, (_, x) => { const n = parseInt(x, 16); return n > 31 && n < 0x110000 && !(n >= 0xd800 && n < 0xe000) && !'"\'\\<>{};'.includes(String.fromCodePoint(n)) ? String.fromCodePoint(n) : ' '; }).replace(/\\([g-z@(:/])/gi, '$1').replace(/\/\*[\s\S]*?\*\//g, ' ');
    const WEB = /url\s*\(\s*["']?(?!\s*data:)|@import|(["'])\s*(?:https?:)?\/\//i, dry = css => opt.images ? css : say(css).replace(/@import[^;]*;?/gi, '').replace(/url\s*\(\s*(["']?)(?!["']?\s*data:)[^)]*\)?/gi, 'none').replace(/(["'])\s*(?:https?:)?\/\/[^"']*\1?/gi, '""');
    for (const e of d.body.querySelectorAll('[style]')) { const c = e.getAttribute('style'); if (/[\\(@]/.test(c)) { if (/https?:|\/\//i.test(c) && WEB.test(say(c))) out.images ||= 1; e.setAttribute('style', dry(c)); } }
    if (/https?:|\/\//i.test(styles) && WEB.test(say(styles))) out.images ||= 1;
    const w = d.createTreeWalker(d.body, NodeFilter.SHOW_COMMENT), dead = []; while (w.nextNode()) dead.push(w.currentNode); dead.forEach(n => n.remove());
    const web = opt.images ? ' https: http:' : '', attrs = ['style', 'bgcolor', 'class', 'dir'].map(k => { const v = k === 'style' ? (d.body.getAttribute(k) || '').replace(/height\s*:[^;]*/gi, '') : d.body.getAttribute(k); return v ? ` ${k}="${v.replace(/&/g, '&amp;').replace(/"/g, '&quot;')}"` : ''; }).join('');
    out.html = `<!doctype html><html><head><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src data:${web}; style-src 'unsafe-inline'"><meta name="referrer" content="no-referrer"><meta name="viewport" content="width=device-width"><style>html{overflow-x:auto;overflow-y:hidden}body{margin:0;padding:16px;font:15px/1.5 system-ui,sans-serif;color:#1c1318;background:#fff;overflow-wrap:break-word}img{max-width:100%}img:not([height]){height:auto}a{color:#933f53}blockquote{margin-inline:0;padding-inline-start:12px;border-inline-start:2px solid #dcc0c7}pre{white-space:pre-wrap}</style><style>${dry(styles)}</style></head><body${attrs}>${d.body.innerHTML}</body></html>`;
    return out;
  }
  const decodeURI2 = u => { try { return decodeURI(u); } catch { return u; } };

  /** A frame that shows cleaned HTML and grows to fit it. */
  function frame(doc) {
    const f = h('iframe', { sandbox: 'allow-same-origin allow-popups allow-popups-to-escape-sandbox', title: 'Message', referrerpolicy: 'no-referrer' }); f.srcdoc = doc;
    f.addEventListener('load', () => {
      const d = f.contentDocument; if (!d?.body) return; let last = 0; const fit = () => { const n = Math.min(60000, Math.ceil(Math.max(d.body.scrollHeight, d.body.getBoundingClientRect().height))); if (Math.abs(n - last) > 1) { last = n; f.style.height = n + 'px'; } };
      fit(); d.querySelectorAll('img').forEach(i => i.addEventListener('load', fit)); setTimeout(fit, 400); setTimeout(fit, 2000); const ro = new ResizeObserver(() => f.isConnected ? fit() : ro.disconnect()); ro.observe(f);
      d.addEventListener('click', e => { const a = e.target.closest?.('a[href]'); if (!a) return; if (a.protocol === 'mailto:') { e.preventDefault(); Compose.mailto(a.href); } });
      d.addEventListener('keydown', e => document.dispatchEvent(new KeyboardEvent('keydown', e)));
    }); return f;
  }

  /** Plain text with its links and quotes. */
  function text(s) {
    const box = h('div', { class: 'text' }); let q = null;
    for (const [i, l] of s.replace(/\r\n?/g, '\n').replace(/\n{4,}/g, '\n\n\n').trimEnd().split('\n').entries()) {
      const quoted = /^\s?>/.test(l), into = quoted ? (q ||= box.appendChild(h('span', { class: 'q' }))) : (q = null, box); if (i && (!quoted || into.childNodes.length)) into.append('\n');
      for (const p of (quoted ? l.replace(/^\s?>\s?/, '') : l).split(/(https?:\/\/[^\s<>"]*[^\s<>".,;:!?')\]])/)) into.append(/^https?:\/\//.test(p) && URL.canParse(p) ? h('a', { href: p, target: '_blank', rel: 'noopener noreferrer' }, p) : p);
    } return box;
  }
  /** What a message says, as plain text, for quoting and for scripts. */
  const plain = m => m.text?.trim() ? m.text : m.html ? Feeds.plain(m.html) : '';
  const esc = s => String(s).replace(/[&<>"]/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' })[c]);
  return { html, frame, text, plain, esc };
})();
