package mime

import (
	"bytes"
	"strings"
	"testing"
)

func crlf(s string) []byte { return []byte(strings.ReplaceAll(s, "\n", "\r\n")) }

func TestWords(t *testing.T) {
	for in, want := range map[string]string{
		"=?utf-8?Q?Gr=C3=BC=C3=9Fe?= aus Dresden":            "Grüße aus Dresden",
		"=?UTF-8?B?8J+M?= =?UTF-8?B?pw==?=":                  "🌧", // one letter cut in half between two words
		"=?iso-8859-1?q?Caf=E9_=80?=":                        "Café €",
		"=?koi8-r?B?8NLJ18XU?=":                              "Привет",
		"=?gb2312?B?xOM=?=":                                  "=?gb2312?B?xOM=?=", // left for the page
		"=?iso-8859-1?q?na=EFve_?= =?iso-8859-1?q?=2C_yes?=": "naïve , yes",       // the space at the end of the first belongs there
		"=?unicode-1-1-utf-7?Q?Gr+APwA3w-e_1_+-_1?=":         "Grüße 1 + 1",
		"plain \u00e9":                                       "plain é",
		"=?utf-8?Q?a=0D=0ABcc:_x@y.z?=":                      "a  Bcc: x@y.z",
	} {
		if got := Words(in); got != want {
			t.Errorf("%q gave %q, not %q", in, got, want)
		}
	}
}

func TestAddresses(t *testing.T) {
	a := Addresses(`"MacLeod, Morag" <morag@example.com>, =?utf-8?Q?J=C3=BCrgen?= <j@example.de>, plain@example.org`)
	if len(a) != 3 || a[0].Name != "MacLeod, Morag" || a[1].Name != "Jürgen" || a[2].Email != "plain@example.org" {
		t.Fatalf("%+v", a)
	}
	if a = Addresses(`=?gb2312?B?xOOjrEE=?= <a@example.com>, =?utf-8?q?x\_(y,_z)?= <b@example.com>, "=?utf-8?q?G=C3=BC?=, x" <c@example.com>`); len(a) != 3 || a[0].Name != "=?gb2312?B?xOOjrEE=?=" || a[1].Name != `x\ (y, z)` || a[2].Name != "Gü, x" {
		t.Fatalf("encoded: %+v", a)
	}
	if a = Addresses("Broken [Team] <team@example.com>, b@example.com"); len(a) != 2 || a[0].Email != "team@example.com" {
		t.Fatalf("loose: %+v", a)
	}
}

func TestReadNested(t *testing.T) {
	m := Read(crlf(`From: Shop <shop@example.com>
To: you@example.com
Subject: Order
List-Unsubscribe: <mailto:out@example.com>, <https://example.com/out?u=1>
List-Unsubscribe-Post: List-Unsubscribe=One-Click
Content-Type: multipart/mixed; boundary="a b"

ignored
--a b
Content-Type: multipart/alternative; boundary=in

--in
Content-Type: text/plain; charset=iso-8859-15
Content-Transfer-Encoding: quoted-printable

Total: 5 =A4=
 today
--in
Content-Type: text/html; charset=utf-8

<b>5 €</b>
--in--
--a b
Content-Type: image/png
Content-ID: <logo>
Content-Transfer-Encoding: base64

iVBO
Rw0K
--a b
Content-Type: application/pdf; name*=utf-8''Rechnung%20M%C3%A4rz.pdf
Content-Disposition: attachment
Content-Transfer-Encoding: base64

JVBERi0=
`)) // and no closing line, which happens
	if m.Text != "Total: 5 € today" || m.HTML != "<b>5 €</b>" {
		t.Errorf("text %q, html %q", m.Text, m.HTML)
	}
	if len(m.Parts) != 2 || !m.Parts[0].Inline || m.Parts[0].CID != "logo" || m.Parts[1].Name != "Rechnung März.pdf" || string(m.Parts[1].Data()) != "%PDF-" {
		t.Errorf("parts %+v", m.Parts)
	}
	if !m.OneClick || len(m.Unsubscribe) != 2 {
		t.Errorf("unsubscribe %+v", m.Unsubscribe)
	}
}

