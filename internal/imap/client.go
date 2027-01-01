package imap

import (
	"bufio"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Edx-X11/Thistle-Mail/internal/old"
)

// Server is where to connect. Security is "tls" or "starttls": there is no unencrypted option.
type Server struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Security string `json:"security"`
	// Pin is the SHA-256 of the certificate of a program on this computer (Proton Mail Bridge makes its own).
	// It is only ever used for loopback addresses.
	Pin string `json:"pin,omitempty"`
}

func (s Server) Addr() string { return net.JoinHostPort(s.Host, strconv.Itoa(s.Port)) }

func loopback(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || ip != nil && ip.IsLoopback()
}

// TLS gives the settings for a server. For a loopback address the certificate is remembered the first time and has to
// stay the same; everywhere else it has to be a valid one.
func (s Server) TLS(learn func(pin string)) *tls.Config {
	c := &tls.Config{ServerName: s.Host, MinVersion: tls.VersionTLS12}
	if loopback(s.Host) {
		c.InsecureSkipVerify = true
		c.VerifyConnection = func(cs tls.ConnectionState) error {
			sum := sha256.Sum256(cs.PeerCertificates[0].Raw)
			got := hex.EncodeToString(sum[:])
			if s.Pin == "" {
				if learn != nil {
					learn(got)
				}
				return nil
			}
			if got != s.Pin {
				return errors.New("the program on this computer now has a different certificate. If you reinstalled Proton Mail Bridge, remove the account and add it again")
			}
			return nil
		}
	}
	return c
}

// Error is a server saying no.
type Error struct{ Status, Text string }

func (e *Error) Error() string {
	t := e.Text
	if strings.HasPrefix(t, "[") {
		if i := strings.IndexByte(t, ']'); i > 0 && strings.TrimSpace(t[i+1:]) != "" {
			t = strings.TrimSpace(t[i+1:])
		}
	}
	return t
}

// ErrAuth wraps a refused sign-in, so the app can ask for the password again.
var ErrAuth = errors.New("sign-in refused")

type Client struct {
	conn     net.Conn
	r        reader
	n        int
	caps     map[string]bool
	Selected string
	Box      Box
	Timeout  time.Duration
}

type Box struct {
	UIDValidity uint32
	Exists      uint32
	ReadOnly    bool
}

