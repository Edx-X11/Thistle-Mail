"""Rules, blocking, clearing out by sender and waiting for answers, in a real browser: python3 tests/sorting.py [folder for pictures]"""
import base64, email, email.policy, json, os, re, subprocess, sys, tempfile, time, urllib.parse
from playwright.sync_api import sync_playwright

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
SHOTS = sys.argv[1] if len(sys.argv) > 1 else None
ENGINE = os.environ.get('BROWSER', 'chromium')
if SHOTS: os.makedirs(SHOTS, exist_ok=True)
tmp = tempfile.mkdtemp()
subprocess.check_call(['go', 'build', '-o', tmp + '/', './cmd/thistle-mail', './tests/fakemail'], cwd=ROOT)
P = dict(stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True)
fake = subprocess.Popen([tmp + '/fakemail'], cwd=ROOT, **P); ports = json.loads(fake.stdout.readline())
def tell(line, answer=False):
    fake.stdin.write(line + '\n'); fake.stdin.flush()
    return json.loads(fake.stdout.readline()) if answer else None
def serve(): 
    a = subprocess.Popen([tmp + '/thistle-mail', '--serve', '--folder', tmp + '/data'], **P); return a, json.loads(a.stdout.readline())['url']
app, url = serve()

def check(ok, what):
    print(('ok   ' if ok else 'FAIL ') + what, flush=True)
    if not ok: check.bad += 1
check.bad = 0

