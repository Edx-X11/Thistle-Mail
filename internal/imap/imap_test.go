package imap

import (
	"bufio"
	"strings"
	"testing"
)

func TestNames(t *testing.T) {
	for plain, coded := range map[string]string{"Entwürfe": "Entw&APw-rfe", "A & B": "A &- B", "台北": "&U,BTFw-", "🌧": "&2DzfJw-"} {
		if EncodeName(plain) != coded || DecodeName(coded) != plain {
			t.Errorf("%q: %q, %q", plain, EncodeName(plain), DecodeName(coded))
		}
	}
}

func TestReplies(t *testing.T) {
	in := "* 3 FETCH (UID 9 FLAGS (\\Seen $x) BODY[HEADER.FIELDS (FROM \"TO\")] {5}\r\na)\r\nb X \"q\\\"(\" NIL)\r\n* OK [UIDVALIDITY 5] (odd text\r\n* LIST (\r\n) NIL {3}\r\nabc\r\n* SEARCH\r\nT1 NO [X] bad \"quote\r\n"
	r := reader{bufio.NewReader(strings.NewReader(in))}
	a, err := r.response()
	if err != nil {
		t.Fatal(err)
	}
	l := a.parts[2].([]any)
	if num(l[1]) != 9 || str(l[5]) != "a)\r\nb" || str(l[7]) != `q"(` || l[8] != nil {
		t.Fatalf("%#v", l)
	}
	if b, err := r.response(); err != nil || b.status != "OK" || b.text != "[UIDVALIDITY 5] (odd text" {
		t.Fatalf("%+v %v", b, err)
	}
	if b, err := r.response(); err != nil || len(b.parts) != 4 || str(b.parts[3]) != "abc" {
		t.Fatalf("%+v %v", b, err)
	}
	if b, err := r.response(); err != nil || len(b.parts) != 1 {
		t.Fatalf("%+v %v", b, err)
	}
	if b, err := r.response(); err != nil || b.tag != "T1" || b.status != "NO" {
		t.Fatalf("%+v %v", b, err)
	}
}

func FuzzReplies(f *testing.F) {
	f.Add("* 1 FETCH (A {1}\r\nx)\r\n")
	f.Fuzz(func(t *testing.T, s string) {
		r := reader{bufio.NewReader(strings.NewReader(s))}
		for i := 0; i < 50; i++ {
			a, err := r.response()
			if err != nil {
				return
			}
			for _, p := range a.parts {
				Layout(p)
			}
		}
	})
}
