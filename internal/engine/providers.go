package engine

import (
	"context"
	"encoding/xml"
	"errors"
	"io"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/Edx-X11/Thistle-Mail/internal/imap"
)

// Provider is a mail service and how to reach it.
type Provider struct {
	ID      string       `json:"id"`
	Name    string       `json:"name"`
	Domains []string     `json:"domains"`
	MX      []string     `json:"-"`
	IMAP    *imap.Server `json:"imap,omitempty"`
	SMTP    *imap.Server `json:"smtp,omitempty"`
	// Sign: "password", "app" (a password made for one app), "microsoft", or "web" when only their own site works
	Sign string `json:"sign"`
	// Browser is the sign-in on the provider's own page, where there is one: "google" or "yahoo"
	Browser string `json:"browser,omitempty"`
	Help    string `json:"help"`
	Link    string `json:"link,omitempty"`  // where that password is made
	Steps   []Step `json:"steps,omitempty"` // what to do first, in place of Help
	Web     string `json:"web"`
	// Files says the server puts sent mail in Sent by itself
	Files bool `json:"files"`
	Desk  bool `json:"desk"` // only on a computer
	Top   bool `json:"top"`  // shown before the rest
}

// Step is one thing to do on the provider's own pages before signing in here.
type Step struct {
	Text string `json:"text"`
	Link string `json:"link"`
	Do   string `json:"do"` // what the button says
}

func tlsAt(h string) *imap.Server { return &imap.Server{Host: h, Port: 993, Security: "tls"} }
func out(h string, port int) *imap.Server {
	s := "tls"
	if port == 587 {
		s = "starttls"
	}
	return &imap.Server{Host: h, Port: port, Security: s}
}