with sync_playwright() as pw:
    b = getattr(pw, ENGINE).launch()
    c = b.new_context(viewport={'width': 1280, 'height': 800}, color_scheme='dark', accept_downloads=True)
    asked = []; c.on('request', lambda r: asked.append(r.url))
    p = c.new_page(); errors = []; p.on('pageerror', lambda e: 'Navigated away' in str(e) or errors.append(str(e))); p.on('console', lambda m: errors.append(m.text) if m.type == 'error' and 'Content Security Policy' not in m.text and 'Failed to load resource' not in m.text and 'WebSocket' not in m.text and 'Navigated away' not in m.text else None)
    def shot(n, pg=None): # without the notices, which would sit on top of what the picture is for
        if SHOTS: g = pg or p; g.mouse.move(0, 0); v = "document.getElementById('toasts').style.visibility = "; g.evaluate(v + "'hidden'"); g.screenshot(path=f'{SHOTS}/{n}.png'); g.evaluate(v + "''")
    def until(f, n=60):
        for _ in range(n):
            if f(): return True
            p.wait_for_timeout(200)
        return False
    rows = p.locator('.row'); look = lambda f: [base64.b64decode(x['Raw']).decode() for x in tell('look ' + f, True) or []]
    p.goto(url); p.wait_for_selector('#places'); p.evaluate("ps => api('add', {new: {provider: 'other', name: 'Maddie', email: 'me@example.com', user: '', pass: 'thistle', sign: 'password', imap: {host: '127.0.0.1', port: ps.imap, security: 'tls'}, smtp: {host: '127.0.0.1', port: ps.smtp, security: 'tls'}}})", ports); p.reload(); p.wait_for_selector('.row >> nth=6')
    gone = lambda t: until(lambda: rows.filter(has_text=t).count() == 0)

    # a rule from nothing: what it asks for, then mail that fits and mail that doesn't
    p.click('#places >> text=Scripts'); p.click('#page >> text=New rule'); d = p.locator('dialog'); d.get_by_role('button', name='Save').click(); check('what to look for' in d.locator('.err').inner_text(), 'an empty rule is turned away')
    d.get_by_label('Name').fill('Club'); d.get_by_label('Part of the message').select_option('subject'); d.get_by_label('What to look for').fill('Curling'); d.get_by_role('button', name='Save').click(); check('something to do' in d.locator('.err').inner_text(), 'and so is one that does nothing')
    d.get_by_label('Where it goes').select_option('move'); d.get_by_label('Folder', exact=True).fill('Club'); d.locator('text=Star it').click(); d.locator('text=Add a line').click(); d.get_by_label('Part of the message').nth(1).select_option('notfrom'); d.get_by_label('What to look for').nth(1).fill('spam.example'); d.locator('summary').click(); check('m.move("Club")' in d.locator('pre').inner_text() and '!(m.from' in d.locator('pre').inner_text(), 'the form shows its script'); shot('rule'); d.get_by_role('button', name='Save').click(); p.wait_for_selector('.toast:has-text("Saved")'); check('subject has "Curling"' in p.inner_text('.item:has-text("Club")'), 'the rule is listed in words'); shot('rules')
    p.click('#boxes button >> nth=0'); tell('from Ailsa <ailsa@ice.example>|Curling on Friday|\\nBring a broom'); tell('from Bad <x@spam.example>|Curling shoes|\\nBuy')
    check(until(lambda: any('Curling on Friday' in str(x) for x in look('Club'))) and until(lambda: rows.filter(has_text='Curling shoes').count() == 1) and rows.filter(has_text='Curling on').count() == 0, 'new mail is sorted by it')
    # changed, and used on what's there already
    p.click('#places >> text=Scripts'); p.click('.item:has-text("Club") >> text=Change'); check(d.get_by_label('What to look for').nth(1).input_value() == 'spam.example', 'a rule opens as it was'); d.get_by_label('Take this line off').nth(1).click(); d.get_by_label('Use it on what').click(); d.get_by_role('button', name='Save').click(); p.wait_for_selector('.toast:has-text("tried on")'); p.click('#boxes button >> nth=0'); check(gone('Curling shoes'), 'and can be used on mail already there')
    p.click('#places >> text=Scripts'); p.click('.item:has-text("Club") >> text=Change'); d.locator('summary').click(); d.locator('text=Turn it into a script').click(); p.locator('dialog').last.get_by_role('button', name='Make it a script').click(); p.wait_for_selector('.item:has-text("Club") >> text=Edit'); check(p.locator('.item:has-text("Club") >> text=Change').count() == 0, 'a rule can become a script'); p.evaluate("Scripts.all.forEach(s => Scripts.end(s.id)); Scripts.all = []; Scripts.keep()")

    # a rule from a message
    p.click('#boxes button >> nth=0'); rows.filter(has_text='Photos').click(); p.wait_for_selector('.body .text'); more = p.locator('#read select').last; more.select_option('rule'); check(d.get_by_label('What to look for').input_value() == 'mum@example.org' and d.get_by_label('Folder', exact=True).input_value() == 'Mum', 'a rule can start from a message'); p.keyboard.press('Escape')

    # blocked: what's here goes, and so does what comes, without a word; then let back in
    tell('from Pest <pest@pest.example>|Buy now|\\nhi'); rows.filter(has_text='Buy now').click(); p.wait_for_selector('.body .text'); p.locator('#read select').last.select_option('block'); shot('block'); d.locator('text=Everyone else at pest.example').click(); d.get_by_role('button', name='Block', exact=True).click(); check(gone('Buy now') and any('Buy now' in str(x) for x in look('Junk')), 'blocking moves what is here to Junk')
    tell('from Other <other@mail.pest.example>|Buy again|\\nhi'); check(until(lambda: any('Buy again' in str(x) for x in look('Junk'))) and gone('Buy again'), 'and what comes later, from anyone there')
    check(p.evaluate("[Rules.blocked('a@notpest.example'), Rules.blocked('A@Pest.Example'), Rules.blocked('')].join()") == 'false,true,false', 'and nobody else')
    p.click('#places >> text=Scripts'); p.click('text=Blocked senders (1)'); d.get_by_role('button', name='Unblock').click(); until(lambda: p.evaluate('Rules.blocks.length') == 0); p.click('#boxes button >> nth=0'); tell('from Pest <pest@pest.example>|Sorry|\\nhi'); check(until(lambda: rows.filter(has_text='Sorry').count() == 1), 'until they are unblocked')

    # cleared out by sender, the starred one stays
    for i in range(6): tell(f'from Shop <shop@shop.example>|Offer {i}|List-Unsubscribe: <mailto:off@shop.example>\\n\\nhi')
    until(lambda: rows.filter(has_text='Offer').count() > 0 and p.evaluate("App.inbox().filter(m => m.subject.startsWith('Offer')).length") == 6); p.evaluate("App.act([App.inbox().find(m => m.subject === 'Offer 3')], 'star')"); p.wait_for_timeout(500)
    p.evaluate("Tidy.open({account: App.accounts()[0].id, folder: 'INBOX'}, 'Inbox', '', () => App.redraw())"); s = d.locator('.sender').first; s.wait_for(); check('shop@shop.example' in s.inner_text() and '6 messages' in s.inner_text() and '1 starred' in s.inner_text(), 'the biggest sender comes first'); shot('senders')
    s.get_by_role('button', name='Delete all').click(); p.locator('dialog').last.get_by_role('button', name='Delete', exact=True).click(); p.wait_for_selector('.toast:has-text("Moved 5")'); check(len([1 for x in look('Trash') if 'Offer' in str(x)]) == 5 and '1 message,' in d.first.locator('.sender', has_text='shop@').inner_text(), 'all of it goes but the starred one')
    d.get_by_label('Find a sender').fill('mum'); check(d.locator('.sender').count() == 1, 'senders can be searched'); p.keyboard.press('Escape'); p.keyboard.press('Escape'); until(lambda: p.locator('dialog').count() == 0)

    # waiting for an answer
    def write(subject):
        p.keyboard.press('c'); p.wait_for_selector('#compose'); p.fill('#c-to', 'euan@example.net'); p.fill('#c-subject', subject); p.locator('#editor').press_sequentially('Well?'); p.click('#compose footer >> text=More'); p.click('text=Remind me if nobody replies'); p.click('dialog >> text=In 3 days'); p.wait_for_selector('#compose >> text=nobody has answered in 3 days'); p.click('#send'); p.wait_for_selector(f'.toast:has-text("Sent: {subject}")', timeout=20000)
    p.click('#boxes button >> nth=0'); write('Van on Sunday'); write('Keys'); hopes = p.evaluate("load('hopes')"); check(len(hopes) == 2 and all(h['msg'] for h in hopes), 'both are waited for')
    tell(f"from Euan <euan@example.net>|Re: Keys|In-Reply-To: <{hopes[1]['msg'].strip('<>')}>\\n\\nUnder the gnome"); until(lambda: rows.filter(has_text='Re: Keys').count() == 1)
    p.evaluate("async () => { const l = await load('hopes'); for (const x of l) x.until = Date.now() - 1000; await save('hopes', l); }"); p.reload(); p.wait_for_selector('.toast:has-text("No answer yet: Van on Sunday")', timeout=20000); check(until(lambda: len(p.evaluate("load('hopes')")) == 1), 'it speaks up only for the one without an answer')
    p.click('.toast >> text=Look'); d.locator('text=Waiting for an answer').wait_for(); shot('waiting'); d.locator('text=Write again').click(); p.wait_for_selector('#compose'); check(p.input_value('#c-subject') == 'Re: Van on Sunday' and 'euan@example.net' in p.input_value('#c-to'), 'writing again is one tap')
    p.reload(); p.wait_for_selector('.row >> nth=6'); p.evaluate("Tidy.open({account: App.accounts()[0].id, folder: 'INBOX'}, 'Inbox', '', () => App.redraw())"); d.locator('.sender', has_text='isla@').get_by_role('button', name='See them').click(); check(until(lambda: 0 < rows.count() < 4 and rows.filter(has_text='Isla').count() == rows.count()), 'one sender\'s mail can be looked at')
    m = b.new_context(viewport={'width': 390, 'height': 844}, device_scale_factor=2, has_touch=True, color_scheme='dark').new_page(); m.on('pageerror', lambda e: errors.append('phone: ' + str(e))); m.goto(url); m.wait_for_selector('.row >> nth=4'); m.evaluate("Tidy.open({account: App.accounts()[0].id, folder: 'INBOX'}, 'Inbox', '', () => {})"); m.wait_for_selector('.sender'); shot('phone-senders', m); wide = "(() => { const d = document.querySelector('dialog'); return d.scrollWidth <= d.clientWidth && document.documentElement.scrollWidth <= 390; })()"; a = m.evaluate(wide); m.keyboard.press('Escape'); m.evaluate("Rules.edit(null, () => {}, { when: [{ k: 'from', v: 'x' }, { k: 'attached' }], go: 'move', to: 'A' })"); m.wait_for_timeout(300); shot('phone-rule', m); check(a and m.evaluate(wide), 'it all fits on a phone')
    check(not errors, 'no errors in the page' + ''.join('\n       ' + e for e in errors[:8])); b.close()
app.stdin.close(); app.wait(20); fake.kill()
print('All good.' if not check.bad else f'{check.bad} failed.'); sys.exit(check.bad > 0)
