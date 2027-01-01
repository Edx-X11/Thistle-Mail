"""A mailbox of thousands, and mail written to misbehave: python3 tests/hard.py"""
import json, os, subprocess, sys, tempfile, time
from playwright.sync_api import sync_playwright
ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__))); tmp = tempfile.mkdtemp(); bad = 0
subprocess.check_call(['go', 'build', '-o', tmp + '/', './cmd/thistle-mail', './tests/fakemail'], cwd=ROOT); P = dict(stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True)
fake = subprocess.Popen([tmp + '/fakemail'], cwd=ROOT, env={**os.environ, 'MANY': '20000'}, **P); ports = json.loads(fake.stdout.readline()); app = subprocess.Popen([tmp + '/thistle-mail', '--serve', '--folder', tmp + '/data'], **P); url = json.loads(app.stdout.readline())['url']
def check(ok, what):
    global bad; bad += not ok; print(('ok   ' if ok else 'FAIL ') + what, flush=True)
def timed(what, most, f):
    t = time.time(); f(); t = time.time() - t; check(t < most, f'{what}: {t:.2f} s (at most {most})')
# each tries to fetch https://spy.example/<n> by itself, or to run something
NASTY = ['<img src=https://spy.example/1>', '<img srcset="https://spy.example/2 1x">', '<picture><source srcset=https://spy.example/3><img></picture>', '<style>@import "https://spy.example/4";body{background:url(https://spy.example/5)}</style>', '<style>@im\\70ort "https://spy.example/6";p{background:u\\72l("https://spy.example/7")}</style><p>a</p>',
  '<div style="background:url(https://spy.example/8)">x</div>', '<div style="background-image:image-set(\'https://spy.example/9\' 1x)">x</div>', '<table background=https://spy.example/10><tr><td>x</table>', '<body background=https://spy.example/11>', '<link rel=stylesheet href=https://spy.example/12><link rel=preload as=image href=https://spy.example/13><link rel=dns-prefetch href=//spy.example>',
  '<video poster=https://spy.example/14 src=https://spy.example/15 autoplay></video><audio src=https://spy.example/16 autoplay></audio>', '<iframe src=https://spy.example/17></iframe><object data=https://spy.example/18></object><embed src=https://spy.example/19>', '<meta http-equiv=refresh content="0;url=https://spy.example/20">', '<base href=https://spy.example/><img src=21>', '<svg><image href=https://spy.example/22 /><use href=https://spy.example/23#a /></svg>', '<input type=image src=https://spy.example/24>',
  '<style>@font-face{font-family:f;src:url(https://spy.example/25)}p{font-family:f}</style><p>a</p>', '<ul style="list-style-image:url(https://spy.example/26)"><li>a</ul>', '<p style="cursor:url(https://spy.example/27),auto;content:url(https://spy.example/28)">a</p>', '<style>li::marker{content:url(https://spy.example/29)}</style><li>x',
  '<script>top.hacked=1</script>', '<img src=x onerror="top.hacked=2">', '<svg onload="top.hacked=3">', '<a href="javascript:top.hacked=4" id=j>press</a>', '<math><mtext><table><mglyph><style><!--</style><img title="--&gt;&lt;img src=1 onerror=top.hacked=5&gt;">', '<noscript><p title="</noscript><img src=x onerror=top.hacked=6>">', '<form action=https://spy.example/30><button>x</button></form>', '<details open ontoggle=top.hacked=7>x</details>', '<style></style ><img src=x onerror=top.hacked=8></style>', '<template><img src=x onerror=top.hacked=9></template>', '<div style="position:fixed;inset:0;z-index:99999;background:red">cover</div>',
  '<iframe srcdoc="<script>top.hacked=10</script>"></iframe>', '<a href="data:text/html,<script>top.hacked=11</script>">x</a>', '<p id=body name=App>clobber</p><img name=getElementById>', '<xmp><img src=x onerror=top.hacked=12></xmp>', '<select><style></select><img src=x onerror=top.hacked=13></style></select>']
