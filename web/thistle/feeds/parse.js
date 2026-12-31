/* Reads RSS 2.0, RSS 1.0, Atom and JSON Feed; reads and writes OPML; writes RSS. (MIT) */
(function (root) {
'use strict';
const abs = (u, base) => { if (!u) return null; try { const x = new URL(u, base); return /^https?:$/.test(x.protocol) ? x.href : null; } catch { return null; } };
const when = s => { const t = Date.parse(s || ''); return Number.isNaN(t) ? null : t; };
/** Feed HTML becomes plain text: nothing in a feed can run or load anything here. */
const plain = h => { const d = new DOMParser().parseFromString(String(h || ''), 'text/html'); d.querySelectorAll('script,style,noscript,template').forEach(n => n.remove()); d.querySelectorAll('br').forEach(n => n.replaceWith('\n')); d.querySelectorAll('p,div,li,h1,h2,h3,h4,blockquote,tr').forEach(n => n.append('\n')); return d.body.textContent.replace(/[ \t\u00a0]+/g, ' ').replace(/ ?\n ?/g, '\n').replace(/\n{3,}/g, '\n\n').trim(); };
/** Titles are usually plain text, sometimes HTML: only treat them as HTML when they really look like it. */
const name1 = t => (/<\/?(a|b|i|em|strong|span|code|sup|sub|br|p)\b[^>]*>|&(#\d+|#x[\da-f]+|[a-z]+);/i.test(t) ? plain(t) : t).replace(/\s+/g, ' ').trim();
const kid = (n, ...names) => { for (const x of names) for (const c of n.children) if (c.nodeName.toLowerCase() === x) return c; return null; }, txt = (n, ...names) => kid(n, ...names)?.textContent.trim() || '';
function parse(text, base) {
  const t = text.trim().replace(/^\ufeff/, '');
  if (t[0] === '{') { let j; try { j = JSON.parse(t); } catch { j = null; } if (!j || !Array.isArray(j.items)) throw new Error("That isn't a feed."); return { title: String(j.title || base), site: abs(j.home_page_url, base), items: j.items.slice(0, 200).map(i => ({ id: String(i.id ?? i.url), title: String(i.title || '') || plain(i.content_text || i.content_html).slice(0, 90), url: abs(i.url || i.external_url, base), at: when(i.date_published), text: i.content_text ? String(i.content_text) : plain(i.content_html || i.summary) })) }; }
  const d = new DOMParser().parseFromString(t, 'text/xml'), r = d.documentElement; if (d.querySelector('parsererror')) throw new Error("That page isn't a feed, or the feed is broken.");
  const name = r.localName.toLowerCase(), item = (n, url, id, at, body) => { const b = plain(body), title = name1(txt(n, 'title')); return { id: id || url || title, title: title || b.slice(0, 90) || 'Untitled', url, at: when(at), text: b }; };
  if (name === 'feed') { const link = n => { const l = [...n.children].filter(c => c.localName === 'link'), x = l.find(c => (c.getAttribute('rel') || 'alternate') === 'alternate') || l[0]; return x ? abs(x.getAttribute('href'), base) : null; }; return { title: plain(txt(r, 'title')) || base, site: link(r), items: [...r.children].filter(c => c.localName === 'entry').slice(0, 200).map(n => item(n, link(n), txt(n, 'id'), txt(n, 'published', 'updated'), txt(n, 'content', 'summary') || kid(n, 'content')?.innerHTML)) }; }
  if (name === 'rss' || name === 'rdf') { const c = kid(r, 'channel') || r, items = [...d.getElementsByTagName('item')]; return { title: plain(txt(c, 'title')) || base, site: abs(txt(c, 'link'), base), items: items.slice(0, 200).map(n => { const g = kid(n, 'guid'), u = abs(txt(n, 'link'), base) || (g && g.getAttribute('isPermaLink') !== 'false' ? abs(g.textContent.trim(), base) : null) || abs(kid(n, 'enclosure')?.getAttribute('url'), base); return item(n, u, g?.textContent.trim(), txt(n, 'pubdate', 'dc:date'), txt(n, 'content:encoded', 'description')); }) }; }
  throw new Error("That page isn't a feed.");
}
/** The feeds an ordinary web page says it has. */
const discover = (html, base) => [...new DOMParser().parseFromString(html, 'text/html').querySelectorAll('link[rel~="alternate"]')].filter(l => /^application\/(rss\+xml|atom\+xml|feed\+json|json)$/i.test(l.getAttribute('type') || '')).map(l => abs(l.getAttribute('href'), base)).filter(Boolean);
const x = s => String(s ?? '').replace(/[\u0000-\u0008\u000b\u000c\u000e-\u001f]/g, '').replace(/[&<>"]/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' })[c]);
const opml = fs => `<?xml version="1.0" encoding="UTF-8"?>\n<opml version="2.0"><head><title>Thistle feeds</title></head><body>\n${fs.map(f => `<outline type="rss" text="${x(f.title)}" title="${x(f.title)}" xmlUrl="${x(f.url)}"/>`).join('\n')}\n</body></opml>\n`;
const fromOpml = t => { const d = new DOMParser().parseFromString(t, 'text/xml'); if (d.querySelector('parsererror')) throw new Error("That isn't an OPML file."); return [...d.querySelectorAll('outline')].map(o => abs(o.getAttribute('xmlUrl'))).filter(Boolean); };
/** Your own feed as RSS 2.0, ready to upload anywhere. */
const write = f => `<?xml version="1.0" encoding="UTF-8"?>\n<rss version="2.0" xmlns:atom="http://www.w3.org/2005/Atom"><channel>\n<title>${x(f.title)}</title>\n<link>${x(f.link)}</link>\n<description>${x(f.about || f.title)}</description>\n${f.self ? `<atom:link href="${x(f.self)}" rel="self" type="application/rss+xml"/>\n` : ''}<generator>Thistle</generator>\n${f.posts.map(p => `<item><title>${x(p.title)}</title>${p.link ? `<link>${x(p.link)}</link>` : ''}<guid isPermaLink="false">${x(p.id)}</guid><pubDate>${new Date(p.at).toUTCString()}</pubDate><description>${x(x(p.text).replace(/\n/g, '<br>'))}</description></item>`).join('\n')}\n</channel></rss>\n`;
root.Feeds = { parse, discover, plain, opml, fromOpml, write, abs };
})(globalThis);
