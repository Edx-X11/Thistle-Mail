"""An older app on a phone fetches the new one and Android puts it in: python3 tests/android_update.py OLD.apk FOLDER_WITH_NEW PORT VERSION"""
import os, re, subprocess, sys, time
import xml.etree.ElementTree as ET
OLD, THERE, PORT, WANT = sys.argv[1:5]; ID = 'xyz.etworks.thistle.mail'; os.makedirs('shots', exist_ok=True)
adb = lambda *a: subprocess.run(['adb', *a], capture_output=True, text=True).stdout
version = lambda: (re.search(r'versionName=(\S+)', adb('shell', 'dumpsys', 'package', ID)) or [0, ''])[1]
def tap(words, wait=60):
    end = time.time() + wait
    while time.time() < end:
        adb('shell', 'uiautomator', 'dump', '/sdcard/n.xml'); x = adb('shell', 'cat', '/sdcard/n.xml')
        try: l = [n for n in ET.fromstring(x[x.index('<?xml'):]).iter('node') if re.fullmatch(words, (n.get('text') or n.get('content-desc') or '').strip(), re.I)]
        except Exception: l = []
        if l: a, b, c, d = map(int, re.findall(r'\d+', l[-1].get('bounds'))); adb('shell', 'input', 'tap', str((a + c) // 2), str((b + d) // 2)); return True
        time.sleep(1)
    return False
def shot(n): open(f'shots/update-{n}.png', 'wb').write(subprocess.run(['adb', 'exec-out', 'screencap', '-p'], capture_output=True).stdout)
adb('uninstall', ID); print(adb('install', OLD).strip()); adb('reverse', f'tcp:{PORT}', f'tcp:{PORT}'); adb('shell', 'appops', 'set', ID, 'REQUEST_INSTALL_PACKAGES', 'allow'); adb('logcat', '-c'); was = version(); ok = was and was != WANT; print('starts from', was)
adb('shell', 'am', 'start', '-n', ID + '/.MainActivity')
ok = ok and tap('Install', 150); shot('asked'); print('ok   it fetched the new one and offers it' if ok else 'FAIL it never offered one')
if ok:
    time.sleep(3); shot('android')
    if version() != WANT: tap('Update|Install', 60)
    for _ in range(60):
        if version() == WANT: break
        time.sleep(1)
    ok = version() == WANT; print('ok   and Android put it in' if ok else f'FAIL still {version()}')
if ok:
    adb('shell', 'am', 'start', '-n', ID + '/.MainActivity'); ok = tap('Add an account', 90); shot('after'); print('ok   the new one opens' if ok else 'FAIL the new one does not open')
if not ok: shot('fail'); print(adb('logcat', '-d', '-s', 'ThistleMail', 'PackageInstaller', 'PackageInstallerSession', 'GoLog', 'AndroidRuntime')[-4000:])
sys.exit(not ok)