func Dial(ctx context.Context, s Server, learn func(string)) (*Client, error) {
	d := &net.Dialer{Timeout: 20 * time.Second, KeepAlive: 30 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", s.Addr())
	if err != nil {
		return nil, err
	}
	c := &Client{conn: conn, Timeout: 60 * time.Second}
	up := func() error {
		t := tls.Client(c.conn, s.TLS(learn))
		c.conn.SetDeadline(time.Now().Add(20 * time.Second))
		if err := t.Handshake(); err != nil {
			return err
		}
		c.conn = t
		return nil
	}
	fail := func(err error) (*Client, error) { conn.Close(); return nil, err }
	if s.Security != "starttls" {
		if err := up(); err != nil {
			return fail(err)
		}
	}
	c.r = reader{bufio.NewReaderSize(c.conn, 32<<10)}
	c.conn.SetDeadline(time.Now().Add(c.Timeout))
	hi, err := c.r.response()
	if err != nil {
		return fail(err)
	}
	if hi.status == "BYE" {
		return fail(&Error{"BYE", hi.text})
	}
	if s.Security == "starttls" {
		if hi.status == "PREAUTH" { // nothing may be trusted before encryption starts
			return fail(errors.New("the server skipped encryption"))
		}
		if _, err := c.Do("STARTTLS"); err != nil {
			return fail(err)
		}
		if c.r.Buffered() > 0 {
			return fail(errors.New("the server sent something before encryption started"))
		}
		if err := up(); err != nil {
			return fail(err)
		}
		c.r = reader{bufio.NewReaderSize(c.conn, 32<<10)}
	}
	return c, c.capability()
}

func (c *Client) Close() {
	c.conn.SetDeadline(time.Now().Add(time.Second))
	fmt.Fprintf(c.conn, "ZZ LOGOUT\r\n")
	c.conn.Close()
}

// Drop closes at once, which also ends a command that is waiting.
func (c *Client) Drop() { c.conn.Close() }

func (c *Client) Has(name string) bool { return c.caps[strings.ToUpper(name)] }

func (c *Client) capability() error {
	rs, err := c.Do("CAPABILITY")
	if err != nil {
		return err
	}
	c.caps = map[string]bool{}
	for _, r := range rs {
		if len(r.parts) > 0 && strings.EqualFold(str(r.parts[0]), "CAPABILITY") {
			for _, p := range r.parts[1:] {
				c.caps[strings.ToUpper(str(p))] = true
			}
		}
	}
	return nil
}

func (c *Client) start(cmd string) (string, error) {
	c.n++
	tag := "T" + strconv.Itoa(c.n)
	c.conn.SetDeadline(time.Now().Add(c.Timeout))
	_, err := c.conn.Write([]byte(tag + " " + cmd + "\r\n"))
	return tag, err
}

// Do sends a command and gives back everything the server said about it.
func (c *Client) Do(cmd string) ([]*response, error) { return c.do(cmd, nil) }

func (c *Client) do(cmd string, more func(challenge string) ([]byte, error)) ([]*response, error) {
	tag, err := c.start(cmd)
	if err != nil {
		return nil, err
	}
	var out []*response
	for {
		c.conn.SetDeadline(time.Now().Add(c.Timeout))
		r, err := c.r.response()
		if err != nil {
			return nil, err
		}
		switch {
		case r.tag == "+":
			if more == nil {
				return nil, errors.New("the server asked for something unexpected")
			}
			b, err := more(r.text)
			if err != nil {
				return nil, err
			}
			if _, err = c.conn.Write(b); err != nil {
				return nil, err
			}
		case r.tag == tag:
			if r.status != "OK" {
				return out, &Error{r.status, r.text}
			}
			return append(out, r), nil
		case r.tag == "*":
			c.note(r)
			out = append(out, r)
		}
	}
}

func (c *Client) note(r *response) {
	if len(r.parts) != 2 {
		return
	}
	if k := str(r.parts[1]); strings.EqualFold(k, "EXISTS") {
		c.Box.Exists = num(r.parts[0])
	} else if strings.EqualFold(k, "EXPUNGE") && c.Box.Exists > 0 {
		c.Box.Exists--
	}
}

var backoff = regexp.MustCompile(`(?i)backoff time:? *(\d{1,9})`)

// Pause tells whether the server only wants to be left alone for a while, and for how long.
func (e *Error) Pause() (time.Duration, bool) {
	low := strings.ToLower(e.Text)
	if strings.Contains(low, "[authenticationfailed]") {
		return 0, false
	}
	for _, s := range []string{"[unavailable]", "[inuse]", "[limit]", "[serverbug]", "throttled", "simultaneous connections", "too many connections"} {
		if strings.Contains(low, s) {
			wait := 30 * time.Second
			if m := backoff.FindStringSubmatch(e.Text); m != nil { // Microsoft says how long, in milliseconds
				n, _ := strconv.Atoi(m[1])
				wait = time.Duration(n) * time.Millisecond
			}
			if wait > 10*time.Minute {
				wait = 10 * time.Minute
			}
			return wait, true
		}
	}
	return 0, false
}

func refused(err error) error {
	var e *Error
	if errors.As(err, &e) && e.Status != "BYE" {
		if _, ok := e.Pause(); ok { // nothing wrong with the password
			return err
		}
		return fmt.Errorf("%w: %s", ErrAuth, e.Error())
	}
	return err
}

func (c *Client) Login(user, pass string) error {
	var err error
	if c.Has("AUTH=PLAIN") {
		tok := base64.StdEncoding.EncodeToString([]byte("\x00" + user + "\x00" + pass))
		_, err = c.do("AUTHENTICATE PLAIN", func(string) ([]byte, error) { return []byte(tok + "\r\n"), nil })
	} else if c.Has("LOGINDISABLED") {
		return errors.New("this server doesn't let mail apps sign in with a password")
	} else {
		for _, s := range user + pass {
			if s > 0x7e {
				return errors.New("this server only takes passwords made of plain letters, numbers and symbols")
			}
		}
		_, err = c.Do("LOGIN " + quote(user) + " " + quote(pass))
	}
	if err != nil {
		return refused(err)
	}
	return c.capability()
}

// Token signs in with OAuth 2 (SASL XOAUTH2).
func (c *Client) Token(user, token string) error {
	first := base64.StdEncoding.EncodeToString([]byte("user=" + user + "\x01auth=Bearer " + token + "\x01\x01"))
	sent := false
	_, err := c.do("AUTHENTICATE XOAUTH2", func(string) ([]byte, error) {
		if sent { // an error report: answer with an empty line to get the real reply
			return []byte("\r\n"), nil
		}
		sent = true
		return []byte(first + "\r\n"), nil
	})
	if err != nil {
		return refused(err)
	}
	return c.capability()
}

type Folder struct {
	Name  string `json:"name"` // as the server spells it
	Title string `json:"title"`
	Sep   string `json:"sep"`
	Role  string `json:"role,omitempty"`
	Open  bool   `json:"open"` // false for a folder that only holds other folders
}

var roles = map[string]string{`\sent`: "sent", `\drafts`: "drafts", `\trash`: "trash", `\junk`: "junk", `\archive`: "archive", `\all`: "all", `\flagged`: "starred", `\important`: "important"}

// Names used when a server doesn't mark its special folders, as mail programs and providers write them in other languages.
var guesses = func() map[string]string {
	out := map[string]string{}
	for role, names := range map[string]string{
		"sent": "sent, sent items, sent messages, sent mail, gesendet, gesendete elemente, gesendete objekte, gesendete nachrichten, envoyés, éléments envoyés, messages envoyés, enviados, elementos enviados, mensajes enviados, correo enviado, itens enviados, mensagens enviadas, inviati, inviata, posta inviata, messaggi inviati, elementi inviati, verzonden, verzonden items, verzonden berichten, " +
			"wysłane, elementy wysłane, skickat, skickade, skickade objekt, sendt, sendte elementer, sendt post, sendt mail, lähetetyt, lähetetyt kohteet, odeslané, odeslaná pošta, odoslané, elküldött, elküldött elemek, trimise, gönderilmiş öğeler, gönderilenler, отправленные, надіслані, απεσταλμένα, 送信済み, 送信済みアイテム, 已发送, 已发送邮件, 寄件備份, 보낸편지함, 보낸 편지함",
		"drafts": "drafts, draft, entwürfe, entwurf, brouillons, brouillon, borradores, borrador, rascunhos, bozze, concepten, robocze, wersje robocze, kopie robocze, szkice, utkast, kladder, luonnokset, koncepty, rozepsané, piszkozatok, ciorne, taslaklar, черновики, чернетки, πρόχειρα, 下書き, 草稿, 草稿箱, 임시보관함, 임시 보관함",
		"trash": "trash, bin, deleted items, deleted messages, deleted, papierkorb, gelöscht, gelöschte elemente, gelöschte objekte, gelöschte nachrichten, corbeille, éléments supprimés, messages supprimés, papelera, papelera de reciclaje, elementos eliminados, mensajes eliminados, lixo, lixeira, reciclagem, itens excluídos, cestino, posta eliminata, elementi eliminati, prullenbak, prullenmand, verwijderde items, " +
			"kosz, elementy usunięte, papperskorgen, borttaget, borttagna objekt, papirkurv, slettede elementer, slettet post, roskakori, poistetut, koš, odstraněná pošta, kôš, kuka, törölt elemek, coș de gunoi, çöp kutusu, çöp, silinmiş öğeler, корзина, удаленные, удалённые, кошик, κάδος, ごみ箱, 削除済みアイテム, 已删除, 已删除邮件, 垃圾桶, 휴지통",
		"junk":    "junk, spam, junk email, junk e-mail, bulk mail, bulk, junk-e-mail, junk-email, spamverdacht, unerwünscht, courrier indésirable, indésirables, pourriel, correo no deseado, no deseado, lixo eletrónico, lixo eletrônico, lixo electrónico, posta indesiderata, indesiderata, ongewenste e-mail, ongewenst, wiadomości-śmieci, skräppost, uønsket e-post, uønsket mail, søppelpost, roskaposti, nevyžádaná pošta, nevyžiadaná pošta, levélszemét, gereksiz, istenmeyen, спам, нежелательная почта, ανεπιθύμητα, 迷惑メール, 垃圾邮件, 垃圾郵件, 스팸메일함, 스팸함",
		"archive": "archive, archives, archiv, archivieren, archivo, archivio, arquivo, archief, archiwum, arkiv, arkisto, archív, arhivă, arşiv, архив, архів, αρχείο, アーカイブ, 归档, 存档, 封存, 보관함",
	} {
		for _, n := range strings.Split(names, ", ") {
			out[n] = role
		}
	}
	return out
}()

func (c *Client) Folders() ([]Folder, error) {
	cmd := `LIST "" "*"`
	if c.Has("SPECIAL-USE") && c.Has("LIST-EXTENDED") {
		cmd = `LIST "" "*" RETURN (SPECIAL-USE)`
	}
	rs, err := c.Do(cmd)
	if err != nil {
		if rs, err = c.Do(`LIST "" "*"`); err != nil {
			return nil, err
		}
	}
	out, taken := []Folder{}, map[string]bool{}
	for _, r := range rs {
		if len(r.parts) < 4 || !strings.EqualFold(str(r.parts[0]), "LIST") {
			continue
		}
		f := Folder{Name: str(r.parts[3]), Sep: str(r.parts[2]), Open: true}
		fl, _ := r.parts[1].([]any)
		for _, a := range fl {
			k := strings.ToLower(str(a))
			if k == `\noselect` || k == `\nonexistent` {
				f.Open = false
			}
			if v := roles[k]; v != "" && !taken[v] {
				f.Role, taken[v] = v, true
			}
		}
		f.Title = DecodeName(f.Name)
		if strings.EqualFold(f.Name, "INBOX") {
			f.Role, f.Title = "inbox", "Inbox"
		}
		out = append(out, f)
	}
	for deep := 0; deep < 3; deep++ { // one at the top wins over one inside another folder
		for i := range out {
			f := &out[i]
			last, at := f.Title, 0
			if f.Sep != "" {
				at = strings.Count(last, f.Sep)
				last = last[strings.LastIndex(last, f.Sep)+1:]
			}
			if v := guesses[strings.ToLower(last)]; at == deep && f.Role == "" && f.Open && v != "" && !taken[v] {
				f.Role, taken[v] = v, true
			}
		}
	}
	return out, nil
}

func (c *Client) Unread(name string) (uint32, error) {
	rs, err := c.Do("STATUS " + quote(name) + " (UNSEEN)")
	if err != nil {
		return 0, err
	}
	for _, r := range rs {
		if len(r.parts) == 3 && strings.EqualFold(str(r.parts[0]), "STATUS") {
			if l, _ := r.parts[2].([]any); len(l) == 2 {
				return num(l[1]), nil
			}
		}
	}
	return 0, nil
}

func (c *Client) Select(name string) error {
	c.Selected, c.Box = "", Box{}
	rs, err := c.Do("SELECT " + quote(name))
	if err != nil {
		return err
	}
	for _, r := range rs {
		t := strings.ToUpper(r.text)
		if i := strings.Index(t, "[UIDVALIDITY "); i >= 0 {
			v, _, _ := strings.Cut(t[i+13:], "]")
			c.Box.UIDValidity = num(v)
		}
		if strings.Contains(t, "[READ-ONLY]") {
			c.Box.ReadOnly = true
		}
	}
	c.Selected = name
	return nil
}

// Item is what a FETCH says about one message.
type Item struct {
	Seq, UID, Size uint32
	Flags          []string
	Date           time.Time
	Structure      any
	Body           map[string]string // by section, such as "" or "1.2"
}

func (c *Client) Fetch(set, what string, uid bool) ([]Item, error) {
	cmd := "FETCH "
	if uid {
		cmd = "UID FETCH "
	}
	rs, err := c.Do(cmd + set + " " + what)
	if err != nil {
		return nil, err
	}
	var out []Item
	for _, r := range rs {
		if len(r.parts) < 3 || !strings.EqualFold(str(r.parts[1]), "FETCH") {
			continue
		}
		l, _ := r.parts[2].([]any)
		it := Item{Seq: num(r.parts[0]), Body: map[string]string{}}
		for i := 0; i+1 < len(l); i += 2 {
			k, v := strings.ToUpper(str(l[i])), l[i+1]
			switch {
			case k == "UID":
				it.UID = num(v)
			case k == "RFC822.SIZE":
				it.Size = num(v)
			case k == "BODYSTRUCTURE":
				it.Structure = v
			case k == "INTERNALDATE":
				it.Date, _ = time.Parse("_2-Jan-2006 15:04:05 -0700", str(v))
			case k == "FLAGS":
				fl, _ := v.([]any)
				it.Flags = []string{}
				for _, f := range fl {
					it.Flags = append(it.Flags, str(f))
				}
			case strings.HasPrefix(k, "BODY["):
				sec, _, _ := strings.Cut(k[5:], "]")
				if strings.HasPrefix(sec, "HEADER.FIELDS") {
					sec = "HEADER"
				}
				it.Body[sec] = str(v)
			}
		}
		out = append(out, it)
	}
	return out, nil
}

func (c *Client) find(rs []*response, err error) ([]uint32, error) {
	if err != nil {
		return nil, err
	}
	out := []uint32{}
	for _, r := range rs {
		if len(r.parts) > 0 && strings.EqualFold(str(r.parts[0]), "SEARCH") {
			for _, p := range r.parts[1:] {
				out = append(out, num(p))
			}
		}
	}
	return out, nil
}

// Set writes messages the way a command wants them, with runs made short: 1:4,9.
func Set(uids []uint32) string {
	us := append([]uint32{}, uids...)
	sort.Slice(us, func(i, j int) bool { return us[i] < us[j] })
	var s []string
	for i := 0; i < len(us); {
		j := i
		for j+1 < len(us) && us[j+1] <= us[j]+1 {
			j++
		}
		if x := strconv.FormatUint(uint64(us[i]), 10); us[i] == us[j] {
			s = append(s, x)
		} else {
			s = append(s, x+":"+strconv.FormatUint(uint64(us[j]), 10))
		}
		i = j + 1
	}
	return strings.Join(s, ",")
}

func (c *Client) Flag(uids []uint32, flag string, on bool) error {
	op := "-FLAGS.SILENT"
	if on {
		op = "+FLAGS.SILENT"
	}
	_, err := c.Do("UID STORE " + Set(uids) + " " + op + " (" + flag + ")")
	return err
}

func (c *Client) Move(uids []uint32, to string) error {
	if c.Has("MOVE") {
		_, err := c.Do("UID MOVE " + Set(uids) + " " + quote(to))
		return err
	}
	if _, err := c.Do("UID COPY " + Set(uids) + " " + quote(to)); err != nil {
		return err
	}
	return c.Delete(uids)
}

// Delete removes messages for good. Without UIDPLUS a server can only clear away everything marked as deleted at once,
// so that's done only when nothing but these is marked. Otherwise they stay marked, and hidden.
func (c *Client) Delete(uids []uint32) error {
	if err := c.Flag(uids, `\Deleted`, true); err != nil {
		return err
	}
	if c.Has("UIDPLUS") {
		_, err := c.Do("UID EXPUNGE " + Set(uids))
		return err
	}
	marked, err := c.find(c.Do("UID SEARCH DELETED"))
	if err != nil {
		return err
	}
	for _, u := range marked {
		if !old.Contains(uids, u) {
			return nil
		}
	}
	_, err = c.Do("EXPUNGE")
	return err
}

func (c *Client) Create(name string) error {
	_, err := c.Do("CREATE " + quote(EncodeName(name)))
	return err
}

func (c *Client) Rename(from, to string) error {
	_, err := c.Do("RENAME " + quote(from) + " " + quote(to))
	return err
}

func (c *Client) RemoveFolder(name string) error {
	_, err := c.Do("DELETE " + quote(name))
	return err
}

// Append stores a message in a folder and gives its UID when the server says it. at may be zero for now.
func (c *Client) Append(folder, flags string, at time.Time, msg []byte) (uint32, error) {
	date := ""
	if !at.IsZero() {
		date = ` "` + at.Format("_2-Jan-2006 15:04:05 -0700") + `"`
	}
	rs, err := c.do(fmt.Sprintf("APPEND %s (%s)%s {%d}", quote(folder), flags, date, len(msg)), func(string) ([]byte, error) {
		return append(append([]byte{}, msg...), '\r', '\n'), nil
	})
	if err != nil {
		return 0, err
	}
	t := rs[len(rs)-1].text
	if i := strings.Index(strings.ToUpper(t), "[APPENDUID "); i >= 0 {
		v, _, _ := strings.Cut(t[i+11:], "]")
		if f := strings.Fields(v); len(f) == 2 {
			return num(f[1]), nil
		}
	}
	return 0, nil
}

// Idle waits until something changes in the open folder, or for at most d.
func (c *Client) Idle(ctx context.Context, d time.Duration) (changed bool, err error) {
	tag, err := c.start("IDLE")
	if err != nil {
		return false, err
	}
	stop := old.After(ctx, func() { c.conn.Close() })
	defer stop()
	done, end := false, time.Now().Add(d)
	finish := func() error {
		done = true
		c.conn.SetDeadline(time.Now().Add(c.Timeout))
		_, err := c.conn.Write([]byte("DONE\r\n"))
		return err
	}
	for {
		if !done {
			// Waiting is done with a peek, so running out of time never loses half a reply
			c.conn.SetReadDeadline(end)
			if _, err := c.r.Peek(1); err != nil {
				var ne net.Error
				if errors.As(err, &ne) && ne.Timeout() && ctx.Err() == nil {
					if err := finish(); err != nil {
						return false, err
					}
					continue
				}
				return false, err
			}
			c.conn.SetReadDeadline(time.Now().Add(c.Timeout))
		}
		r, err := c.r.response()
		if err != nil {
			return false, err
		}
		if r.tag == tag {
			if r.status != "OK" {
				return changed, &Error{r.status, r.text}
			}
			return changed, nil
		}
		if r.status == "BYE" {
			return false, &Error{"BYE", r.text}
		}
		if r.tag == "*" && len(r.parts) >= 2 {
			had := c.Box.Exists
			c.note(r)
			// some servers repeat the count each time we start waiting, which isn't news
			if k := strings.ToUpper(str(r.parts[1])); k == "EXISTS" && c.Box.Exists != had || k == "EXPUNGE" || k == "FETCH" {
				if changed = true; !done {
					if err := finish(); err != nil {
						return false, err
					}
				}
			}
		}
	}
}

// Text says where the readable part of a message is.
type Text struct{ Section, Encoding, Charset, Type string }

// Layout reads a BODYSTRUCTURE: the first readable part, and whether anything is attached.
func Layout(s any) (t Text, attached bool) {
	var walk func(v any, path string, depth int)
	params := func(v any) map[string]string {
		m := map[string]string{}
		l, _ := v.([]any)
		for i := 0; i+1 < len(l); i += 2 {
			m[strings.ToLower(str(l[i]))] = str(l[i+1])
		}
		return m
	}
	walk = func(v any, path string, depth int) {
		l, ok := v.([]any)
		if !ok || len(l) == 0 || depth > 20 {
			return
		}
		if _, multi := l[0].([]any); multi {
			for i, p := range l {
				if _, ok := p.([]any); !ok {
					break
				}
				sub := strconv.Itoa(i + 1)
				if path != "" {
					sub = path + "." + sub
				}
				walk(p, sub, depth+1)
			}
			return
		}
		if len(l) < 7 {
			return
		}
		if path == "" {
			path = "1"
		}
		kind, sub, ps := strings.ToLower(str(l[0])), strings.ToLower(str(l[1])), params(l[2])
		named := ps["name"] != "" || ps["name*"] != ""
		for _, x := range l[7:] {
			if d, _ := x.([]any); len(d) == 2 {
				if k := strings.ToLower(str(d[0])); k == "attachment" {
					named = true
				} else if k == "inline" && str(l[3]) != "" {
					named = false
				}
			}
		}
		if kind == "text" && (sub == "plain" || sub == "html") && !named {
			if t.Section == "" || t.Type == "html" && sub == "plain" {
				t = Text{path, strings.ToLower(str(l[5])), ps["charset"], sub}
			}
			return
		}
		if named || kind != "text" && kind != "image" && sub != "pgp-signature" && sub != "pkcs7-signature" {
			attached = true
		}
	}
	walk(s, "", 0)
	return
}