var Providers = []Provider{
	{ID: "gmail", Top: true, Name: "Gmail", Domains: []string{"gmail.com", "googlemail.com"}, MX: []string{"google.com", "googlemail.com"}, IMAP: tlsAt("imap.gmail.com"), SMTP: out("smtp.gmail.com", 465), Sign: "app", Browser: "google", Files: true, Web: "https://mail.google.com/",
		Steps: []Step{{"Turn on 2-Step Verification, if it isn't on already.", "https://myaccount.google.com/signinoptions/two-step-verification", "Check it"}, {"Make an app password. Call it Thistle Mail, and copy the 16 letters Google shows.", "https://myaccount.google.com/apppasswords", "Make one"}},
		Help:  "Google wants a 16-letter app password here, not your usual one. Turn on 2-Step Verification first, then make one. Some work and school accounts don't allow them.", Link: "https://myaccount.google.com/apppasswords"},
	{ID: "outlook", Top: true, Name: "Outlook", Domains: []string{"outlook.com", "hotmail.com", "live.com", "msn.com", "hotmail.co.uk", "live.co.uk", "outlook.de", "hotmail.de", "hotmail.fr", "live.de"}, MX: []string{"outlook.com"}, IMAP: tlsAt("outlook.office365.com"), SMTP: out("smtp-mail.outlook.com", 587), Sign: "microsoft", Files: true, Web: "https://outlook.live.com/mail/",
		Help: "Microsoft signs you in on its own page with a short code. In Outlook.com, turn on Settings, Mail, Forwarding and IMAP first.", Link: "https://outlook.live.com/mail/0/options/mail/accounts"},
	{ID: "icloud", Top: true, Name: "iCloud Mail", Domains: []string{"icloud.com", "me.com", "mac.com"}, MX: []string{"icloud.com"}, IMAP: tlsAt("imap.mail.me.com"), SMTP: out("smtp.mail.me.com", 587), Sign: "app", Web: "https://www.icloud.com/mail",
		Steps: []Step{{"Sign in to your Apple account, open App-Specific Passwords, and make one called Thistle Mail. Copy what Apple shows.", "https://account.apple.com/account/manage", "Make one"}},
		Help:  "Apple wants an app-specific password. Make one under Sign-In and Security.", Link: "https://account.apple.com/account/manage"},
	{ID: "yahoo", Top: true, Name: "Yahoo Mail", Domains: []string{"yahoo.com", "yahoo.co.uk", "yahoo.de", "yahoo.fr", "yahoo.it", "yahoo.es", "yahoo.ca", "ymail.com", "rocketmail.com"}, MX: []string{"yahoodns.net"}, IMAP: tlsAt("imap.mail.yahoo.com"), SMTP: out("smtp.mail.yahoo.com", 465), Sign: "app", Browser: "yahoo", Files: true, Web: "https://mail.yahoo.com/",
		Steps: []Step{{"Under Security, choose app password and make one called Thistle Mail. Copy what Yahoo shows.", "https://login.yahoo.com/account/security", "Make one"}},
		Help:  "Yahoo wants an app password. Make one under Security.", Link: "https://login.yahoo.com/account/security"},
	{ID: "aol", Top: true, Name: "AOL Mail", Domains: []string{"aol.com", "aol.co.uk", "aim.com"}, IMAP: tlsAt("imap.aol.com"), SMTP: out("smtp.aol.com", 465), Sign: "app", Files: true, Web: "https://mail.aol.com/",
		Steps: []Step{{"Under Security, choose app password and make one called Thistle Mail. Copy what AOL shows.", "https://login.aol.com/account/security", "Make one"}},
		Help:  "AOL wants an app password. Make one under Security.", Link: "https://login.aol.com/account/security"},
	{ID: "proton", Top: true, Name: "Proton Mail", Domains: []string{"proton.me", "protonmail.com", "pm.me"}, MX: []string{"protonmail.ch"}, IMAP: &imap.Server{Host: "127.0.0.1", Port: 1143, Security: "starttls"}, SMTP: &imap.Server{Host: "127.0.0.1", Port: 1025, Security: "starttls"}, Sign: "app", Files: true, Desk: true, Web: "https://mail.proton.me/",
		Help: "Works through Proton Mail Bridge, Proton's own app for computers, which needs a paid Proton plan. Start Bridge, then copy the password it shows. On a free plan or a phone, use their site.", Link: "https://proton.me/mail/bridge"},
	{ID: "tuta", Top: true, Name: "Tuta", Domains: []string{"tuta.com", "tutanota.com", "tutanota.de", "tutamail.com", "tuta.io", "keemail.me"}, MX: []string{"tutanota.de"}, Sign: "web", Web: "https://app.tuta.com/",
		Help: "Tuta only lets its own apps and site read your mail, because of how it encrypts it. Thistle Mail can keep a shortcut to it."},
	{ID: "hushmail", Top: true, Name: "Hushmail", Domains: []string{"hushmail.com", "hush.com", "hush.ai", "hushmail.me", "mac.hush.com"}, MX: []string{"hushmail.com"}, IMAP: tlsAt("imap.hushmail.com"), SMTP: out("smtp.hushmail.com", 465), Sign: "password", Web: "https://www.hushmail.com/",
		Help: "Use your Hushmail password. With two-step verification on, Hushmail's help says what to add to it."},
	{ID: "zoho", Top: true, Name: "Zoho Mail", Domains: []string{"zohomail.com", "zoho.com"}, MX: []string{"zoho.com", "zoho.in", "zoho.com.au"}, IMAP: tlsAt("imap.zoho.com"), SMTP: out("smtp.zoho.com", 465), Sign: "app", Files: true, Web: "https://mail.zoho.com/",
		Help: "Zoho leaves IMAP out of newer free plans. If yours has it, turn it on in Zoho's settings. With two-factor sign-in, use an app password.", Link: "https://accounts.zoho.com/home#security/app_password"},
	{ID: "zoho-eu", Name: "Zoho Mail (Europe)", Domains: []string{"zohomail.eu", "zoho.eu"}, MX: []string{"zoho.eu"}, IMAP: tlsAt("imap.zoho.eu"), SMTP: out("smtp.zoho.eu", 465), Sign: "app", Files: true, Web: "https://mail.zoho.eu/",
		Help: "Zoho leaves IMAP out of newer free plans. If yours has it, turn it on in Zoho's settings. With two-factor sign-in, use an app password.", Link: "https://accounts.zoho.eu/home#security/app_password"},
	{ID: "fastmail", Top: true, Name: "Fastmail", Domains: []string{"fastmail.com", "fastmail.fm"}, MX: []string{"messagingengine.com"}, IMAP: tlsAt("imap.fastmail.com"), SMTP: out("smtp.fastmail.com", 465), Sign: "app", Web: "https://app.fastmail.com/",
		Steps: []Step{{"Under Privacy & Security, make an app password called Thistle Mail. Copy what Fastmail shows.", "https://app.fastmail.com/settings/security/apps", "Make one"}},
		Help:  "Fastmail wants an app password. Make one under Privacy & Security.", Link: "https://app.fastmail.com/settings/security/apps"},
	{ID: "gmx", Top: true, Name: "GMX", Domains: []string{"gmx.net", "gmx.de", "gmx.at", "gmx.ch"}, IMAP: tlsAt("imap.gmx.net"), SMTP: out("mail.gmx.net", 465), Sign: "password", Web: "https://www.gmx.net/",
		Help: "Turn on POP3 and IMAP in GMX's settings first."},
	{ID: "webde", Name: "WEB.DE", Domains: []string{"web.de"}, IMAP: tlsAt("imap.web.de"), SMTP: out("smtp.web.de", 587), Sign: "password", Web: "https://web.de/",
		Help: "Turn on POP3 and IMAP in WEB.DE's settings first."},
	{ID: "other", Top: true, Name: "Your own server, or another", Sign: "password", Help: "Any mailbox with IMAP works, and so does your own server: Dovecot, Stalwart, Zimbra, Mailcow, Mail-in-a-Box, iRedMail and the like. Your provider's help pages list the servers."},
}