func TestNastyNames(t *testing.T) {
	for in, want := range map[string]string{"../../etc/passwd": "passwd", `C:\x\run.exe`: "run.exe", "invoice\u202efdp.exe": "invoice_fdp.exe", "a\"b.txt": "a_b.txt"} {
		if got := fileName(in); got != want {
			t.Errorf("%q gave %q", in, got)
		}
	}
}

func TestWriteAndReadBack(t *testing.T) {
	d := Draft{From: Address{"Maddie", "maddie@example.com"}, To: []Address{{"Jürgen \"J\"\r\nBcc: evil@example.com", "j@example.de"}}, Bcc: []Address{{"", "secret@example.com"}}, Subject: "Grüße\r\nX-Evil: yes " + strings.Repeat("äöü ", 40),
		Text: "Hello\n.\n..dots\nlong " + strings.Repeat("wörd ", 60), HTML: "<b>Hello</b>", Files: []File{{Name: "Müller.txt", Type: "text/plain", Data: []byte("hi")}}, InReplyTo: "<a@b>", References: []string{"<r@b>", "<a@b>"}, Patch: "#coding"}
	b, err := d.Write(false)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(b, []byte("secret@")) || bytes.Contains(b, []byte("\r\nX-Evil")) || bytes.Contains(b, []byte("\r\nBcc")) {
		t.Fatalf("something slipped into the header:\n%s", b)
	}
	for _, l := range strings.Split(string(b), "\r\n") {
		if len(l) > 990 || strings.Contains(l, "\n") {
			t.Fatalf("bad line %q", l)
		}
	}
	m := Read(b)
	if strings.ReplaceAll(m.Text, "\r\n", "\n") != d.Text || m.HTML != d.HTML || m.Patch != "#coding" || len(m.Parts) != 1 || m.Parts[0].Name != "Müller.txt" || string(m.Parts[0].Data()) != "hi" || len(m.References) != 2 || !strings.HasPrefix(m.Subject, "Grüße") {
		t.Fatalf("%+v", m)
	}
	if _, err := (&Draft{From: d.From, To: []Address{{"", "a@b.c>\r\nRCPT TO:<x@y.z"}}}).Write(false); err == nil {
		t.Fatal("a broken address was taken")
	}
}

func FuzzRead(f *testing.F) {
	f.Add([]byte("Content-Type: multipart/mixed; boundary=a\r\n\r\n--a\r\n\r\nx\r\n--a--"))
	f.Add([]byte("Subject: =?utf-8?B?/w==?=\n\n=ZZ"))
	f.Fuzz(func(t *testing.T, b []byte) { Read(b) })
}

func TestHTMLSaysItsOwnLetters(t *testing.T) {
	page := "<html><head><meta http-equiv=\"Content-Type\" content=\"text/html; charset=windows-1251\"></head><body>\xcf\xf0\xe8\xe2\xe5\xf2"
	for head, want := range map[string]string{"text/html": "Привет", "text/html; charset=us-ascii": "Привет", "text/html; charset=koi8-r": "оПХБЕР"} {
		if m := Read([]byte("Content-Type: " + head + "\n\n" + page)); !strings.Contains(m.HTML, want) {
			t.Errorf("%s gave %q", head, m.HTML)
		}
	}
	if m := Read([]byte("Content-Type: text/html\n\n<meta charset=windows-1251>Привет")); !strings.Contains(m.HTML, "Привет") {
		t.Errorf("good UTF-8 was spoilt: %q", m.HTML)
	}
	m := Read([]byte("Content-Disposition: attachment; filename*=UTF-8''f%2520g.bin\n\nx"))
	if n := Read([]byte("Content-Disposition: attachment; filename=\"f%20g.bin\"\n\nx")); m.Parts[0].Name != "f%20g.bin" || n.Parts[0].Name != "f g.bin" {
		t.Errorf("names: %q %q", m.Parts[0].Name, n.Parts[0].Name)
	}
}
