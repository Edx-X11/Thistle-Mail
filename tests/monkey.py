"""Random keys and presses while mail arrives. Afterwards the screen has to match the server, and nothing may be lost: python3 tests/monkey.py [seed] [steps]"""
import base64, json, os, random, re, subprocess, sys, tempfile
from playwright.sync_api import sync_playwright
ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__))); tmp = tempfile.mkdtemp(); seed = int(sys.argv[1]) if len(sys.argv) > 1 else random.randrange(10**6); steps = int(sys.argv[2]) if len(sys.argv) > 2 else 250; R = random.Random(seed); print('seed', seed, flush=True)
subprocess.check_call(['go', 'build', '-o', tmp + '/', './cmd/thistle-mail', './tests/fakemail'], cwd=ROOT); P = dict(stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True)
fake = subprocess.Popen([tmp + '/fakemail'], cwd=ROOT, env={**os.environ, 'MANY': '30'}, **P); ports = json.loads(fake.stdout.readline()); app = subprocess.Popen([tmp + '/thistle-mail', '--serve', '--folder', tmp + '/data'], **P); url = json.loads(app.stdout.readline())['url']
def tell(line, answer=True):
    fake.stdin.write(line + '\n'); fake.stdin.flush(); return json.loads(fake.stdout.readline()) if answer else None
subjects = lambda box: [re.search(r'^Subject: (.*)$', base64.b64decode(m['Raw']).decode('latin-1'), re.M)[1].strip() for m in tell('look ' + box) or []]
BOXES = ['INBOX', 'Sent', 'Archive', 'Trash', 'Junk', 'F&APY-hr', 'Drafts']; bad = []; gone = 0
with sync_playwright() as pw:
    b = getattr(pw, os.environ.get("BROWSER", "chromium")).launch(); p = b.new_context(viewport={'width': 1280, 'height': 800}).new_page(); errors = []; p.on('pageerror', lambda e: errors.append(str(e))); p.on('dialog', lambda d: d.accept()); p.goto(url); p.wait_for_selector('.none h2')
    p.evaluate("ps => api('add', {new: {provider: 'other', name: 'Me', email: 'me@example.com', user: '', pass: 'thistle', sign: 'password', imap: {host: '127.0.0.1', port: ps.imap, security: 'tls'}, smtp: {host: '127.0.0.1', port: ps.smtp, security: 'tls'}}}).then(a => App.added(a))", ports); p.wait_for_selector('.row >> nth=6')
    start = sorted(s for x in BOXES for s in subjects(x)); arrived = []; did = []
    def press(sel):
        l = p.locator(sel); n = l.count()
        if n:
            try: l.nth(R.randrange(n)).click(timeout=400)
            except Exception: pass
    for i in range(steps):
        what = R.choice(['j', 'j', 'k', 'e', 'e', '#', 's', 'x', 'u', 'l', '!', 'row', 'row', 'undo', 'undo', 'new', 'box', 'box', 'again', 'bulk', 'unread', 'search', 'back', 'wait', 'page']); did.append(what)
        if p.locator('dialog[open]').count() and what != 'wait':
            if R.random() < .4: press('dialog[open] .kinds button')
            p.keyboard.press('Escape'); 
        if len(what) == 1: p.keyboard.press(what)
        elif what == 'row': press('.row')
        elif what == 'undo': press('.toast button')
        elif what == 'new': s = f'Fresh {i}'; tell('new ' + s, False); arrived.append(s)
        elif what == 'box': press('#boxes .acct button')
        elif what == 'again': press('#again')
        elif what == 'bulk': press('#bulk button')
        elif what == 'unread': press('#unreadonly')
        elif what == 'search': p.evaluate('q => App.find(q)', R.choice(['old', 'from:morag', 'nothing at all', '']))
        elif what == 'back': p.evaluate('goBack()')
        elif what == 'page': p.evaluate('v => App.go(v)', R.choice(['contacts', 'settings', 'mail', 'mail']))
        p.wait_for_timeout(R.choice([0, 0, 10, 60, 300]))
    for _ in range(6):
        if p.locator('dialog[open]').count(): p.keyboard.press('Escape'); p.wait_for_timeout(60)
    p.wait_for_timeout(6500) # until every Undo has run out
    p.evaluate("App.go('mail')"); p.wait_for_timeout(200)
    if p.get_attribute('#unreadonly', 'aria-pressed') == 'true': p.click('#unreadonly')
    p.evaluate("(async () => { App.settings.threads = false; for (const m of [...Later.waiting()]) await Later.drop([m]); })()")
    now = sorted(s for x in BOXES for s in subjects(x)); lost = [s for s in start + arrived if s not in now]; twice = [s for s in set(now) if now.count(s) > (start + arrived).count(s)]
    # only deleting from the bin, junk or drafts may make something go, and that asks first (the monkey never says yes)
    if lost: bad.append(f'lost: {lost}')
    if twice: bad.append(f'there twice: {twice}')
    for title, box in (('INBOX', 'INBOX'), ('Archive', 'Archive'), ('Trash', 'Trash'), ('Junk', 'Junk')):
        for how in ('as it is', 'after asking again'):
            if how == 'as it is': p.evaluate('f => App.openBox(App.accounts()[0].id, f)', box); p.wait_for_timeout(900)
            else: p.click('#again'); p.wait_for_timeout(700)
            while p.locator('.more:has-text("Show older")').count(): p.click('.more'); p.wait_for_timeout(500)
            shown, real = sorted(p.evaluate('App.shown().map(m => m.subject)')), sorted(p.evaluate('l => l.map(s => words(s))', subjects(box)))
            if [x for x in shown if '=?' not in x and 'Gr' not in x] != [x for x in real if '=?' not in x and 'Gr' not in x]: bad.append(f'{box} {how}: only shown {[x for x in shown if x not in real]}, only on the server {[x for x in real if x not in shown]}')
    if errors: bad.append(f'errors: {errors[:4]}')
    b.close()
app.terminate(); fake.kill()
if bad: print('FAIL', *bad, sep='\n  '); print('  did:', ' '.join(did))
else: print('All good.', len(did), 'steps')
sys.exit(bool(bad))