func provider(id string) *Provider {
	for i := range Providers {
		if Providers[i].ID == id {
			return &Providers[i]
		}
	}
	return &Providers[len(Providers)-1]
}

func within(host, domain string) bool {
	return strings.EqualFold(host, domain) || strings.HasSuffix(strings.ToLower(host), "."+domain)
}

var domainName = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]*[a-z0-9])?\.)+[a-z][a-z0-9-]*$`)

// Find works out who runs an address: by its ending, then who takes mail for that domain, then the domain's own
// published settings. sure is false when the servers are only a guess.
func (e *Engine) Find(ctx context.Context, email string) (p Provider, sure bool, err error) {
	_, d, ok := strings.Cut(strings.ToLower(strings.TrimSpace(email)), "@")
	if !ok || !domainName.MatchString(d) {
		return p, false, errors.New("that isn't a whole email address yet")
	}
	if why := closed[d]; why != "" {
		return p, false, errors.New(why + ", so there's no mail left to get")
	}
	for _, p := range Providers {
		for _, x := range p.Domains {
			if x == d || strings.HasSuffix(d, ".rr.com") && p.ID == "spectrum" {
				return p, true, nil
			}
		}
	}
	ctx, stop := context.WithTimeout(ctx, 8*time.Second)
	defer stop()
	mx, _ := net.DefaultResolver.LookupMX(ctx, d)
	for _, m := range mx {
		h := strings.TrimSuffix(m.Host, ".")
		for _, p := range Providers {
			for _, x := range p.MX {
				if !within(h, x) {
					continue
				}
				if strings.HasPrefix(p.ID, "zoho") { // people with their own domain are on another server
					i, s := *p.IMAP, *p.SMTP
					i.Host, s.Host = strings.Replace(i.Host, "imap.", "imappro.", 1), strings.Replace(s.Host, "smtp.", "smtppro.", 1)
					p.IMAP, p.SMTP = &i, &s
				}
				if p.ID == "outlook" {
					p.SMTP = out("smtp.office365.com", 587)
				}
				return p, true, nil
			}
		}
	}
	p = *provider("other")
	if i, s := e.published(ctx, d); i != nil && s != nil {
		p.IMAP, p.SMTP = i, s
		return p, true, nil
	}
	if i, s := srv(ctx, d, "imaps"), srv(ctx, d, "submissions"); i != nil && s != nil {
		p.IMAP, p.SMTP = i, s
		return p, true, nil
	}
	p.IMAP, p.SMTP = tlsAt("imap."+d), out("smtp."+d, 465)
	return p, false, nil
}

func srv(ctx context.Context, d, kind string) *imap.Server {
	_, l, err := net.DefaultResolver.LookupSRV(ctx, kind, "tcp", d)
	if err != nil || len(l) == 0 {
		return nil
	}
	h := strings.TrimSuffix(l[0].Target, ".")
	if !within(h, d) { // DNS isn't proof, so a server elsewhere has to be typed in by the person
		return nil
	}
	return &imap.Server{Host: h, Port: int(l[0].Port), Security: "tls"}
}

func (e *Engine) published(ctx context.Context, d string) (in, send *imap.Server) {
	type server struct {
		Type   string `xml:"type,attr"`
		Host   string `xml:"hostname"`
		Port   int    `xml:"port"`
		Socket string `xml:"socketType"`
	}
	var c struct {
		In  []server `xml:"emailProvider>incomingServer"`
		Out []server `xml:"emailProvider>outgoingServer"`
	}
	for _, u := range []string{"https://autoconfig." + d + "/mail/config-v1.1.xml", "https://" + d + "/.well-known/autoconfig/mail/config-v1.1.xml"} {
		q, _ := http.NewRequestWithContext(ctx, "GET", u, nil)
		r, err := e.web.Do(q)
		if err != nil {
			continue
		}
		b, _ := io.ReadAll(io.LimitReader(r.Body, 1<<18))
		r.Body.Close()
		if r.StatusCode == 200 && xml.Unmarshal(b, &c) == nil {
			break
		}
	}
	pick := func(l []server, kind string) *imap.Server {
		for _, want := range []string{"SSL", "STARTTLS"} {
			for _, s := range l {
				if s.Type == kind && s.Socket == want && domainName.MatchString(strings.ToLower(s.Host)) && s.Port > 0 && s.Port < 65536 {
					sec := "tls"
					if want == "STARTTLS" {
						sec = "starttls"
					}
					return &imap.Server{Host: s.Host, Port: s.Port, Security: sec}
				}
			}
		}
		return nil
	}
	return pick(c.In, "imap"), pick(c.Out, "smtp")
}
