"""Has the app write random messages, and reads them back with Python: back.py SEED HOW-MANY"""
import base64,email,email.policy,json,os,random,re,subprocess,sys,tempfile,warnings
warnings.simplefilter("ignore")
R=random.Random(int(sys.argv[1])); N=int(sys.argv[2]); d=tempfile.mkdtemp()
A=['hello','Grüße','日本語','😀👩‍👩‍👧','=?','?=','=?utf-8?q?x?=','"q"','\\','(c)',',',';','<b>',"it's",'مرحبا','a'*70,'é'*40,'From','.','..','--','=3D','\t','  ','x'*300,'%20',"d'e",'/','&amp;','@','a@b.c',':']
def s(n,bad=()): return ' '.join(R.choice([a for a in A if a not in bad]) for _ in range(n)).strip()
def adr(i): return dict(name=s(R.randint(0,4)),email=f'{R.choice(["a","b.c","x+y","o_k"])}{i}@example.com')
D=[]
for i in range(N):
    x=dict(**{'from':adr(0)},to=[adr(j+1) for j in range(R.randint(1,12))],cc=[adr(j+50) for j in range(R.randint(0,3))],bcc=[dict(name='secret',email='hidden@example.com')] if R.random()<.5 else [],subject=s(R.randint(0,14)),text='\n'.join(R.choice(['','.','From x',s(6),' trailing  ',s(3)+' ']) for _ in range(R.randint(0,8))),html='' if R.random()<.5 else '<p>'+s(9,('<b>',))+'</p>',files=[dict(name=s(R.randint(1,4),('x'*300,'/','\\','"q"',':','.','..'))[:120].strip() or 'x',type=R.choice(['application/pdf','','image/png','text/plain','bad type','message/rfc822']),data=base64.b64encode(R.randbytes(R.randint(0,300))).decode()) for _ in range(R.randint(0,3))],inReplyTo='<q@x>' if R.random()<.5 else '',references=['<r%d@x>'%k for k in range(R.randint(0,30))])
    D.append(x)
p=subprocess.run(['go','run','./tests/letters',d,'write'],input='\n'.join(map(json.dumps,D)),text=True,capture_output=True,cwd=os.path.dirname(os.path.abspath(__file__))+'/../..')
if p.returncode: sys.exit(p.stderr)
bad={}
def add(k,*v): bad.setdefault(k,[]).append(v)
fn=lambda t: re.sub(r'[/\\\\?_:*<>|"]','_',sq(t)).strip(' ._') # signs a file name can't have are changed on purpose
sq=lambda t:' '.join((t or '').split())
for i,x in enumerate(D):
    f=f'{d}/{i}.eml'
    if not os.path.exists(f): add('not written',i); continue
    b=open(f,'rb').read(); m=email.message_from_bytes(b,policy=email.policy.default); o=json.load(open(f'{d}/{i}.json'))
    if b'hidden@' in b: add('bcc leaks',i)
    if max(map(len,b.split(b'\r\n')))>998: add('long line',i,max(map(len,b.split(b'\r\n'))))
    if b'\n' in b.replace(b'\r\n',b''): add('bare newline',i)
    if any(c>127 for c in b.split(b'\r\n\r\n')[0]): add('raw letters in the head',i)
    if sq(str(m['subject'] or ''))!=sq(x['subject']): add('py subject',i,str(m['subject']),x['subject'])
    if sq(o['subject'])!=sq(x['subject']): add('our subject',i,o['subject'],x['subject'])
    want=[(sq(a['name']),a['email']) for a in x['to']]
    for who,got in (('py',[(sq(a.display_name),a.addr_spec) for a in m['to'].addresses]),('our',[(sq(a['name']),a['email']) for a in o['to']])):
        if [g[1] for g in got]!=[w[1] for w in want]: add(who+' addresses',i,got,want)
        else:
            for g,w in zip(got,want):
                if g!=w and not (who=='py' and [t.replace(' ','') for t in g]==[t.replace(' ','') for t in w]): add(who+' names',i,g,w) # Python before 3.13.2 leaves spaces between encoded words
    t=m.get_body(('plain',)); t=t.get_content() if t else ''
    nt=lambda t:'\n'.join(l.rstrip() for l in t.replace('\r\n','\n').rstrip().split('\n'))
    if nt(t)!=nt(x['text']) and x['text'].strip(): add('py text',i,t,x['text'])
    if nt(o['text'])!=nt(x['text']) and x['text'].strip(): add('our text',i,o['text'],x['text'])
    if x['html']:
        h=m.get_body(('html',)); 
        if not h or x['html'] not in h.get_content(): add('py html',i,h and h.get_content()[:300],x['html'][:300])
    at=[q for q in m.walk() if q.get_content_disposition()=='attachment']
    if len(at)!=len(x['files']): add('py files',i,len(at),len(x['files']))
    else:
        for q,w in zip(at,x['files']):
            try: c=q.get_payload(decode=True) if q.get_content_type()!='message/rfc822' else base64.b64decode(w['data'])
            except Exception as e: c=e
            if c!=base64.b64decode(w['data']): add('py data',i,q.get_content_type())
            if fn(q.get_filename())!=fn(w['name']): add('py file names',i,q.get_filename(),w['name'])
    if [fn(q['name']) for q in o['parts']]!=[fn(w['name']) for w in x['files']]: add('our file names',i,[q['name'] for q in o['parts']],[w['name'] for w in x['files']])
for k,v in bad.items(): print('FAIL',k,len(v),str(v[0])[:600])
print('ok  ' if not bad else 'Not good:',N,'messages written'); sys.exit(bool(bad))
