"""Can everyone use it? Names for every control, contrast, and the keyboard: python3 tests/access.py"""
import json, os, subprocess, sys, tempfile
from playwright.sync_api import sync_playwright
ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__))); tmp = tempfile.mkdtemp(); bad = 0
subprocess.check_call(['go', 'build', '-o', tmp + '/', './cmd/thistle-mail', './tests/fakemail'], cwd=ROOT); P = dict(stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True)
fake = subprocess.Popen([tmp + '/fakemail'], cwd=ROOT, **P); ports = json.loads(fake.stdout.readline()); app = subprocess.Popen([tmp + '/thistle-mail', '--serve', '--folder', tmp + '/data'], **P); url = json.loads(app.stdout.readline())['url']
LOOK = r'''() => {
  const out = [], seen = e => e.checkVisibility({ visibilityProperty: true }) && e.getClientRects().length, name = e => (e.getAttribute('aria-label') || (e.getAttribute('aria-labelledby') || '').split(' ').map(i => document.getElementById(i)?.textContent).join('') || [...(e.labels || [])].map(l => l.textContent).join('') || (e.matches('button,a,summary,[role=button]') ? e.textContent : '') || e.title || '').trim(), where = e => e.outerHTML.slice(0, 110);
  const top = [...document.querySelectorAll('dialog[open]')].at(-1) || document.body;
  for (const e of top.querySelectorAll('button,a[href],input,select,textarea,summary,[role=button],[contenteditable=true]')) if (seen(e) && e.type !== 'hidden' && e.type !== 'file' && !name(e)) out.push('no name: ' + where(e));
  for (const e of top.querySelectorAll('img')) if (seen(e) && !e.hasAttribute('alt')) out.push('no alt: ' + where(e));
  const ids = [...document.querySelectorAll('[id]')].map(e => e.id), twice = ids.filter((x, i) => ids.indexOf(x) !== i); if (twice.length) out.push('same id twice: ' + twice);
  const cv = document.createElement('canvas').getContext('2d', { willReadFrequently: true }), px = c => { cv.clearRect(0, 0, 1, 1); cv.fillStyle = c; cv.fillRect(0, 0, 1, 1); const d = cv.getImageData(0, 0, 1, 1).data; return [d[0], d[1], d[2], d[3] / 255]; }, lum = c => { const f = c.map(v => (v /= 255) <= .03928 ? v / 12.92 : ((v + .055) / 1.055) ** 2.4); return .2126 * f[0] + .7152 * f[1] + .0722 * f[2]; };
  const under = e => { let l = []; for (let x = e; x; x = x.parentElement) { const b = px(getComputedStyle(x).backgroundColor); if (b[3] > 0) l.push(b); if (b[3] === 1) break; } let c = [255, 255, 255]; for (const b of l.reverse()) c = c.map((v, i) => v * (1 - b[3]) + b[i] * b[3]); return c; };
  const walk = document.createTreeWalker(top, NodeFilter.SHOW_TEXT), done = new Set(); while (walk.nextNode()) { const e = walk.currentNode.parentElement; if (!walk.currentNode.data.trim() || done.has(e) || !seen(e) || e.closest(':disabled,[aria-hidden=true],iframe')) continue; done.add(e); const s = getComputedStyle(e), c = px(s.color), b = under(e), f = c.slice(0, 3).map((v, i) => v * c[3] + b[i] * (1 - c[3])), [x, y] = [lum(f), lum(b)].sort((p, q) => q - p), r = (x + .05) / (y + .05), big = parseFloat(s.fontSize) >= 24 || parseFloat(s.fontSize) >= 18.6 && +s.fontWeight >= 700; if (r < (big ? 3 : 4.5)) out.push(`contrast ${r.toFixed(2)}: ${e.textContent.trim().slice(0, 40)} ${s.color} ${e.className}`); }
  if (matchMedia('(pointer:coarse)').matches) for (const e of top.querySelectorAll('button,select,input:not([type=checkbox])')) { if (!seen(e)) continue; const r = e.getBoundingClientRect(); if (r.height < 24 || r.width < 24) out.push(`too small to tap, ${Math.round(r.width)} by ${Math.round(r.height)}: ` + where(e)); }
  return [...new Set(out)]; }'''
