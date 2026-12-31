package mime

import "testing"

func TestOlderCharsets(t *testing.T) {
	for n, s := range tables {
		if len([]rune(s)) != 128 {
			t.Errorf("%s has %d letters", n, len([]rune(s)))
		}
	}
	for _, a := range alias {
		if tables[a] == "" {
			t.Errorf("%s isn't there", a)
		}
	}
	for _, x := range [][3]string{{"KOI8-R", "\xf0\xd2\xc9\xd7\xc5\xd4", "Привет"}, {"windows-1251", "\xcf\xf0\xe8\xe2\xe5\xf2", "Привет"}, {"iso-8859-2", "\xb1\xf3\xb3", "ąół"}, {"ISO-8859-7", "\xc3\xe5\xe9\xe1", "Γεια"}, {"iso-8859-9", "\xfe\xf0", "şğ"}, {"windows-1255", "\xf9\xec\xe5\xed", "שלום"}, {"cp850", "\x81", "ü"}} {
		if got, ok := Decode(x[0], []byte(x[1])); !ok || got != x[2] {
			t.Errorf("%s: %q", x[0], got)
		}
	}
	if _, ok := Decode("gb2312", []byte("\xc4\xe3")); ok {
		t.Error("the page does those")
	}
}
