// Package mime reads and writes mail messages. It is forgiving when reading: a lot of real mail breaks the rules.
package mime

import (
	"encoding/base64"
	"regexp"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// 0x80 to 0x9f in Windows-1252, which is also what "iso-8859-1" mail really uses.
var w1252 = [32]rune{0x20ac, 0x81, 0x201a, 0x192, 0x201e, 0x2026, 0x2020, 0x2021, 0x2c6, 0x2030, 0x160, 0x2039, 0x152, 0x8d, 0x17d, 0x8f, 0x90, 0x2018, 0x2019, 0x201c, 0x201d, 0x2022, 0x2013, 0x2014, 0x2dc, 0x2122, 0x161, 0x203a, 0x153, 0x9d, 0x17e, 0x178}

func latin(b []byte, fix map[byte]rune) string {
	var o strings.Builder
	for _, c := range b {
		r := rune(c)
		if f, ok := fix[c]; ok {
			r = f
		} else if c >= 0x80 && c < 0xa0 {
			r = w1252[c-0x80]
		}
		o.WriteRune(r)
	}
	return o.String()
}

// Decode turns bytes into text. ok is false for a character set it doesn't know; the page has a decoder for those.
func Decode(charset string, b []byte) (text string, ok bool) {
	switch strings.ToLower(strings.Trim(charset, `"' `)) {
	case "", "utf-8", "utf8", "us-ascii", "ascii", "ansi_x3.4-1968", "unknown-8bit", "utf-8//translit":
		if utf8.Valid(b) {
			return string(b), true
		}
		if charset == "" || !strings.Contains(strings.ToLower(charset), "utf") {
			return latin(b, nil), true
		}
		return strings.ToValidUTF8(string(b), "\ufffd"), true
	case "iso-8859-1", "latin1", "iso_8859-1", "iso8859-1", "windows-1252", "cp1252", "l1":
		return latin(b, nil), true
	case "iso-8859-15", "latin9", "iso8859-15":
		return latin(b, map[byte]rune{0xa4: 0x20ac, 0xa6: 0x160, 0xa8: 0x161, 0xb4: 0x17d, 0xb8: 0x17e, 0xbc: 0x152, 0xbd: 0x153, 0xbe: 0x178}), true
	case "utf-16", "utf-16le", "utf-16be":
		big := !strings.HasSuffix(strings.ToLower(charset), "le")
		if len(b) > 1 && b[0] == 0xff && b[1] == 0xfe {
			big, b = false, b[2:]
		} else if len(b) > 1 && b[0] == 0xfe && b[1] == 0xff {
			big, b = true, b[2:]
		}
		u := make([]uint16, 0, len(b)/2)
		for i := 0; i+1 < len(b); i += 2 {
			if big {
				u = append(u, uint16(b[i])<<8|uint16(b[i+1]))
			} else {
				u = append(u, uint16(b[i+1])<<8|uint16(b[i]))
			}
		}
		return string(utf16.Decode(u)), true
	}
	name := strings.ToLower(strings.Trim(charset, `"' `))
	if name == "utf-7" || name == "unicode-1-1-utf-7" {
		return utf7(string(b)), true
	}
	if a := alias[name]; a != "" {
		name = a
	}
	if t, ok := tables[name]; ok {
		up := []rune(t)
		var o strings.Builder
		for _, c := range b {
			if c < 0x80 {
				o.WriteByte(c)
			} else {
				o.WriteRune(up[c-0x80])
			}
		}
		return o.String(), true
	}
	return "", false
}

var shifted = regexp.MustCompile(`\+[A-Za-z0-9+/]*-?`)

// utf7 is what some old Exchange servers write: letters as base64 between a plus and a minus.
func utf7(s string) string {
	return shifted.ReplaceAllStringFunc(s, func(w string) string {
		in := strings.TrimSuffix(w[1:], "-")
		if in == "" {
			if w == "+-" {
				return "+"
			}
			return w
		}
		b, _ := base64.RawStdEncoding.DecodeString(in)
		t, _ := Decode("utf-16be", b[:len(b)&^1])
		return t
	})
}

var inside = regexp.MustCompile(`(?i)<meta[^>]{0,200}charset\s*=\s*["']?\s*([A-Za-z0-9_:.-]+)`)

// htmlSet is the character set of an HTML part. When the message doesn't say, the page inside often does.
func htmlSet(said string, b []byte) string {
	switch strings.ToLower(strings.Trim(said, `"' `)) {
	case "", "us-ascii", "ascii", "unknown-8bit", "x-unknown", "default":
	default:
		return said
	}
	if utf8.Valid(b) {
		return said
	}
	top := b
	if len(top) > 4096 {
		top = top[:4096]
	}
	if m := inside.FindSubmatch(top); m != nil && !strings.HasPrefix(strings.ToLower(string(m[1])), "utf-") {
		return string(m[1])
	}
	return said
}
