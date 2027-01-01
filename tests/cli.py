"""Uses the terminal commands against the pretend provider: python3 tests/cli.py path/to/thistle-mail path/to/fakemail"""
import email, email.policy
import base64, json, os, subprocess, sys, tempfile, time
EXE, FAKE = (os.path.abspath(a) for a in sys.argv[1:3]); tmp = tempfile.mkdtemp(); env = {**os.environ, 'THISTLE_MAIL_FOLDER': os.path.join(tmp, 'mail')}
fake = subprocess.Popen([FAKE], stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True); P = json.loads(fake.stdout.readline())
def tell(l): fake.stdin.write(l + '\n'); fake.stdin.flush(); return json.loads(fake.stdout.readline())
bad = 0
def check(ok, what, more=''):
    global bad; bad += not ok; print(('ok   ' if ok else 'FAIL ') + what + ('' if ok else f'\n{more}'), flush=True)
def run(*a, inp='', want=0):
    r = subprocess.run([EXE, *a], input=inp.encode(), capture_output=True, env=env, cwd=tmp, timeout=90); o = r.stdout.decode(errors='replace'); e = r.stderr.decode(errors='replace')
    if (r.returncode != 0) != bool(want): check(False, ' '.join(a) + f' ended with {r.returncode}', o + e)
    return o.replace('\r\n', '\n') if not want else e
answers = f'me@example.com\nMaddie\n127.0.0.1:{P["imap"]}\n127.0.0.1:{P["smtp"]}\n\n%s\n'
check('no account' in run('list', want=1), 'says when there is no account'); check('refused' in run('add', inp=answers % 'wrong', want=1).lower(), 'a wrong password'); o = run('add', inp=answers % 'thistle'); check('is ready' in o, 'adding an account', o)
check('can send' in run('sending'), 'says who can send'); o = run('list'); L = o.splitlines(); check(len(L) == 12 and 'Photos from the loch' in L[0] and L[0].split()[1] == '*', 'the list', o); check('Привет' in o, 'names in older character sets', o); check(run('unread').strip() == '6', 'the unread count')
n = next(l.split()[0] for l in L if 'summer ticket' in l); o = run('read', n); check('Ride all summer' in o and 'Hello! Your ticket is ready.' in o and '<' not in o.split('\n\n', 1)[1] and 'color' not in o, 'HTML mail as text', o); check(run('unread').strip() == '5', 'reading marks it read')
n = next(l.split()[0] for l in L if 'Poster proof' in l); o = run('save', n); check(os.path.getsize(os.path.join(tmp, 'poster-v3.pdf')) == 42000, 'saving attachments', o); run('save', n); check(os.path.exists(os.path.join(tmp, 'poster-v3 (2).pdf')), 'without writing over anything')
open(os.path.join(tmp, 'dog.txt'), 'w').write('woof'); o = run('send', '-s', 'Grüße', '-a', 'dog.txt', 'Mum <mum@example.org>', inp='Hello\n.\nfrom a pipe\n'); s = tell('sent'); raw = base64.b64decode(s[0]['Raw']).decode(); check(o.strip() == 'Sent.' and s[0]['To'] == ['mum@example.org'] and 'dog.txt' in raw and 'from a pipe' in raw and email.message_from_string(raw, policy=email.policy.default)['subject'] == 'Grüße', 'sending from a pipe', raw); time.sleep(.5); check(len(tell('look Sent')) == 2, 'and filing it')
run('reply', '1', inp='Aye!\n'); raw = base64.b64decode(tell('sent')[1]['Raw']).decode(); check('Aye!' in raw and '> Love, Mum' in raw and 'In-Reply-To' in raw, 'replying', raw)
o = run('archive', '1'); check('Archive' in o and len(tell('look Archive')) == 1, 'archiving', o); run('list'); check('bin' in run('delete', '1') and len(tell('look Trash')) == 1, 'deleting'); check('Euan' in run('search', 'shortbread'), 'searching'); check('Euan' in run('search', 'from:euan', 'newer:3d') and 'Euan' not in run('search', '-from:euan', 'hogmanay at ours'), 'searching by who and when'); box = os.path.join(tmp, 'a.mbox'); open(box, 'w').write(run('export', 'sent')); check('From me@example.com' in open(box).read() and '3 added' in run('import', box, 'Föhr') and '0 added, 3 there' in run('import', box, 'Föhr'), 'a folder goes out and comes in', open(box).read()[:300] + run('import', box, 'Föhr')); check('Föhr' in run('folders'), 'folders'); check(json.loads(run('list', '--json'))[0]['uid'] > 0, 'JSON for other programs')
o = run('shell', inp='1\n\nl sent\nnonsense\nm mum@example.org\nFrom the prompt\nHi there\n.\nquit\n'); check(o.count('Subject:') == 2 and "isn't a command" in o and 'Sent.' in o and 'From the prompt' in base64.b64decode(tell('sent')[2]['Raw']).decode(), 'the prompt', o)
tell_new = fake.stdin.write('new \x1b]0;owned\x07\x1b[31mRed\n'); fake.stdin.flush(); o = run('list'); check('\x1b' not in o and '\x07' not in o and 'Red' in o, "mail can't control the terminal", repr(o))
app = subprocess.Popen([EXE, '--serve'], stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True, env=env); app.stdout.readline(); check('Maddie' in run('list', 'sent') or 'Hogmanay' in run('list', 'sent'), 'alongside the open app'); app.stdin.close(); app.wait(30); fake.kill(); print('All good.' if not bad else f'{bad} failed.'); sys.exit(bad > 0)
