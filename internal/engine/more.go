package engine

import "strings"

// More mail services, one to a line: ID, name, domains, incoming server, outgoing server and port, how you sign in,
// site, and anything worth knowing. Incoming is always IMAP over TLS on port 993. "-" leaves something out.
// tests/providers checks every server here, so the list stays true.
const more = `
mailcom    |Mail.com            |mail.com,email.com,usa.com,iname.com,myself.com,consultant.com,post.com,europe.com,dr.com,engineer.com |imap.mail.com |smtp.mail.com:587 |password |https://www.mail.com/ |IMAP needs mail.com Premium, and has to be turned on in its settings.
att        |AT&T Mail           |att.net,sbcglobal.net,bellsouth.net,pacbell.net,ameritech.net,swbell.net,nvbell.net,prodigy.net,flash.net,snet.net,wans.net |imap.mail.att.net |smtp.mail.att.net:465 |app |https://currently.att.yahoo.com/ |AT&T wants a secure mail key here, not your usual password. Make one in your AT&T profile.
earthlink  |EarthLink           |earthlink.net,mindspring.com |imap.earthlink.net |smtpauth.earthlink.net:587 |password |https://webmail.earthlink.net/ |-
spectrum   |Spectrum            |charter.net,rr.com,twc.com,roadrunner.com,brighthouse.com,spectrum.net |mobile.charter.net |mobile.charter.net:587 |password |https://www.spectrum.net/ |-
xfinity    |Comcast Xfinity     |comcast.net |imap.mail.yahoo.com |smtp.mail.yahoo.com:465 |app |https://mail.yahoo.com/ |Comcast has been moving its mail to Yahoo. Once yours has moved, make an app password in your new Yahoo account. If it hasn't yet, change the servers below to imap.comcast.net and smtp.comcast.net.
cox        |Cox                 |cox.net |imap.mail.yahoo.com |smtp.mail.yahoo.com:465 |app |https://mail.yahoo.com/ |Cox moved its mail to Yahoo, so make an app password in your Yahoo account.
bt         |BT Mail             |btinternet.com,btopenworld.com,talk21.com |mail.btinternet.com |mail.btinternet.com:465 |password |https://www.bt.com/email |-
sky        |Sky Mail            |sky.com |imap.tools.sky.com |smtp.tools.sky.com:465 |app |https://mail.sky.com/ |Sky's mail runs on Yahoo, so it wants an app password made in your account's security settings.
virgin     |Virgin Media Mail   |virginmedia.com,virgin.net,ntlworld.com,blueyonder.co.uk |imap.virginmedia.com |smtp.virginmedia.com:465 |app |https://mail.virginmedia.com/ |Virgin Media wants an app password, made in its webmail settings.
orange     |Orange Mail         |orange.fr,wanadoo.fr |imap.orange.fr |smtp.orange.fr:465 |password |https://messagerie.orange.fr/ |Turn on access for mail apps in Orange's webmail settings first.
laposte    |Laposte.net         |laposte.net |imap.laposte.net |smtp.laposte.net:465 |password |https://www.laposte.net/ |-
libero     |Libero Mail         |libero.it,iol.it,inwind.it,blu.it,giallo.it |imapmail.libero.it |smtp.libero.it:465 |app |https://mail.libero.it/ |Libero wants a password made for apps, in its security settings.
tiscali    |Tiscali Mail        |tiscali.it |imap.tiscali.it |smtp.tiscali.it:465 |password |https://mail.tiscali.it/ |-
bluewin    |Bluewin (Swisscom)  |bluewin.ch,bluemail.ch |imaps.bluewin.ch |smtpauths.bluewin.ch:465 |password |https://www.bluewin.ch/ |-
telstra    |Telstra and BigPond |bigpond.com,bigpond.net.au,telstra.com |imap.telstra.com |smtp.telstra.com:465 |password |https://www.telstra.com.au/webmail |-
seznam     |Seznam Email        |seznam.cz,email.cz,post.cz,spoluzaci.cz |imap.seznam.cz |smtp.seznam.cz:465 |password |https://email.seznam.cz/ |Turn on IMAP in Seznam's settings first. With two-step sign-in, use an app password.
wp         |WP Poczta           |wp.pl |imap.wp.pl |smtp.wp.pl:465 |password |https://poczta.wp.pl/ |Turn on access for mail apps in WP's settings first.
onet       |Onet Poczta         |onet.pl,op.pl,vp.pl,poczta.onet.pl,onet.eu,poczta.onet.eu |imap.poczta.onet.pl |smtp.poczta.onet.pl:465 |app |https://poczta.onet.pl/ |Onet wants a password made for apps, in its security settings.
interia    |Interia Poczta      |interia.pl,interia.eu,poczta.fm,interia.com |poczta.interia.pl |poczta.interia.pl:465 |password |https://poczta.interia.pl/ |Turn on access for mail apps in Interia's settings first.
yandex     |Yandex Mail         |yandex.com,yandex.ru,ya.ru,yandex.by,yandex.kz |imap.yandex.com |smtp.yandex.com:465 |app |https://mail.yandex.com/ |Turn on IMAP in Yandex's settings, then make an app password.
mailru     |Mail.ru             |mail.ru,inbox.ru,list.ru,bk.ru |imap.mail.ru |smtp.mail.ru:465 |app |https://e.mail.ru/ |Mail.ru wants a password made for apps, in its security settings.
naver      |Naver Mail          |naver.com |imap.naver.com |smtp.naver.com:465 |app |https://mail.naver.com/ |Turn on IMAP in Naver's settings. With two-step sign-in, use an app password.
daum       |Daum and Kakao Mail |daum.net,hanmail.net |imap.daum.net |smtp.daum.net:465 |app |https://mail.daum.net/ |Turn on IMAP in Daum's settings, then make an app password.
kakao      |Kakao Mail          |kakao.com |imap.kakao.com |smtp.kakao.com:465 |app |https://mail.kakao.com/ |Turn on IMAP in Kakao's settings, then make an app password.
qq         |QQ Mail             |qq.com,foxmail.com,vip.qq.com |imap.qq.com |smtp.qq.com:465 |app |https://mail.qq.com/ |Turn on IMAP in QQ Mail's settings. It gives you an authorisation code to use as the password.
netease163 |NetEase 163         |163.com |imap.163.com |smtp.163.com:465 |app |https://mail.163.com/ |Turn on IMAP in the settings. It gives you an authorisation code to use as the password.
netease126 |NetEase 126         |126.com |imap.126.com |smtp.126.com:465 |app |https://mail.126.com/ |Turn on IMAP in the settings. It gives you an authorisation code to use as the password.
sina       |Sina Mail           |sina.com,sina.cn |imap.sina.com |smtp.sina.com:465 |app |https://mail.sina.com.cn/ |Turn on IMAP in the settings. It gives you an authorisation code to use as the password.
startmail  |StartMail           |startmail.com |imap.startmail.com |smtp.startmail.com:465 |app |https://app.startmail.com/ |StartMail wants a password made for each app, under its IMAP settings.
mailboxorg |mailbox.org         |mailbox.org |imap.mailbox.org |smtp.mailbox.org:465 |password |https://mailbox.org/ |With two-factor sign-in, use an app password.
posteo     |Posteo              |posteo.de,posteo.net,posteo.eu,posteo.at,posteo.ch,posteo.org |posteo.de |posteo.de:465 |password |https://posteo.de/ |-
mailfence  |Mailfence           |mailfence.com |imap.mailfence.com |smtp.mailfence.com:465 |password |https://mailfence.com/ |IMAP needs a paid Mailfence plan.
runbox     |Runbox              |runbox.com |mail.runbox.com |mail.runbox.com:465 |password |https://runbox.com/ |With two-factor sign-in, use an app password.
kolabnow   |Kolab Now           |kolabnow.com,mykolab.com |imap.kolabnow.com |smtp.kolabnow.com:465 |password |https://kolabnow.com/ |-
disroot    |Disroot             |disroot.org |disroot.org |disroot.org:465 |password |https://webmail.disroot.org/ |Your user name is the part before the @.
infomaniak |Infomaniak Mail     |ikmail.com,ik.me,etik.com |mail.infomaniak.com |mail.infomaniak.com:465 |app |https://mail.infomaniak.com/ |Infomaniak wants a password made for this device, in its Mail settings.
soverin    |Soverin             |soverin.net,soverin.com |imap.soverin.net |smtp.soverin.net:465 |password |https://soverin.com/ |-
riseup     |Riseup              |riseup.net |mail.riseup.net |mail.riseup.net:465 |password |https://mail.riseup.net/ |Your user name is the part before the @.
autistici  |Autistici/Inventati |autistici.org,inventati.org |mail.autistici.org |smtp.autistici.org:465 |password |https://www.autistici.org/ |With two-factor sign-in, use an app password.
systemli   |Systemli            |systemli.org |mail.systemli.org |mail.systemli.org:465 |password |https://www.systemli.org/ |-
neomailbox |Neomailbox          |neomailbox.net,neomailbox.com,neomailbox.ch |imap.neomailbox.net |smtp.neomailbox.net:465 |password |https://www.neomailbox.com/ |-
vfemail    |VFEmail             |vfemail.net |mail.vfemail.net |mail.vfemail.net:465 |password |https://www.vfemail.net/ |-
rackspace  |Rackspace Email     |- |secure.emailsrvr.com |secure.emailsrvr.com:465 |password |https://apps.rackspace.com/ |-
titan      |Titan Email         |- |imap.titan.email |smtp.titan.email:465 |password |https://app.titan.email/ |Turn on access for other apps in Titan's settings first.
godaddy    |GoDaddy Workspace   |- |imap.secureserver.net |smtpout.secureserver.net:465 |password |https://email.godaddy.com/ |If your GoDaddy mail runs on Microsoft 365, pick Outlook instead.
namecheap  |Namecheap Private Email |privateemail.com |mail.privateemail.com |mail.privateemail.com:465 |password |https://privateemail.com/ |-
hover      |Hover Email         |- |mail.hover.com |mail.hover.com:465 |password |https://mail.hover.com/ |-
migadu     |Migadu              |- |imap.migadu.com |smtp.migadu.com:465 |password |https://webmail.migadu.com/ |-
purelymail |Purelymail          |purelymail.com |imap.purelymail.com |smtp.purelymail.com:465 |app |https://purelymail.com/ |With two-factor sign-in, use an app password.
forwardemail|Forward Email      |forwardemail.net |imap.forwardemail.net |smtp.forwardemail.net:465 |app |https://forwardemail.net/ |Make a password for your alias on its site. Mailboxes need a paid plan.
rediff     |Rediffmail          |rediffmail.com,rediff.com |- |- |web |https://mail.rediff.com/ |-
lycos      |Lycos Mail          |lycos.com |- |- |web |https://mail.lycos.com/ |-
juno       |Juno                |juno.com |- |- |web |https://webmail.juno.com/ |-
netzero    |NetZero             |netzero.net,netzero.com |- |- |web |https://webmail.netzero.net/ |-
hey        |HEY                 |hey.com |- |- |web |https://app.hey.com/ |HEY only works in its own apps and site.
countermail|CounterMail         |countermail.com |- |- |web |https://countermail.com/ |-
safemail   |Safe-mail.net       |safe-mail.net |- |- |web |https://www.safe-mail.net/ |-
guerrilla  |Guerrilla Mail      |guerrillamail.com,sharklasers.com |- |- |web |https://www.guerrillamail.com/ |A throwaway address that anyone who knows it can read. Good for a sign-up you don't trust, never for anything private.
tenminute  |10 Minute Mail      |- |- |- |web |https://10minutemail.com/ |A throwaway address that's gone in minutes.
`

