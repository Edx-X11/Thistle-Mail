"""Writes messages in every character set and way of packing: make.py FOLDER SEED HOW-MANY. Then: go run ./tests/letters FOLDER N | node tests/letters/check.mjs FOLDER"""
import base64, json, os, quopri, random, sys
from email.charset import Charset
from email.header import Header, decode_header, make_header
out=sys.argv[1]; os.makedirs(out,exist_ok=True); R=random.Random(int(sys.argv[2])); N=int(sys.argv[3])
W={'utf-8':['Grüße','日本語','😀','naïve','Привет','مرحبا','עברית','ไทย'],'iso-8859-1':['Grüße','naïve','señor','æøå'],'iso-8859-2':['Łódź','žluťoučký','kůň'],'iso-8859-15':['10€','œuvre'],'windows-1252':['“quoted”','€5','naïve'],'windows-1251':['Привет','мир'],'koi8-r':['Привет','почта'],'windows-1250':['Łódź','šťastný'],'windows-1253':['Καλημέρα'],'windows-1254':['İstanbul','ığdır'],'windows-1255':['שלום'],'windows-1256':['مرحبا'],'iso-8859-7':['Καλημέρα'],'iso-8859-9':['İstanbul'],'iso-8859-5':['Привет'],'iso-2022-jp':['日本語','こんにちは'],'shift_jis':['日本語','カタカナ'],'euc-jp':['日本語','ありがとう'],'euc-kr':['안녕하세요','한국어'],'gb2312':['你好','中文'],'gbk':['你好','繁體'],'gb18030':['你好','𠀀'],'big5':['你好','繁體'],'us-ascii':['plain','words'],'koi8-u':['Привіт','їжак'],'windows-1257':['Šiauliai','ąžuolas'],'windows-1258':['à','ê'],'iso-8859-13':['ąžuolas'],'iso-8859-4':['ąžuolas'],'iso-8859-10':['þæö'],'iso-8859-14':['ŵŷ'],'iso-8859-16':['Ștefan'],'iso-8859-8':['שלום'],'iso-8859-6':['مرحبا'],'iso-8859-3':['ĉĝĥ'],'cp866':['Привет'],'macintosh':['Grüße','é']}
A=['hello','the','=','=3D','a_b','?','?=','=?','x  y','(c)','"q"',"it's",'<t>',',',';','\\','.','From here','-- ','100%']
def words(cs,n): return ' '.join(R.choice(W[cs]+A) for _ in range(n))
truth=[]
def seen(line):
    try: return ' '.join(str(make_header(decode_header(line.split(':',1)[1].strip().replace('\r\n','')))).split())
    except Exception: return None
for i in range(N):
    cs=R.choice(list(W)); subj=words(cs,R.randint(1,18)).strip(); name=R.choice(W[cs])+' '+R.choice(['Smith','O"Neil','Mc, Donald','(x)'])
    pc='mac_roman' if cs=='macintosh' else cs
    body='\n'.join(words(cs,R.randint(0,30)) for _ in range(R.randint(1,6)))+'\n'
    # transfer
    how=R.choice(['qp','b64','8bit']); raw=body.replace('\n','\r\n').encode(pc)
    if how=='qp':
        enc=quopri.encodestring(body.encode(pc)).replace(b'\n',b'\r\n'); te='quoted-printable'
    elif how=='b64': enc=base64.encodebytes(raw).replace(b'\n',b'\r\n'); te='base64'
    else:
        enc=raw; te='8bit'
    def hdr(s,enc2): 
        try:
            h=Header(s,Charset(enc2),maxlinelen=R.choice([40,76]),header_name='Subject').encode(linesep='\r\n')
            return h.replace('=?gb2312?','=?eucgb2312_cn?').replace('=?big5?','=?big5_tw?') if R.random()<.3 else h # as older Python writes them
        except Exception: return Header(s,'utf-8').encode(linesep='\r\n')
    def cutup(s,e):
        b=s.encode(e); k=R.randint(1,12); return '\r\n '.join('=?%s?B?%s?='%(e,base64.b64encode(b[j:j+k]).decode()) for j in range(0,len(b),k))
    hc=R.choice([pc if cs!='macintosh' else 'utf-8','utf-8'])
    H=['Subject: '+(cutup(subj,cs) if R.random()<.15 and cs in ('gbk','big5','gb18030','euc-kr','shift_jis','euc-jp','utf-8') else hdr(subj,hc)),'From: '+hdr(name,hc)+' <a%d@example.com>'%i,'To: me@example.com','Message-ID: <%d@x>'%i,'Date: Sat, 02 Jan 2027 10:00:00 +0100','MIME-Version: 1.0']
    q=R.choice(['"','']); part=('Content-Type: text/plain; charset=%s%s%s'%(q,R.choice([cs,cs.upper()]),q)+R.choice(['','; format=fixed'])+'\r\nContent-Transfer-Encoding: '+R.choice([te,te.upper()])+'\r\n\r\n').encode()+enc
    fname=None; data=None
    if R.random()<.5:
        fname=(R.choice(W['utf-8'])+' '+R.choice(['a','b c',"d'e",'f%20g','long '*20])).strip()+'.bin'; data=bytes(R.randrange(256) for _ in range(R.randint(0,500)))
        pct=''.join('%%%02X'%b if not (48<=b<58 or 65<=b<91 or 97<=b<123 or b in b'.-_') else chr(b) for b in fname.encode()); st=R.randrange(4)
        if st==0: disp="attachment; filename*=UTF-8''"+pct
        elif st==1:
            ps=[];s="UTF-8''"+pct
            while s:
                k=min(len(s),50)
                while k<len(s) and '%' in s[k-2:k]: k-=1
                ps.append(s[:k]); s=s[k:]
            disp='attachment'+''.join(';\r\n filename*%d*=%s'%(j,x) for j,x in enumerate(ps))
        elif st==2: disp='attachment; filename="'+Header(fname,'utf-8',maxlinelen=70).encode(linesep='\r\n')+'"'
        else: disp='attachment; filename="'+fname+'"'
        att=('Content-Type: application/octet-stream\r\nContent-Transfer-Encoding: base64\r\nContent-Disposition: '+disp+'\r\n\r\n').encode()+base64.encodebytes(data).replace(b'\n',b'\r\n')
        b='b%d=_x'%R.randrange(10**6); inner=part
        if R.random()<.4:
            b2='i'+b; inner=('Content-Type: multipart/alternative; boundary="%s"\r\n\r\npre\r\n--%s\r\n'%(b2,b2)).encode()+part+('\r\n--%s--\r\nepi'%b2).encode()
        msg=('\r\n'.join(H)+'\r\nContent-Type: multipart/mixed;\r\n\tboundary="%s"\r\n\r\npreamble\r\n--%s\r\n'%(b,b)).encode()+inner+('\r\n--%s\r\n'%b).encode()+att+('\r\n--%s--\r\n'%b).encode()
    else: msg='\r\n'.join(H).encode()+b'\r\n'+part
    nl=R.random()<.2
    if nl and how!='8bit': msg=msg.replace(b'\r\n',b'\n')
    open(f'{out}/{i}.eml','wb').write(msg)
    truth.append(dict(psub=seen(H[0]),pname=seen(H[1].rsplit(' <',1)[0]),plain=bool(fname and st==3),i=i,cs=cs,hc=hc,how=how,subject=' '.join(subj.split()),name=' '.join(name.split()),text=body,fname=fname,data=base64.b64encode(data).decode() if data is not None else None))
json.dump(truth,open(out+'/truth.json','w'))
