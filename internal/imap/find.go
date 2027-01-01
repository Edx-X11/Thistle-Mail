package imap

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Query is what someone typed in the search box, understood.
type Query struct {
	keys  []key
	Files int // 1 for only messages with files, -1 for only those without. Servers can't look for that, so it's checked afterwards
}

type key struct {
	not        bool
	name, word string // word goes in quotes, or as a literal when it isn't plain ASCII
	raw        bool   // word is a number or a date, and goes as it is
}

var part = regexp.MustCompile(`-?(?:[a-zA-Z]+:)?(?:"[^"]*"?|[^\s"]+)`)
var span = regexp.MustCompile(`^(\d{1,4})([dwmy])$`)
var amount = regexp.MustCompile(`(?i)^(\d{1,6})(kb?|mb?)?$`)

// ParseQuery reads words, "whole phrases", -without, and from: to: cc: subject: has:file is:unread is:starred is:answered
// before: after: older:30d newer:2w bigger:5mb smaller:. Anything it doesn't know is looked for as it stands.
func ParseQuery(s string, now time.Time) Query {
	var q Query
	for _, w := range part.FindAllString(strings.ToValidUTF8(s, ""), 30) {
		k := key{}
		whole := w
		if len(w) > 1 && w[0] == '-' {
			k.not, w = true, w[1:]
		}
		name, v, ok := strings.Cut(w, ":")
		if strings.HasPrefix(w, `"`) {
			ok = false
		}
		if ok {
			name, v = strings.ToLower(name), strings.Trim(v, `"`)
			low := strings.ToLower(v)
			switch name {
			case "from", "to", "cc", "subject":
				k.name, k.word = strings.ToUpper(name), v
			case "has":
				if strings.HasPrefix("files", low) && low != "" || strings.HasPrefix("attachments", low) && low != "" {
					if q.Files = 1; k.not {
						q.Files = -1
					}
					continue
				}
			case "is":
				k.name = map[string]string{"unread": "UNSEEN", "new": "UNSEEN", "read": "SEEN", "starred": "FLAGGED", "answered": "ANSWERED"}[low]
			case "before", "after", "older", "newer":
				if t, good := day(low, now); good {
					k.name, k.raw = "SENTBEFORE", true
					if name == "after" || name == "newer" {
						k.name = "SENTSINCE"
					}
					k.word = t.Format("02-Jan-2006")
				}
			case "bigger", "larger", "smaller":
				if m := amount.FindStringSubmatch(low); m != nil {
					n, _ := strconv.Atoi(m[1])
					switch {
					case strings.HasPrefix(m[2], "k"):
						n *= 1000
					case strings.HasPrefix(m[2], "m"):
						n = min64(n, 2000) * 1000000
					}
					k.name, k.raw, k.word = "LARGER", true, strconv.Itoa(n)
					if name == "smaller" {
						k.name = "SMALLER"
					}
				}
			}
		}
		if k.name == "" { // just words
			w = whole
			if k.not {
				w = w[1:]
			}
			k.name, k.word = "TEXT", strings.Trim(w, `"`)
		}
		if k.word == "" && (k.raw || k.name == "TEXT" || k.name == "FROM" || k.name == "TO" || k.name == "CC" || k.name == "SUBJECT") {
			continue
		}
		q.keys = append(q.keys, k)
	}
	return q
}

func min64(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func day(s string, now time.Time) (time.Time, bool) {
	if m := span.FindStringSubmatch(s); m != nil {
		n, _ := strconv.Atoi(m[1])
		switch m[2] {
		case "d":
			return now.AddDate(0, 0, -n), true
		case "w":
			return now.AddDate(0, 0, -7*n), true
		case "m":
			return now.AddDate(0, -n, 0), true
		}
		return now.AddDate(-n, 0, 0), true
	}
	for _, f := range []string{"2006-1-2", "2006/1/2", "2.1.2006", "2006-1", "2006"} {
		if t, err := time.Parse(f, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// Empty says there's nothing to look for.
func (q Query) Empty() bool { return len(q.keys) == 0 && q.Files == 0 }

// lines is the command in pieces: the server has to say it's ready before each one that follows a literal.
func (q Query) lines() []string {
	plain := true
	for _, k := range q.keys {
		plain = plain && english(k.word)
	}
	cmd := "UID SEARCH"
	if !plain {
		cmd += " CHARSET UTF-8"
	}
	if len(q.keys) == 0 {
		return []string{cmd + " ALL"}
	}
	var out []string
	for _, k := range q.keys {
		word := strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return ' '
			}
			return r
		}, k.word)
		if k.not {
			cmd += " NOT"
		}
		cmd += " " + k.name
		switch ascii := english(word); {
		case word == "":
		case k.raw:
			cmd += " " + word
		case ascii:
			cmd += " " + quote(word)
		default:
			out = append(out, fmt.Sprintf("%s {%d}", cmd, len(word)))
			cmd = word
		}
	}
	return append(out, cmd)
}

// news asks what has changed. Until then a server may search as if the newest mail weren't there.
func (c *Client) news() error { _, err := c.Do("NOOP"); return err }

// Find looks for messages on the server, oldest first. Microsoft's servers turn away every search with a letter outside
// English in it. Then the words they can take still narrow it down, and left holds the ones to check afterwards.
func (c *Client) Find(q Query) (us []uint32, left Words, err error) {
	if err = c.news(); err != nil {
		return nil, nil, err
	}
	us, err = c.ask(q)
	var no *Error
	if !errors.As(err, &no) {
		return us, nil, err
	}
	easy := Query{}
	for _, k := range q.keys {
		if english(k.word) {
			easy.keys = append(easy.keys, k)
		} else {
			left = append(left, k)
		}
	}
	if left == nil {
		return nil, nil, err
	}
	if us, err = c.ask(easy); err != nil {
		return nil, nil, err
	}
	return us, left, nil
}

func english(s string) bool { return strings.IndexFunc(s, func(r rune) bool { return r >= 0x7f }) < 0 }

// Words are the parts of a search the server couldn't do.
type Words []key

// Match checks a message against them. The text is only asked for when it's needed.
func (w Words) Match(from, to, cc, subject string, text func() string) bool {
	in := func(s string, k key) bool {
		return strings.Contains(strings.ToLower(s), strings.ToLower(k.word))
	}
	for _, k := range w {
		ok := false
		switch k.name {
		case "FROM":
			ok = in(from, k)
		case "TO":
			ok = in(to, k)
		case "CC":
			ok = in(cc, k)
		case "SUBJECT":
			ok = in(subject, k)
		default:
			ok = in(from+"\n"+to+"\n"+cc+"\n"+subject, k) || in(text(), k)
		}
		if ok == k.not {
			return false
		}
	}
	return true
}

// Answers finds the messages that say they answer one with this ID.
func (c *Client) Answers(id string) ([]uint32, error) {
	if len(id) < 3 || !english(id) {
		return nil, nil
	}
	if err := c.news(); err != nil {
		return nil, err
	}
	us, err := c.find(c.Do("UID SEARCH OR HEADER IN-REPLY-TO " + quote(id) + " HEADER REFERENCES " + quote(id)))
	var no *Error
	if errors.As(err, &no) { // not every server can look there
		return nil, nil
	}
	return us, err
}

func (c *Client) ask(q Query) ([]uint32, error) {
	l := q.lines()
	i := 0
	return c.find(c.do(l[0], func(string) ([]byte, error) {
		i++
		if i >= len(l) {
			return nil, fmt.Errorf("the server asked for something unexpected")
		}
		return []byte(l[i] + "\r\n"), nil
	}))
}
