// Package imap is a small IMAP4rev1 client: just what a mail app needs, with no dependencies.
package imap

import (
	"bufio"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Atom is a bare word. Quoted strings and literals are plain strings, so NIL and "NIL" stay different.
type Atom string

const (
	maxLiteral = 64 << 20
	maxDepth   = 60
	maxLine    = 1 << 20
)

type reader struct{ *bufio.Reader }

// response is one reply. Status replies (OK, NO, BAD, BYE, PREAUTH) keep their text; the rest are parsed.
type response struct {
	tag    string // "*", "+" or a command's tag
	status string
	text   string
	parts  []any
}

func (r reader) line() (string, error) {
	var b []byte
	for {
		p, err := r.ReadSlice('\n')
		b = append(b, p...)
		if err == nil {
			return strings.TrimRight(string(b), "\r\n"), nil
		}
		if err != bufio.ErrBufferFull {
			return "", err
		}
		if len(b) > maxLine {
			return "", errors.New("the server sent a line that is far too long")
		}
	}
}

func (r reader) response() (*response, error) {
	tag, err := r.ReadString(' ')
	if err != nil {
		return nil, err
	}
	out := &response{tag: strings.TrimSpace(tag)}
	if len(out.tag) > 64 {
		return nil, errors.New("this doesn't look like a mail server")
	}
	if out.tag == "+" {
		out.text, err = r.line()
		return out, err
	}
	first, end, err := r.value(0)
	if err != nil {
		return nil, err
	}
	if a, ok := first.(Atom); ok {
		switch s := strings.ToUpper(string(a)); s {
		case "OK", "NO", "BAD", "BYE", "PREAUTH":
			out.status = s
			if !end {
				out.text, err = r.line()
				out.text = strings.TrimSpace(out.text)
			}
			return out, err
		}
	}
	out.parts = append(out.parts, first)
	for !end {
		var v any
		if v, end, err = r.value(0); err != nil {
			return nil, err
		}
		if v != nil || !end {
			out.parts = append(out.parts, v)
		}
	}
	return out, nil
}

type closer struct{}

// value reads one value. end is true when the line finished straight after it.
func (r reader) value(depth int) (v any, end bool, err error) {
	if depth > maxDepth {
		return nil, false, errors.New("the server sent something nested too deeply")
	}
	c, err := r.ReadByte()
	for err == nil && (c == ' ' || depth > 0 && (c == '\r' || c == '\n')) { // some servers break lines inside a list
		c, err = r.ReadByte()
	}
	if err != nil {
		return nil, false, err
	}
	switch c {
	case '\r', '\n':
		if c == '\r' {
			_, err = r.ReadByte()
		}
		return nil, true, err
	case '(':
		list := []any{}
		for {
			x, e, err := r.value(depth + 1)
			if err != nil {
				return nil, false, err
			}
			if _, done := x.(closer); done {
				break
			}
			if e {
				return nil, false, errors.New("the server's reply was cut short")
			}
			list = append(list, x)
			if len(list) > 200000 {
				return nil, false, errors.New("the server sent a list that is far too long")
			}
		}
		v = list
	case ')':
		return closer{}, false, nil
	case '"':
		var b strings.Builder
		for {
			if c, err = r.ReadByte(); err != nil {
				return nil, false, err
			}
			if c == '"' {
				break
			}
			if c == '\\' {
				if c, err = r.ReadByte(); err != nil {
					return nil, false, err
				}
			}
			if b.WriteByte(c); b.Len() > maxLine {
				return nil, false, errors.New("the server sent a string that is far too long")
			}
		}
		v = b.String()
	case '{':
		n, err := r.line()
		if err != nil {
			return nil, false, err
		}
		size, err := strconv.ParseInt(strings.TrimRight(n, "+}"), 10, 64)
		if err != nil || size < 0 || size > maxLiteral {
			return nil, false, fmt.Errorf("the server sent a part of %s bytes, which is too big", strings.TrimRight(n, "}"))
		}
		var b strings.Builder
		if _, err = io.CopyN(&b, r, size); err != nil {
			return nil, false, err
		}
		v = b.String()
	default:
		b, in := []byte{c}, c == '['
		for {
			if c, err = r.ReadByte(); err != nil {
				return nil, false, err
			}
			if !in && (c == ' ' || c == ')' || c == '(' || c == '\r' || c == '\n') {
				if err = r.UnreadByte(); err != nil {
					return nil, false, err
				}
				break
			}
			if c == '[' {
				in = true
			} else if c == ']' {
				in = false
			}
			if b = append(b, c); len(b) > maxLine {
				return nil, false, errors.New("the server sent a word that is far too long")
			}
		}
		if v = Atom(b); strings.EqualFold(string(b), "NIL") {
			v = nil
		}
	}
	if depth == 0 { // was that the last thing on the line?
		p, err := r.Peek(1)
		if err != nil {
			return v, false, err
		}
		if p[0] == '\r' || p[0] == '\n' {
			_, err = r.line()
			return v, true, err
		}
	}
	return v, false, nil
}

func str(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case Atom:
		return string(x)
	}
	return ""
}
func num(v any) uint32 { n, _ := strconv.ParseUint(str(v), 10, 32); return uint32(n) }

func quote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\r", "", "\n", "", "\x00", "").Replace(s) + `"`
}

// Mailbox names travel in a UTF-7 of their own (RFC 3501, 5.1.3).
var b64m = base64.NewEncoding("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+,").WithPadding(base64.NoPadding)

func EncodeName(s string) string {
	var o strings.Builder
	var run []rune
	flush := func() {
		if len(run) == 0 {
			return
		}
		var b []byte
		for _, u := range utf16.Encode(run) {
			b = append(b, byte(u>>8), byte(u))
		}
		o.WriteString("&" + b64m.EncodeToString(b) + "-")
		run = nil
	}
	for _, c := range s {
		if c >= 0x20 && c <= 0x7e {
			flush()
			if o.WriteRune(c); c == '&' {
				o.WriteByte('-')
			}
		} else {
			run = append(run, c)
		}
	}
	flush()
	return o.String()
}

func DecodeName(s string) string {
	var o strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '&' {
			o.WriteByte(s[i])
			continue
		}
		j := strings.IndexByte(s[i:], '-')
		if j < 0 {
			return s
		}
		if j == 1 {
			o.WriteByte('&')
		} else {
			b, err := b64m.DecodeString(s[i+1 : i+j])
			if err != nil {
				return s
			}
			var u []uint16
			for k := 0; k+1 < len(b); k += 2 {
				u = append(u, uint16(b[k])<<8|uint16(b[k+1]))
			}
			o.WriteString(string(utf16.Decode(u)))
		}
		i += j
	}
	if !utf8.ValidString(o.String()) {
		return s
	}
	return o.String()
}