with sync_playwright() as pw:
    b = getattr(pw, os.environ.get("BROWSER", "chromium")).launch()
    for look, opt in (('night', dict(color_scheme='dark')), ('day', dict(color_scheme='light')), ('phone', dict(color_scheme='dark', viewport={'width': 390, 'height': 844}, has_touch=True, **({} if os.environ.get("BROWSER") == "firefox" else {"is_mobile": True})))):
        c = b.new_context(**{'viewport': {'width': 1280, 'height': 800}, **opt}); p = c.new_page(); p.goto(url); p.wait_for_selector('#app[data-ready]')
        def see(what):
            global bad
            p.wait_for_timeout(250); l = p.evaluate(LOOK); bad += len(l); print(('ok   ' if not l else 'FAIL ') + look + ', ' + what + ''.join('\n       ' + x for x in l[:12]), flush=True)
        if look == 'night':
            see('welcome'); p.evaluate("ps => api('add', {new: {provider: 'other', name: 'Me', email: 'me@example.com', user: '', pass: 'thistle', sign: 'password', imap: {host: '127.0.0.1', port: ps.imap, security: 'tls'}, smtp: {host: '127.0.0.1', port: ps.smtp, security: 'tls'}}}).then(a => App.added(a))", ports)
        p.wait_for_selector('.row >> nth=4'); see('list'); p.click('.row:has-text("Please confirm")'); p.wait_for_selector('.note'); see('a message with warnings'); p.evaluate('goBack()'); p.wait_for_timeout(200); p.click('.row:has-text("Band practice")'); p.wait_for_selector('.invite'); see('an invitation'); p.evaluate('goBack()')
        for w in ('contacts', 'feeds', 'scripts', 'settings'): p.evaluate('w => App.go(w)', w); p.wait_for_timeout(300); see(w)
        p.evaluate("Rules.edit(null, () => {}, { when: [{ k: 'from', v: 'x' }, { k: 'attached' }], go: 'move', to: 'A' })"); p.click('dialog summary'); see('a rule'); p.keyboard.press('Escape'); p.evaluate("Rules.block({ name: 'X', email: 'x@y.example' })"); see('blocking'); p.keyboard.press('Escape'); p.evaluate("Tidy.open({ account: App.accounts()[0].id, folder: 'INBOX' }, 'Inbox', '', () => {})"); p.wait_for_selector('.sender'); see('who fills a folder'); p.keyboard.press('Escape')
        p.evaluate("App.go('mail')"); p.click('#boxmenu'); see('folder menu'); p.keyboard.press('Escape'); p.click('#tips'); see('search tips'); p.keyboard.press('Escape'); p.evaluate('Setup.add()'); see('add an account'); p.click('dialog >> text=Gmail'); see('sign in'); p.keyboard.press('Escape'); p.evaluate('Compose.open({})'); p.click('#compose >> text=More'); see('writing, more'); p.keyboard.press('Escape'); see('writing'); p.keyboard.press('Escape'); p.wait_for_timeout(200)
        if look == 'night': # without a mouse
            p.evaluate("App.go('mail')"); p.keyboard.press('Escape'); p.evaluate('document.activeElement.blur()'); names = []
            for _ in range(40): p.keyboard.press('Tab'); names.append(p.evaluate("(document.activeElement.id || document.activeElement.className || '') + '|' + getComputedStyle(document.activeElement).outlineStyle"))
            ok = any(n.startswith('row') for n in names) and not any(n.endswith('|none') and n[0] != '|' for n in names); bad += not ok; print(('ok   ' if ok else 'FAIL ') + 'Tab reaches the messages, and you can see where you are' + ('' if ok else str(names)))
            p.evaluate("document.querySelector('.row').focus()"); p.keyboard.press('Enter'); p.wait_for_selector('.mail'); print('ok   Enter opens one')
        c.close()
    b.close()
app.terminate(); fake.kill(); print('All good.' if not bad else f'{bad} found.'); sys.exit(bad > 0)
