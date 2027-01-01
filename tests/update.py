"""An older copy brings itself up to date, for real:   python3 tests/update.py serve FOLDER PORT        what GitHub would answer, from a folder of downloads
  python3 tests/update.py go EXPECTED WAY PROGRAM     opens PROGRAM, updates it, closes it (WAY close) or has it restart (WAY again), and looks at what's there then"""
import hashlib, http.server, json, os, subprocess, sys, tempfile, time, urllib.request
if sys.argv[1] == 'serve':
    there, port = os.path.abspath(sys.argv[2]), int(sys.argv[3]); v = open(os.path.join(os.path.dirname(__file__), '..', 'VERSION')).read().strip()
    class H(http.server.BaseHTTPRequestHandler):
        def do_GET(s):
            n = s.path.split('/')[-1]; f = os.path.join(there, n)
            if s.path == '/latest': b = json.dumps({'tag_name': 'v' + v}).encode()
            elif s.path == f'/download/v{v}/SHA256SUMS': b = ''.join(f'{hashlib.sha256(open(os.path.join(there, x), "rb").read()).hexdigest()}  {x}\n' for x in os.listdir(there)).encode()
            elif s.path == f'/download/v{v}/{n}' and os.path.isfile(f): b = open(f, 'rb').read()
            else: s.send_error(404); return
            s.send_response(200); s.send_header('Content-Length', str(len(b))); s.end_headers(); s.wfile.write(b)
    http.server.ThreadingHTTPServer(('127.0.0.1', port), H).serve_forever()
want, way, exe = sys.argv[2:5]; d = tempfile.mkdtemp(); env = {**os.environ, 'THISTLE_MAIL_FOLDER': d}; bad = 0; note = os.path.join(d, 'running.json')
def check(ok, what, more=''):
    global bad; bad += not ok; print('ok  ' if ok else 'FAIL', what, '' if ok else more, flush=True)
def api(cmd, body={}):
    r = json.load(open(note)); q = urllib.request.Request(f"http://{r['address']}/api/{cmd}", json.dumps(body).encode(), {'Content-Type': 'application/json', 'Authorization': 'Bearer ' + r['token']}); return json.load(urllib.request.urlopen(q, timeout=60))
def until(f, s=90):
    last = None
    for _ in range(s * 2):
        try:
            last = f()
            if last: return last
        except Exception as e: last = e
        time.sleep(.5)
    print('     last:', repr(last)); return None
app = subprocess.Popen([exe], env=env, stdin=subprocess.PIPE, **({} if sys.platform == 'win32' else {'start_new_session': True}))
check(until(lambda: api('pages')['open'] or os.environ.get('NO_WINDOW')), 'the old one opens'); first = json.load(open(note)); s = api('start')['info']['version'] if until(lambda: api('start')) else ''; check(s and s != want, 'and it is old', s)
s = api('update'); check(s['new'] == want and s['how'] != 'hand', 'it finds the new one', s); api('update-get', {'text': want}); check(until(lambda: api('update')['ready'], 240), 'fetches it and gets it ready')
if way == 'again':
    api('restart')
    def back():
        r = json.load(open(note)); return r['token'] != first['token'] and api('start')['info']['version'] == want
    check(until(back, 120), 'and opens again, updated')
    if until(lambda: api('update')['new'] == '', 20) is None: check(False, 'it still wants to update')
    api('restart') if sys.platform == 'darwin' else None
else:
    if sys.platform == 'win32': subprocess.run(['taskkill', '/im', 'Thistle Mail.exe'])
    else: os.killpg(app.pid, 15)
    check(until(lambda: not os.path.exists(note), 40), 'it closes')
    tool = os.path.join(os.path.dirname(exe), 'thistle-mail.exe') if sys.platform == 'win32' else os.path.join(os.path.dirname(exe), 'thistle-mail') if sys.platform == 'darwin' else exe
    check(until(lambda: want in subprocess.run([tool, '--version'], capture_output=True, text=True).stdout, 120), 'and is the new one from then on')
if sys.platform == 'win32': time.sleep(3); subprocess.run(['taskkill', '/f', '/im', 'Thistle Mail.exe'])
elif way == 'again': subprocess.run(['pkill', '-f', 'histle']) if os.environ.get('CI') else None
print('All good.' if not bad else f'{bad} failed.'); sys.exit(bad > 0)