with sync_playwright() as pw:
    b = getattr(pw, os.environ.get('BROWSER', 'chromium')).launch(); c = b.new_context(viewport={'width': 1280, 'height': 800}); asked = []; c.on('request', lambda r: asked.append(r.url)); p = c.new_page(); p.goto(url); p.wait_for_selector('.none h2')
    acc = lambda: p.evaluate("ps => api('add', {new: {provider: 'other', name: 'Me', email: 'me@example.com', user: '', pass: 'thistle', sign: 'password', imap: {host: '127.0.0.1', port: ps.imap, security: 'tls'}, smtp: {host: '127.0.0.1', port: ps.smtp, security: 'tls'}}}).then(a => App.added(a))", ports)
    timed('adding an account with 20,000 messages', 6, lambda: (acc(), p.wait_for_selector('.row >> nth=6')))
    timed('opening it again', 3, lambda: (p.goto(url), p.wait_for_selector('.row >> nth=6')))
    timed('one page older', 3, lambda: (p.click('text=Show older'), p.wait_for_selector('.row >> nth=120', state='attached')))
    timed('2,000 messages in the list', 15, lambda: p.evaluate("async () => { for (let i = 0; i < 19; i++) { const n = document.querySelectorAll('.row').length; document.querySelector('.more').click(); while (document.querySelectorAll('.row').length === n) await new Promise(r => setTimeout(r, 10)); } }"))
    print('     ', p.locator('.row').count(), 'rows')
    def move():
        for _ in range(20): p.keyboard.press('j')
    timed('twenty steps down that list', 4, move)
    timed('counting who sent the newest 10,000', 8, lambda: check(p.evaluate("api('senders', { account: App.accounts()[0].id, folder: 'INBOX' }).then(r => r.more && r.senders.reduce((n, s) => n + s.count, 0))") == 10000, 'all of them are counted'))
    timed('searching all of it', 6, lambda: (p.fill('#q', 'number 777'), p.press('#q', 'Enter'), p.wait_for_selector('.row:has-text("Old message 777")')))
    fake.stdin.write('english\n'); fake.stdin.flush()
    timed('a word the server refuses', 6, lambda: (p.fill('#q', 'grüße'), p.press('#q', 'Enter'), p.wait_for_selector('.row:has-text("Grüße aus Dresden")'), p.wait_for_selector('.partly')))
    if len(sys.argv) > 1: p.screenshot(path=sys.argv[1])
    timed('and one that is nowhere', 6, lambda: (p.fill('#q', 'smørrebrød'), p.press('#q', 'Enter'), p.wait_for_selector('h2:has-text("Nothing found")'), p.wait_for_selector('.partly')))
    print('      memory', open(f'/proc/{app.pid}/status').read().split('VmRSS:')[1].split('\n')[0].strip() if os.path.exists('/proc') else '')
    p.evaluate("addEventListener('securitypolicyviolation', () => {})"); asked.clear()
    for i, x in enumerate(NASTY):
        out = p.evaluate("""async src => { const c = Clean.html(src, {tidy: true, inline: () => null}); const f = Clean.frame(c.html); f.id = 'nasty'; document.body.append(f); await new Promise(r => setTimeout(r, 120)); f.contentDocument?.querySelectorAll('a,button,details').forEach(e => e.click()); await new Promise(r => setTimeout(r, 60)); f.remove(); return [window.hacked ?? null, c.html]; }""", x)
        if out[0]: check(False, f'message {i} ran something ({out[0]}): {x}'); p.evaluate('delete window.hacked')
        if any('spy.example' in u for u in asked): check(False, f'message {i} phoned home: {x}  ->  {out[1][-300:]}'); asked.clear()
    check(p.url.startswith(url.split('?')[0]), f'{len(NASTY)} nasty messages looked at')
    b.close()
app.terminate(); fake.kill(); print('All good.' if not bad else f'{bad} failed.'); sys.exit(bad > 0)
