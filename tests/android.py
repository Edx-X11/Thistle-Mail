"""Taps through the app on an emulator, with the pretend provider on this machine: python3 tests/android.py app.apk path/to/fakemail"""
import json, os, re, subprocess, sys, time
import xml.etree.ElementTree as ET
APK, FAKE = sys.argv[1:3]; os.makedirs('shots', exist_ok=True); ID = 'xyz.etworks.thistle.mail'; bad = 0
def adb(*a, **k): return subprocess.run(['adb', *a], capture_output=True, timeout=120, **k).stdout.decode(errors='replace')
def shot(n): open(f'shots/{n}.png', 'wb').write(subprocess.run(['adb', 'exec-out', 'screencap', '-p'], capture_output=True, timeout=60).stdout)
def check(ok, w):
    global bad; bad += not ok; print(('ok   ' if ok else 'FAIL ') + w, flush=True)
    if not ok: shot('fail-' + re.sub(r'\W+', '-', w)[:60])
def nodes():
    adb('shell', 'uiautomator', 'dump', '/sdcard/u.xml'); t = adb('exec-out', 'cat', '/sdcard/u.xml')
    try: return [n.attrib for n in ET.fromstring(t[t.index('<?xml'):]).iter('node')]
    except Exception: return []
words = lambda n: ' '.join(filter(None, (n.get('text'), n.get('content-desc'), n.get('hint'))))
def find(w, n=12, cls=''):
    for _ in range(n):
        all = nodes()
        for x in all:
            if re.search(w, words(x)) and cls in x['class']: return x
        if cls: # Android 14 doesn't say what a box is called, so take the one under its label
            side = lambda x: [int(v) for v in re.findall(r'\d+', x['bounds'])]; said = re.sub(r'(ing) (server|port)$', r'\1 mail', w)
            for l in all:
                if re.search(said, words(l)) and cls not in l['class']:
                    under = sorted((x for x in all if cls in x['class'] and side(x)[1] >= side(l)[1] and side(x)[3] > side(x)[1]), key=lambda x: (side(x)[1] // 20, side(x)[0])); n2 = w.endswith('port')
                    if len(under) > n2: return under[n2]
        time.sleep(1)
def tap(w, **k):
    x = find(w, **k)
    if not x: check(False, f'find {w}'); return
    a, b, c, d = map(int, re.findall(r'\d+', x['bounds'])); adb('shell', 'input', 'tap', str((a + c) // 2), str((b + d) // 2)); time.sleep(1.2)
def fill(w, t): # every box starts out empty. A slow phone can miss a tap, so look whether the words arrived
    has = lambda: sum(t in (n.get('text') or '') and 'EditText' in n['class'] for n in nodes()); was = has() # another box may hold the same words
    for _ in range(3):
        tap(w, cls='EditText'); time.sleep(.5); adb('shell', 'input', 'text', t); time.sleep(1.2)
        if has() > was or 'assword' in w: return
# A new emulator updates Google Play Services soon after it starts, and Android then closes every app that uses its fonts
pid, since, end = '', time.time(), time.time() + 420
while time.time() < end and time.time() - since < 100:
    now = adb('shell', 'pidof', 'com.google.android.gms.persistent').strip()
    if now != pid: pid, since = now, time.time()
    time.sleep(5)
fake = subprocess.Popen([FAKE], stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True); P = json.loads(fake.stdout.readline())
for p in P.values(): adb('reverse', f'tcp:{p}', f'tcp:{p}')
adb('install', '-r', APK); adb('shell', 'pm', 'grant', ID, 'android.permission.POST_NOTIFICATIONS'); [adb('shell', 'pm', 'disable-user', k) for k in ('com.google.android.inputmethod.latin', 'com.android.inputmethod.latin')]; adb('logcat', '-c'); adb('shell', 'am', 'start', '-n', ID + '/.MainActivity')
if len(sys.argv) > 3: check(find("web viewer is too old", 40) is not None, 'a phone with a very old web viewer is told what to do'); shot('old'); fake.kill(); sys.exit(bad > 0)
check(find('Welcome to Thistle Mail', 60) is not None, 'it starts')
if bad: open('shots/log.txt', 'w').write(adb('logcat', '-d')); print(adb('logcat', '-d', '-s', 'chromium', 'ThistleMail', 'GoLog', 'AndroidRuntime')[-3000:]); sys.exit(1); shot('welcome')
adb('logcat', '-b', 'events', '-c'); tap('^Add an account$'); shot('add'); tap('Your own server, or another'); fill('Your name', 'Maddie'); fill('^Email address', 'me@example.com'); fill('^Password', 'thistle'); shot('form')
for w, v in (('Incoming server', '127.0.0.1'), ('Incoming port', P['imap']), ('Outgoing server', '127.0.0.1'), ('Outgoing port', P['smtp'])):
    if not find(w, 2, 'EditText'): adb('shell', 'input', 'swipe', '500', '1500', '500', '900', '300'); time.sleep(1)
    fill(w, str(v))
shot('servers')
adb('shell', 'input', 'keyevent', '66') # Enter, from the last box
check(find('Photos from the loch', 40) is not None, 'mail arrives, over TLS'); shot('list')
tap('Photos from the loch'); check(find('Finally got them off the camera', 20) is not None, 'a message opens'); shot('read'); adb('shell', 'input', 'keyevent', '4'); time.sleep(1.5); check(find('Poster proof', 10) is not None, 'Back goes back to the list')
adb('shell', 'am', 'start', '-a', 'android.intent.action.SENDTO', '-d', 'mailto:euan@example.net?subject=Hello', '-n', ID + '/.MainActivity'); x = find('euan@example.net', 15); check(x is not None, 'an email link starts a message'); shot('write'); adb('shell', 'input', 'keyevent', '4'); time.sleep(1); adb('shell', 'input', 'keyevent', '4')
adb('shell', 'input', 'keyevent', '3'); time.sleep(4); fake.stdin.write('new While you were away\n'); fake.stdin.flush(); adb('shell', 'cmd', 'jobscheduler', 'run', '-f', ID, '1'); time.sleep(15); check('While you were away' in adb('shell', 'dumpsys', 'notification', '--noredact'), 'a notice about new mail in the background')
adb('shell', 'am', 'force-stop', ID); adb('shell', 'am', 'start', '-n', ID + '/.MainActivity'); check(find('While you were away', 40) is not None, 'and everything is there after a restart'); shot('again')
log = adb('logcat', '-d'); print(*[l[:260] for l in (log + adb('logcat', '-b', 'events', '-d')).splitlines() if bad and (re.search(r'web viewer stopped|wm_|am_crash|am_anr|am_wtf|input_focus|sysui_multi', l) or 'thistle' in l) and 'am_proc_died' not in l][:120], sep='\n'); crash = [l for l in log.splitlines() if ('AndroidRuntime' in l and 'Process: ' + ID in l) or ('chromium' in l and 'Uncaught' in l)]; check(not crash, 'no crashes ' + ' '.join(crash[:3])); open('shots/log.txt', 'w').write(log); fake.kill(); print('All good.' if not bad else f'{bad} failed.'); sys.exit(bad > 0)
