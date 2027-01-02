"""Uses the real app in a real browser against the pretend provider: python3 tests/ui.py [folder for pictures]"""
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
    # nobody gets in without the key
    check(p.request.get(url.split('?')[0]).status == 403, 'the page is shut without its key')
    p.goto(url); p.wait_for_selector('.none h2'); check('?k=' not in p.url, 'the key leaves the address'); shot('welcome')
    check(p.request.post(url.split('?')[0] + 'api/start', headers={'Content-Type': 'application/json', 'Host': 'evil.example'}, data='{}').status == 403, 'another host name is turned away')

    # signing in on Google's page, as far as that goes without Google
    # a slip in the address, the steps, an everyday password that stays here, and one pasted with spaces that goes by itself
    p.click('text=Add an account >> nth=0'); d = p.locator('dialog'); d.locator('input[type=email]').fill('me@gmial.com'); d.get_by_role('button', name='Next').click(); d.get_by_role('button', name='me@gmail.com').click(); p.wait_for_selector('.steps'); check(d.locator('.steps li').count() == 3 and d.locator('.steps button').count() == 2 and d.get_by_label('Email address').input_value() == 'me@gmail.com', 'a slip in the address is noticed, and Gmail says what to do step by step')
    sent = []; p.route('**/api/add', lambda r: (sent.append(r.request.post_data_json['new']), r.fulfill(status=400, json={'error': 'sign-in refused'})))
    d.get_by_label('Your name').fill('Maddie'); d.get_by_label('App password').fill('hunter2'); d.locator('button.main').click(); check("doesn't look like an app password" in d.locator('.err').inner_text() and not sent, 'a usual password isn\'t sent by mistake')
    d.get_by_label('App password').fill(''); d.get_by_label('App password').evaluate("e => { e.value = 'abcd efgh ijkl mnop'; e.dispatchEvent(new ClipboardEvent('paste', { bubbles: true })); }"); check(until(lambda: len(sent) == 1) and sent[0]['pass'] == 'abcdefghijklmnop' and until(lambda: 'for this address' in d.locator('.err').inner_text()), 'a pasted one goes by itself, without its spaces'); shot('steps'); p.unroute('**/api/add'); p.keyboard.press('Escape'); until(lambda: p.locator('dialog').count() == 0)
    check(p.evaluate("App.providers.length") > 50, 'the providers are there')
    p.click('text=Add an account >> nth=0'); p.click('.kinds >> text=Gmail'); d = p.locator('dialog'); check(d.locator('input[type=password]').count() == 1, 'Gmail takes an app password'); d.get_by_label('Email address').fill('me@gmail.com'); d.locator('summary').click(); d.locator('text=Sign in with Google, with an ID').click(); p.wait_for_selector('dialog >> text=Google client ID'); until(lambda: p.locator('dialog').count() == 1)
    check(d.locator('input[type=password]').count() == 0 and d.get_by_label('Email address').input_value() == 'me@gmail.com', 'or Google\'s own page'); shot('google'); d.get_by_label('Google client ID').fill('test-id'); d.get_by_label('Client secret').fill('test-secret'); d.locator('button.main').click()
    to = p.locator("dialog a:has-text(\"Open Google's page\")").get_attribute('href'); ask = dict(urllib.parse.parse_qsl(to.split('?')[1])); check(to.startswith('https://accounts.google.com/') and ask['redirect_uri'] == url.split('?')[0] + 'signed-in' and ask['code_challenge_method'] == 'S256' and 'test-secret' not in to, 'Google is asked properly'); shot('google-wait')
    q = c.new_page(); q.goto(url.split('?')[0] + 'signed-in?code=evil&state=guess'); check("didn't work" in q.inner_text('body'), 'a made-up answer is turned away'); q.goto(ask['redirect_uri'] + '?error=access_denied&state=' + ask['state']); q.close()
    p.wait_for_selector('dialog .err:has-text("turned down")'); check(True, 'saying no there is understood here'); p.click('dialog >> text=Back'); p.locator('dialog').get_by_label('Close').first.click()

    # add an account
    p.click('text=Add an account >> nth=0'); p.fill('dialog input[type=search]', 'posteo'); check(p.locator('.kinds button').count() == 2, 'providers can be searched'); shot('add')
    p.click('.kinds >> text=another'); d = p.locator('dialog'); d.get_by_label('Your name').fill('Maddie'); d.get_by_label('Email address').fill('me@example.com'); d.locator('input[type=password]').fill('wrong')
    for k, v in (('Incoming', ports['imap']), ('Outgoing', ports['smtp'])): d.get_by_label(k + ' server').fill('127.0.0.1'); d.get_by_label(k + ' port').fill(str(v)); d.get_by_label(k + ' security').select_option('tls')
    d.locator('button.main').click(); p.wait_for_selector('dialog .err:has-text("refused")'); check(True, 'a wrong password is explained')
    d.locator('input[type=password]').fill('thistle'); d.locator('button.main').click(); p.wait_for_selector('.row >> nth=6'); check(True, 'the inbox fills')
    rows = p.locator('.row'); check('Photos from the loch' in rows.nth(0).inner_text(), 'newest first'); check(rows.filter(has_text='Hogmanay').count() == 1 and '2' in rows.filter(has_text='Hogmanay').locator('small').inner_text(), 'replies are grouped')
    check('Привет' in rows.filter(has_text='Grüße aus Dresden').inner_text(), 'rarer character sets in names')
    check('ticket is ready' in rows.filter(has_text='summer ticket').inner_text(), 'previews of HTML mail')

    # reading, and mail that means harm
    rows.filter(has_text='Please confirm').click(); f = p.frame_locator('.paper iframe'); f.locator('text=Dear customer').wait_for(); p.wait_for_timeout(400)
    check(p.evaluate('window.hacked') is None and p.title() != 'hacked', 'nothing in a message runs')
    check(f.locator('script,form,input,svg,iframe,[onerror],[onload],a[href^="javascript"]').count() == 0, 'and none of it is left')
    n = p.locator('.note').all_inner_texts(); check(any("couldn't confirm" in x for x in n) and any('really goes to evil.example' in x for x in n) and any('different address' in x for x in n), 'three warnings on a fake bank'); shot('warning')
    rows.filter(has_text='summer ticket').click(); f.locator('text=Ride all summer').wait_for(); p.wait_for_timeout(500)
    check(not [u for u in asked if re.match(r'https?://[^/]*(subway|track|evil)', u)], 'opening mail asks the web for nothing' + str([u for u in asked if 'example' in u][:3])); check('1 hidden tracker removed' in p.locator('.note').last.inner_text(), 'trackers are taken out')
    check(f.locator('a').first.get_attribute('href') == 'https://subway.example/t?id=7', 'tracking codes come off links'); shot('newsletter')
    p.click('text=Show pictures'); p.wait_for_timeout(500); check([u for u in asked if 'subway.example/map.png' in u] and not [u for u in asked if 'track.example' in u], 'pictures load when asked, trackers never')
    rows.filter(has_text='Grüße aus Dresden').click(); p.wait_for_selector('.body .text:has-text("Привет")'); check(True, 'rarer character sets in text')
    rows.filter(has_text='Poster proof').click(); f.locator('img').wait_for(); check(f.locator('img').evaluate('i => i.src.startsWith("data:image/png")'), 'pictures inside the message show')
    with p.expect_download() as dl: p.click('.files a')
    check(dl.value.suggested_filename == 'poster-v3.pdf' and os.path.getsize(dl.value.path()) == 42000, 'attachments download whole'); shot('reading')
    rows.filter(has_text='Come and test').click(); p.wait_for_selector('text=Open the room'); shot('invite')
    p.wait_for_timeout(1200); rows.filter(has_text='Hogmanay').click(); p.wait_for_selector('.mail >> nth=2'); check(until(lambda: p.locator('.mail').count() == 3 and p.locator('.body .q').count() == 1 and 'Count me in' in p.inner_text('#read')), 'a conversation in one place, your own replies too')

    # attachments of other kinds
    rows.filter(has_text='Fwd: Your room').click(); p.wait_for_selector('.files .pic img'); check(until(lambda: p.locator('.files .pic img').evaluate('i => i.naturalWidth') > 0), 'pictures have a preview'); shot('attached'); p.click('.files .pic'); p.wait_for_selector('dialog >> text=view.png'); p.keyboard.press('Escape')
    p.click('.files >> text=Your room.eml'); d = p.locator('dialog'); d.locator('text=Glen Hotel').wait_for(); check(p.frame_locator('dialog iframe').locator('text=two nights').count() == 1 and p.evaluate('window.hacked') is None and until(lambda: d.locator('.pic img').evaluate('i => i.naturalWidth') > 0), 'a message inside a message opens, with its own files'); shot('within'); p.keyboard.press('Escape'); until(lambda: p.locator('dialog').count() == 0)
    rows.filter(has_text='Secret plans').click(); p.wait_for_selector('.note:has-text("OpenPGP")'); check(True, "mail it can't open says so")

    # reply, with the forgotten attachment script on
    p.click('#places >> text=Scripts'); p.click('.item:has-text("Forgot the file") >> text=Add'); p.locator('.acts input[type=checkbox]').check(); p.click('#page button:text-is("Save")'); p.wait_for_selector('.toast:has-text("running")'); shot('script')
    p.click('#page button:text-is("Back")'); p.click('.item:has-text("Newsletters") >> text=Add'); p.locator('.acts input[type=checkbox]').check(); p.click('#page button:text-is("Save")'); p.wait_for_timeout(300)
    p.click('#page button:text-is("Back")'); p.click('.item:has-text("Quick replies") >> text=Add'); p.locator('.acts input[type=checkbox]').check(); p.click('#page button:text-is("Save")'); p.wait_for_timeout(300); p.click('#page button:text-is("Back")'); p.wait_for_selector('h2:has-text("Ready-made")'); shot('scripts')
    p.click('#boxes button >> nth=0'); rows.filter(has_text='Photos').click(); p.wait_for_selector('.body .text'); p.keyboard.press('r'); p.wait_for_timeout(800); print(p.locator('.toast').all_inner_texts(), errors, p.evaluate('App.current()?.subject + App.view + document.activeElement.outerHTML.slice(0,90)')) if not p.locator('#compose').count() else 0; p.wait_for_selector('#compose', timeout=3000)
    check(p.input_value('#c-to').startswith('Mum <mum@example.org>') and p.input_value('#c-subject') == 'Re: Photos from the loch' and 'Love, Mum' in p.inner_text('#editor blockquote'), 'a reply is filled in')
    p.locator('#editor').press_sequentially('Lovely! See the attached one.'); shot('compose'); p.click('#send'); p.wait_for_selector('dialog:has-text("Send it anyway?")'); check(True, 'an RBIScript check stops a forgotten file'); shot('forgot')
    p.click('dialog >> text=Send anyway'); p.wait_for_selector('.toast:has-text("Sending")'); p.click('.toast >> text=Undo'); p.wait_for_selector('#compose'); check('attached one' in p.inner_text('#editor') and not tell('sent', True), 'undo brings it back unsent')
    with p.expect_file_chooser() as fc: p.click('#compose button:text-is("Attach")')
    fc.value.set_files({'name': 'dog.txt', 'mimeType': 'text/plain', 'buffer': b'woof'}); p.wait_for_selector('#compose .files .f'); p.click('#send'); p.wait_for_selector('.toast:has-text("Sent:")', timeout=20000)
    out = tell('sent', True); raw = base64.b64decode(out[0]['Raw']).decode(); check(len(out) == 1 and out[0]['To'] == ['mum@example.org'] and 'In-Reply-To: <12@demo>' in raw and 'dog.txt' in raw and '> Love, Mum' in raw, 'it goes once, with its file and thread')

    # sealed
    p.keyboard.press('c'); p.wait_for_selector('#compose'); p.fill('#c-to', 'me@example.com'); p.fill('#c-subject', 'Secret'); p.locator('#editor').press_sequentially('The key is under the gnome'); p.click('#compose footer >> text=More'); p.click('text=Seal with a password'); p.fill('#sealpw', 'correct horse battery'); p.click('text=Seal it'); p.click('#send'); p.wait_for_selector('.toast:has-text("Sent: Secret")', timeout=20000)
    raw = base64.b64decode(tell('sent', True)[1]['Raw']); check(b'gnome' not in raw and b'message.thistle' in raw, 'a sealed message gives nothing away')
    box = json.loads(base64.b64decode(re.search(rb'base64\r?\n\r?\n([A-Za-z0-9+/=\r\n]+)', raw)[1])); p.evaluate("async ([f]) => { window.o = await Seal.open('correct horse battery', f); try { await Seal.open('wrong', f) } catch (e) { window.w = e.message } }", [json.dumps(box)]); check(p.evaluate('o.text') == 'The key is under the gnome' and 'wrong' in p.evaluate('w'), 'and opens with the right password only')

    # new mail, and the newsletter script filing it
    p.click('#boxes button >> nth=0'); tell('new Weekly digest'); 
    for _ in range(40):
        p.wait_for_timeout(200)
        if tell('look Newsletters', True): break
    check(len(tell('look Newsletters', True) or []) == 1, 'an RBIScript rule files a newsletter by itself'); check(len(tell('look INBOX', True)) == 12, 'and leaves older mail alone')

    # archive, undo, delete, star, search
    row = rows.filter(has_text='Long time no see'); row.click(); p.wait_for_selector('.body .text'); p.click('#again'); p.wait_for_timeout(500); p.keyboard.press('e'); p.click('.toast:has-text("Archived") >> text=Undo'); p.wait_for_timeout(300); check(row.count() == 1 and len(tell('look Archive', True) or []) == 0, 'undoing an archive')
    row.click(); p.wait_for_selector('.body .text'); p.keyboard.press('e'); p.wait_for_timeout(5500); check(len(tell('look Archive', True)) == 1 and row.count() == 0, 'archiving'); 
    p.fill('#q', 'shortbread'); p.press('#q', 'Enter'); until(lambda: rows.count() == 1); check('Euan' in rows.inner_text(), 'searching on the server'); p.fill('#q', '"count me in"'); p.press('#q', 'Enter'); p.wait_for_selector('h2:has-text("Nothing found")'); p.click('text=Look in every folder'); check(until(lambda: rows.count() == 1) and 'Sent' in rows.inner_text(), 'and in every folder'); p.fill('#q', 'has:file from:studio'); p.press('#q', 'Enter'); check(until(lambda: rows.count() == 1 and 'Poster' in rows.inner_text()), 'by what a message has'); p.click('#tips'); shot('tips'); p.click('dialog >> text=is:unread >> nth=0'); check(p.input_value('#q') == 'has:file from:studio is:unread', 'the tips fill it in'); p.fill('#q', ''); p.press('#q', 'Enter'); p.wait_for_selector('.row >> nth=4')
    p.keyboard.press('Escape'); p.click('#boxes >> text=Sent'); p.wait_for_selector('.row:has-text("To mum")'); check(rows.count() == 3, 'sent mail is filed')

    # drafts
    p.keyboard.press('c'); p.wait_for_selector('#compose'); p.fill('#c-to', 'euan@example.net'); p.fill('#c-subject', 'Half an idea'); p.keyboard.press('Escape'); p.click('text=Keep draft'); p.wait_for_selector('.toast:has-text("Drafts")'); p.click('#boxes >> text=Drafts'); p.click('.row:has-text("Half an idea")'); p.wait_for_selector('#compose'); check('euan@example.net' in p.input_value('#c-to'), 'drafts come back'); p.click('#compose >> [aria-label=Close]')

    # calendar invitations
    p.click('#boxes button >> nth=0'); p.wait_for_selector('.row:has-text("Band practice")'); rows.filter(has_text='Band practice').click(); p.wait_for_selector('.invite'); t = p.inner_text('.invite'); check('false' not in t and 'The Old Fruitmarket, Glasgow' in t and 'Every week, 6 times' in t and '3 people, 2 coming' in t and 'Are you free' in p.inner_text('.body'), 'an invitation shows what, when and where'); shot('invitation')
    p.click('.invite summary'); p.fill('.invite details input', 'Might be late'); p.click('.invite button:text-is("Yes")'); p.wait_for_selector('.invite >> text=You said yes'); until(lambda: any('Accepted' in base64.b64decode(x['Raw']).decode() for x in tell('sent', True))); raw = [r for r in (base64.b64decode(x['Raw']).decode() for x in tell('sent', True)) if 'Accepted' in r][-1]
    check('text/calendar; method=REPLY' in raw and 'PARTSTAT=3DACCEPTED' in raw and 'mailto:me@example.com' in raw.replace('=\r\n', '') and 'practice@example.com' in raw, 'and the answer is one other programs understand')
    with p.expect_download() as dl: p.click('.invite >> text=Save for your calendar')
    check(dl.value.suggested_filename .endswith('.ics'), 'it saves for a calendar')
    p.click('#write'); p.fill('#c-to', 'euan@example.net'); p.fill('#c-subject', 'Tea'); p.click('#compose >> text=More'); p.click('text=Ask people to something'); d = p.locator('dialog').last; d.get_by_label('Where').fill('Kelvingrove'); shot('ask'); d.locator('text=Add it').click(); p.wait_for_selector('#compose .note:has-text("Kelvingrove")'); p.click('#send'); p.wait_for_selector('.toast:has-text("Sent: Tea")', timeout=20000)
    raw = base64.b64decode(tell('sent', True)[-1]['Raw']); got = {x.get_content_type(): x.get_content() for x in email.message_from_bytes(raw, policy=email.policy.default).walk() if x.get_content_maintype() == 'text'}; check(b'method=REQUEST' in raw and 'LOCATION:Kelvingrove' in got['text/calendar'] and 'Kelvingrove' in got['text/plain'], 'and you can ask people to something')

    # whole folders
    p.click('#boxes button:has-text("Sent")'); p.wait_for_selector('.row'); p.click('#boxmenu'); shot('folder'); check(p.locator('dialog >> text=Rename').count() == 0, "the provider's own folders keep their names")
    with p.expect_download() as dl: p.click('text=Save all of it as a file')
    dl.value.save_as(tmp + '/sent.mbox'); n = open(tmp + '/sent.mbox').read().count('\nMessage-ID:'); check(dl.value.suggested_filename == 'me@example.com Sent.mbox' and n >= 3, 'a folder saves as one file')
    p.click('text=New folder'); p.fill('dialog input', 'Old'); p.click('text=Make folder'); p.click('#boxes button:has-text("Old")'); p.click('#boxmenu')
    with p.expect_file_chooser() as fc: p.click('text=Bring in mail from a file')
    fc.value.set_files(tmp + '/sent.mbox'); p.wait_for_selector(f'.toast:has-text("{n} messages added")'); check(until(lambda: rows.count() == n), 'and comes back in'); p.click('#boxmenu'); p.click('dialog >> text=Rename'); p.fill('dialog input', 'Älter'); p.click('dialog button.main'); check(until(lambda: 'Älter' in p.inner_text('#boxes') and rows.count() == n), 'a folder can be renamed')
    rows.nth(0).hover(); rows.nth(0).locator('input').click(); rows.nth(n - 1).click(modifiers=['Shift']); check(until(lambda: f'{n} picked' in p.inner_text('#bulk')), 'Shift picks everything between'); p.click('#bulk >> text=Cancel')
    p.click('#boxmenu'); p.click('text=Remove this folder'); p.click('dialog button:text-is("Remove")'); check(until(lambda: 'Älter' not in p.inner_text('#boxes')), 'and removed')

    # links and saved texts
    p.click('#write'); p.fill('#c-to', 'euan@example.net'); p.fill('#c-subject', 'Linked'); p.click('#editor'); p.keyboard.type('See '); p.click('#compose [aria-label=Link]'); p.locator('dialog').last.get_by_label('Address').fill('javascript:alert(1)'); p.click('dialog >> text=Put it in'); p.wait_for_selector('.err:has-text("web address")'); p.locator('dialog').last.get_by_label('Address').fill('example.org/a?b=1&c=2'); p.locator('dialog').last.get_by_label('Words to show').fill('this page'); p.click('dialog >> text=Put it in'); p.wait_for_timeout(100); p.keyboard.type(' now.')
    p.click('#compose >> text=More'); p.click('text=Saved texts'); p.click("text=Save what I've written"); p.click('dialog >> text=Save >> nth=-1'); p.wait_for_selector('.toast:has-text("Saved.")'); p.click('#send'); p.wait_for_selector('.toast:has-text("Sent: Linked")', timeout=20000); raw = base64.b64decode(tell('sent', True)[-1]['Raw']).decode().replace('=\r\n', '').replace('=\n', '').replace('=3D', '=').replace('=C2=A0', ' '); check('See this page (https://example.org/a?b=1&c=2) now.' in raw and '<a href="https://example.org/a?b=1&amp;c=2">this page</a> now.' in raw, 'a link goes out, in words and in HTML')
    p.click('#write'); p.click('#editor'); p.click('#compose >> text=More'); p.click('text=Saved texts'); shot('texts'); p.click('dialog .list button >> nth=0'); check(until(lambda: 'See this page (https://example.org' in p.inner_text('#editor')), 'saved texts go back in'); p.click('#compose >> [aria-label=Close]'); p.click('text=Throw away')

    # another address of the same account
    p.click('#places >> text=Settings'); p.click('.item:has-text("me@example.com") >> text=Change'); p.locator('dialog').get_by_label('Other addresses').fill('nonsense'); p.click('dialog >> text=Save'); p.wait_for_selector('.toast:has-text("nonsense")'); p.locator('dialog').get_by_label('Other addresses').fill('The Shop <shop@example.com>'); p.click('dialog >> text=Save'); until(lambda: p.locator('dialog').count() == 0)
    p.click('#write'); p.select_option('#c-from', label='The Shop <shop@example.com>'); p.fill('#c-to', 'euan@example.net'); p.fill('#c-subject', 'From the shop'); p.click('#send'); p.wait_for_selector('.toast:has-text("Sent: From the shop")', timeout=20000); x = tell('sent', True)[-1]; check(x['From'] == 'shop@example.com' and 'The Shop <shop@example.com>' in base64.b64decode(x['Raw']).decode().replace('"', ''), 'sending from another address of the account')

    # later
    p.click('#boxes button >> nth=0'); rows.filter(has_text='Come and test').click(); p.wait_for_selector('text=Open the room'); p.keyboard.press('l'); p.wait_for_selector('dialog >> text=Tomorrow morning'); shot('later'); p.click('dialog >> text=Tomorrow morning'); check(until(lambda: rows.filter(has_text='Come and test').count() == 0) and 'Later' in p.inner_text('#boxes'), 'a message can wait until later')
    p.click('.toast >> text=Undo'); check(until(lambda: rows.filter(has_text='Come and test').count() == 1), 'or not after all'); p.evaluate("Later.add([App.shown().find(m => m.subject.includes('Come and test'))], new Date(Date.now() + 1500))"); until(lambda: rows.filter(has_text='Come and test').count() == 0)
    check(until(lambda: 'Come and test' in rows.nth(0).inner_text() and 'Back' in rows.nth(0).inner_text()), 'and it comes back at the top')

    # contacts
    p.click('#places >> text=Contacts'); p.wait_for_selector('h1:has-text("Contacts")'); check(p.locator('.item').count() >= 1, 'people you wrote to are in Contacts')
    open(tmp + '/a.vcf', 'wb').write('BEGIN:VCARD\r\nVERSION:3.0\r\nFN:Isla Åström\\, Dr\r\nEMAIL;TYPE=HOME:Isla@Example.com\r\nitem1.EMAIL:isla@work.example\r\nTEL;TYPE=CELL:+44 20 7946 0000\r\nCATEGORIES:Band,myContacts\r\nNOTE:Plays the fid\r\n dle\\nand sings\r\nEND:VCARD\r\nBEGIN:VCARD\r\nVERSION:2.1\r\nN;CHARSET=UTF-8;ENCODING=QUOTED-PRINTABLE:M=C3=BCller;J=C3=BC=\r\nrgen\r\nEMAIL;INTERNET:jm@example.de\r\nEND:VCARD\r\nBEGIN:VCARD\r\nFN:<img src=x onerror=hacked=1>\r\nEMAIL:x@example.com\r\nEND:VCARD\r\n'.encode())
    with p.expect_file_chooser() as fc: p.click('text=Bring in a vCard file')
    fc.value.set_files(tmp + '/a.vcf'); p.wait_for_selector('.toast:has-text("Added 3 people")'); t = p.inner_text('#page'); check('Isla Åström, Dr' in t and 'isla@example.com' in t and 'Plays the fiddle' in t and 'Jürgen Müller' in t and p.evaluate('window.hacked') is None, 'a vCard file comes in')
    with p.expect_download() as dl: p.click('text=Save as vCard')
    v = open(dl.value.path(), encoding='utf-8', newline='').read(); check('FN:Isla Åström\\, Dr' in v and 'CATEGORIES:Band' in v and all(len(l.encode()) <= 75 for l in v.split('\r\n')) and p.evaluate('t => Contacts.read(t).length', v) >= 5, 'and goes out again')
    p.click('text=New group'); d = p.locator('dialog'); d.get_by_label('Name').fill('Family'); d.get_by_label('Addresses').fill('Mum <mum@example.org>\nIsla <isla@example.com>'); d.locator('text=Save').click(); p.wait_for_selector('.item:has-text("Family")')
    p.click('.item:has-text("onerror") >> text=Edit'); p.click('dialog >> text=Remove'); until(lambda: p.locator('dialog').count() == 0); shot('contacts')
    p.click('#write'); p.fill('#c-to', ''); p.locator('#c-to').press_sequentially('fam'); p.wait_for_selector('#l-to li'); p.press('#c-to', 'Enter'); check('mum@example.org' in p.input_value('#c-to') and 'isla@example.com' in p.input_value('#c-to'), 'a group fills in everyone'); p.click('#compose >> [aria-label=Close]'); p.click('text=Throw away')
    p.click('.item:has-text("Jürgen") >> text=Edit'); d = p.locator('dialog'); d.get_by_label('Email address').fill('juergen@example.de'); d.locator('text=Save').click(); check(until(lambda: 'juergen@example.de' in p.inner_text('#page') and 'jm@example.de' not in p.inner_text('#page')), 'an address can change'); p.click('.item:has-text("Jürgen") >> text=Edit'); p.click('dialog >> text=Remove'); check(until(lambda: 'Jürgen' not in p.inner_text('#page')), 'and people can be taken out'); p.click('#boxes button >> nth=0')

    # the other places
    p.click('#places >> text=Patch chat'); ch = p.frame_locator('#chatpage iframe'); ch.locator('#nick').fill('maddie'); ch.locator('#room').fill('#test-mail'); shot('chat-join'); ch.locator('button:has-text("Join room")').click(); ch.locator('#log >> text=You\'re in #test-mail').wait_for(); ch.locator('#code').click(); ch.locator('#source').fill('print("hi from mail")'); ch.locator('#lang').select_option('RBIScript'); ch.locator('#codebox button:has-text("Share")').click(); ch.locator('button:has-text("Run")').click(); ch.locator('.ran:has-text("hi from mail")').wait_for(); check(True, "Thistle's chat works here, and runs RBIScript"); shot('chat')
    # Thistle's own Moods page and engine
    p.click('#places >> text=Moods'); mo = p.frame_locator('#moodpage iframe'); mo.locator('#list >> text=Rainy Tower').click(); mo.locator('#use').click(); mo.locator('#msg:has-text("On in")').wait_for(); check('me@example.com' in mo.locator('#msg').inner_text(), "a Thistle mood, for this account"); p.wait_for_timeout(500); shot('moods')
    fill = "getComputedStyle(document.documentElement).getPropertyValue('--fill').trim()"; check(p.evaluate(fill) == '#ff7ac0', 'the app wears its colours'); p.click('#boxes button >> nth=0'); p.wait_for_selector('.row'); p.keyboard.press('Escape'); p.wait_for_timeout(700); shot('rainy-tower'); check(p.evaluate("MoodSound.playing()") == 'rain', 'and its sound'); rows.nth(1).click(); p.wait_for_timeout(500); shot('rainy-read')
    for name in ('The Study', 'Glen'): p.evaluate("n => Moods.use(n)", name); p.wait_for_timeout(900); shot('mood-' + name.split()[-1].lower())
    p.evaluate("Moods.use('Rainy Tower')"); p.wait_for_timeout(500)
    p.click('#places >> text=Scripts'); p.wait_for_selector('h1:has-text("Scripts")')
    p.click('#places >> text=Feeds'); p.wait_for_selector('h1:has-text("Feeds")'); shot('feeds'); p.click('#places >> text=Settings'); p.wait_for_selector('h1:has-text("Settings")'); shot('settings')

    # it stops while you're writing
    p.click('#boxes button >> nth=0'); p.click('#write'); p.fill('#c-to', 'mum@example.org'); p.fill('#c-subject', 'Half done'); p.click('#editor'); p.keyboard.type('Dear Mum, I was just'); p.wait_for_timeout(3600); app.kill(); app.wait(20); p.on('dialog', lambda d: d.accept()); app, url = serve(); p.goto(url); p.wait_for_selector('.toast:has-text("Half done")'); p.click('text=Go on with it'); p.wait_for_selector('#compose'); check('I was just' in p.inner_text('#editor') and 'mum@' in p.input_value('#c-to'), "what you were writing survives a crash"); p.click('#compose >> [aria-label=Close]'); p.click('text=Throw away'); p.wait_for_timeout(300); check(p.evaluate("load('unsent')") is None, 'and is forgotten once you throw it away')

    # close it, open it again: everything is still there
    app.stdin.close(); app.wait(20); app, url = serve(); p.goto(url); p.wait_for_selector('.row >> nth=4'); check(until(lambda: p.evaluate(fill) == '#ff7ac0') and p.evaluate('Scripts.all.length') == 3, 'accounts, scripts and moods survive a restart'); p.click('#places >> text=Patch chat'); ch.locator('#nick').wait_for(); p.wait_for_timeout(300); check(ch.locator('#nick').input_value() == 'maddie', 'so does your chat name')
    p.evaluate("(async () => { for (const s of Scripts.all) { s.on = false; await Scripts.restart(s) } await Scripts.keep(); await Mood.ops['mood-use']({ id: '' }) })()"); p.wait_for_timeout(300)

    # Proton, which only works through its own program on the computer
    q = c.new_page(); q.on('pageerror', lambda e: errors.append('proton: ' + str(e))); how = {'b': {'running': False, 'installed': False, 'imap': 0, 'smtp': 0}}
    q.route('**/api/bridge', lambda r: r.fulfill(json=how['b'])); q.route('**/api/bridge-open', lambda r: (how.update(b={'running': True, 'installed': True, 'imap': 1144, 'smtp': 1026}), r.fulfill(json={'ok': True})))
    q.goto(url); q.wait_for_selector('.row'); q.click('text=Add an account >> nth=0'); q.click('.kinds >> text=Proton'); q.wait_for_selector('.bridge[data-now=none] >> text=Get Bridge')
    if len(sys.argv) > 1: q.screenshot(path=sys.argv[1] + '/proton.png')
    how['b']['installed'] = True; q.click('.bridge >> text=Start Bridge'); q.wait_for_selector('.bridge[data-now=on]'); q.click('dialog summary')
    check(q.get_by_label('Incoming port').input_value() == '1144' and q.get_by_label('Outgoing port').input_value() == '1026', 'Proton Mail Bridge is found, started and filled in')
    if len(sys.argv) > 1: q.screenshot(path=sys.argv[1] + '/proton-on.png')
    q.click("text=I'm on the free plan"); q.wait_for_selector('dialog >> text=Add a shortcut'); check(until(lambda: q.locator('dialog').count() == 1), 'and a free plan gets a shortcut'); q.close()

    # an Outlook mailbox that Microsoft lets apps read but not send from. Only its answers are made up here
    q = c.new_page(); q.on('pageerror', lambda e: errors.append('sending: ' + str(e))); how = {'send': 'off', 'asked': 0}
    def start(r):
        a = r.fetch(); j = a.json(); j['accounts'][0]['send'] = how['send']; r.fulfill(response=a, json=j)
    def finish(r):
        how['asked'] += 1; how['send'] = 'graph' if how['asked'] > 1 else 'off'; r.fulfill(json={'done': how['asked'] > 1})
    q.route('**/api/start', start); q.route('**/api/sending', lambda r: r.fulfill(json={'id': 'x', 'code': 'KELP-42', 'page': 'https://example.com/', 'every': .2})); q.route('**/api/sending-finish', finish)
    q.goto(url); q.wait_for_selector("text=This account can't send yet"); q.click('text=Turn on sending'); q.wait_for_selector('dialog h2:has-text("One more step to send")')
    if len(sys.argv) > 1: q.screenshot(path=sys.argv[1] + '/sending.png')
    q.click('dialog >> text=Turn on sending'); q.wait_for_selector('.bigcode:has-text("KELP-42")'); q.wait_for_selector('text=can send now'); check(until(lambda: q.locator("text=This account can't send yet").count() == 0 and q.locator('dialog').count() == 0), 'a mailbox that can only be read gets its own way to send'); q.close()

    # the setup, taken to another device
    p.click('#places >> text=Settings'); p.click('text=Take it with you'); p.fill('dialog input', 'three random words')
    with p.expect_download() as dl: p.click('text=Save the file')
    dl.value.save_as(tmp + '/setup.thistle'); check('example.com' not in open(tmp + '/setup.thistle').read(), 'the setup file gives nothing away'); shot('settings')
    two = subprocess.Popen([tmp + '/thistle-mail', '--serve', '--folder', tmp + '/other'], **P); q = c.new_page(); q.goto(json.loads(two.stdout.readline())['url']); q.wait_for_selector('.none h2'); q.click('#places >> text=Settings')
    with q.expect_file_chooser() as fc: q.click('text=Bring it in')
    fc.value.set_files(tmp + '/setup.thistle'); q.fill('dialog input', 'wrong password'); q.click('dialog button.main'); q.wait_for_selector('dialog .err:has-text("wrong")'); q.fill('dialog input', 'three random words'); q.click('dialog button.main'); q.click('dialog >> text=me@example.com'); d = q.locator('dialog').last; check(d.get_by_label('Incoming port').input_value() == str(ports['imap']) and d.get_by_label('Your name').input_value() == 'Maddie', 'accounts come along, but not their passwords')
    d.locator('input[type=password]').fill('thistle'); d.locator('button.main').click(); q.wait_for_selector('.row >> nth=4'); check(q.evaluate('Scripts.all.length') == 3 and q.evaluate("Contacts.suggest('fam').length") == 1, 'and so do scripts and contacts'); check(q.evaluate("[Carry.newer('v0.2.0','0.1.9'), Carry.newer('0.1.0','0.1.0'), Carry.newer('0.1.10','0.1.9-legacy'), Carry.newer('0.1.0','0.2.0')].join()") == 'true,false,true,false', 'which version is newer'); q.close(); two.stdin.close(); two.wait(20)

    # light, and on a phone
    p.emulate_media(color_scheme='light'); p.click('#boxes button >> nth=0'); rows.filter(has_text='Poster proof').click(); f.locator('img').wait_for(); p.wait_for_timeout(300); check(p.evaluate('document.documentElement.dataset.theme') == 'dawn', 'Rose Dawn by day'); shot('dawn'); p.emulate_media(color_scheme='dark')
    m = b.new_context(viewport={'width': 390, 'height': 844}, device_scale_factor=2, has_touch=True, color_scheme='dark', **({} if ENGINE == 'firefox' else {'is_mobile': True})).new_page(); m.on('pageerror', lambda e: errors.append('phone: ' + str(e))); m.goto(url); m.wait_for_selector('.row >> nth=4'); m.wait_for_timeout(400); shot('phone-list', m)
    m.tap('.row:has-text("Poster proof")'); m.frame_locator('.paper iframe').locator('img').wait_for(); m.wait_for_timeout(400); shot('phone-read', m); check(m.evaluate('document.documentElement.scrollWidth') <= 390, 'nothing sticks out on a phone'); check(m.evaluate('goBack()') and m.locator('.row').first.is_visible(), "the phone's Back button")
    drag = '''async ([t, dx, stop]) => { const e = [...document.querySelectorAll('.row')].find(r => r.textContent.includes(t)), b = e.getBoundingClientRect(), y = b.top + 30, x = 200, P = (k, i) => e.dispatchEvent(new PointerEvent(k, { bubbles: true, cancelable: true, pointerType: 'touch', isPrimary: true, pointerId: 5, clientX: x + dx * i, clientY: y })); P('pointerdown', 0); for (let i = 1; i <= 10; i++) { P('pointermove', i / 10); await new Promise(r => setTimeout(r, 10)); } if (stop) return; P('pointerup', 1); await new Promise(r => setTimeout(r, 300)); }'''
    n = m.locator('.row').count(); m.evaluate(drag, ['Kirsty', 40, 0]); check(m.locator('.row').count() == n and m.locator('.under').count() == 0 and m.evaluate("App.current() === null"), 'a small swipe springs back'); m.evaluate(drag, ['Kirsty', -170, 1]); m.wait_for_timeout(200); shot('phone-swipe', m); m.evaluate("document.querySelector('.held').dispatchEvent(new PointerEvent('pointercancel', { bubbles: true, pointerType: 'touch', isPrimary: true, pointerId: 5 }))"); m.wait_for_timeout(300)
    m.evaluate(drag, ['Kirsty', 170, 0]); check(m.locator('.row:has-text("Kirsty")').count() == 0 and 'Archived' in m.inner_text('#toasts'), 'a swipe to the right archives'); m.click('.toast >> text=Undo'); m.wait_for_selector('.row:has-text("Kirsty")'); check(True, 'and it can be undone')
    m.tap('#menu'); m.wait_for_timeout(400); shot('phone-menu', m); m.evaluate('goBack()'); m.wait_for_timeout(300); m.tap('#fab'); m.wait_for_selector('#compose'); shot('phone-write', m)
    check(not errors, 'no errors in the page' + ''.join('\n       ' + e for e in errors[:8])); b.close()
app.stdin.close(); app.wait(20); fake.kill()
print('All good.' if not check.bad else f'{check.bad} failed.'); sys.exit(check.bad > 0)
