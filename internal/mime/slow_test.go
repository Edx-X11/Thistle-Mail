package mime

import (
	"strings"
	"testing"
	"time"
)

func TestSlow(t *testing.T) {
	for n, s := range map[string]string{
		"hdr":   "To: " + strings.Repeat("a@", 200000),
		"hdr2":  "To: " + strings.Repeat("a@b ", 100000),
		"from":  "From: " + strings.Repeat("=?", 200000),
		"words": "Subject: " + strings.Repeat("=?u?q?a?= ", 60000),
		"fold":  "X: a\n" + strings.Repeat(" b\n", 300000),
		"nest":  strings.Repeat("Content-Type: multipart/mixed; boundary=a\n\n--a\n", 200),
		"bnd":   "Content-Type: multipart/mixed; boundary=a\n\n" + strings.Repeat("--a\n", 300000),
		"text":  "Content-Type: multipart/mixed; boundary=a\n\n" + strings.Repeat("--a\n\nx\n", 200000),
		"paren": "To: " + strings.Repeat("(", 100000),
		"ct":    "Content-Type: " + strings.Repeat("a;", 100000),
	} {
		a := time.Now()
		Read([]byte(s))
		if d := time.Since(a); d > 8*time.Second { // takes a tenth of a second, but far longer under the race detector on a busy machine
			t.Errorf("%s %v", n, d)
		}
	}
}
