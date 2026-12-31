"""The page in an old Firefox, the one Thistle Legacy is made from: python3 tests/oldfox.py firefox thistle-mail fakemail"""
import json, os, subprocess, sys, tempfile, time
from selenium import webdriver
from selenium.webdriver.common.by import By
FOX, EXE, FAKE = (os.path.abspath(a) for a in sys.argv[1:4]); d = tempfile.mkdtemp(); env = {**os.environ, 'THISTLE_MAIL_FOLDER': d}; P = dict(stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True); os.chmod(EXE, 0o755); os.makedirs('shots', exist_ok=True)
fake = subprocess.Popen([FAKE], **P); p = json.loads(fake.stdout.readline()); subprocess.run([EXE, 'add'], input=f'me@example.com\nMaddie\n127.0.0.1:{p["imap"]}\n127.0.0.1:{p["smtp"]}\n\nthistle\n', text=True, env=env, check=True)
app = subprocess.Popen([EXE, '--serve'], env=env, **P); url = json.loads(app.stdout.readline())['url']; o = webdriver.FirefoxOptions(); o.binary_location = FOX; o.add_argument('-headless'); f = webdriver.Firefox(options=o); f.set_window_size(1280, 850); bad = 0
def wait(css, n=20):
    for _ in range(n * 4):
        e = f.find_elements(By.CSS_SELECTOR, css)
        if e: return e
        time.sleep(.25)
    return []
def check(ok, w): 
    global bad; bad += not ok; print(('ok   ' if ok else 'FAIL ') + w)
print(f.capabilities['browserVersion']); f.get(url); r = wait('.row'); check(len(r) >= 7, 'the inbox'); next(x for x in r if 'Poster proof' in x.text).click(); wait('.paper iframe'); time.sleep(2); f.save_screenshot('shots/old-firefox.png'); check('poster-v3.pdf' in f.find_element(By.ID, 'read').text, 'a message')
f.execute_script("Moods.use('Rainy Tower')"); time.sleep(2); check(f.execute_script("return getComputedStyle(document.documentElement).getPropertyValue('--fill').trim()") == '#ff7ac0', 'moods'); f.find_element(By.ID, 'write').click(); check(bool(wait('#compose')), 'writing'); f.save_screenshot('shots/old-firefox-mood.png'); f.quit(); app.stdin.close(); app.wait(30); fake.kill(); sys.exit(bad > 0)
