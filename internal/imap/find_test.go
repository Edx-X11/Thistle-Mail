package imap

import (
	"strings"
	"testing"
	"time"
)

func TestQuery(t *testing.T) {
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	for in, want := range map[string]string{
		"subway ticket":                          `UID SEARCH TEXT "subway" TEXT "ticket"`,
		`"subway ticket" -bus`:                   `UID SEARCH TEXT "subway ticket" NOT TEXT "bus"`,
		`from:morag subject:"see you" is:unread`: `UID SEARCH FROM "morag" SUBJECT "see you" UNSEEN`,
		"older:30d bigger:5mb":                   `UID SEARCH SENTBEFORE 01-Dec-2026 LARGER 5000000`,
		"after:2026-02-03 -is:starred":           `UID SEARCH SENTSINCE 03-Feb-2026 NOT FLAGGED`,
		"has:file":                               `UID SEARCH ALL`,
		"straße from:jürgen x":                   "UID SEARCH CHARSET UTF-8 TEXT {7}|straße FROM {7}|jürgen TEXT \"x\"",
		"12:30 http://a.b is:odd before:soon":    `UID SEARCH TEXT "12:30" TEXT "http://a.b" TEXT "is:odd" TEXT "before:soon"`,
		`a"b\c` + "\r\nX LOGOUT":                 `UID SEARCH TEXT "a" TEXT "b\\c  X LOGOUT"`,
		"from: -":                                `UID SEARCH TEXT "-"`,
	} {
		if got := strings.Join(ParseQuery(in, now).lines(), "|"); got != want {
			t.Errorf("%q\n got %s\nwant %s", in, got, want)
		}
	}
	if q := ParseQuery("has:file x", now); q.Files != 1 || q.Empty() {
		t.Error("has:file")
	}
	if !ParseQuery("  ", now).Empty() {
		t.Error("nothing should be nothing")
	}
}

func FuzzQuery(f *testing.F) {
	f.Add("from:a \"b\r\nc\" -d")
	f.Fuzz(func(t *testing.T, s string) {
		for _, l := range ParseQuery(s, time.Now()).lines() {
			if strings.ContainsAny(l, "\r\n\x00") {
				t.Fatalf("%q", l)
			}
		}
	})
}

func TestSet(t *testing.T) {
	for want, in := range map[string][]uint32{"": nil, "7": {7}, "1:4,9,11:12": {3, 1, 2, 4, 9, 12, 11}, "5": {5, 5}} {
		if got := Set(in); got != want {
			t.Errorf("%v gave %s, not %s", in, got, want)
		}
	}
}
