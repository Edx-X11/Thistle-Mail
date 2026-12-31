"""Opens the real app and waits for its page to come up in its own window: python3 tests/window.py picture.png program [arguments]"""
import json, os, subprocess, sys, tempfile, time, urllib.request
shot, cmd = sys.argv[1], sys.argv[2:]; d = tempfile.mkdtemp(); env = {**os.environ, 'THISTLE_MAIL_FOLDER': d}; last = None; own = {} if sys.platform == 'win32' else {'start_new_session': True}; app = subprocess.Popen(cmd, env=env, **own); ok = False
def pages():
    r = json.load(open(os.path.join(d, 'running.json'))); q = urllib.request.Request(f"http://{r['address']}/api/pages", b'{}', {'Content-Type': 'application/json', 'Authorization': 'Bearer ' + r['token']}); return json.load(urllib.request.urlopen(q, timeout=5))['open']
for _ in range(60):
    time.sleep(1)
    try:
        if pages(): ok = True; break
    except Exception as e: last = e
time.sleep(4)
if sys.platform == 'darwin': subprocess.run(['screencapture', '-x', shot])
elif sys.platform == 'win32': subprocess.run(['powershell', '-c', f"Add-Type -A System.Windows.Forms,System.Drawing; $b=[Windows.Forms.Screen]::PrimaryScreen.Bounds; $i=New-Object Drawing.Bitmap $b.Width,$b.Height; [Drawing.Graphics]::FromImage($i).CopyFromScreen(0,0,0,0,$i.Size); $i.Save('{os.path.abspath(shot)}')"])
else: subprocess.run(['import', '-window', 'root', shot])
print('ok   the page came up in the window' if ok else 'FAIL nothing came up'); 
if ok:
    if sys.platform == 'win32': subprocess.run(['taskkill', '/im', 'Thistle Mail.exe'])
    else: os.killpg(app.pid, 15)
    for _ in range(30):
        time.sleep(1)
        if not os.path.exists(os.path.join(d, 'running.json')): break
    gone = not os.path.exists(os.path.join(d, 'running.json')); print('ok   and it closed tidily' if gone else 'FAIL the engine stayed behind'); ok = ok and gone
else:
    print('last:', repr(last), 'app ended:', app.poll(), 'folder:', os.listdir(d))
    print(subprocess.run(['tasklist'] if sys.platform == 'win32' else ['ps', 'ax'], capture_output=True, text=True).stdout[-3000:]); app.kill()
sys.exit(not ok)