// Who takes the mail for people with their own domain.
var takes = map[string][]string{"rackspace": {"emailsrvr.com"}, "titan": {"titan.email"}, "godaddy": {"secureserver.net"}, "namecheap": {"privateemail.com"}, "migadu": {"migadu.com"}, "purelymail": {"purelymail.com"}, "forwardemail": {"forwardemail.net"}, "yandex": {"yandex.net", "yandex.ru"}, "mailru": {"mail.ru"}, "mailboxorg": {"mailbox.org"}, "infomaniak": {"infomaniak.ch"}, "soverin": {"soverin.net"}, "startmail": {"startmail.com"}, "mailfence": {"mailfence.com"}, "runbox": {"runbox.com"}, "kolabnow": {"kolabnow.com"}, "posteo": {"posteo.de"}}

// Services that have closed, so an old address gets a straight answer.
var closed = map[string]string{"skiff.com": "Skiff closed in August 2024", "ctemplar.com": "CTemplar closed in May 2022"}

func init() {
	old := map[string][]string{"yahoo": {"yahoo.com.au", "yahoo.com.br", "yahoo.co.in", "yahoo.co.jp"}, "aol": {"verizon.net", "compuserve.com", "cs.com", "netscape.net", "love.com", "wow.com", "games.com"}, "outlook": {"passport.com", "hotmail.it", "hotmail.es", "live.fr", "live.nl", "outlook.fr", "outlook.es", "outlook.it"}}
	for i := range Providers {
		p := &Providers[i]
		if p.ID == "yahoo" {
			p.Domains = append(p.Domains, old["yahoo"][:3]...) // Yahoo Japan is a different company with its own servers
			continue
		}
		p.Domains = append(p.Domains, old[p.ID]...)
	}
	last := Providers[len(Providers)-1]
	list := Providers[: len(Providers)-1 : len(Providers)-1]
	for _, l := range strings.Split(strings.TrimSpace(more), "\n") {
		f := strings.Split(l, "|")
		for i := range f {
			if f[i] = strings.TrimSpace(f[i]); f[i] == "-" {
				f[i] = ""
			}
		}
		p := Provider{ID: f[0], Name: f[1], MX: takes[f[0]], Sign: f[5], Web: f[6], Help: f[7]}
		if f[2] != "" {
			p.Domains = strings.Split(f[2], ",")
		}
		if f[3] != "" {
			host, port, _ := strings.Cut(f[4], ":")
			p.IMAP, p.SMTP = tlsAt(f[3]), out(host, map[string]int{"465": 465, "587": 587}[port])
		} else if p.Help == "" {
			p.Help = "Thistle Mail doesn't connect to this one directly, so it keeps a shortcut to its site."
		}
		list = append(list, p)
	}
	Providers = append(list, last)
}
